package pipeline

import "sync"

// StopMode describes how the pipeline should stop.
type StopMode int

const (
	StopModeNone         StopMode = iota // not stopping
	StopModeAfterCurrent                 // finish in-flight jobs, skip queued ones
	StopModeNow                          // cancel everything immediately
)

// Controller is a thread-safe pause/resume/stop signal shared between the
// pipeline workers, the FFmpeg runner, and the TUI.
//
// Workers call [Controller.CheckPause] at the start of each job — this blocks
// while the controller is paused and returns false when the pipeline should
// stop entirely.
//
// FFmpeg callers register a [SuspendFunc] via [Controller.SetSuspendFunc] so
// the running FFmpeg process is also suspended while paused.
type Controller struct {
	mu            sync.Mutex
	cond          *sync.Cond
	paused        bool // manual pause requested by user
	autoPaused    bool // automatic pause while PC is actively in use
	ecoThrottled  bool // cap active workers to 1 while PC is actively in use
	activeWorkers int
	stopped       bool
	mode          StopMode

	// suspendFns holds one suspend/resume function per active job.
	// The function receives true to suspend and false to resume.
	suspendFns   map[uint64]func(suspend bool)
	nextFnID     uint64
	skippedFiles map[int]bool // 1-based file numbers removed from the queue mid-run
}

// NewController returns a ready-to-use Controller.
func NewController() *Controller {
	c := &Controller{
		suspendFns:   make(map[uint64]func(suspend bool)),
		skippedFiles: make(map[int]bool),
	}
	c.cond = sync.NewCond(&c.mu)
	return c
}

// ── Worker API ────────────────────────────────────────────────────────────────

func (c *Controller) effectivelyPausedLocked() bool {
	return c.paused || c.autoPaused
}

// CheckPause is called by a pipeline worker before it starts a new job.
// It blocks while the controller is paused. It returns false when the worker
// should stop without processing any more jobs (StopNow or StopAfterCurrent).
func (c *Controller) CheckPause() (shouldContinue bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.effectivelyPausedLocked() && !c.stopped {
		c.cond.Wait()
	}
	return !c.stopped
}

// AcquireWorkerTurn waits while paused OR while Eco mode caps concurrency to 1
// active worker. Call ReleaseWorkerTurn once the job finishes.
func (c *Controller) AcquireWorkerTurn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for !c.stopped && (c.effectivelyPausedLocked() || (c.ecoThrottled && c.activeWorkers >= 1)) {
		c.cond.Wait()
	}
	if c.stopped {
		return false
	}
	c.activeWorkers++
	return true
}

// ReleaseWorkerTurn marks an in-flight worker slot free and wakes parked workers.
func (c *Controller) ReleaseWorkerTurn() {
	c.mu.Lock()
	if c.activeWorkers > 0 {
		c.activeWorkers--
	}
	c.cond.Broadcast()
	c.mu.Unlock()
}

// RegisterSuspendFn registers a suspend/resume callback for an active job and
// returns an ID to use when unregistering. The callback is called with true
// immediately if the controller is currently paused.
func (c *Controller) RegisterSuspendFn(fn func(suspend bool)) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextFnID
	c.nextFnID++
	c.suspendFns[id] = fn
	if c.effectivelyPausedLocked() {
		fn(true) // immediately suspend the new process
	}
	return id
}

// UnregisterSuspendFn removes the suspend callback for the given ID.
func (c *Controller) UnregisterSuspendFn(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.suspendFns, id)
}

// ── UI API ────────────────────────────────────────────────────────────────────

// Pause suspends all workers and running FFmpeg processes (manual user pause).
// No-op if already manually paused or stopped.
func (c *Controller) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped || c.paused {
		return
	}
	wasEffective := c.effectivelyPausedLocked()
	c.paused = true
	if !wasEffective {
		for _, fn := range c.suspendFns {
			fn(true)
		}
	}
}

