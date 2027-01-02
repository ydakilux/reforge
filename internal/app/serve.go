package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/fallback"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/logging"
	"github.com/ydakilux/reforge/internal/notify"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/power"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

// activeHeadlessRun ensures that one conversion runs at a time and tracks the
// batch started via the Web UI, if any. Whoever holds the reservation (busy)
// must give it back through nextOrRelease.
type activeHeadlessRun struct {
	mu   sync.Mutex
	busy bool
	// cancel ends the batch, also while it has no ctrl yet.
	cancel context.CancelFunc
	ctrl   *pipeline.Controller
	pipe   *pipeline.Pipeline
	ui     *tui.UI
	wg     sync.WaitGroup
}

// startOrQueue reserves the converter and calls start, or queues req on hub
// when a conversion is active, in which case the queued batch is returned.
// Reserving and queuing share one lock, so no accepted request is ever lost.
func (r *activeHeadlessRun) startOrQueue(hub *webui.Hub, req webui.StartRunRequest, start func()) *webui.QueuedBatch {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.busy {
		b := hub.EnqueueBatch(req)
		return &b
	}
	r.busy = true
	r.wg.Add(1)
	start()
	return nil
}

// control applies an action of the web page to the batch. ok is false when none
// is running.
func (r *activeHeadlessRun) control(action string, hub *webui.Hub) (ok bool, err error) {
	r.mu.Lock()
	cancel, ctrl, pipe, ui := r.cancel, r.ctrl, r.pipe, r.ui
	r.mu.Unlock()
	switch {
	case ctrl != nil:
		return true, executeWebControl(action, ctrl, pipe, ui)
	case cancel != nil && (action == "stop_now" || action == "stop_after_current"):
		cancel()
		hub.OnControlState(false, tui.StopKindNow)
		return true, nil
	}
	return false, nil
}

// reserveForMainRun takes the reservation for the terminal run, so that Web UI
// requests queue behind it. It must be called before the server starts.
func (r *activeHeadlessRun) reserveForMainRun() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.busy = true
	r.wg.Add(1)
}

// nextOrRelease returns the next queued batch while keeping the reservation.
// When the queue is empty or drain is false, it gives the reservation back.
func (r *activeHeadlessRun) nextOrRelease(hub *webui.Hub, drain bool) (webui.StartRunRequest, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel, r.ctrl, r.pipe, r.ui = nil, nil, nil, nil
	if drain {
		if b, ok := hub.PopNextBatch(); ok {
			return b.Request, true
		}
	}
	hub.SetCurrentBatch(nil)
	r.busy = false
	r.wg.Done()
	return webui.StartRunRequest{}, false
}

func driveEntriesFromTUI() []webui.DriveEntry {
	src := getAvailableDrives()
	out := make([]webui.DriveEntry, 0, len(src))
	for _, d := range src {
		out = append(out, webui.DriveEntry{
			Root:      d.Root,
			Label:     d.Label,
			FreeBytes: d.FreeBytes,
		})
	}
	return out
}

// buildQueueItemsAndTotalBytes orders files identically to [discovery.Produce]
// so FileNum 1..N matches the live conversion queue 1-for-1.
func buildQueueItemsAndTotalBytes(ctx context.Context, files []string) ([]webui.QueueFileItem, int64) {
	groups := discovery.OrderFilesByFolder(files)
	items := make([]webui.QueueFileItem, 0, len(files))
	var totalBytes int64
	num := 0
	for _, g := range groups {
		for _, fp := range g.Files {
			num++
			var sz int64
			if info, err := fileutil.Interruptible(ctx, func() (os.FileInfo, error) { return os.Stat(fp) }); err == nil {
				sz = info.Size()
				totalBytes += sz
			}
			items = append(items, webui.QueueFileItem{
				FileNum:   num,
				Name:      filepath.Base(fp),
				Folder:    g.Name,
				SizeBytes: sz,
				Status:    "pending",
			})
		}
	}
	return items, totalBytes
}

