// Package app wires all subsystems together and exposes a single Run entry point.
// It replaces the package-level globals that previously lived in main.go.
package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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
	"github.com/ydakilux/reforge/internal/gpu/detect"
	"github.com/ydakilux/reforge/internal/gpu/hardware"
	"github.com/ydakilux/reforge/internal/gpu/nvidia"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/logging"
	"github.com/ydakilux/reforge/internal/notify"
	"github.com/ydakilux/reforge/internal/originals"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/power"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

// MaxParallelJobsCap is the hard upper bound on concurrent conversion jobs.
const MaxParallelJobsCap = 8

// clampParallelJobs bounds n to [1, MaxParallelJobsCap].
func clampParallelJobs(n int) int {
	if n < 1 {
		return 1
	}
	if n > MaxParallelJobsCap {
		return MaxParallelJobsCap
	}
	return n
}

// AppVersion is set by main.go at startup via the version variable injected
// by -ldflags. It is exposed here so TUI components can display it without
// requiring the version to be threaded through every function signature.
var AppVersion = "0.11.0"

// Options holds the parsed CLI flags.
type Options struct {
	ConfigFile        string
	DryRun            bool
	Bypass            bool
	RetryRejected     bool
	ForceHevc         bool
	ForceAV1          bool
	SameDrive         bool
	EncoderName       string
	EncoderExplicit   bool
	PresetName        string
	PresetExplicit    bool
	AutoCRF           bool
	TargetVMAF        float64
	MinVMAF           float64
	NoVerify          bool
	FilmGrain         int
	FilmGrainExplicit bool
	ParallelJobs      int
	NonInteractive    bool
	Rebenchmark       bool
	DBPath            string
	WebEnabled        bool
	NoWeb             bool
	WebAddr           string
	WebToken          string
	ActivityMode      string
	IdleMinutes       int
	Language          string // display language: "en", "fr", or "" for the saved one
	Paths             []string
}

// setupResult carries the values produced by runSetupPhase that the
// conversion phase needs.
type setupResult struct {
	paths     []string
	bypass    bool
	forceHevc bool
	// retryRejected limits the run to files that an earlier run rejected.
	retryRejected bool
}

// App holds all runtime state, replacing the package-level globals in main.go.
type App struct {
	opts            Options
	config          types.Config
	execDir         string
	configFilePath  string
	log             *logrus.Logger
	logCleanup      func()
	logFlush        func(serverURL, apiKey, execDir string, seqEnabled bool, w io.Writer) (*logrus.Logger, func())
	storeMu         sync.RWMutex
	store           database.Store
	stats           types.Stats
	selectedEncoder encoder.Encoder
	svtEncoder      *encoder.SvtAV1Encoder
	bestHEVCEncoder string
	bestAV1Encoder  string
	autoFormat      bool   // video_encoder is "auto": Reforge chooses the format
	savedEncoder    string // video_encoder as it is in the config file
	qualityCaps     quality.Capabilities
	encoderRegistry *encoder.Registry
	fbManager       *fallback.FallbackManager
	ui              *tui.UI
	webHub          *webui.Hub
	webSrv          *webui.Server
	savedConfig     func() (types.Config, error) // latest saved settings; nil without the Web UI
	speedTestVideos []string                     // videos of this run that the speed test may use
	machine         *machine                     // what batches of the Web UI know about this computer
	remoteActive    *activeHeadlessRun
	mainRunReserved bool // this run holds remoteActive's reservation
	activity        *activityBridge
	pending         *pendingRuns // saved web queue, nil if this process does not own it
	pipelineMu      sync.RWMutex
	pipeline        *pipeline.Pipeline // stored so the TUI control callback can call Stop()
	pipelineCtrl    *pipeline.Controller
	outputDrive     string          // "" = use source drive
	hardware        hardware.Info   // graphics cards, drivers and FFmpeg of this computer
	gpuBenchmarks   map[int]float64 // gpuIndex → FPS (nil for single-GPU or CPU)
	sourcePaths     []string        // paths actually processed (echoed in the final summary)
	runID           int64           // id of the runs row created for this invocation (0 if not yet created)
	runStartedAt    time.Time       // wall-clock start of this run (set when runID is created)
}

// New creates an App from parsed options and validates basic preconditions.
func New(opts Options) (*App, error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, i18n.Errorf("Reforge cannot find its own folder: %s.", fileutil.Reason(err))
	}
	return &App{
		opts:    opts,
		execDir: filepath.Dir(exePath),
	}, nil
}

// Run executes the full conversion workflow. It is the single entry point
// called by main after flag parsing.
func (a *App) Run() error {
	defer notify.Flush(flushTimeout)
	defer a.stopWebServer()

	sr, err := a.runSetupPhase()
	if err != nil {
		return err
	}

	if err := a.runConversionPhase(sr); err != nil {
		return err
	}

	a.runSummaryPhase()
	return nil
}

// closeNow ends the program without waiting for the current step, see limitExit.
func (a *App) closeNow() {
	a.ui.Kill()
	fmt.Println(i18n.T("Reforge closes without waiting any longer."))
	os.Exit(1)
}

func (a *App) startCompanionWebServer() {
	if !a.config.Web.Enabled || a.opts.NoWeb {
		return
	}
	if err := ensureWebToken(&a.config, a.configFilePath); err != nil {
		a.log.Warnf("%v; the Web UI PIN is valid for this run only", err)
	}
	a.webHub = webui.NewHub(AppVersion, "companion")
	a.webHub.SetCapabilities(webui.CapabilitiesInfo{
		BestHEVC: a.bestHEVCEncoder,
		BestAV1:  a.bestAV1Encoder,
		HasVMAF:  a.qualityCaps.HasVMAF,
		HasSSIM:  a.qualityCaps.HasSSIM,
		Encoders: cfgpkg.ValidEncoders(),
	})

	a.machine = newMachine(machineInfo{hardware: a.hardware, bestHEVC: a.bestHEVCEncoder, bestAV1: a.bestAV1Encoder, qCaps: a.qualityCaps})
	thisPC := a.machine
	a.remoteActive = &activeHeadlessRun{}
	remoteActive := a.remoteActive
	ffmpegExe := cfgpkg.ResolveExecutable(a.config.FFmpegPath, cfgpkg.ExeName("ffmpeg"), a.execDir)
	// Saving another setting must not replace "auto" by the encoder found today.
	saved := a.config
	saved.VideoEncoder = a.savedEncoder
	cfgStore := newLiveConfigStore(a.configFilePath, saved, a.activity)
	a.savedConfig = cfgStore.get

	remoteActive.reserveForMainRun()
	a.mainRunReserved = true
	srv, err := startServerWithFallback(webui.ServerConfig{
		ListenAddr:       a.config.Web.ListenAddr,
		AuthToken:        a.config.Web.AuthToken,
		Hub:              a.webHub,
		VideoExtensions:  a.config.FileExtensions,
		DrivesProvider:   driveEntriesFromTUI,
		StoreProvider:    a.borrowStoreForWeb,
		OnActivityConfig: a.activity.configure,
		OnGetConfig:      cfgStore.get,
		OnSaveConfig:     cfgStore.save,
		OnSetLanguage:    cfgStore.setLanguage,
		OnCheckCopy:      copyChecker(a.config, a.execDir),
		OnRunAdvisor: func(ctx context.Context) (*webui.AdvisorReport, error) {
			pc := thisPC.get()
			return RunPCAdvisor(ctx, ffmpegExe, a.configFilePath, pc.bestHEVC, pc.bestAV1, pc.qCaps, a.log, nil)
		},
		OnControl: func(action string) error {
			if ok, err := remoteActive.control(action, a.webHub); ok {
				return err
			}
			a.pipelineMu.RLock()
			ctrl, pipe := a.pipelineCtrl, a.pipeline
			a.pipelineMu.RUnlock()
			return executeWebControl(action, ctrl, pipe, a.ui)
		},
		OnRemoveQueueItems: func(fileNums []int) {
			remoteActive.mu.Lock()
			rCtrl := remoteActive.ctrl
			remoteActive.mu.Unlock()
			if rCtrl != nil {
				rCtrl.SkipFiles(fileNums)
				return
			}
			a.pipelineMu.RLock()
			ctrl := a.pipelineCtrl
			a.pipelineMu.RUnlock()
			if ctrl != nil {
				ctrl.SkipFiles(fileNums)
			}
		},
		OnStartRun: func(req webui.StartRunRequest) (*webui.QueuedBatch, error) {
			if err := cfgpkg.ValidateEncoder(req.Encoder); err != nil {
				return nil, err
			}
			return remoteActive.startOrQueue(a.webHub, req, func() {
				go a.newBatchRunner(cfgStore.get).runAll(req)
			}), nil
		},
		Logger: a.log,
	}, a.log)
	if err != nil {
		a.log.Warnf("Could not start Web UI server on %s: %v", a.config.Web.ListenAddr, err)
		a.webHub = nil
		return
	}
	a.webSrv = srv
	if !a.config.NonInteractive { // a script expects its own folders only
		a.pending = restorePendingRuns(a.configFilePath, a.webHub, a.log, func(req webui.StartRunRequest) {
			remoteActive.startOrQueue(a.webHub, req, func() { go a.newBatchRunner(cfgStore.get).runAll(req) })
		})
	}
	a.webHub.SetConcurrencyRecorder(func(runID int64, s database.ConcurrencySample) {
		st, cleanup, err := a.borrowStoreForWeb()
		if err != nil || st == nil {
			return
		}
		if cleanup != nil {
			defer cleanup()
		}
		_ = st.RecordConcurrencySample(context.Background(), runID, s)
	})
	a.activity.attachHub(a.webHub)
	a.log.Infof("Web UI server listening on: %s", strings.Join(srv.DisplayURLs(), ", "))
}

