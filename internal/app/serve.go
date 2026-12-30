package app

import (
	"context"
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
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/gpu/detect"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/logging"
	"github.com/ydakilux/reforge/internal/pipeline"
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
	ctrl *pipeline.Controller
	pipe *pipeline.Pipeline
	ui   *tui.UI
	wg   sync.WaitGroup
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
	r.ctrl, r.pipe, r.ui = nil, nil, nil
	if drain {
		if b, ok := hub.PopNextBatch(); ok {
			return b.Request, true
		}
	}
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
func buildQueueItemsAndTotalBytes(files []string) ([]webui.QueueFileItem, int64) {
	groups := discovery.OrderFilesByFolder(files)
	items := make([]webui.QueueFileItem, 0, len(files))
	var totalBytes int64
	num := 0
	for _, g := range groups {
		for _, fp := range g.Files {
			num++
			var sz int64
			if info, err := os.Stat(fp); err == nil {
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
		return i18n.Errorf("no active conversion pipeline")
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
		fmt.Fprint(os.Stderr, i18n.T("Error resolving executable path: %v\n", err))
		os.Exit(1)
	}
	execDir := filepath.Dir(exePath)

	cfgPath := *configFlag
	if !filepath.IsAbs(cfgPath) {
		cfgPath = filepath.Join(execDir, cfgPath)
	}
	cfg, err := cfgpkg.LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Error loading config %s: %v\n", cfgPath, err))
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
		fmt.Fprint(os.Stderr, i18n.T("Warning: %v; this PIN is valid until the server stops\n", err))
	}

	logger, logCleanup := logging.SetupLogging(cfg.Seq.ServerURL, cfg.Seq.APIKey, cfg.LogLevel, execDir, cfg.Seq.Enabled, os.Stdout)
	defer logCleanup()

	dbPath := *dbPathFlag
	if dbPath == "" {
		dbPath = filepath.Join(execDir, "conversions.db")
	}
	store, err := database.NewSQLiteStore(dbPath, logger)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Error opening database %s: %v\n", dbPath, err))
		os.Exit(1)
	}
	defer store.Close()

	ffmpegExe := cfgpkg.ResolveExecutable(cfg.FFmpegPath, cfgpkg.ExeName("ffmpeg"), execDir)
	if ffmpegExe == "" {
		fmt.Fprintln(os.Stderr, i18n.T("ERROR: ffmpeg was not found on PATH or in config."))
		os.Exit(1)
	}

	bestHEVC, bestAV1 := probeBestEncoders(ffmpegExe, cfgPath, false, logger)
	qCaps := quality.ProbeCapabilities(ffmpegExe)

	hub := webui.NewHub(AppVersion, "serve")
	hub.SetConcurrencyRecorder(func(runID int64, s database.ConcurrencySample) {
		_ = store.RecordConcurrencySample(context.Background(), runID, s)
	})
	hub.SetCapabilities(webui.CapabilitiesInfo{
		BestHEVC: bestHEVC,
		BestAV1:  bestAV1,
		HasVMAF:  qCaps.HasVMAF,
		HasSSIM:  qCaps.HasSSIM,
		Encoders: cfgpkg.ValidEncoders(),
	})

	active := &activeHeadlessRun{}
	storeProvider := func() (database.Store, func(), error) {
		return store, nil, nil
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	bridge := startActivityBridge(ctx, cfg.Activity, logger)
	bridge.attachHub(hub)
	cfgStore := newLiveConfigStore(cfgPath, cfg, bridge)

	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr:       cfg.Web.ListenAddr,
		AuthToken:        cfg.Web.AuthToken,
		Hub:              hub,
		OnActivityConfig: bridge.configure,
		OnGetConfig:      cfgStore.get,
		OnSaveConfig:     cfgStore.save,
		OnSetLanguage:    cfgStore.setLanguage,
		OnRunAdvisor: func(callCtx context.Context) (*webui.AdvisorReport, error) {
			return RunPCAdvisor(callCtx, ffmpegExe, cfgPath, bestHEVC, bestAV1, qCaps, logger, nil)
		},
		StoreProvider:   storeProvider,
		DrivesProvider:  driveEntriesFromTUI,
		VideoExtensions: cfg.FileExtensions,
		OnControl: func(action string) error {
			active.mu.Lock()
			ctrl, pipe, ui := active.ctrl, active.pipe, active.ui
			active.mu.Unlock()
			return executeWebControl(action, ctrl, pipe, ui)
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
					return nil, i18n.Errorf("input path not accessible (%s): %w", p, err)
				}
			}
			if req.Encoder != "" {
				if err := cfgpkg.ValidateEncoder(req.Encoder); err != nil {
					return nil, err
				}
			}
			runner := &batchRunner{
				ctx:           ctx,
				execDir:       execDir,
				cfgPath:       cfgPath,
				config:        cfgStore.get,
				ffmpegExe:     ffmpegExe,
				bestHEVC:      bestHEVC,
				bestAV1:       bestAV1,
				qCaps:         qCaps,
				storeProvider: storeProvider,
				hub:           hub,
				active:        active,
				logDest:       logger.Out,
			}
			return active.startOrQueue(hub, req, func() { go runner.runAll(req) }), nil
		},
		Logger: logger,
	})
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Failed to start Web server on %s: %v\n", cfg.Web.ListenAddr, err))
		os.Exit(1)
	}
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
	logger.Info("Shutting down Reforge Web Server...")
	active.mu.Lock()
	ctrl, pipe, ui := active.ctrl, active.pipe, active.ui
	active.mu.Unlock()
	if ctrl != nil {
		_ = executeWebControl("stop_now", ctrl, pipe, ui)
	}
	active.wg.Wait()

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

