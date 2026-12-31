package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/originals"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// copyChecker returns the last check of a converted copy before its original
// goes to the Recycle Bin.
func copyChecker(cfg types.Config, execDir string) func(ctx context.Context, original, copyPath string) string {
	ffprobeExe := discovery.ResolveFFprobeExe(&cfg, execDir)
	return func(ctx context.Context, original, copyPath string) string {
		return converter.CheckCopy(ctx, original, copyPath, ffprobeExe)
	}
}

// withRunOriginals calls fn with a finder on the database of this run, which is
// closed by the time the summary is shown.
func (a *App) withRunOriginals(fn func(f *originals.Finder)) {
	store, release, err := a.borrowStoreForWeb()
	if err != nil {
		a.log.Warnf("Could not look for originals to clean up: %v", err)
		return
	}
	defer release()
	fn(originals.New(store, a.config.MinVMAF, copyChecker(a.config, a.execDir)))
}

// originalsOffer returns the question for the end of an interactive run, or ""
// when nobody is there to answer or no original of this run can go.
func (a *App) originalsOffer() (offer string) {
	cancelled := a.pipelineCtrl != nil && a.pipelineCtrl.Mode() == pipeline.StopModeNow
	if a.config.NonInteractive || a.opts.DryRun || a.runID == 0 || cancelled {
		return ""
	}
	a.withRunOriginals(func(f *originals.Finder) {
		list, err := f.List(context.Background())
		if err != nil {
			a.log.Warnf("Could not look for originals to clean up: %v", err)
			return
		}
		if items := originals.OfRun(list.Items, a.runID); len(items) > 0 {
			offer = i18n.T("Send originals of this run to the Recycle Bin (%d, %s)? [Enter] to choose",
				len(items), formatBytes(originals.TotalSize(items)))
		}
	})
	return offer
}

// chooseOriginals opens the originals of this run once its own screen is closed.
func (a *App) chooseOriginals() {
	a.withRunOriginals(func(f *originals.Finder) { runOriginalsScreen(f, a.runID, a.log) })
}

// runLauncherOriginals opens the full list from the main menu. It reports
// whether the user wants to leave Reforge.
func runLauncherOriginals(store database.Store) (quit bool) {
	execDir := "."
	if exePath, err := os.Executable(); err == nil {
		execDir = filepath.Dir(exePath)
	}
	log := subcommandLogger()
	cfg, err := cfgpkg.LoadConfig(filepath.Join(execDir, "reforge.json"))
	if err != nil {
		log.Warnf("%v", err)
	}
	cfgpkg.ApplyQualityDefaults(&cfg)
	return runOriginalsScreen(originals.New(store, cfg.MinVMAF, copyChecker(cfg, execDir)), 0, log)
}

// logTrashed writes the outcome of one move to the log.
func logTrashed(log *logrus.Logger, res originals.Result) {
	if res.Reason == "" {
		log.Infof("Original sent to the Recycle Bin: %s", res.Path)
	} else {
		log.Warnf("Original not moved (%s %s): %s", res.Reason, res.Detail, res.Path)
	}
}
