package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/webui"
)

// pendingRuns is the file that keeps the runs requested through the Web UI,
// the current one first, so that they survive a restart of the computer.
type pendingRuns struct {
	path string
	lock *os.File
	log  *logrus.Logger
}

type pendingRun struct {
	Request webui.StartRunRequest `json:"request"`
	// StartedAt is zero for a run that was still waiting.
	StartedAt time.Time `json:"startedAt,omitzero"`
}

// openPendingRuns returns nil when another Reforge of the same folder is
// running: that one owns the file.
func openPendingRuns(cfgPath string, log *logrus.Logger) *pendingRuns {
	path := filepath.Join(filepath.Dir(cfgPath), "pending_runs.json")
	lock, err := lockFile(path + ".lock")
	if err != nil {
		log.Debugf("The web queue of this process is not saved: %v", err)
		return nil
	}
	return &pendingRuns{path: path, lock: lock, log: log}
}

func (p *pendingRuns) load() []webui.StartRunRequest {
	data, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var runs []pendingRun
	if err == nil {
		err = json.Unmarshal(data, &runs)
	}
	if err != nil {
		p.log.Warnf("Could not read the saved web queue %s: %v", p.path, err)
		return nil
	}
	reqs := make([]webui.StartRunRequest, len(runs))
	for i, r := range runs {
		reqs[i] = r.Request
		reqs[i].Restored, reqs[i].DoneSince = true, r.StartedAt
	}
	return reqs
}

func (p *pendingRuns) save(reqs []webui.StartRunRequest) {
	if err := p.write(reqs); err != nil {
		p.log.Warnf("Could not save the web queue: %v", err)
	}
}

func (p *pendingRuns) write(reqs []webui.StartRunRequest) error {
	if len(reqs) == 0 {
		if err := os.Remove(p.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	runs := make([]pendingRun, len(reqs))
	for i, r := range reqs {
		runs[i] = pendingRun{Request: r, StartedAt: r.DoneSince}
	}
	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	// Synced and renamed, so that a power cut leaves the old or the new list.
	tmp := p.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

// restorePendingRuns gives the saved runs to submit, in order, and from then on
// saves every change of the queue of hub, until hub.KeepQueue. It returns nil when
// another Reforge owns the file.
func restorePendingRuns(cfgPath string, hub *webui.Hub, log *logrus.Logger, submit func(webui.StartRunRequest)) *pendingRuns {
	pending := openPendingRuns(cfgPath, log)
	if pending == nil {
		return nil
	}
	reqs := pending.load()
	// Keep the file as it is until all runs are back in the queue.
	for _, req := range reqs {
		submit(req)
	}
	hub.SetQueueRecorder(pending.save)
	if len(reqs) > 0 {
		hub.OnLog(i18n.T("⏳ %d run(s) of the last session continue", len(reqs)))
	}
	return pending
}

func (p *pendingRuns) close() {
	if p != nil {
		p.lock.Close()
	}
}

const (
	pathPoll = 5 * time.Second
	pathWait = 5 * time.Minute
)

// waitForPaths gives external and network drives time to appear after a restart
// of the computer.
func (b *batchRunner) waitForPaths(ctx context.Context, paths []string) {
	deadline := time.Now().Add(pathWait)
	for announced := false; ; announced = true {
		missing := ""
		for _, p := range paths {
			if _, err := fileutil.Interruptible(ctx, func() (os.FileInfo, error) { return os.Stat(p) }); err != nil {
				missing = p
				break
			}
		}
		if missing == "" || ctx.Err() != nil || time.Now().After(deadline) {
			return
		}
		if !announced {
			b.notify(i18n.T("Waiting up to 5 minutes for %s…", missing))
			if b.hub != nil {
				b.hub.BeginPreparing(missing)
				defer b.hub.BeginPreparing("")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pathPoll):
		}
	}
}