// newBatchRunner returns a runner for batches requested through the Web UI
// that accompanies this conversion.
func (a *App) newBatchRunner(config func() (types.Config, error)) *batchRunner {
	return &batchRunner{
		ctx:           context.Background(),
		execDir:       a.execDir,
		cfgPath:       a.configFilePath,
		config:        config,
		savedConfig:   a.savedConfig,
		ffmpegExe:     cfgpkg.ResolveExecutable(a.config.FFmpegPath, cfgpkg.ExeName("ffmpeg"), a.execDir),
		machine:       a.machine,
		storeProvider: a.borrowStoreForWeb,
		hub:           a.webHub,
		active:        a.remoteActive,
		logDest:       a.ui.Writer(),
	}
}

// finishMainRun ends the terminal run's hold on the converter. With drain, it
// first runs the batches queued through the Web UI. Later calls do nothing.
func (a *App) finishMainRun(drain bool) {
	if !a.mainRunReserved {
		return
	}
	a.mainRunReserved = false
	if req, ok := a.remoteActive.nextOrRelease(a.webHub, drain); ok {
		a.newBatchRunner(func() (types.Config, error) { return a.config, nil }).runAll(req)
	}
}

func (a *App) stopWebServer() {
	defer a.pending.close()
	a.finishMainRun(false)
	if a.remoteActive != nil {
		a.remoteActive.mu.Lock()
		busy := a.remoteActive.busy
		a.remoteActive.mu.Unlock()
		if busy {
			fmt.Println(i18n.T("A conversion started from the web page is still running. Reforge closes when it ends. Press Ctrl+C to close now."))
			a.remoteActive.wg.Wait()
		}
	}
	if a.webSrv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = a.webSrv.Shutdown(ctx)
	a.webSrv = nil
}

func (a *App) borrowStoreForWeb() (database.Store, func(), error) {
	a.storeMu.RLock()
	if a.store != nil {
		return a.store, func() { a.storeMu.RUnlock() }, nil
	}
	a.storeMu.RUnlock()

	dbPath := a.opts.DBPath
	if dbPath == "" {
		dbPath = filepath.Join(a.execDir, "conversions.db")
	}
	tempStore, err := database.NewSQLiteStore(dbPath, subcommandLogger())
	if err != nil {
		return nil, nil, err
	}
	return tempStore, func() { tempStore.Close() }, nil
}

