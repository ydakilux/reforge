package app

import (
	"context"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/activity"
	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

// activityBridge fans out PC user-activity transitions (from activity.Monitor)
// to every active pipeline controller, FFmpeg process priority, Web UI hub, and TUI.
// One bridge exists per process. All methods are nil-safe and thread-safe.
type activityBridge struct {
	mu      sync.Mutex
	monitor *activity.Monitor
	last    activity.Status
	ctrls   map[*pipeline.Controller]struct{}
	hubs    map[*webui.Hub]struct{}
	ui      *tui.UI
	log     *logrus.Logger
}

var (
	activityOnce   sync.Once
	sharedActivity *activityBridge
)

// startActivityBridge starts the process-wide activity monitor (once) and returns it.
func startActivityBridge(ctx context.Context, cfg types.ActivityConfig, log *logrus.Logger) *activityBridge {
	activityOnce.Do(func() {
		b := &activityBridge{
			ctrls: make(map[*pipeline.Controller]struct{}),
			hubs:  make(map[*webui.Hub]struct{}),
			log:   log,
		}
		b.monitor = activity.NewMonitor(activity.NormalizeMode(cfg.Mode), cfg.IdleMinutes, b.apply, nil)
		sharedActivity = b
		b.monitor.Start(ctx, 2*time.Second)
		if log != nil {
			st := b.monitor.Status()
			log.Infof("PC activity mode: %s (idle threshold %d min, detection supported: %v)", st.Mode, st.IdleMinutes, st.Supported)
		}
	})
	return sharedActivity
}

// currentActivityBridge returns the shared bridge, or nil if not started.
func currentActivityBridge() *activityBridge {
	return sharedActivity
}

func (b *activityBridge) apply(st activity.Status) {
	b.mu.Lock()
	prev := b.last.Effective
	b.last = st
	ctrls := make([]*pipeline.Controller, 0, len(b.ctrls))
	for c := range b.ctrls {
		ctrls = append(ctrls, c)
	}
	hubs := make([]*webui.Hub, 0, len(b.hubs))
	for h := range b.hubs {
		hubs = append(hubs, h)
	}
	ui := b.ui
	log := b.log
	b.mu.Unlock()

	eco := st.Effective == "eco_throttled"
	auto := st.Effective == "auto_paused"
	ffmpeg.SetGlobalEcoMode(eco)
	for _, c := range ctrls {
		c.SetEcoThrottled(eco)
		c.SetAutoPaused(auto)
	}
	for _, h := range hubs {
		h.SetActivityStatus(st)
	}
	if ui != nil {
		ui.SendActivityState(activityBadge(st), auto, st.IdleMinutes)
	}
	if log != nil && prev != "" && prev != st.Effective {
		log.Debugf("PC activity state: %s -> %s (mode=%s, idle=%ds)", prev, st.Effective, st.Mode, st.IdleSeconds)
	}
}

func (b *activityBridge) current() activity.Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.last
}

// attachCtrl registers a pipeline controller and applies the current state to it.
func (b *activityBridge) attachCtrl(c *pipeline.Controller) {
	if b == nil || c == nil {
		return
	}
	b.mu.Lock()
	b.ctrls[c] = struct{}{}
	st := b.last
	b.mu.Unlock()
	c.SetEcoThrottled(st.Effective == "eco_throttled")
	c.SetAutoPaused(st.Effective == "auto_paused")
}

// detachCtrl unregisters a finished pipeline controller.
func (b *activityBridge) detachCtrl(c *pipeline.Controller) {
	if b == nil || c == nil {
		return
	}
	b.mu.Lock()
	delete(b.ctrls, c)
	b.mu.Unlock()
}

// attachHub registers a Web UI hub and pushes the current status to it.
func (b *activityBridge) attachHub(h *webui.Hub) {
	if b == nil || h == nil {
		return
	}
	b.mu.Lock()
	b.hubs[h] = struct{}{}
	b.mu.Unlock()
	h.SetActivityStatus(b.current())
}

// setUI registers the interactive TUI and pushes the current badge to it.
func (b *activityBridge) setUI(u *tui.UI) {
	if b == nil || u == nil {
		return
	}
	b.mu.Lock()
	b.ui = u
	b.mu.Unlock()
	st := b.current()
	u.SendActivityState(activityBadge(st), st.Effective == "auto_paused", st.IdleMinutes)
}

// configure changes mode/idle threshold live (Web UI POST /api/activity).
func (b *activityBridge) configure(mode string, idleMinutes int) (activity.Status, error) {
	if b == nil {
		return activity.Status{}, nil
	}
	return b.monitor.Configure(activity.NormalizeMode(mode), idleMinutes), nil
}

// cycle advances Eco -> Pause -> Off -> Eco (TUI key [e]).
func (b *activityBridge) cycle() {
	if b == nil {
		return
	}
	b.monitor.CycleMode()
}

// activityBadge returns a compact TUI label for the current activity mode/state.
func activityBadge(st activity.Status) string {
	switch st.Mode {
	case activity.ModeOff:
		return i18n.T("full speed")
	case activity.ModePause:
		if st.Effective == "auto_paused" {
			return i18n.T("paused now")
		}
		return i18n.T("pause")
	default:
		if st.Effective == "eco_throttled" {
			return i18n.T("slowed now")
		}
		return i18n.T("go slower")
	}
}
