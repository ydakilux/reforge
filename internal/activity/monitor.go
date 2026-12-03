// Package activity monitors local desktop user activity (keyboard, mouse, and
// fullscreen games/video) so Reforge can automatically throttle or pause
// CPU/GPU encoding while someone is using the PC and resume full speed once idle.
package activity

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Mode controls how Reforge reacts when someone actively uses the computer.
type Mode string

const (
	// ModeOff runs at 100% CPU/GPU speed regardless of user activity.
	ModeOff Mode = "off"
	// ModeEco lowers FFmpeg CPU/GPU priority, enables EcoQoS, limits CPU affinity,
	// and caps active workers to 1 while the user is active; restores 100% once idle.
	ModeEco Mode = "eco"
	// ModePause suspends FFmpeg processes completely (0% CPU/GPU) while the user
	// is active and resumes automatically after IdleThreshold of inactivity.
	ModePause Mode = "pause"
)

// NormalizeMode validates and normalizes a mode string, defaulting to ModeEco.
func NormalizeMode(raw string) Mode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled", "full":
		return ModeOff
	case "pause", "auto_pause", "autopause":
		return ModePause
	case "eco", "quiet", "throttle", "":
		return ModeEco
	default:
		return ModeEco
	}
}

// ValidMode reports whether raw is a recognized activity mode string.
func ValidMode(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "off", "none", "disabled", "full", "eco", "quiet", "throttle", "pause", "auto_pause", "autopause":
		return true
	default:
		return false
	}
}

// NextMode cycles ModeEco -> ModePause -> ModeOff -> ModeEco (used by TUI key [e]).
func NextMode(m Mode) Mode {
	switch m {
	case ModeEco:
		return ModePause
	case ModePause:
		return ModeOff
	default:
		return ModeEco
	}
}

// Status describes the current user-activity monitor state.
type Status struct {
	Supported   bool   `json:"supported"`
	Mode        Mode   `json:"mode"`
	IdleMinutes int    `json:"idleMinutes"`
	UserActive  bool   `json:"userActive"`
	IdleSeconds int    `json:"idleSeconds"`
	Effective   string `json:"effective"` // "full", "eco_throttled", "auto_paused"
}

// Monitor polls desktop idle time and triggers state updates when user activity
// crosses the configured idle threshold or when Mode/IdleMinutes are changed live.
type Monitor struct {
	mu          sync.RWMutex
	mode        Mode
	idleMinutes int
	userActive  bool
	lastIdle    time.Duration
	supported   bool
	idleProbe   func() (time.Duration, bool)
	onChange    func(st Status)
}

// NewMonitor constructs an activity Monitor. Pass nil for idleProbe to use the OS detector.
func NewMonitor(mode Mode, idleMinutes int, onChange func(st Status), idleProbe func() (time.Duration, bool)) *Monitor {
	if idleMinutes <= 0 {
		idleMinutes = 3
	}
	if idleProbe == nil {
		idleProbe = IdleDuration
	}
	idle, ok := idleProbe()
	threshold := time.Duration(idleMinutes) * time.Minute
	active := ok && idle < threshold

	return &Monitor{
		mode:        NormalizeMode(string(mode)),
		idleMinutes: idleMinutes,
		userActive:  active,
		lastIdle:    idle,
		supported:   ok,
		idleProbe:   idleProbe,
		onChange:    onChange,
	}
}

// Start begins polling user activity in the background until ctx is cancelled.
func (m *Monitor) Start(ctx context.Context, pollInterval time.Duration) {
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	// Emit initial state immediately so the pipeline controller & UI start synced.
	if m.onChange != nil {
		m.onChange(m.Status())
	}

	go func() {
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.pollOnce()
			}
		}
	}()
}

func (m *Monitor) pollOnce() {
	idle, ok := m.idleProbe()

	m.mu.Lock()
	m.supported = ok
	m.lastIdle = idle
	threshold := time.Duration(m.idleMinutes) * time.Minute
	newActive := ok && idle < threshold && m.mode != ModeOff
	if m.mode == ModeOff {
		newActive = ok && idle < threshold
	}
	prevEff := m.effectiveLocked()
	m.userActive = newActive
	newEff := m.effectiveLocked()
	st := m.statusLocked()
	cb := m.onChange
	m.mu.Unlock()

	if prevEff != newEff && cb != nil {
		cb(st)
	}
}

// Configure updates mode and idleMinutes at runtime and fires onChange immediately.
func (m *Monitor) Configure(mode Mode, idleMinutes int) Status {
	idle, ok := m.idleProbe()

	m.mu.Lock()
	m.mode = NormalizeMode(string(mode))
	if idleMinutes > 0 {
		m.idleMinutes = idleMinutes
	}
	m.supported = ok
	m.lastIdle = idle
	threshold := time.Duration(m.idleMinutes) * time.Minute
	m.userActive = ok && idle < threshold
	st := m.statusLocked()
	cb := m.onChange
	m.mu.Unlock()

	if cb != nil {
		cb(st)
	}
	return st
}

// CycleMode advances to the next Mode (Eco -> Pause -> Off -> Eco) and returns the new Status.
func (m *Monitor) CycleMode() Status {
	m.mu.RLock()
	next := NextMode(m.mode)
	mins := m.idleMinutes
	m.mu.RUnlock()
	return m.Configure(next, mins)
}

// Status returns a snapshot of the current Monitor state.
func (m *Monitor) Status() Status {
	idle, ok := m.idleProbe()
	m.mu.Lock()
	m.supported = ok
	m.lastIdle = idle
	threshold := time.Duration(m.idleMinutes) * time.Minute
	m.userActive = ok && idle < threshold
	st := m.statusLocked()
	m.mu.Unlock()
	return st
}

func (m *Monitor) effectiveLocked() string {
	if !m.supported || !m.userActive || m.mode == ModeOff {
		return "full"
	}
	if m.mode == ModePause {
		return "auto_paused"
	}
	return "eco_throttled"
}

func (m *Monitor) statusLocked() Status {
	return Status{
		Supported:   m.supported,
		Mode:        m.mode,
		IdleMinutes: m.idleMinutes,
		UserActive:  m.userActive,
		IdleSeconds: int(m.lastIdle.Seconds()),
		Effective:   m.effectiveLocked(),
	}
}