func (a *App) runSetupPhase() (setupResult, error) {
	if err := a.loadConfig(); err != nil {
		return setupResult{}, err
	}

	console := logging.NewConsoleGate(os.Stderr)
	a.log, a.logFlush = logging.SetupEarlyLogging(a.config.LogLevel, console, a.execDir)
	a.activity = startActivityBridge(context.Background(), a.config.Activity, a.log)

	setupStart := time.Now()
	a.log.Info("Initializing setup phase...")

	resStart := time.Now()
	ffmpegExe := cfgpkg.ResolveExecutable(a.config.FFmpegPath, cfgpkg.ExeName("ffmpeg"), a.execDir)
	a.log.Infof("Resolved FFmpeg executable: %q (%v elapsed)", ffmpegExe, time.Since(resStart))

	if ffmpegExe == "" {
		if err := a.promptInstallFFmpeg(); err != nil {
			return setupResult{}, err
		}
	}

	a.fbManager = fallback.NewFallbackManager(a.log)

	encStart := time.Now()
	a.log.Infof("Selecting video encoder (config setting: %s)...", a.config.VideoEncoder)
	if err := a.selectEncoder(ffmpegExe); err != nil {
		return setupResult{}, err
	}
	a.log.Infof("Encoder selection complete (%v elapsed)", time.Since(encStart))

	cache, _ := benchmark.LoadCache(a.configFilePath)
	hevcParallel := recommendedParallelForEncoder(cache, a.hardware, a.bestHEVCEncoder, a.config.MaxParallelJobs)
	av1Parallel := recommendedParallelForEncoder(cache, a.hardware, a.bestAV1Encoder, 1)

	defaultCodec := string(encoder.CodecOf(a.selectedEncoder))
	if defaultCodec == "av1" {
		a.config.MaxParallelJobs = av1Parallel
	} else {
		a.config.MaxParallelJobs = hevcParallel
	}

	startupCh := make(chan string, 16)

	// When paths are already known (CLI args), do a fast pre-discovery (directory
	// walk only — no FFprobe) so we can show the total file size on the output-drive
	// selection screen before the user picks a drive.
	var preDiscoveredTotalBytes int64
	preBytesPerDrive := make(map[string]int64)
	if len(a.opts.Paths) > 0 {
		discStart := time.Now()
		a.log.Infof("Running pre-discovery scan on %d path(s)...", len(a.opts.Paths))
		preFiles, _ := discovery.DiscoverFiles(context.Background(), a.opts.Paths, a.config.FileExtensions, a.log)
		a.speedTestVideos = preFiles
		for _, f := range preFiles {
			if info, err := os.Stat(f); err == nil {
				preDiscoveredTotalBytes += info.Size()
				preBytesPerDrive[fileutil.GetDriveRoot(f)] += info.Size()
			}
		}
		a.log.Infof("Pre-discovery complete: %d file(s), %d bytes (%v elapsed)", len(preFiles), preDiscoveredTotalBytes, time.Since(discStart))
	}
	a.log.Infof("Setup phase initialized in %v", time.Since(setupStart))

	drivesCh := make(chan []tui.DriveInfo, 1)

	// ask: setup questions beyond the input folder and the output drive.
	interactive := !a.config.NonInteractive
	ask := interactive && !a.config.ExpressSetup

	// A file that Reforge converted to H.265 is converted again when AV1 is the
	// format now: say how many, unless the command line already decided.
	var countHEVC func([]string) int
	hevcDone := 0
	if !a.opts.EncoderExplicit && !a.opts.Bypass && !a.opts.RetryRejected {
		if interactive {
			countHEVC = a.countHEVC
		}
		if len(a.opts.Paths) > 0 && defaultCodec == "av1" {
			hevcDone = a.countHEVC(a.opts.Paths)
			if hevcDone > 0 && !interactive {
				a.log.Warn(i18n.T("Videos already converted to H.265 that are converted again to AV1: %d. Use --encoder auto_hevc to leave them.", hevcDone))
			}
		}
	}

	setupOpts := tui.SetupOptions{
		StartupCh:            startupCh,
		DrivesCh:             drivesCh,
		NeedFolder:           len(a.opts.Paths) == 0,
		VideoExtensions:      a.config.FileExtensions,
		CountHEVC:            countHEVC,
		HEVCDone:             hevcDone,
		NeedCodec:            ask && !a.opts.EncoderExplicit,
		DefaultCodec:         defaultCodec,
		HEVCEncoderLabel:     a.bestHEVCEncoder,
		AV1EncoderLabel:      a.bestAV1Encoder,
		HEVCDefaultParallel:  hevcParallel,
		AV1DefaultParallel:   av1Parallel,
		NeedQualityPreset:    ask && !a.opts.PresetExplicit && !a.opts.AutoCRF,
		DefaultQualityPreset: a.config.QualityPreset,
		HasVMAF:              a.qualityCaps.HasVMAF,
		NeedFilmGrain:        ask && !a.opts.FilmGrainExplicit,
		DefaultFilmGrain:     a.config.AV1FilmGrain,
		NeedBypass:           ask && !a.opts.Bypass && !a.opts.RetryRejected,
		NeedForceHevc:        ask && !a.opts.ForceHevc && !a.opts.RetryRejected,
		NeedParallelJobs:     ask && a.opts.ParallelJobs == 0,
		DefaultParallel:      a.config.MaxParallelJobs,
		NeedOutputDrive:      interactive && !a.opts.SameDrive && strings.TrimSpace(a.config.DefaultOutputDrive) == "",
		TotalFileSizeBytes:   preDiscoveredTotalBytes,
		BytesPerDrive:        preBytesPerDrive,
	}

	var answersCh <-chan tui.SetupAnswers

	tuiInitStart := time.Now()
	a.startCompanionWebServer()
	a.log.Info("Initializing TUI interface...")
	console.Close()
	a.ui, answersCh = tui.New(setupOpts, func(action tui.ControlAction) {
		if action == tui.ActionCycleActivity {
			a.activity.cycle()
			return
		}
		if action == tui.ActionCloseNow {
			a.closeNow()
		}
		a.pipelineMu.RLock()
		ctrl, pipe := a.pipelineCtrl, a.pipeline
		a.pipelineMu.RUnlock()
		if ctrl == nil {
			if action == tui.ActionStopNow { // the speed test, before the run
				a.closeNow()
			}
			return
		}
		// A batch of the web page that follows the run of the terminal.
		if a.remoteActive != nil {
			a.remoteActive.mu.Lock()
			if a.remoteActive.ctrl != nil {
				ctrl, pipe = a.remoteActive.ctrl, a.remoteActive.pipe
			}
			a.remoteActive.mu.Unlock()
		}
		switch action {
		case tui.ActionPause:
			_ = executeWebControl("toggle_pause", ctrl, pipe, a.ui)
		case tui.ActionStopAfterCurrent:
			_ = executeWebControl("stop_after_current", ctrl, pipe, a.ui)
		case tui.ActionStopNow:
			_ = executeWebControl("stop_now", ctrl, pipe, a.ui)
		}
	})
	if a.webHub != nil {
		a.ui.SetObserver(a.webHub)
	}
	if a.webSrv != nil {
		label := a.webSrv.PrimaryURL()
		if a.config.Web.AuthToken != "" {
			label += "  PIN " + a.config.Web.AuthToken
		}
		a.ui.SetWebURL(label)
	}
	a.activity.setUI(a.ui)
	a.log.Infof("TUI interface initialized (%v elapsed)", time.Since(tuiInitStart))

	startupErrCh := make(chan error, 1)
	go func() {
		defer close(startupCh)
		defer close(drivesCh)

		driveStart := time.Now()
		a.log.Info("Detecting available drives asynchronously...")
		drives := getAvailableDrives()
		drivesCh <- drives
		a.log.Infof("Drive detection complete: %d drive(s) found (%v elapsed)", len(drives), time.Since(driveStart))

		startupCh <- i18n.T("Encoder: %s", a.config.VideoEncoder)

		if err := a.runBenchmarks(ffmpegExe, startupCh); err != nil {
			startupErrCh <- err
			return
		}
		startupCh <- i18n.T("Ready  (parallel jobs: %d)", a.config.MaxParallelJobs)
		startupErrCh <- nil
	}()

	tuiWaitStart := time.Now()
	a.log.Info("Rendering setup UI form and awaiting user input...")

	answers := <-answersCh
	a.log.Infof("Setup UI form completed by user (%v elapsed)", time.Since(tuiWaitStart))
	if answers.Cancelled {
		a.ui.Wait()
		go func() { <-startupErrCh }()
		return setupResult{}, i18n.Errorf("Nothing was converted: you left the questions before the end.")
	}

	if err := <-startupErrCh; err != nil {
		a.ui.Wait()
		return setupResult{}, err
	}

	// Apply codec family, quality preset, and film-grain choices from the interactive wizard.
	switchedCodec := false
	if answers.CodecFamily == "av1" && encoder.CodecOf(a.selectedEncoder) != encoder.CodecAV1 {
		if enc, ok := a.encoderRegistry.Get(a.bestAV1Encoder); ok {
			a.config.VideoEncoder = a.bestAV1Encoder
			a.selectedEncoder = enc
			switchedCodec = true
		}
	} else if answers.CodecFamily == "hevc" && encoder.CodecOf(a.selectedEncoder) != encoder.CodecHEVC {
		if enc, ok := a.encoderRegistry.Get(a.bestHEVCEncoder); ok {
			a.config.VideoEncoder = a.bestHEVCEncoder
			a.selectedEncoder = enc
			switchedCodec = true
		}
	}
	if encoder.IsCPU(a.selectedEncoder) {
		a.gpuBenchmarks = nil
	} else if switchedCodec {
		discardCh := make(chan string, 32)
		go func() {
			for range discardCh {
			}
		}()
		_ = a.runBenchmarks(ffmpegExe, discardCh)
		close(discardCh)
	}
	if answers.QualityPreset != "" {
		a.config.QualityPreset = answers.QualityPreset
	}
	if answers.FilmGrainChosen {
		a.config.AV1FilmGrain = answers.FilmGrain
		if a.svtEncoder != nil {
			a.svtEncoder.SetFilmGrain(answers.FilmGrain)
		}
	}

	if answers.ParallelJobs > 0 {
		a.config.MaxParallelJobs = answers.ParallelJobs
	} else if a.opts.ParallelJobs > 0 {
		if a.opts.ParallelJobs > MaxParallelJobsCap {
			a.opts.ParallelJobs = MaxParallelJobsCap
		}
		a.config.MaxParallelJobs = a.opts.ParallelJobs
	}
	// Whatever the source (TUI form, --jobs, config file, benchmark sweep),
	// the effective value must stay within [1, MaxParallelJobsCap].
	a.config.MaxParallelJobs = clampParallelJobs(a.config.MaxParallelJobs)
	if answers.OutputDrive != "" {
		a.outputDrive = answers.OutputDrive
	} else if !a.opts.SameDrive {
		defOut := strings.TrimSpace(a.config.DefaultOutputDrive)
		if defOut != "" && !strings.EqualFold(defOut, "same") {
			a.outputDrive = defOut
		}
	}
	paths := a.opts.Paths
	if len(paths) == 0 {
		paths = answers.Paths
	}
	if len(paths) == 0 {
		a.ui.Wait()
		return setupResult{}, i18n.Errorf("Reforge needs a folder or a video to convert. Drop one on reforge.exe, or start it without anything to see the menu.")
	}

	return setupResult{
		paths:         paths,
		bypass:        a.opts.Bypass || a.config.BypassByDefault || answers.Bypass,
		forceHevc:     a.opts.ForceHevc || a.config.ForceHevcByDefault || answers.ForceHevc,
		retryRejected: a.opts.RetryRejected || answers.RetryRejected,
	}, nil
}

