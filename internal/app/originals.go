package app

import (
	"context"

	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/discovery"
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