func executeWebControl(action string, ctrl *pipeline.Controller, pipe *pipeline.Pipeline, ui *tui.UI) error {
	if ctrl == nil {
		return i18n.Errorf("No conversion is running any more.")
	}
	switch action {
	case "pause":
		if !ctrl.IsPaused() {
			ctrl.Pause()
			if ui != nil {
				ui.SendControlState(true, tui.StopKindNone)
			}
		}
	case "resume":
		if ctrl.IsPaused() {
			ctrl.Resume()
			if ui != nil {
				ui.SendControlState(false, tui.StopKindNone)
			}
		}
	case "toggle_pause":
		if ctrl.IsPaused() {
			ctrl.Resume()
			if ui != nil {
				ui.SendControlState(false, tui.StopKindNone)
			}
		} else {
			ctrl.Pause()
			if ui != nil {
				ui.SendControlState(true, tui.StopKindNone)
			}
		}
	case "stop_after_current":
		ctrl.StopAfterCurrent()
		if ui != nil {
			ui.SendControlState(false, tui.StopKindAfterCurrent)
		}
	case "stop_now":
		ctrl.StopNow()
		if pipe != nil {
			pipe.Stop()
		}
		if ui != nil {
			ui.SendControlState(false, tui.StopKindNow)
		}
	default:
		return i18n.Errorf("unsupported action %q", action)
	}
	return nil
}

func fallbackListenAddr(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "127.0.0.1:0"
	}
	if host == "" {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, "0")
}

// startServerWithFallback binds cfg.ListenAddr, falling back to an ephemeral
// free port on the same interface if the configured port is already occupied.
func startServerWithFallback(cfg webui.ServerConfig, logger *logrus.Logger) (*webui.Server, error) {
	srv, err := webui.NewServer(cfg)
	if err != nil {
		origAddr := cfg.ListenAddr
		cfg.ListenAddr = fallbackListenAddr(origAddr)
		srv, err = webui.NewServer(cfg)
		if err != nil {
			return nil, err
		}
		if logger != nil {
			logger.Warnf("Port %s busy — Web UI bound to fallback address %s", origAddr, srv.Addr())
		}
	}
	srv.Start()
	return srv, nil
}