func (a *App) runConversionPhase(sr setupResult) error {
	a.sourcePaths = append(a.sourcePaths[:0], sr.paths...)

	if a.logFlush != nil {
		a.log, a.logCleanup = a.logFlush(a.config.Seq.ServerURL, a.config.Seq.APIKey, a.execDir, a.config.Seq.Enabled, a.ui.Writer())
		a.logFlush = nil
	}

	dbPath := a.opts.DBPath
	if dbPath == "" {
		dbPath = filepath.Join(a.execDir, "conversions.db")
	}
	store, err := database.NewSQLiteStore(dbPath, a.log)
	if err != nil {
		return i18n.Errorf("Reforge cannot open its history: %s. Your videos are not affected. Close any other Reforge, then start it again.", fileutil.Reason(err))
	}
	defer func() {
		a.storeMu.Lock()
		a.store = nil
		a.storeMu.Unlock()
		store.Close()
	}()
	a.storeMu.Lock()
	a.store = store
	a.storeMu.Unlock()
	a.stats.TouchedDrives = make(map[string]bool)
	defer func() {
		cancelled := a.pipelineCtrl != nil && a.pipelineCtrl.Mode() == pipeline.StopModeNow
		a.finishMainRun(!cancelled)
	}()

	// Create the run row up front so its id can be attached to every
	// conversion record written by the converter. Failure to create the row
	// is non-fatal: we log and continue with runID=0 (records remain
	// orphan, just like in the pre-runs era).
	a.runStartedAt = time.Now().UTC()
	filmGrain := 0
	if a.config.VideoEncoder == "libsvtav1" {
		filmGrain = a.config.AV1FilmGrain
	}
	if a.webHub != nil {
		a.webHub.BeginRun(webui.RunMeta{
			Encoder:       a.config.VideoEncoder,
			CodecFamily:   string(encoder.CodecOf(a.selectedEncoder)),
			QualityPreset: a.config.QualityPreset,
			FilmGrain:     filmGrain,
			ParallelJobs:  a.config.MaxParallelJobs,
			SourcePaths:   sr.paths,
			OutputDrive:   a.outputDrive,
			VerifyQuality: a.config.VerifyQuality && !a.config.NoVerifyQuality,
			TargetVMAF:    a.config.TargetVMAF,
			MinVMAF:       a.config.MinVMAF,
			DryRun:        a.opts.DryRun,
		}, &a.stats)
	}
	runID, runErr := a.store.CreateRun(context.Background(), database.RunInfo{
		StartedAt:     a.runStartedAt.Format(time.RFC3339),
		SourcePaths:   sr.paths,
		OutputDrive:   a.outputDrive,
		Encoder:       a.config.VideoEncoder,
		QualityPreset: a.config.QualityPreset,
		FilmGrain:     filmGrain,
		ParallelJobs:  a.config.MaxParallelJobs,
	})
	if runErr != nil {
		a.log.Warnf("Failed to create run row (records will not be grouped): %v", runErr)
	} else {
		a.runID = runID
		if a.webHub != nil {
			a.webHub.UpdateRunID(runID)
		}
	}

	phone := a.newNotifier()
	a.fbManager.OnGPULost = phone.GPULost
	if !a.opts.DryRun {
		defer func() { notifyRunEnd(phone, &a.stats, a.pipelineCtrl, false, a.runStartedAt) }()
	}

	defer power.KeepAwake()()
	// Before the search for videos, so that Pause and Stop already work then.
	numWorkers := a.config.MaxParallelJobs
	if numWorkers < 1 {
		numWorkers = 1
	}

	gpuAssigner := pipeline.NewGPUAssigner(a.gpuBenchmarks)
	if gpuAssigner != nil && gpuAssigner.NumGPUs() > 1 {
		numWorkers = gpuAssigner.NumGPUs() * a.config.MaxEncodesPerGPU
		if numWorkers > MaxParallelJobsCap {
			numWorkers = MaxParallelJobsCap
		}
		if numWorkers < 1 {
			numWorkers = 1
		}
		a.log.Infof("Multi-GPU: %d GPUs × %d encodes/GPU = %d workers", gpuAssigner.NumGPUs(), a.config.MaxEncodesPerGPU, numWorkers)
	}
	bufSize := numWorkers * 2
	if a.config.MaxQueueSize > bufSize {
		bufSize = a.config.MaxQueueSize
	}

	ctx := context.Background()
	pipe := pipeline.NewPipeline(ctx, numWorkers, bufSize)
	defer pipe.Stop()
	ctrl := pipe.Controller()
	a.pipelineMu.Lock()
	a.pipeline = pipe
	a.pipelineCtrl = ctrl
	a.pipelineMu.Unlock()
	a.activity.attachCtrl(ctrl)
	defer a.activity.detachCtrl(ctrl)

	if numWorkers > 1 {
		a.log.Infof("Parallel mode: %d concurrent jobs", numWorkers)
	}

	a.log.Info("Discovering files...")
	files, fileToBaseDir := discovery.DiscoverFiles(ctrl.Stopping(), sr.paths, a.config.FileExtensions, a.log, a.ui.Searching)
	if ctrl.Stopping().Err() == nil && len(files) == 0 {
		a.log.Info("No files found")
		return nil
	}
	a.log.Infof("Found %d files to process", len(files))

	// Sum file sizes for the global ETA and populate the live Web UI file queue.
	queueItems, totalDiscoveredBytes := buildQueueItemsAndTotalBytes(ctrl.Stopping(), files)
	if a.webHub != nil {
		a.webHub.SetFileQueue(queueItems)
	}
	a.ui.SetConversionStats(len(files), totalDiscoveredBytes)

	conv := &converter.Converter{
		Config:              &a.config,
		ExecDir:             a.execDir,
		SelectedEncoder:     a.selectedEncoder,
		EncoderRegistry:     a.encoderRegistry,
		FallbackManager:     a.fbManager,
		OnDriveFull:         phone.DriveFull,
		DB:                  a.store,
		UI:                  a.ui,
		Stats:               &a.stats,
		Ctrl:                a.pipelineCtrl,
		OutputDriveOverride: a.outputDrive,
		Log:                 a.log,
		RunID:               a.runID,
		QualityCaps:         a.qualityCaps,
		QualityProbed:       true,
	}
	// Enforce MaxEncodesPerGPU at execution time (only meaningful with several
	// GPUs; with a single GPU concurrency is governed by MaxParallelJobs).
	if gpuAssigner.NumGPUs() > 1 {
		conv.GPUSlots = pipeline.NewGPUSlots(gpuAssigner.GPUs(), a.config.MaxEncodesPerGPU)
	}

	a.pipeline.Start(func(ctx context.Context, job types.Job) pipeline.ConversionResult {
		conv.Process(ctx, job, a.opts.DryRun)
		return pipeline.ConversionResult{Job: job}
	})

	a.ui.SetStats(&a.stats)
	a.ui.StartTimer()

	go func() {
		discovery.Produce(files, fileToBaseDir, a.pipeline, sr.bypass, sr.forceHevc, discovery.ProducerConfig{
			Config:        &a.config,
			ExecDir:       a.execDir,
			DB:            a.store,
			Stats:         &a.stats,
			Log:           a.log,
			GPUAssigner:   gpuAssigner,
			TargetCodec:   encoder.CodecOf(a.selectedEncoder),
			ForceAV1:      a.opts.ForceAV1 || a.config.ForceAV1ByDefault,
			RetryRejected: sr.retryRejected,
			RunID:         a.runID,
			OnFileSkipped: a.ui.FileSkipped,
			OnCheck:       a.ui.Check,
			OnDuplicate: func(fileNum int, sameAs string) {
				if a.webHub != nil {
					a.webHub.SetSameAs(fileNum, sameAs)
				}
			},
			OnFileStatus: func(fileNum int, status, detail string, heightP int) {
				if a.webHub != nil {
					a.webHub.UpdateFileStatus(fileNum, status, detail, heightP)
				}
			},
		})
	}()

	for result := range a.pipeline.Results() {
		a.ui.FileFinished(result.Job.OriginalSize)
	}

	a.finalizeRun()
	if a.webHub != nil {
		cancelled := a.pipelineCtrl != nil && a.pipelineCtrl.Mode() == pipeline.StopModeNow
		a.webHub.FinishRun(cancelled)
	}

	return nil
}