func probeBestEncoders(ffmpegExe, cfgPath string, rebenchmark bool, logger *logrus.Logger) (bestHEVC, bestAV1 string) {
	cache, _ := benchmark.LoadCache(cfgPath)
	if cache == nil {
		cache = &benchmark.BenchmarkCache{
			Results:         make(map[string]benchmark.BenchmarkResult),
			ParallelResults: make(map[string]benchmark.ParallelBenchmarkResult),
			Version:         "1",
		}
	}
	dirty := false

	if !rebenchmark && benchmark.IsDetectionCacheValid(cache) {
		bestHEVC = cache.Detection.BestEncoder
	} else {
		if res, err := detect.DetectEncoders(ffmpegExe, logger); err == nil {
			bestHEVC = detect.SelectBest(res).Encoder
		} else {
			bestHEVC = "libx265"
		}
		if cache.Detection == nil {
			cache.Detection = &benchmark.DetectionCache{}
		}
		cache.Detection.BestEncoder = bestHEVC
		cache.Detection.Timestamp = time.Now()
		dirty = true
	}

	if !rebenchmark && benchmark.IsAV1DetectionCacheValid(cache) {
		bestAV1 = cache.Detection.BestAV1Encoder
	} else {
		if res, err := detect.DetectAV1Encoders(ffmpegExe, logger); err == nil {
			bestAV1 = detect.SelectBestAV1(res).Encoder
		} else {
			bestAV1 = "libsvtav1"
		}
		if cache.Detection == nil {
			cache.Detection = &benchmark.DetectionCache{}
		}
		cache.Detection.BestAV1Encoder = bestAV1
		cache.Detection.AV1Timestamp = time.Now()
		dirty = true
	}

	if dirty {
		_ = benchmark.SaveCache(cfgPath, cache)
	}
	if bestHEVC == "" {
		bestHEVC = "libx265"
	}
	if bestAV1 == "" {
		bestAV1 = "libsvtav1"
	}
	return bestHEVC, bestAV1
}

// batchRunner runs conversion batches requested through the Web UI.
type batchRunner struct {
	ctx           context.Context
	execDir       string
	cfgPath       string
	config        func() (types.Config, error) // latest saved settings
	ffmpegExe     string
	bestHEVC      string
	bestAV1       string
	qCaps         quality.Capabilities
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
		next, ok := b.active.nextOrRelease(b.hub, b.ctx.Err() == nil)
		if !ok {
			return
		}
		req = next
	}
}

