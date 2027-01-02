package converter

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/pipeline"
)

const (
	// spaceMargin stays free on the drive besides what a file needs.
	spaceMargin = 500 << 20
	// maxDiskFullRetries limits how often a file that filled the drive is encoded again.
	maxDiskFullRetries = 3
)

// spacePoll is how often a waiting file looks at the free space again.
var spacePoll = 3 * time.Second

// spaceGuard shares the free space of the drives between parallel jobs.
type spaceGuard struct {
	mu       sync.Mutex
	reserved map[string]int64 // output root → bytes that running jobs may still write
	waiting  int              // jobs that wait because a drive is full
	// free replaces fileutil.DiskSpace in tests.
	free func(path string) (freeBytes, totalBytes uint64, ok bool)
}

func (g *spaceGuard) freeBytes(paths []string) (int64, bool) {
	probe := g.free
	if probe == nil {
		probe = fileutil.DiskSpace
	}
	least, known := int64(0), false
	for _, p := range paths {
		if free, _, ok := probe(p); ok && (!known || int64(free) < least) {
			least, known = int64(free), true
		}
	}
	return least, known
}

// take reserves need bytes. full means that they would not fit either without
// the other jobs, so that somebody has to make room.
func (g *spaceGuard) take(paths []string, need int64) (ok, full bool, free int64) {
	free, known := g.freeBytes(paths)
	g.mu.Lock()
	defer g.mu.Unlock()
	root := paths[0]
	if known && free < need+spaceMargin+g.reserved[root] {
		return false, free < need+spaceMargin, free
	}
	if g.reserved == nil {
		g.reserved = map[string]int64{}
	}
	g.reserved[root] += need
	return true, false, free
}

func (g *spaceGuard) giveBack(root string, need int64) {
	g.mu.Lock()
	g.reserved[root] -= need
	g.mu.Unlock()
}

// addWaiting returns how many jobs wait after the change.
func (g *spaceGuard) addWaiting(n int) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.waiting += n
	return g.waiting
}

// waitForSpace blocks until the drives of paths have room for need bytes, and
// reserves them until release is called. paths[0] is the output root. It returns
// ok = false when the run is stopped meanwhile.
func (c *Converter) waitForSpace(ctx context.Context, jobID uint64, fileName string, paths []string, need int64) (release func(), ok bool) {
	announced := false
	for first := true; ; first = false {
		taken, full, free := c.space.take(paths, need)
		if taken {
			if announced {
				c.space.addWaiting(-1)
				c.Log.Info(i18n.T("▶ There is space again on %s — continuing with %s", paths[0], fileName))
			}
			return sync.OnceFunc(func() { c.space.giveBack(paths[0], need) }), true
		}
		if first {
			c.UI.SetJobStage(jobID, i18n.T("Waiting for free space on %s", paths[0]), true)
		}
		if full && !announced {
			announced = true
			c.Log.Warn(i18n.T("⏸ The drive %s is almost full: %s free, about %s needed for %s. Nothing is lost. The conversion continues by itself once you free some space.",
				strings.Join(paths, ", "), fileutil.FormatBytes(free), fileutil.FormatBytes(need+spaceMargin), fileName))
			if c.space.addWaiting(1) == 1 && c.OnDriveFull != nil {
				c.OnDriveFull()
			}
		}
		stopped := false
		select {
		case <-ctx.Done():
			stopped = true
		case <-time.After(spacePoll):
			stopped = c.Ctrl != nil && c.Ctrl.Mode() != pipeline.StopModeNone
		}
		if stopped {
			if announced {
				c.space.addWaiting(-1)
			}
			return func() {}, false
		}
	}
}

func diskFullMessage(ffmpegOutput string) bool {
	return strings.Contains(strings.ToLower(ffmpegOutput), "no space left on device")
}