// finalizeRun writes the end timestamp and aggregate counters onto the run row
// created at the start of runConversionPhase. Safe to call when runID == 0
// (no-op) or when the store is unavailable (logs and returns).
func (a *App) finalizeRun() {
	if a.runID == 0 || a.store == nil {
		return
	}
	a.stats.Mu.Lock()
	stats := database.RunStats{
		EndedAt:        time.Now().UTC().Format(time.RFC3339),
		FileCount:      a.stats.FilesProcessed,
		OriginalBytes:  a.stats.OriginalBytes,
		ConvertedBytes: a.stats.FinalBytes,
		ErrorCount:     a.stats.FilesErrored,
		NotBeneficial:  a.stats.FilesDiscarded,
	}
	a.stats.Mu.Unlock()
	if err := a.store.FinalizeRun(context.Background(), a.runID, stats); err != nil {
		a.log.Warnf("Failed to finalize run %d: %v", a.runID, err)
	}
}

func (a *App) runSummaryPhase() {
	elapsed := a.ui.Elapsed()
	tuiSummary := a.buildStatsSummary(elapsed)

	for _, line := range tuiSummary {
		a.log.Info(line)
	}

	sizes := a.collectSummaryData(elapsed)
	a.ui.Freed(sizes.originalBytes, sizes.finalBytes)
	offers, replaced := a.offers(), false
	switch a.ui.ShowSummary(tuiSummary, offers, !a.config.NonInteractive) {
	case tui.OfferedDuplicates:
		a.withRunOriginals(func(f *originals.Finder) {
			quit := runDuplicatesScreen(f, a.runID, a.log)
			if !quit && offers.Originals != "" {
				_, replaced = runOriginalsScreen(f, a.runID, a.log)
			}
		})
	case tui.OfferedOriginals:
		a.withRunOriginals(func(f *originals.Finder) { _, replaced = runOriginalsScreen(f, a.runID, a.log) })
	}

	boxSummary := a.buildStatsSummaryBox(elapsed)
	a.ui.PrintSummary(boxSummary)

	if !a.config.NonInteractive && !replaced {
		openREFORGEDFolders(a.stats.TouchedDrives, a.outputDrive)
	}

	fmt.Println(i18n.T("All tasks completed"))
	fmt.Println()
	if a.config.NonInteractive {
		fmt.Printf("ELAPSED=%s\n", fileutil.FmtElapsed(elapsed))
	}
}

// ── private helpers ────────────────────────────────────────────────────────────

func (a *App) loadConfig() error {
	configPath := a.opts.ConfigFile
	if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(a.execDir, configPath)
	}
	cfg, err := cfgpkg.LoadConfig(configPath)
	if err != nil {
		return i18n.Errorf("Reforge cannot read its settings in reforge.json: %s. Correct that file, or rename it to start again with the default settings.", fileutil.Reason(err))
	}
	a.config = cfg
	a.savedEncoder = cfg.VideoEncoder
	a.configFilePath = configPath
	if err := setLanguage(a.opts.Language, cfg.Language); err != nil {
		return err
	}

	if a.opts.NonInteractive {
		a.config.NonInteractive = true
	}
	if a.opts.Rebenchmark {
		a.config.Rebenchmark = true
	}
	if a.opts.EncoderExplicit || (a.opts.EncoderName != "" && a.opts.EncoderName != "auto") {
		a.config.VideoEncoder = a.opts.EncoderName
	} else if a.config.VideoEncoder == "" {
		a.config.VideoEncoder = "auto"
	}
	if a.opts.AutoCRF {
		a.config.QualityPreset = "auto_vmaf"
	} else if a.opts.PresetName != "" {
		a.config.QualityPreset = strings.ToLower(a.opts.PresetName)
	}
	if a.opts.TargetVMAF > 0 {
		a.config.TargetVMAF = a.opts.TargetVMAF
	}
	if a.opts.MinVMAF > 0 {
		a.config.MinVMAF = a.opts.MinVMAF
	}
	if a.opts.NoVerify {
		a.config.NoVerifyQuality = true
	}
	if a.opts.FilmGrainExplicit || a.opts.FilmGrain >= 0 {
		if a.opts.FilmGrain < 0 {
			a.config.AV1FilmGrain = 0
		} else {
			a.config.AV1FilmGrain = a.opts.FilmGrain
		}
	}
	if a.opts.WebEnabled {
		a.config.Web.Enabled = true
	}
	if a.opts.NoWeb {
		a.config.Web.Enabled = false
	}
	if a.opts.WebAddr != "" {
		a.config.Web.ListenAddr = a.opts.WebAddr
	}
	if a.opts.WebToken != "" {
		a.config.Web.AuthToken = a.opts.WebToken
	}
	if a.opts.ActivityMode != "" {
		a.config.Activity.Mode = a.opts.ActivityMode
	}
	if a.opts.IdleMinutes > 0 {
		a.config.Activity.IdleMinutes = a.opts.IdleMinutes
	}
	cfgpkg.ApplyGPUDefaults(&a.config)
	cfgpkg.ApplyQualityDefaults(&a.config)
	cfgpkg.ApplyWebDefaults(&a.config)
	cfgpkg.ApplyActivityDefaults(&a.config)
	return nil
}

func recommendedParallelForEncoder(cache *benchmark.BenchmarkCache, hw hardware.Info, encName string, fallbackJobs int) int {
	if encName == "libsvtav1" || encName == "libx265" {
		if fallbackJobs > 1 && encName == "libx265" {
			return clampParallelJobs(fallbackJobs)
		}
		return 1
	}
	if cache != nil {
		parallelKey := benchmark.ParallelCacheKey(encName)
		if benchmark.IsParallelCacheUsable(cache, parallelKey, hw.StampFor(encName)) {
			if cached, ok := cache.ParallelResults[parallelKey]; ok && cached.BestParallelism > 0 {
				return clampParallelJobs(cached.BestParallelism)
			}
		}
	}
	if fallbackJobs > 0 {
		return clampParallelJobs(fallbackJobs)
	}
	return 1
}

