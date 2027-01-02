package main

//go:generate go-winres make --product-version=git-tag --file-version=git-tag

import (
	"flag"
	"fmt"
	"os"

	"github.com/ydakilux/reforge/internal/app"
	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/i18n"
)

var (
	version = "0.19.0" // overridden at release time via -ldflags "-X main.version=x.y.z"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// Disable Windows 10/11 EcoQoS / background power throttling so Reforge
	// and its FFmpeg workers keep full P-core + E-core boost when minimized.
	ffmpeg.DisablePowerThrottlingSelf()

	// Propagate the build-time version to the app package so TUI components
	// can render it without needing it threaded through every call site.
	app.AppVersion = version
	app.InitLanguage()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Printf("reforge v%s (commit: %s, built: %s)\n", version, commit, date)
			return
		case "stats":
			app.RunStats(os.Args[2:])
			return
		case "errors":
			app.RunErrors(os.Args[2:])
			return
		case "recent":
			app.RunRecent(os.Args[2:])
			return
		case "not-beneficial":
			app.RunNotBeneficial(os.Args[2:])
			return
		case "formats":
			app.RunFormats(os.Args[2:])
			return
		case "space-saved":
			app.RunSpaceSaved(os.Args[2:])
			return
		case "dashboard":
			app.RunDashboard(os.Args[2:])
			return
		case "serve":
			app.RunServe(os.Args[2:])
			return
		}
	} else {
		// No arguments at all: show the interactive launcher menu.
		switch app.RunLauncher() {
		case app.LauncherQuit:
			return
		case app.LauncherStartServe:
			app.RunServe(nil)
			return
		}
	}

	// Default: existing conversion flow
	var (
		configFile     = flag.String("config", "reforge.json", "Path to config file")
		dryRun         = flag.Bool("dry-run", false, "Dry run mode")
		bypassFlag     = flag.Bool("bypass", false, "Re-convert files already in the database (bypass DB check)")
		retryFlag      = flag.Bool("retry-rejected", false, "Convert only the files that an earlier run rejected (not beneficial or low quality); takes precedence over --bypass")
		forceHevcFlag  = flag.Bool("force-hevc", false, "Re-compress files that are already H.265/HEVC to HEVC (AV1 always converts them)")
		forceAV1Flag   = flag.Bool("force-av1", false, "Re-compress files that are already AV1 (when targeting AV1)")
		sameDrive      = flag.Bool("same-drive", false, "Write output to the same drive as the source (skip drive prompt)")
		encoderFlag    = flag.String("encoder", "auto", "Video encoder (auto: best format for this PC, auto_hevc, auto_av1, hevc_nvenc, hevc_amf, hevc_qsv, libx265, av1_nvenc, av1_amf, av1_qsv, libsvtav1)")
		presetFlag     = flag.String("preset", "", "Quality preset (auto_vmaf, high_quality, balanced, space_saver)")
		autoCRFFlag    = flag.Bool("auto-crf", false, "Use per-file VMAF binary search (shortcut for --preset auto_vmaf)")
		targetVMAFFlag = flag.Float64("target-vmaf", 0, "Target VMAF score for Auto-CRF (default: 95.0)")
		minVMAFFlag    = flag.Float64("min-vmaf", 0, "Minimum acceptable post-encode VMAF score (default: 92.0)")
		noVerifyFlag   = flag.Bool("no-verify", false, "Skip post-encode VMAF/SSIM quality verification")
		filmGrainFlag  = flag.Int("film-grain", -1, "SVT-AV1 film grain synthesis level 0–50 (0 = disabled, 6 = light, 10 = strong)")
		parallelJobs   = flag.Int("jobs", 0, "Number of parallel conversion jobs (0 = use benchmark recommendation)")
		nonInteractive = flag.Bool("non-interactive", false, "Ask nothing: use the saved settings, write to the source drive unless default_output_drive is set, and exit at the end")
		rebenchmark    = flag.Bool("rebenchmark", false, "Force GPU benchmark even if cache exists")
		dbPath         = flag.String("db-path", "", "Path to SQLite database (default: conversions.db next to executable)")
		webFlag        = flag.Bool("web", false, "Enable embedded HTTP/SSE remote control server during conversion")
		noWebFlag      = flag.Bool("no-web", false, "Disable embedded HTTP/SSE remote control server for this run")
		webAddrFlag    = flag.String("web-addr", "", "Listen address for the embedded Web UI (default: 127.0.0.1:8300, this machine only; 0.0.0.0:8300 opens it to the network with a PIN)")
		webTokenFlag   = flag.String("web-token", "", "PIN or Bearer token required to access the Web UI (created and saved automatically when the address is open to the network)")
		activityFlag   = flag.String("activity-mode", "", "Behaviour when the PC is in use: eco (low priority, 1 job), pause (suspend), off (always 100%). Default: config / eco")
		idleFlag       = flag.Int("idle-minutes", 0, "Minutes of keyboard/mouse inactivity before restoring full speed (default: config / 3)")
	)
	langFlag := flag.String("lang", "", "Display language: en or fr (default: the language setting, else the system language)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Reforge v%s — batch HEVC & AV1 video converter\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage: %s [subcommand] [flags] [directory]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Subcommands:\n")
		fmt.Fprintf(os.Stderr, "  version         Print version information\n")
		fmt.Fprintf(os.Stderr, "  serve           Start persistent remote Web UI server (monitor, control & launch runs)\n")
		fmt.Fprintf(os.Stderr, "  stats           Show conversion statistics\n")
		fmt.Fprintf(os.Stderr, "  errors          List failed conversions\n")
		fmt.Fprintf(os.Stderr, "  recent          Show recent conversions\n")
		fmt.Fprintf(os.Stderr, "  not-beneficial  List conversions where output was larger\n")
		fmt.Fprintf(os.Stderr, "  formats         Show source format breakdown\n")
		fmt.Fprintf(os.Stderr, "  space-saved     Show total space saved\n")
		fmt.Fprintf(os.Stderr, "  dashboard       Generate interactive HTML dashboard\n")
		fmt.Fprintf(os.Stderr, "\nConversion flags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	var (
		encoderExplicit   bool
		presetExplicit    bool
		filmGrainExplicit bool
	)
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "encoder":
			encoderExplicit = true
		case "preset", "auto-crf":
			presetExplicit = true
		case "film-grain":
			filmGrainExplicit = true
		}
	})

	a, err := app.New(app.Options{
		ConfigFile:        *configFile,
		DryRun:            *dryRun,
		Bypass:            *bypassFlag,
		RetryRejected:     *retryFlag,
		ForceHevc:         *forceHevcFlag,
		ForceAV1:          *forceAV1Flag,
		SameDrive:         *sameDrive,
		EncoderName:       *encoderFlag,
		EncoderExplicit:   encoderExplicit,
		PresetName:        *presetFlag,
		PresetExplicit:    presetExplicit,
		AutoCRF:           *autoCRFFlag,
		TargetVMAF:        *targetVMAFFlag,
		MinVMAF:           *minVMAFFlag,
		NoVerify:          *noVerifyFlag,
		FilmGrain:         *filmGrainFlag,
		FilmGrainExplicit: filmGrainExplicit,
		ParallelJobs:      *parallelJobs,
		NonInteractive:    *nonInteractive,
		Rebenchmark:       *rebenchmark,
		DBPath:            *dbPath,
		WebEnabled:        *webFlag,
		NoWeb:             *noWebFlag,
		WebAddr:           *webAddrFlag,
		WebToken:          *webTokenFlag,
		ActivityMode:      *activityFlag,
		IdleMinutes:       *idleFlag,
		Language:          *langFlag,
		Paths:             flag.Args(),
	})
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Error: %v\n", err))
		app.ExitWithPause(1, !*nonInteractive)
	}

	if err := a.Run(); err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Error: %v\n", err))
		app.ExitWithPause(1, !*nonInteractive)
	}
}