// RunServe starts Reforge in persistent HTTP/SSE server mode (`reforge serve`),
// allowing remote monitoring, pause/resume/cancel, history/dashboard browsing,
// and launching new conversion batches from any browser on the LAN or reverse proxy.
func RunServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configFlag := fs.String("config", "reforge.json", "Path to config file")
	addrFlag := fs.String("addr", "", "Listen address (overrides config web.listen_addr, default 127.0.0.1:8300, this machine only; 0.0.0.0:8300 opens it to the network with a PIN)")
	tokenFlag := fs.String("token", "", "PIN or Bearer token required to access the Web UI (created and saved automatically when the address is open to the network)")
	dbPathFlag := fs.String("db-path", "", "Path to SQLite database (default: conversions.db next to executable)")
	langFlag := fs.String("lang", "", "Display language: en or fr (default: the language setting, else the system language)")
	openFlag := fs.Bool("open", false, "Open the Web UI in the default browser on startup")
	activityFlag := fs.String("activity-mode", "", "Behaviour when the PC is in use: eco, pause, or off (default: config / eco)")
	idleFlag := fs.Int("idle-minutes", 0, "Minutes of inactivity before restoring full speed (default: config / 3)")
	_ = fs.Parse(args)

	exePath, err := os.Executable()
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Reforge cannot find its own folder: %s.\n", fileutil.Reason(err)))
		os.Exit(1)
	}
	execDir := filepath.Dir(exePath)

	cfgPath := *configFlag
	if !filepath.IsAbs(cfgPath) {
		cfgPath = filepath.Join(execDir, cfgPath)
	}
	cfg, err := cfgpkg.LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Reforge cannot read its settings in %s: %s.\nCorrect that file, or rename it to start again with the default settings.\n", cfgPath, fileutil.Reason(err)))
		os.Exit(1)
	}
	if err := setLanguage(*langFlag, cfg.Language); err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Error: %v\n", err))
		os.Exit(1)
	}
	cfg.NonInteractive = true
	cfgpkg.ApplyGPUDefaults(&cfg)
	cfgpkg.ApplyQualityDefaults(&cfg)
	cfgpkg.ApplyWebDefaults(&cfg)

	if *addrFlag != "" {
		cfg.Web.ListenAddr = *addrFlag
	}
	if *tokenFlag != "" {
		cfg.Web.AuthToken = *tokenFlag
	}
	if *activityFlag != "" {
		cfg.Activity.Mode = *activityFlag
	}
	if *idleFlag > 0 {
		cfg.Activity.IdleMinutes = *idleFlag
	}
	cfgpkg.ApplyActivityDefaults(&cfg)

	if err := ensureWebToken(&cfg, cfgPath); err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Warning: %s. This PIN only works until Reforge is closed.\n", fileutil.Reason(err)))
	}

	logger, logCleanup := logging.SetupLogging(cfg.Seq.ServerURL, cfg.Seq.APIKey, cfg.LogLevel, execDir, cfg.Seq.Enabled, os.Stdout)
	defer logCleanup()

	dbPath := *dbPathFlag
	if dbPath == "" {
		dbPath = filepath.Join(execDir, "conversions.db")
	}
	store, err := database.NewSQLiteStore(dbPath, logger)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Reforge cannot open its history (%s): %s.\nYour videos are not affected. Close any other Reforge, then start it again.\n", dbPath, fileutil.Reason(err)))
		os.Exit(1)
	}
	defer store.Close()

	ffmpegExe := cfgpkg.ResolveExecutable(cfg.FFmpegPath, cfgpkg.ExeName("ffmpeg"), execDir)
	if ffmpegExe == "" {
		fmt.Fprintln(os.Stderr, i18n.T("Reforge needs FFmpeg, a free program that does the conversion, and cannot find it.\nDownload it from https://www.ffmpeg.org/download.html, then put ffmpeg.exe and ffprobe.exe in the folder of reforge.exe."))
		os.Exit(1)
	}

	hw := queryHardware(ffmpegExe)
	bestHEVC, bestAV1 := probeBestEncoders(ffmpegExe, cfgPath, hw, logger)
	qCaps := quality.ProbeCapabilities(ffmpegExe)

	hub := webui.NewHub(AppVersion, "serve")
	hub.SetConcurrencyRecorder(func(runID int64, s database.ConcurrencySample) {
		_ = store.RecordConcurrencySample(context.Background(), runID, s)
	})
	hub.SetCapabilities(webCapabilities(bestHEVC, bestAV1, qCaps))
	thisPC := newMachine(machineInfo{hardware: hw, bestHEVC: bestHEVC, bestAV1: bestAV1, qCaps: qCaps})

	active := &activeHeadlessRun{}
	storeProvider := func() (database.Store, func(), error) {
		return store, nil, nil
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	bridge := startActivityBridge(ctx, cfg.Activity, logger)
	bridge.attachHub(hub)
	cfgStore := newLiveConfigStore(cfgPath, cfg, bridge)

	startRun := func(req webui.StartRunRequest) *webui.QueuedBatch {
		runner := &batchRunner{
			ctx:           ctx,
			execDir:       execDir,
			cfgPath:       cfgPath,
			config:        cfgStore.get,
			ffmpegExe:     ffmpegExe,
			machine:       thisPC,
			storeProvider: storeProvider,
			hub:           hub,
			active:        active,
			logDest:       logger.Out,
		}
		return active.startOrQueue(hub, req, func() { go runner.runAll(req) })
	}

	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr:       cfg.Web.ListenAddr,
		AuthToken:        cfg.Web.AuthToken,
		Hub:              hub,
		OnActivityConfig: bridge.configure,
		OnGetConfig:      cfgStore.get,
		OnSaveConfig:     cfgStore.save,
		OnSetLanguage:    cfgStore.setLanguage,
		OnCheckCopy:      copyChecker(cfg, execDir),
		OnRunAdvisor: func(callCtx context.Context) (*webui.AdvisorReport, error) {
			// No encoder names: a card or driver may have changed since the start.
			return RunPCAdvisor(callCtx, ffmpegExe, cfgPath, "", "", thisPC.get().qCaps, logger, nil)
		},
		StoreProvider:   storeProvider,
		DrivesProvider:  driveEntriesFromTUI,
		VideoExtensions: cfg.FileExtensions,
		OnControl: func(action string) error {
			if ok, err := active.control(action, hub); ok {
				return err
			}
			return executeWebControl(action, nil, nil, nil)
		},
		OnRemoveQueueItems: func(fileNums []int) {
			active.mu.Lock()
			ctrl := active.ctrl
			active.mu.Unlock()
			if ctrl != nil {
				ctrl.SkipFiles(fileNums)
			}
		},
		OnStartRun: func(req webui.StartRunRequest) (*webui.QueuedBatch, error) {
			for _, p := range req.Paths {
				if _, err := os.Stat(p); err != nil {
					return nil, i18n.Errorf("Reforge cannot open %s: %s. Nothing was started. Choose the folder or the video again.", p, fileutil.Reason(err))
				}
			}
			if req.Encoder != "" {
				if err := cfgpkg.ValidateEncoder(req.Encoder); err != nil {
					return nil, err
				}
			}
			return startRun(req), nil
		},
		Logger: logger,
	})
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.Errno(10048)) { // 10048 on Windows
			fmt.Fprint(os.Stderr, i18n.T("\nAnother program already uses %s, most likely Reforge itself.\nOpen that page in a browser, or close the other Reforge, or choose another port with --addr.\n", cfg.Web.ListenAddr))
		} else {
			fmt.Fprint(os.Stderr, i18n.T("The web page of Reforge could not start at %s: %s.\n", cfg.Web.ListenAddr, fileutil.Reason(err)))
		}
		if args == nil { // from the menu: the window would close with the message
			fmt.Fprint(os.Stderr, i18n.T("\nPress Enter to close.\n"))
			_, _ = fmt.Scanln()
		}
		os.Exit(1)
	}
	// Before the server starts, so that saved runs come before new requests.
	pending := restorePendingRuns(cfgPath, hub, logger, func(req webui.StartRunRequest) { startRun(req) })
	defer pending.close()
	srv.Start()

	fmt.Println()
	fmt.Print(i18n.T("Reforge v%s — Web Remote Server active\n", AppVersion))
	fmt.Println("────────────────────────────────────────────────────────")
	for _, u := range srv.DisplayURLs() {
		fmt.Printf("  ➜  %s\n", u)
	}
	if cfg.Web.AuthToken != "" {
		fmt.Print(i18n.T("  🔒 PIN: %s\n", cfg.Web.AuthToken))
	}
	fmt.Println(i18n.T("  Press Ctrl+C to stop the server."))
	fmt.Println()

	if *openFlag {
		_ = openURL(srv.PrimaryURL())
	}

	<-ctx.Done()
	again := make(chan os.Signal, 1)
	signal.Notify(again, os.Interrupt, syscall.SIGTERM)
	defer limitExit(again, exitNotice, exitLimit, func(s string) { fmt.Println(s) }, os.Exit)()
	logger.Info("Shutting down Reforge Web Server...")
	hub.KeepQueue()
	active.mu.Lock()
	busy := active.busy
	active.mu.Unlock()
	if busy && pending != nil {
		fmt.Println(i18n.T("The current run and the queue continue at the next start."))
	}
	_, _ = active.control("stop_now", hub)
	active.wg.Wait()
	notify.Flush(flushTimeout)

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