func (a *App) selectEncoder(ffmpegExe string) error {
	a.encoderRegistry = encoder.NewRegistry()
	a.svtEncoder = encoder.RegisterAll(a.encoderRegistry, a.config.AV1FilmGrain)
	a.qualityCaps = quality.ProbeCapabilities(ffmpegExe)

	cache := loadBenchmarkCache(a.configFilePath)
	cacheDirty := false

	// Results are kept only for the hardware, driver and FFmpeg they were measured on.
	a.hardware = queryHardware(ffmpegExe)
	a.log.Infof("Hardware: %s", a.hardware)
	prepare := func(enc encoder.Encoder, force bool) bool {
		works, tested := prepareEncoder(ffmpegExe, cache, a.hardware, enc, force, a.log)
		cacheDirty = cacheDirty || tested
		return works
	}
	detectBest := func(codec encoder.CodecFamily) string {
		best, tested := bestEncoder(ffmpegExe, cache, a.hardware, codec, a.config.Rebenchmark, a.log)
		cacheDirty = cacheDirty || tested
		if enc, ok := a.encoderRegistry.Get(best); ok {
			prepare(enc, false)
		}
		return best
	}

	// "auto" chooses between both formats, and so does the interactive codec picker.
	needBothFamilies := a.config.VideoEncoder == "auto" || (!a.opts.EncoderExplicit && !a.config.NonInteractive)
	if a.config.VideoEncoder == "auto_hevc" || needBothFamilies {
		a.bestHEVCEncoder = detectBest(encoder.CodecHEVC)
	}

	if a.config.VideoEncoder == "auto_av1" || needBothFamilies {
		a.bestAV1Encoder = detectBest(encoder.CodecAV1)
	}

	saveDetection := func() {
		if !cacheDirty {
			return
		}
		if err := benchmark.SaveCache(a.configFilePath, cache); err != nil {
			a.log.Warnf("Failed to save detection cache: %v", err)
		}
		cacheDirty = false
	}
	saveDetection()

	if a.bestHEVCEncoder == "" {
		if cache.Detection != nil && cache.Detection.BestEncoder != "" {
			a.bestHEVCEncoder = cache.Detection.BestEncoder
		} else {
			a.bestHEVCEncoder = "libx265"
		}
	}
	if a.bestAV1Encoder == "" {
		if cache.Detection != nil && cache.Detection.BestAV1Encoder != "" {
			a.bestAV1Encoder = cache.Detection.BestAV1Encoder
		} else {
			a.bestAV1Encoder = "libsvtav1"
		}
	}

	requestedEncoder := a.config.VideoEncoder
	a.autoFormat = requestedEncoder == "auto"
	fellBackToCPU := false
	usedDetectionCache := false

	switch a.config.VideoEncoder {
	case "auto", "auto_hevc":
		a.config.VideoEncoder = resolveEncoder(requestedEncoder, a.bestHEVCEncoder, a.bestAV1Encoder)
		usedDetectionCache = true
		fellBackToCPU = a.config.VideoEncoder == "libx265"
	case "auto_av1":
		// Note: resolving auto_av1 -> libsvtav1 is normal on GPUs without HW AV1
		// (e.g. RTX 30-series) and must NOT trigger an error-style CPU fallback prompt.
		a.config.VideoEncoder = a.bestAV1Encoder
		usedDetectionCache = true
	}

	// Verify explicitly configured GPU encoders actually work on this system.
	// The auto-detected ones were tested above.
	if candidate, found := a.encoderRegistry.Get(a.config.VideoEncoder); found && !encoder.IsCPU(candidate) {
		if !usedDetectionCache {
			if !prepare(candidate, a.config.Rebenchmark) {
				// The saved encoder may belong to a card that was replaced: use the
				// best one of this computer. An --encoder choice is not changed.
				var replacement encoder.Encoder
				if !a.opts.EncoderExplicit {
					best := detectBest(encoder.CodecOf(candidate))
					saveDetection()
					replacement = workingGPUEncoder(a.encoderRegistry, best, ffmpegExe, cache, a.hardware, a.log)
				}
				if replacement != nil {
					a.log.Warnf("Configured encoder %q does not work on this computer — using %s", a.config.VideoEncoder, replacement.Name())
					a.config.VideoEncoder = replacement.Name()
				} else {
					fbCPU := encoder.CPUFallbackName(candidate)
					a.log.Warnf("Configured encoder %q is not available on this system — falling back to %s", a.config.VideoEncoder, fbCPU)
					a.log.Warnf("Hint: if you are using FFmpeg 9, NVIDIA driver ≥ 610 is required for NVENC (API 13.1)")
					a.config.VideoEncoder = fbCPU
					fellBackToCPU = true
				}
			}
			saveDetection()
		}
	}

	enc, ok := a.encoderRegistry.Get(a.config.VideoEncoder)
	if !ok {
		a.log.Warnf("Unknown encoder %q, falling back to libx265", a.config.VideoEncoder)
		enc, _ = a.encoderRegistry.Get("libx265")
		a.config.VideoEncoder = "libx265"
		fellBackToCPU = true
	}
	a.selectedEncoder = enc

	// Ensure bestHEVCEncoder / bestAV1Encoder reflect an explicitly chosen valid encoder of that family.
	if encoder.CodecOf(enc) == encoder.CodecAV1 {
		a.bestAV1Encoder = enc.Name()
	} else {
		a.bestHEVCEncoder = enc.Name()
	}

	if fellBackToCPU && requestedEncoder != "libx265" && requestedEncoder != "libsvtav1" {
		if err := a.confirmCPUFallback(a.config.VideoEncoder); err != nil {
			return err
		}
	}

	a.log.Infof("Selected encoder: %s (libvmaf=%v, ssim=%v)", a.config.VideoEncoder, a.qualityCaps.HasVMAF, a.qualityCaps.HasSSIM)
	return nil
}

// countHEVC counts the videos under paths that an AV1 run would convert again.
func (a *App) countHEVC(paths []string) int {
	store, done, err := a.borrowStoreForWeb()
	if err != nil {
		a.log.Warnf("Cannot look for earlier H.265 conversions: %v", err)
		return 0
	}
	if done != nil {
		defer done()
	}
	n, err := database.CountKeptHEVC(context.Background(), store, paths)
	if err != nil {
		a.log.Warnf("Cannot look for earlier H.265 conversions: %v", err)
	}
	return n
}

func (a *App) confirmCPUFallback(cpuEncoderName string) error {
	if a.config.NonInteractive {
		a.log.Warnf("No GPU encoder available — continuing with CPU (%s) in non-interactive mode", cpuEncoderName)
		return nil
	}

	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, i18n.T("Reforge cannot use a graphics card on this PC. The processor (%s) can do the conversion, but much more slowly.", cpuEncoderName))
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, i18n.T("If this PC has a graphics card, update its driver first. NVIDIA cards with FFmpeg 9 need driver 610 or later: https://www.nvidia.com/Download/index.aspx"))
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprint(os.Stderr, i18n.T("Continue with the processor? [Y/n] "))

	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return nil
	}
	answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
	if answer == "" || answer == "y" || answer == "yes" {
		return nil
	}
	return i18n.Errorf("Nothing was converted, as you chose not to use the processor.")
}

// runBenchmarks measures the speed of the selected GPU encoder. An encoder that
// cannot finish this test would fail or hang on the videos too, so the next best
// one of the same codec takes its place, and the CPU when there is none.
func (a *App) runBenchmarks(ffmpegExe string, startupCh chan<- string) error {
	failed := make(map[string]bool)
	for !encoder.IsCPU(a.selectedEncoder) {
		err := a.benchmarkEncoder(ffmpegExe, startupCh)
		if err == nil {
			return nil
		}
		name := a.selectedEncoder.Name()
		failed[name] = true
		a.replaceFailedEncoder(ffmpegExe, failed)
		a.log.Warnf("%v", err)
		msg := i18n.T("The graphics card did not pass its speed test (%s). This conversion uses %s instead, which may be slower.", name, a.config.VideoEncoder)
		a.log.Warn(msg)
		startupCh <- msg
	}
	return nil
}

// replaceFailedEncoder selects another encoder of the same codec for this run,
// leaving out the failed ones. It also forgets that these passed their first
// test, so that the next start tests them again.
func (a *App) replaceFailedEncoder(ffmpegExe string, failed map[string]bool) {
	codec := encoder.CodecOf(a.selectedEncoder)
	next, _ := a.encoderRegistry.Get(encoder.CPUFallbackName(a.selectedEncoder))
	cache := loadBenchmarkCache(a.configFilePath)

	// An --encoder choice is only ever replaced by the CPU.
	if !a.opts.EncoderExplicit {
		bestEncoder(ffmpegExe, cache, a.hardware, codec, false, a.log)
		order := detect.PriorityOrder()
		if codec == encoder.CodecAV1 {
			order = detect.AV1PriorityOrder()
		}
		for _, name := range order {
			enc, ok := a.encoderRegistry.Get(name)
			if !ok || failed[name] || encoder.IsCPU(enc) {
				continue
			}
			if _, works := cache.WorkingEncoder(name, a.hardware.StampFor(name)); works {
				prepareEncoder(ffmpegExe, cache, a.hardware, enc, false, a.log)
				next = enc
				break
			}
		}
	}
	for name := range failed {
		delete(cache.Encoders, name)
	}
	if err := benchmark.SaveCache(a.configFilePath, cache); err != nil {
		a.log.Warnf("Failed to save detection cache: %v", err)
	}

	a.selectedEncoder = next
	a.config.VideoEncoder = next.Name()
	if codec == encoder.CodecAV1 {
		a.bestAV1Encoder = next.Name()
	} else {
		a.bestHEVCEncoder = next.Name()
	}
	// AV1 was only chosen because a card does it: without one, go back to HEVC.
	if a.autoFormat && codec == encoder.CodecAV1 && encoder.IsCPU(next) {
		if hevc, ok := a.encoderRegistry.Get(a.bestHEVCEncoder); ok {
			next = hevc
			a.selectedEncoder = next
			a.config.VideoEncoder = next.Name()
		}
	}
	a.config.MaxParallelJobs = recommendedParallelForEncoder(cache, a.hardware, next.Name(), 1)

	if a.machine != nil {
		pc := a.machine.get()
		pc.bestHEVC, pc.bestAV1 = a.bestHEVCEncoder, a.bestAV1Encoder
		a.machine.set(pc)
	}
	if a.webHub != nil {
		a.webHub.SetCapabilities(webCapabilities(a.bestHEVCEncoder, a.bestAV1Encoder, a.qualityCaps))
	}
}

