package app

import (
	"time"

	"github.com/ydakilux/reforge/internal/notify"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// flushTimeout is how long the program waits for phone notifications when it exits.
const flushTimeout = 15 * time.Second

// newNotifier announces the events of the terminal run on the phone.
func (a *App) newNotifier() *notify.Notifier {
	return notify.New(notifySettings(func() (types.Config, error) {
		if a.savedConfig != nil {
			return a.savedConfig()
		}
		return a.config, nil
	}), a.log)
}

// newNotifier announces the events of a Web UI batch on the phone.
func (b *batchRunner) newNotifier() *notify.Notifier {
	config := b.config
	if b.savedConfig != nil {
		config = b.savedConfig
	}
	return notify.New(notifySettings(config), b.logger())
}

func notifySettings(config func() (types.Config, error)) func() types.NotifyConfig {
	return func() types.NotifyConfig {
		cfg, err := config()
		if err != nil {
			return types.NotifyConfig{}
		}
		return cfg.Notify
	}
}

// notifyRunEnd announces the end of a run. ctrl is nil when no file was found;
// closed means that the program is shutting down.
func notifyRunEnd(n *notify.Notifier, stats *types.Stats, ctrl *pipeline.Controller, closed bool, startedAt time.Time) {
	stats.Mu.Lock()
	end := notify.RunEnd{
		Stopped:    ctrl != nil && ctrl.Mode() != pipeline.StopModeNone,
		Closed:     closed,
		Converted:  stats.FilesImproved,
		NotKept:    stats.FilesDiscarded,
		Failed:     stats.FilesErrored,
		SavedBytes: stats.OriginalBytes - stats.FinalBytes,
		Elapsed:    time.Since(startedAt),
	}
	stats.Mu.Unlock()
	n.RunEnded(end)
}