// Resume clears manual pause (and any active auto-pause override for the moment)
// and un-suspends workers and FFmpeg processes.
func (c *Controller) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.paused && !c.autoPaused {
		return
	}
	c.paused = false
	c.autoPaused = false
	for _, fn := range c.suspendFns {
		fn(false)
	}
	c.cond.Broadcast()
}

// SetAutoPaused sets or clears automatic user-activity pause without altering
// an explicit manual pause set via [Controller.Pause].
func (c *Controller) SetAutoPaused(auto bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped || c.autoPaused == auto {
		return
	}
	wasEffective := c.effectivelyPausedLocked()
	c.autoPaused = auto
	nowEffective := c.effectivelyPausedLocked()
	if !wasEffective && nowEffective {
		for _, fn := range c.suspendFns {
			fn(true)
		}
	} else if wasEffective && !nowEffective {
		for _, fn := range c.suspendFns {
			fn(false)
		}
		c.cond.Broadcast()
	}
}

// SetEcoThrottled enables or disables the single-worker concurrency cap used
// while someone is actively using the PC in Eco mode.
func (c *Controller) SetEcoThrottled(eco bool) {
	c.mu.Lock()
	changed := c.ecoThrottled != eco
	c.ecoThrottled = eco
	if changed && !eco {
		c.cond.Broadcast()
	}
	c.mu.Unlock()
}

// StopNow cancels everything. Workers that are currently blocked in
// CheckPause will unblock and return false. In-flight FFmpeg processes
// will be killed by the pipeline's context cancellation (handled externally).
func (c *Controller) StopNow() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
	c.resumeSuspendedLocked()
	c.mode = StopModeNow
	c.cond.Broadcast()
}

// StopAfterCurrent signals that no new jobs should be started but in-flight
// jobs should finish. Workers check IsStopped() after each job.
func (c *Controller) StopAfterCurrent() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
	c.resumeSuspendedLocked()
	c.mode = StopModeAfterCurrent
	c.cond.Broadcast()
}

// resumeSuspendedLocked clears the paused flag and un-suspends every running
// FFmpeg process. Without this, stopping while paused would leave in-flight
// processes suspended forever (Resume is a no-op once paused is false), so
// "finish current jobs" would never complete. Caller must hold c.mu.
func (c *Controller) resumeSuspendedLocked() {
	if !c.effectivelyPausedLocked() {
		return
	}
	c.paused = false
	c.autoPaused = false
	for _, fn := range c.suspendFns {
		fn(false)
	}
}

// ── State queries ─────────────────────────────────────────────────────────────

// IsPaused reports whether the controller is currently paused (manually or auto-paused).
func (c *Controller) IsPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.effectivelyPausedLocked()
}

// IsManualPaused reports whether the user manually paused processing.
func (c *Controller) IsManualPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

// IsAutoPaused reports whether processing is currently auto-paused due to PC activity.
func (c *Controller) IsAutoPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.autoPaused && !c.paused
}

// IsEcoThrottled reports whether Eco concurrency throttling is currently active.
func (c *Controller) IsEcoThrottled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ecoThrottled
}

// Mode returns the current stop mode.
func (c *Controller) Mode() StopMode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

// SkipFiles marks one or more 1-based file numbers as removed from the active
// queue so neither the discovery producer nor pipeline workers process them.
func (c *Controller) SkipFiles(fileNums []int) {
	c.mu.Lock()
	if c.skippedFiles == nil {
		c.skippedFiles = make(map[int]bool)
	}
	for _, n := range fileNums {
		if n > 0 {
			c.skippedFiles[n] = true
		}
	}
	c.mu.Unlock()
}

// IsFileSkipped reports whether fileNum (1-based) was removed from the queue.
func (c *Controller) IsFileSkipped(fileNum int) bool {
	if fileNum <= 0 {
		return false
	}
	c.mu.Lock()
	skipped := c.skippedFiles[fileNum]
	c.mu.Unlock()
	return skipped
}