// benchmarkEncoder measures the selected GPU encoder, or reads the saved
// measurement. It returns an error when the encoder cannot finish the test.
func (a *App) benchmarkEncoder(ffmpegExe string, startupCh chan<- string) error {
	progress := func(msg string) { startupCh <- msg }
	hw := a.hardware.StampFor(a.config.VideoEncoder)

	cache := loadBenchmarkCache(a.configFilePath)
	test := a.newSpeedTest(ffmpegExe)
	defer test.close()

	if gpu, ok := a.selectedEncoder.(encoder.GPUEncoder); ok && len(gpu.Missing()) > 0 {
		msg := i18n.T("%s works on this GPU without: %s", gpu.Name(), joinOptions(gpu.Missing()))
		a.log.Info(msg)
		progress(msg)
	}

	if !a.config.Rebenchmark && measuredElsewhere(cache, a.config.VideoEncoder, hw) {
		a.log.Info("The graphics card, driver or FFmpeg changed since the last benchmark — measuring again")
		progress(i18n.T("Graphics card, driver or FFmpeg changed: testing again…"))
	}

	// Multi-GPU: enumerate NVIDIA GPUs and benchmark each one individually.
	if a.config.VideoEncoder == "hevc_nvenc" || a.config.VideoEncoder == "av1_nvenc" {
		gpus, err := nvidia.QueryGPUs(a.log)
		if err == nil && len(gpus) > 1 {
			a.log.Infof("Detected %d NVIDIA GPUs — benchmarking each", len(gpus))
			progress(i18n.T("Detected %d NVIDIA GPUs", len(gpus)))
			a.gpuBenchmarks = make(map[int]float64, len(gpus))

			for i, gpu := range gpus {
				deviceArgs := a.selectedEncoder.DeviceArgs(gpu.Index)
				key := benchmark.CacheKey(a.config.VideoEncoder, gpu.Name, "")

				if !a.config.Rebenchmark && benchmark.IsCacheValid(cache, key, hw) {
					cached := cache.Results[key]
					a.log.Infof("Using cached benchmark for GPU %d (%s): %.1f FPS", gpu.Index, gpu.Name, cached.FPS)
					progress(i18n.T("GPU %d: %.0f FPS (cached)", gpu.Index, cached.FPS))
					a.gpuBenchmarks[gpu.Index] = cached.FPS
					continue
				}

				a.log.Infof("Benchmarking GPU %d (%s, %d MB VRAM)...", gpu.Index, gpu.Name, gpu.VRAMTotalMB)
				progress(i18n.T("Benchmarking GPU %d/%d (%s)…", i+1, len(gpus), gpu.Name))
				sweep, err := test.measure(deviceArgs, 1)
				if err != nil {
					a.log.Warnf("Benchmark failed for GPU %d (%s): %v — skipping this GPU", gpu.Index, gpu.Name, err)
					continue
				}
				result := sweep.Runs[1]
				result.GPUIndex = gpu.Index
				a.log.Infof("GPU %d (%s): %.1f FPS (%.2fx realtime)", gpu.Index, gpu.Name, result.FPS, result.SpeedX)
				progress(i18n.T("GPU %d: %.0f FPS", gpu.Index, result.FPS))
				result.CacheKey = key
				result.Hardware = &hw
				cache.Results[key] = result
				a.gpuBenchmarks[gpu.Index] = result.FPS
			}

			if len(a.gpuBenchmarks) == 0 {
				a.log.Warn("All GPU benchmarks failed — falling back to single-GPU mode")
				a.gpuBenchmarks = nil
			}
		}
	}

	// Single GPU: one test gives the speed and the best number of parallel jobs.
	// With several GPUs, the number of jobs follows from the number of GPUs.
	if a.gpuBenchmarks == nil {
		singleKey := benchmark.CacheKey(a.config.VideoEncoder, "", "")
		parallelKey := benchmark.ParallelCacheKey(a.config.VideoEncoder)
		if a.config.Rebenchmark || !benchmark.IsCacheValid(cache, singleKey, hw) || !benchmark.IsParallelCacheValid(cache, parallelKey, hw) {
			a.log.Info("Running the GPU speed test (1 to 4 parallel jobs)...")
			progress(i18n.T("Benchmarking GPU speed…"))
			sweep, err := test.measure(nil, advisorMaxParallel)
			if errors.Is(err, errNoSpeedClip) {
				a.log.Warnf("Speed test skipped: %v", err)
				return nil
			}
			if err != nil {
				return err
			}
			single := sweep.Runs[1]
			single.CacheKey, single.Hardware = singleKey, &hw
			sweep.Hardware = &hw
			cache.Results[singleKey] = single
			cache.ParallelResults[parallelKey] = *sweep
			a.config.MaxParallelJobs = sweep.BestParallelism
			a.log.Infof("Benchmark: %s @ %.1f FPS (%.2fx realtime)", a.config.VideoEncoder, single.FPS, single.SpeedX)
			a.log.Infof("Auto-configured: %d parallel job(s) gives best throughput (%.1f FPS)", sweep.BestParallelism, sweep.BestFPS)
			progress(i18n.T("Benchmark: %.0f FPS (%.1fx realtime)", single.FPS, single.SpeedX))
		} else {
			cached, parallel := cache.Results[singleKey], cache.ParallelResults[parallelKey]
			a.log.Infof("Using cached benchmark: %.1f FPS for %s", cached.FPS, a.config.VideoEncoder)
			a.log.Infof("Using cached parallel sweep: best = %d job(s) @ %.1f FPS", parallel.BestParallelism, parallel.BestFPS)
			progress(i18n.T("Benchmark: %.0f FPS (cached)", cached.FPS))
			if a.config.MaxParallelJobs <= 1 {
				a.config.MaxParallelJobs = parallel.BestParallelism
			}
		}
	}

	if err := benchmark.SaveCache(a.configFilePath, cache); err != nil {
		a.log.Warnf("Failed to save benchmark cache: %v", err)
	}
	return nil
}

type summaryData struct {
	filesAnalyzed   int
	filesProcessed  int
	filesImproved   int
	filesDiscarded  int
	filesLowQuality int
	filesSkipped    int
	filesErrored    int
	originalBytes   int64
	finalBytes      int64
	savedBytes      int64
	savedPct        float64
	vmafCount       int
	avgVMAF         float64
	minVMAF         float64
	elapsed         time.Duration
}

func (a *App) collectSummaryData(elapsed time.Duration) summaryData {
	a.stats.Mu.Lock()
	defer a.stats.Mu.Unlock()

	sd := summaryData{
		filesAnalyzed:   a.stats.FilesAnalyzed,
		filesProcessed:  a.stats.FilesProcessed,
		filesImproved:   a.stats.FilesImproved,
		filesDiscarded:  a.stats.FilesDiscarded,
		filesLowQuality: a.stats.FilesLowQuality,
		filesSkipped:    a.stats.FilesSkipped,
		filesErrored:    a.stats.FilesErrored,
		originalBytes:   a.stats.OriginalBytes,
		finalBytes:      a.stats.FinalBytes,
		vmafCount:       a.stats.VMAFCount,
		minVMAF:         a.stats.VMAFMin,
		elapsed:         elapsed,
	}
	if sd.vmafCount > 0 {
		sd.avgVMAF = a.stats.VMAFSum / float64(sd.vmafCount)
	}
	if sd.originalBytes > 0 {
		sd.savedBytes = sd.originalBytes - sd.finalBytes
		sd.savedPct = float64(sd.savedBytes) / float64(sd.originalBytes) * 100
	}
	return sd
}