// batchRunner runs conversion batches requested through the Web UI.
type batchRunner struct {
	ctx           context.Context
	execDir       string
	cfgPath       string
	config        func() (types.Config, error) // settings of the batches
	savedConfig   func() (types.Config, error) // latest saved settings, if config is older
	ffmpegExe     string
	machine       *machine // shared with the other batches
	machineInfo            // what the current batch uses, set by refreshHardware
	storeProvider func() (database.Store, func(), error)
	hub           *webui.Hub
	active        *activeHeadlessRun
	logDest       io.Writer
}

// runAll runs req and then every batch queued meanwhile. The caller must hold
// the reservation of b.active; runAll gives it back.
func (b *batchRunner) runAll(req webui.StartRunRequest) {
	for {
		b.run(req)
		if b.ctx.Err() != nil {
			b.hub.KeepQueue()
		}
		next, ok := b.active.nextOrRelease(b.hub, b.ctx.Err() == nil)
		if !ok {
			return
		}
		req = next
	}
}

func (b *batchRunner) run(req webui.StartRunRequest) {
	hub, ffmpegExe := b.hub, b.ffmpegExe
	phone := b.newNotifier()
	defer power.KeepAwake()()
	ctx, cancel := context.WithCancel(b.ctx)
	defer cancel()
	if hub != nil {
		hub.SetCurrentBatch(&req)
		hub.BeginPreparing("")
	}
	b.active.mu.Lock()
	b.active.cancel = cancel
	b.active.mu.Unlock()
	// stopped ends the batch when it was told to stop before its first file.
	stopped := func() bool {
		if ctx.Err() == nil {
			return false
		}
		b.notify(i18n.T("Conversion stopped. The originals have not changed."))
		if hub != nil {
			if b.ctx.Err() != nil {
				hub.KeepQueue() // Reforge is closing: nobody cancelled the queue
			}
			hub.FinishRun(true)
		}
		return true
	}
	if req.Restored {
		b.waitForPaths(ctx, req.Paths)
	}
	if stopped() {
		return
	}

	store, closeStore, err := b.storeProvider()
	if err != nil || store == nil {
		if hub != nil {
			hub.OnLog(i18n.T("✗ Nothing was converted: Reforge cannot open its history (%s). Your videos are not affected. Close any other Reforge, then try again.", fileutil.Reason(err)))
			hub.FinishRun(true)
		}
		phone.RunFailed()
		return
	}
	if closeStore != nil {
		defer closeStore()
	}

	cfg, err := b.config()
	if err != nil {
		hub.OnLog(i18n.T("✗ Nothing was converted: Reforge cannot read its settings (%s). Your videos are not affected. Correct reforge.json, then try again.", fileutil.Reason(err)))
		hub.FinishRun(true)
		return
	}
	cfg.NonInteractive = true
	savedEncoder := cfg.VideoEncoder
	if req.Encoder != "" {
		cfg.VideoEncoder = req.Encoder
	}
	if req.QualityPreset != "" {
		cfg.QualityPreset = strings.ToLower(req.QualityPreset)
	}
	if req.FilmGrain >= 0 {
		cfg.AV1FilmGrain = req.FilmGrain
	}
	if req.TargetVMAF > 0 {
		cfg.TargetVMAF = req.TargetVMAF
	}
	if req.MinVMAF > 0 {
		cfg.MinVMAF = req.MinVMAF
	}
	if req.NoVerify {
		cfg.NoVerifyQuality = true
	}
	cfgpkg.ApplyQualityDefaults(&cfg)

	b.refreshHardware()

	cfg.VideoEncoder = resolveEncoder(cfg.VideoEncoder, b.bestHEVC, b.bestAV1)

	reg := encoder.NewRegistry()
	encoder.RegisterAll(reg, cfg.AV1FilmGrain)
	selEnc, ok := reg.Get(cfg.VideoEncoder)
	if !ok {
		selEnc, _ = reg.Get("libx265")
		cfg.VideoEncoder = "libx265"
	} else if cache := loadBenchmarkCache(b.cfgPath); !b.prepare(cache, selEnc) {
		best := b.bestHEVC
		if encoder.CodecOf(selEnc) == encoder.CodecAV1 {
			best = b.bestAV1
		}
		// The saved encoder may belong to a card that was replaced.
		if gpu := workingGPUEncoder(reg, best, ffmpegExe, cache, b.hardware, b.logger()); gpu != nil && selEnc.Name() == savedEncoder {
			selEnc = gpu
		} else {
			selEnc, _ = reg.Get(encoder.CPUFallbackName(selEnc))
			phone.GPULost()
		}
		cfg.VideoEncoder = selEnc.Name()
	}

	if req.ParallelJobs > 0 {
		cfg.MaxParallelJobs = clampParallelJobs(req.ParallelJobs)
	} else {
		if !req.DryRun {
			b.refreshParallel(ctx, selEnc, cfg.MaxParallelJobs)
		}
		cache, _ := benchmark.LoadCache(b.cfgPath)
		cfg.MaxParallelJobs = recommendedParallelForEncoder(cache, b.hardware, cfg.VideoEncoder, cfg.MaxParallelJobs)
	}

	if stopped() {
		return
	}

	ui := tui.NewPlain(io.Discard)
	if hub != nil {
		ui.SetObserver(hub)
	}

	runLog := logrus.New()
	runLog.SetFormatter(&logging.SimpleFormatter{})
	if lvl, err := logrus.ParseLevel(cfg.LogLevel); err == nil {
		runLog.SetLevel(lvl)
	}
	if b.logDest != nil {
		runLog.SetOutput(io.MultiWriter(b.logDest, ui.Writer()))
	} else {
		runLog.SetOutput(ui.Writer())
	}

	tmpApp := &App{sourcePaths: req.Paths, outputDrive: req.OutputDrive}
	tmpApp.stats.TouchedDrives = make(map[string]bool)
	stats := &tmpApp.stats
	grainMeta := 0
	if cfg.VideoEncoder == "libsvtav1" {
		grainMeta = cfg.AV1FilmGrain
	}

	if hub != nil {
		hub.BeginRun(webui.RunMeta{
			Encoder:       cfg.VideoEncoder,
			CodecFamily:   string(encoder.CodecOf(selEnc)),
			QualityPreset: cfg.QualityPreset,
			FilmGrain:     grainMeta,
			ParallelJobs:  cfg.MaxParallelJobs,
			SourcePaths:   req.Paths,
			OutputDrive:   req.OutputDrive,
			VerifyQuality: cfg.VerifyQuality && !cfg.NoVerifyQuality,
			TargetVMAF:    cfg.TargetVMAF,
			MinVMAF:       cfg.MinVMAF,
			DryRun:        req.DryRun,
		}, stats)
	}

	startedAt := time.Now().UTC()
	var runID int64
	if !req.DryRun {
		if id, err := store.CreateRun(b.ctx, database.RunInfo{
			StartedAt:     startedAt.Format(time.RFC3339),
			SourcePaths:   req.Paths,
			OutputDrive:   req.OutputDrive,
			Encoder:       cfg.VideoEncoder,
			QualityPreset: cfg.QualityPreset,
			FilmGrain:     grainMeta,
			ParallelJobs:  cfg.MaxParallelJobs,
		}); err == nil {
			runID = id
			if hub != nil {
				hub.UpdateRunID(runID)
			}
		}
	}

	var ctrl *pipeline.Controller
	if !req.DryRun {
		defer func() { notifyRunEnd(phone, stats, ctrl, b.ctx.Err() != nil, startedAt) }()
	}

	// Before the search for videos, so that Pause and Stop already work then.
	numWorkers := clampParallelJobs(cfg.MaxParallelJobs)
	bufSize := numWorkers * 2
	if cfg.MaxQueueSize > bufSize {
		bufSize = cfg.MaxQueueSize
	}

	pipe := pipeline.NewPipeline(ctx, numWorkers, bufSize)
	ctrl = pipe.Controller()
	defer pipe.Stop()
	b.active.mu.Lock()
	b.active.pipe = pipe
	b.active.ctrl = ctrl
	b.active.ui = ui
	b.active.mu.Unlock()
	currentActivityBridge().attachCtrl(ctrl)
	defer currentActivityBridge().detachCtrl(ctrl)

	ui.Searching(0)
	runLog.Info(i18n.T("Starting remote conversion on %d path(s) with %s (%s)...", len(req.Paths), cfg.VideoEncoder, cfg.QualityPreset))
	files, fileToBaseDir := discovery.DiscoverFiles(ctrl.Stopping(), req.Paths, cfg.FileExtensions, runLog, ui.Searching)
	if ctrl.Stopping().Err() == nil && len(files) == 0 {
		runLog.Info(i18n.T("There is no video to convert in the chosen folders."))
		if hub != nil {
			hub.FinishRun(false)
		}
		return
	}

	var totalBytes int64
	queueItems, totalBytes := buildQueueItemsAndTotalBytes(ctrl.Stopping(), files)
	if hub != nil {
		hub.SetFileQueue(queueItems)
	}
	ui.SetConversionStats(len(files), totalBytes)

	fbManager := fallback.NewFallbackManager(runLog)
	fbManager.OnGPULost = phone.GPULost

	conv := &converter.Converter{
		Config:              &cfg,
		ExecDir:             b.execDir,
		SelectedEncoder:     selEnc,
		EncoderRegistry:     reg,
		FallbackManager:     fbManager,
		OnDriveFull:         phone.DriveFull,
		DB:                  store,
		UI:                  ui,
		Stats:               stats,
		Ctrl:                ctrl,
		OutputDriveOverride: req.OutputDrive,
		Log:                 runLog,
		RunID:               runID,
		QualityCaps:         b.qCaps,
		QualityProbed:       true,
	}

	pipe.Start(func(ctx context.Context, job types.Job) pipeline.ConversionResult {
		conv.Process(ctx, job, req.DryRun)
		return pipeline.ConversionResult{Job: job}
	})

	ui.StartTimer()

	go func() {
		discovery.Produce(files, fileToBaseDir, pipe, req.Bypass, req.ForceHevc, discovery.ProducerConfig{
			Config:        &cfg,
			ExecDir:       b.execDir,
			DB:            store,
			Stats:         stats,
			Log:           runLog,
			TargetCodec:   encoder.CodecOf(selEnc),
			ForceAV1:      req.ForceAV1,
			RetryRejected: req.RetryRejected,
			DoneSince:     req.DoneSince,
			RunID:         runID,
			OnFileSkipped: ui.FileSkipped,
			OnCheck:       ui.Check,
			OnDuplicate: func(fileNum int, sameAs string) {
				if hub != nil {
					hub.SetSameAs(fileNum, sameAs)
				}
			},
			OnFileStatus: func(fileNum int, status, detail string, heightP int) {
				if hub != nil {
					hub.UpdateFileStatus(fileNum, status, detail, heightP)
				}
			},
		})
	}()

	for res := range pipe.Results() {
		ui.FileFinished(res.Job.OriginalSize)
	}

	if runID != 0 {
		stats.Mu.Lock()
		rs := database.RunStats{
			EndedAt:        time.Now().UTC().Format(time.RFC3339),
			FileCount:      stats.FilesProcessed,
			OriginalBytes:  stats.OriginalBytes,
			ConvertedBytes: stats.FinalBytes,
			ErrorCount:     stats.FilesErrored,
			NotBeneficial:  stats.FilesDiscarded,
		}
		stats.Mu.Unlock()
		_ = store.FinalizeRun(context.Background(), runID, rs)
	}

	cancelled := ctrl.Mode() == pipeline.StopModeNow || ctx.Err() != nil
	if cancelled {
		runLog.Warn(i18n.T("Conversion stopped. The originals have not changed."))
		if b.ctx.Err() != nil && hub != nil {
			hub.KeepQueue() // Reforge is closing: nobody cancelled the queue
		}
		if hub != nil {
			hub.FinishRun(true)
		}
		return
	}

	summaryLines := tmpApp.buildStatsSummary(ui.Elapsed())
	ui.ShowSummary(summaryLines, tui.Offers{}, false)
	if hub != nil {
		hub.FinishRun(false)
	}
}
