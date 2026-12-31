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
	fn(originals.New(store, a.config.MinVMAF, a.config.UsePartialHash, copyChecker(a.config, a.execDir)))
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
			offer = i18n.T("Replace the originals of this run with the new files (%d)? [Enter]", len(items))
		}
	})
	return offer
}

// chooseOriginals opens the originals of this run once its own screen is closed.
// It reports whether any new file took the place of its original.
func (a *App) chooseOriginals() (replaced bool) {
	a.withRunOriginals(func(f *originals.Finder) { _, replaced = runOriginalsScreen(f, a.runID, a.log) })
	return replaced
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
	quit, _ = runOriginalsScreen(originals.New(store, cfg.MinVMAF, cfg.UsePartialHash, copyChecker(cfg, execDir)), 0, log)
	return quit
}

// logTrashed writes the outcome of one move to the log.
func logTrashed(log *logrus.Logger, done string, res originals.Result) {
	if res.Reason == "" {
		log.Infof("%s: %s %s", done, res.Path, res.Detail)
	} else {
		log.Warnf("Original not moved (%s %s): %s", res.Reason, res.Detail, res.Path)
	}
}