func (b *batchRunner) run(req webui.StartRunRequest) {
	hub, ffmpegExe := b.hub, b.ffmpegExe

	store, closeStore, err := b.storeProvider()
	if err != nil || store == nil {
		if hub != nil {
			hub.OnLog(i18n.T("✗ ERROR: could not open database: %v", err))
			hub.FinishRun(true)
		}
		return
	}
	if closeStore != nil {
		defer closeStore()
	}

	cfg, err := b.config()
	if err != nil {
		hub.OnLog(i18n.T("✗ ERROR: could not read settings: %v", err))
		hub.FinishRun(true)
		return
	}
	cfg.NonInteractive = true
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

	switch cfg.VideoEncoder {
	case "", "auto":
		cfg.VideoEncoder = b.bestHEVC
	case "auto_av1":
		cfg.VideoEncoder = b.bestAV1
	}

	reg := encoder.NewRegistry()
	encoder.RegisterAll(reg, cfg.AV1FilmGrain)
	selEnc, ok := reg.Get(cfg.VideoEncoder)
	if !ok {
		selEnc, _ = reg.Get("libx265")
		cfg.VideoEncoder = "libx265"
	} else if !encoder.IsCPU(selEnc) && !selEnc.IsAvailable(ffmpegExe) {
		fb := encoder.CPUFallbackName(selEnc)
		selEnc, _ = reg.Get(fb)
		cfg.VideoEncoder = fb
	}

	cache, _ := benchmark.LoadCache(b.cfgPath)
	if req.ParallelJobs > 0 {
		cfg.MaxParallelJobs = clampParallelJobs(req.ParallelJobs)
	} else {
		cfg.MaxParallelJobs = recommendedParallelForEncoder(cache, cfg.VideoEncoder, cfg.MaxParallelJobs)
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

	runLog.Info(i18n.T("Starting remote conversion on %d path(s) with %s (%s)...", len(req.Paths), cfg.VideoEncoder, cfg.QualityPreset))
	files, fileToBaseDir := discovery.DiscoverFiles(req.Paths, cfg.FileExtensions, runLog)
	if len(files) == 0 {
		runLog.Info(i18n.T("No matching video files found in selected path(s)."))
		if hub != nil {
			hub.FinishRun(false)
		}
		return
	}

	var totalBytes int64
	queueItems, totalBytes := buildQueueItemsAndTotalBytes(files)
	if hub != nil {
		hub.SetFileQueue(queueItems)
	}
	ui.SetConversionStats(len(files), totalBytes)

	numWorkers := clampParallelJobs(cfg.MaxParallelJobs)
	bufSize := numWorkers * 2
	if cfg.MaxQueueSize > bufSize {
		bufSize = cfg.MaxQueueSize
	}

	pipe := pipeline.NewPipeline(b.ctx, numWorkers, bufSize)
	ctrl := pipe.Controller()

	b.active.mu.Lock()
	b.active.pipe = pipe
	b.active.ctrl = ctrl
	b.active.ui = ui
	b.active.mu.Unlock()
	currentActivityBridge().attachCtrl(ctrl)
	defer currentActivityBridge().detachCtrl(ctrl)

	conv := &converter.Converter{
		Config:              &cfg,
		ExecDir:             b.execDir,
		SelectedEncoder:     selEnc,
		EncoderRegistry:     reg,
		FallbackManager:     fallback.NewFallbackManager(runLog),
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
			RunID:         runID,
			OnFileSkipped: ui.FileSkipped,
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

	cancelled := ctrl.Mode() == pipeline.StopModeNow || b.ctx.Err() != nil
	if cancelled {
		runLog.Warn(i18n.T("Remote conversion cancelled."))
		if hub != nil {
			hub.FinishRun(true)
		}
		return
	}

	summaryLines := tmpApp.buildStatsSummary(ui.Elapsed())
	ui.ShowSummary(summaryLines, false)
	if hub != nil {
		hub.FinishRun(false)
	}
}