func (a *App) buildStatsSummary(elapsed time.Duration) []string {
	sd := a.collectSummaryData(elapsed)

	var lines []string
	lines = append(lines,
		"",
		i18n.T("  VIDEO CONVERSION SUMMARY"),
		"  ─────────────────────────────────────",
		i18n.T("  Files Analyzed:     %d", sd.filesAnalyzed),
		i18n.T("  Files Converted:    %d", sd.filesProcessed),
		i18n.T("    → Improved:       %d", sd.filesImproved),
		i18n.T("    → Discarded:      %d", sd.filesDiscarded),
	)
	if sd.filesLowQuality > 0 {
		lines = append(lines, i18n.T("    → Low quality:    %d", sd.filesLowQuality))
	}
	lines = append(lines,
		i18n.T("  Files Skipped:      %d", sd.filesSkipped),
		i18n.T("  Files Errored:      %d", sd.filesErrored),
		"  ─────────────────────────────────────",
	)

	if sd.originalBytes > 0 {
		lines = append(lines,
			i18n.T("  Original Size:      %s", fileutil.FormatBytes(sd.originalBytes)),
			i18n.T("  Final Size:         %s", fileutil.FormatBytes(sd.finalBytes)),
			i18n.T("  Space Saved:        %s  (%.1f%%)", fileutil.FormatBytes(sd.savedBytes), sd.savedPct),
		)
	}
	if sd.vmafCount > 0 {
		lines = append(lines,
			i18n.T("  Average VMAF:       %.1f  (min %.1f)", sd.avgVMAF, sd.minVMAF),
		)
	}

	if sd.elapsed > 0 {
		lines = append(lines,
			"  ─────────────────────────────────────",
			i18n.T("  Total Time:         %s", fileutil.FmtElapsed(sd.elapsed)),
		)
	}

	// Echo source and destination paths so the user can verify them at a
	// glance before pressing Enter to dismiss the TUI.
	if pathLines := a.buildPathsSummary("  "); len(pathLines) > 0 {
		lines = append(lines, "  ─────────────────────────────────────")
		lines = append(lines, pathLines...)
	}

	lines = append(lines, "")
	return lines
}

// buildStatsSummaryBox returns the same data formatted as a fixed-width box for
// the post-TUI plain-text stdout print.
func (a *App) buildStatsSummaryBox(elapsed time.Duration) []string {
	sd := a.collectSummaryData(elapsed)

	var lines []string
	lines = append(lines,
		"",
		"╔════════════════════════════════════════════════════════════════╗",
		i18n.T("║           VIDEO CONVERSION SUMMARY                             ║"),
		"╠════════════════════════════════════════════════════════════════╣",
		i18n.T("║ Files Analyzed:     %-43d║", sd.filesAnalyzed),
		i18n.T("║ Files Converted:    %-43d║", sd.filesProcessed),
		i18n.T("║   → Improved:       %-43d║", sd.filesImproved),
		i18n.T("║   → Discarded:      %-43d║", sd.filesDiscarded),
	)
	if sd.filesLowQuality > 0 {
		lines = append(lines, i18n.T("║   → Low quality:    %-43d║", sd.filesLowQuality))
	}
	lines = append(lines,
		i18n.T("║ Files Skipped:      %-43d║", sd.filesSkipped),
		i18n.T("║ Files Errored:      %-43d║", sd.filesErrored),
		"╠════════════════════════════════════════════════════════════════╣",
	)

	if sd.originalBytes > 0 {
		lines = append(lines,
			i18n.T("║ Original Size:      %-43s║", fileutil.FormatBytes(sd.originalBytes)),
			i18n.T("║ Final Size:         %-43s║", fileutil.FormatBytes(sd.finalBytes)),
			i18n.T("║ Space Saved:        %-43s║", fmt.Sprintf("%s  (%.1f%%)", fileutil.FormatBytes(sd.savedBytes), sd.savedPct)),
		)
	}
	if sd.vmafCount > 0 {
		vmafText := i18n.T("%.1f  (min %.1f)", sd.avgVMAF, sd.minVMAF)
		lines = append(lines,
			i18n.T("║ Average VMAF:       %-43s║", vmafText),
		)
	}

	if sd.elapsed > 0 {
		lines = append(lines,
			"╠════════════════════════════════════════════════════════════════╣",
			i18n.T("║ Total Time:         %-43s║", fileutil.FmtElapsed(sd.elapsed)),
		)
	}

	lines = append(lines,
		"╚════════════════════════════════════════════════════════════════╝",
		"",
	)

	// Echo source and destination paths after the box so users can verify
	// where files came from and went to. Kept outside the fixed-width box
	// because real-world paths can easily exceed the box's inner width.
	if pathLines := a.buildPathsSummary(""); len(pathLines) > 0 {
		lines = append(lines, pathLines...)
		lines = append(lines, "")
	}
	return lines
}

// buildPathsSummary returns human-readable "Source" and "Destination" sections
// for the final summary. Each output line is prefixed with indent. Returns nil
// when there is nothing meaningful to show (e.g. no source paths recorded).
func (a *App) buildPathsSummary(indent string) []string {
	if len(a.sourcePaths) == 0 {
		return nil
	}

	sortedPaths := make([]string, len(a.sourcePaths))
	copy(sortedPaths, a.sourcePaths)
	sort.Slice(sortedPaths, func(i, j int) bool {
		return strings.ToLower(sortedPaths[i]) < strings.ToLower(sortedPaths[j])
	})

	var lines []string
	if len(sortedPaths) == 1 {
		lines = append(lines, indent+i18n.T("Source path:"))
	} else {
		lines = append(lines, indent+i18n.T("Source paths (%d):", len(sortedPaths)))
	}
	for _, p := range sortedPaths {
		lines = append(lines, indent+"  • "+p)
	}

	dests := a.destinationPaths()
	if len(dests) > 0 {
		if len(dests) == 1 {
			lines = append(lines, indent+i18n.T("Destination:"))
		} else {
			lines = append(lines, indent+i18n.T("Destinations (%d):", len(dests)))
		}
		for _, d := range dests {
			lines = append(lines, indent+"  • "+d)
		}
	}
	return lines
}

// destinationPaths returns the resolved REFORGED output folders for this run.
// When the user picked an explicit output drive, that single drive's REFORGED
// folder is returned. Otherwise the REFORGED folder on each touched source
// drive is returned, sorted for stable display.
func (a *App) destinationPaths() []string {
	if a.outputDrive != "" {
		return []string{filepath.Join(a.outputDrive, converter.OutputDirName)}
	}
	a.stats.Mu.Lock()
	defer a.stats.Mu.Unlock()
	if len(a.stats.TouchedDrives) == 0 {
		return nil
	}
	dests := make([]string, 0, len(a.stats.TouchedDrives))
	for drive := range a.stats.TouchedDrives {
		dests = append(dests, filepath.Join(drive, converter.OutputDirName))
	}
	sort.Strings(dests)
	return dests
}

// ── interactive prompt helpers ─────────────────────────────────────────────────

// promptInstallFFmpeg informs the user that ffmpeg was not found and offers to
// open the download page in their browser. It always returns a non-nil error so
// that Run() exits cleanly after the prompt.
func (a *App) promptInstallFFmpeg() error {
	const downloadURL = "https://www.ffmpeg.org/download.html"

	if !a.config.NonInteractive {
		if err := openURL(downloadURL); err != nil {
			fmt.Fprint(os.Stderr, i18n.T("The browser did not open: %s. Open this address yourself: https://www.ffmpeg.org/download.html\n", fileutil.Reason(err)))
		}
	}

	return i18n.Errorf("Reforge needs FFmpeg, a free program that does the conversion, and cannot find it.\nDownload it from https://www.ffmpeg.org/download.html, then put ffmpeg.exe and ffprobe.exe in the folder of reforge.exe.")
}

func openREFORGEDFolders(touchedDrives map[string]bool, outputDriveOverride string) {
	// When an output drive was chosen, all files land on that single drive.
	// Open only that drive's REFORGED folder; ignore the source drives.
	if outputDriveOverride != "" {
		REFORGEDPath := filepath.Join(outputDriveOverride, converter.OutputDirName)
		if _, err := os.Stat(REFORGEDPath); err == nil {
			openFolder(REFORGEDPath) //nolint:errcheck
		}
		return
	}
	for drive := range touchedDrives {
		REFORGEDPath := filepath.Join(drive, converter.OutputDirName)
		if _, err := os.Stat(REFORGEDPath); err == nil {
			openFolder(REFORGEDPath) //nolint:errcheck
		}
	}
}

// ExitWithPause exits with code. If pause is set, it first waits for Enter, so
// that a window opened by a double click does not close at once.
func ExitWithPause(code int, pause bool) {
	if !pause {
		os.Exit(code)
	}
	fmt.Fprintln(os.Stderr, i18n.T("\nPress Enter to exit..."))
	bufio.NewReader(os.Stdin).ReadBytes('\n') //nolint:errcheck
	os.Exit(code)
}
