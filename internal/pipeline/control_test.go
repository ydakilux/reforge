package pipeline

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ── Initial state ─────────────────────────────────────────────────────────────

func TestNewController(t *testing.T) {
	c := NewController()
	if c.IsPaused() {
		t.Error("new controller should not be paused")
	}
	if c.Mode() != StopModeNone {
		t.Errorf("new controller mode = %v, want StopModeNone", c.Mode())
	}
}

// ── Pause / Resume ────────────────────────────────────────────────────────────

func TestPauseResume(t *testing.T) {
	c := NewController()
	c.Pause()
	if !c.IsPaused() {
		t.Error("after Pause: IsPaused should be true")
	}
	if c.Mode() != StopModeNone {
		t.Errorf("Pause should not change Mode; got %v", c.Mode())
	}
	c.Resume()
	if c.IsPaused() {
		t.Error("after Resume: IsPaused should be false")
	}
}

func TestPauseIdempotent(t *testing.T) {
	c := NewController()
	var calls int
	c.RegisterSuspendFn(func(suspend bool) {
		if suspend {
			calls++
		}
	})
	c.Pause()
	c.Pause() // second Pause should be no-op
	if !c.IsPaused() {
		t.Error("should still be paused")
	}
	if calls != 1 {
		t.Errorf("suspend fn called %d times for double Pause, want 1", calls)
	}
}

func TestResumeIdempotent(t *testing.T) {
	c := NewController()
	// Resume on un-paused controller should not panic
	c.Resume()
	if c.IsPaused() {
		t.Error("IsPaused should be false after Resume on un-paused")
	}
}

// ── StopNow / StopAfterCurrent ────────────────────────────────────────────────

func TestStopNow(t *testing.T) {
	c := NewController()
	c.StopNow()
	if c.Mode() != StopModeNow {
		t.Errorf("after StopNow: Mode=%v, want StopModeNow", c.Mode())
	}
	if c.IsPaused() {
		t.Error("StopNow should clear paused")
	}
}

func TestStopNowIdempotent(t *testing.T) {
	c := NewController()
	c.StopNow()
	c.StopNow() // second call should not panic
	if c.Mode() != StopModeNow {
		t.Errorf("Mode should still be StopModeNow, got %v", c.Mode())
	}
}

func TestStopAfterCurrent(t *testing.T) {
	c := NewController()
	c.StopAfterCurrent()
	if c.Mode() != StopModeAfterCurrent {
		t.Errorf("after StopAfterCurrent: Mode=%v, want StopModeAfterCurrent", c.Mode())
	}
	if c.IsPaused() {
		t.Error("StopAfterCurrent should clear paused")
	}
}

func TestPauseNoOpAfterStop(t *testing.T) {
	c := NewController()
	c.StopNow()
	c.Pause() // should be no-op since stopped
	if c.IsPaused() {
		t.Error("Pause after Stop should be no-op; IsPaused should remain false")
	}
}

// ── SuspendFn ─────────────────────────────────────────────────────────────────

func TestRegisterSuspendFnCalledOnPause(t *testing.T) {
	c := NewController()
	var got []bool
	c.RegisterSuspendFn(func(suspend bool) { got = append(got, suspend) })
	c.Pause()
	if len(got) != 1 || !got[0] {
		t.Errorf("suspend fn should be called with true on Pause; got %v", got)
	}
}

func TestRegisterSuspendFnCalledOnResume(t *testing.T) {
	c := NewController()
	var got []bool
	c.RegisterSuspendFn(func(suspend bool) { got = append(got, suspend) })
	c.Pause()
	c.Resume()
	if len(got) != 2 || got[1] != false {
		t.Errorf("suspend fn should be called with false on Resume; got %v", got)
	}
}

func TestRegisterSuspendFnImmediateIfPaused(t *testing.T) {
	c := NewController()
	c.Pause()
	var got []bool
	c.RegisterSuspendFn(func(suspend bool) { got = append(got, suspend) })
	// Should have been called immediately with true
	if len(got) != 1 || !got[0] {
		t.Errorf("fn should be called immediately with true when already paused; got %v", got)
	}
}

func TestUnregisterSuspendFn(t *testing.T) {
	c := NewController()
	var calls int
	id := c.RegisterSuspendFn(func(suspend bool) { calls++ })
	c.Pause()
	c.UnregisterSuspendFn(id)
	c.Resume() // should NOT call the fn since it was unregistered
	if calls != 1 {
		t.Errorf("fn should be called exactly once (for Pause), got %d", calls)
	}
}

func TestRegisterMultipleSuspendFns(t *testing.T) {
	c := NewController()
	var mu sync.Mutex
	pauseCalls := 0
	resumeCalls := 0
	for i := 0; i < 3; i++ {
		c.RegisterSuspendFn(func(suspend bool) {
			mu.Lock()
			defer mu.Unlock()
			if suspend {
				pauseCalls++
			} else {
				resumeCalls++
			}
		})
	}
	c.Pause()
	c.Resume()
	mu.Lock()
	defer mu.Unlock()
	if pauseCalls != 3 {
		t.Errorf("pauseCalls=%d, want 3", pauseCalls)
	}
	if resumeCalls != 3 {
		t.Errorf("resumeCalls=%d, want 3", resumeCalls)
	}
}

// ── AcquireWorkerTurn (blocking) ─────────────────────────────────────────────────────

func TestAcquireWorkerTurnReturnsTrueWhenNotPaused(t *testing.T) {
	c := NewController()
	done := make(chan bool, 1)
	go func() { done <- c.AcquireWorkerTurn() }()
	select {
	case result := <-done:
		if !result {
			t.Error("AcquireWorkerTurn should return true when not paused or stopped")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("AcquireWorkerTurn blocked unexpectedly on non-paused controller")
	}
}

func TestAcquireWorkerTurnReturnsFalseAfterStopAfterCurrent(t *testing.T) {
	c := NewController()
	c.StopAfterCurrent()
	done := make(chan bool, 1)
	go func() { done <- c.AcquireWorkerTurn() }()
	select {
	case result := <-done:
		if result {
			t.Error("AcquireWorkerTurn should return false after StopAfterCurrent")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("AcquireWorkerTurn blocked after StopAfterCurrent")
	}
}

func TestAcquireWorkerTurnReturnsFalseAfterStopNow(t *testing.T) {
	c := NewController()
	c.StopNow()
	done := make(chan bool, 1)
	go func() { done <- c.AcquireWorkerTurn() }()
	select {
	case result := <-done:
		if result {
			t.Error("AcquireWorkerTurn should return false after StopNow")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("AcquireWorkerTurn blocked after StopNow")
	}
}

func TestAcquireWorkerTurnBlocksWhilePaused(t *testing.T) {
	c := NewController()
	c.Pause()

	started := make(chan struct{})
	done := make(chan bool, 1)
	go func() {
		close(started)
		done <- c.AcquireWorkerTurn()
	}()

	<-started
	// Give goroutine time to block inside AcquireWorkerTurn
	time.Sleep(60 * time.Millisecond)

	select {
	case <-done:
		t.Fatal("AcquireWorkerTurn should still be blocking while paused")
	default:
		// Good — still blocked
	}

	c.Resume()
	select {
	case result := <-done:
		if !result {
			t.Error("AcquireWorkerTurn should return true after Resume")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AcquireWorkerTurn did not unblock after Resume")
	}
}

func TestAcquireWorkerTurnUnblocksOnStopNow(t *testing.T) {
	c := NewController()
	c.Pause()

	started := make(chan struct{})
	done := make(chan bool, 1)
	go func() {
		close(started)
		done <- c.AcquireWorkerTurn()
	}()

	<-started
	time.Sleep(60 * time.Millisecond)

	c.StopNow()
	select {
	case result := <-done:
		if result {
			t.Error("AcquireWorkerTurn should return false after StopNow unblocks it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AcquireWorkerTurn did not unblock after StopNow")
	}
}

// ── Concurrency / race detector ───────────────────────────────────────────────

func TestConcurrentPauseResume(t *testing.T) {
	c := NewController()
	var wg sync.WaitGroup
	const goroutines = 10
	const iters = 50

	stopFlag := atomic.Bool{}

	// Separate goroutine calling AcquireWorkerTurn in a loop
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stopFlag.Load() {
			// non-blocking: only call AcquireWorkerTurn if not stopped
			c.mu.Lock()
			paused := c.paused
			stopped := c.stopped
			c.mu.Unlock()
			if paused && !stopped {
				if c.AcquireWorkerTurn() {
					c.ReleaseWorkerTurn()
				}
			}
			time.Sleep(time.Microsecond)
		}
	}()

	// Goroutines doing Pause/Resume
	var opWg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		opWg.Add(1)
		go func() {
			defer opWg.Done()
			for j := 0; j < iters; j++ {
				c.Pause()
				c.Resume()
			}
		}()
	}
	opWg.Wait()

	stopFlag.Store(true)
	// Ensure AcquireWorkerTurn goroutine is not blocked
	c.StopNow()
	wg.Wait()
}

func TestConcurrentRegisterUnregister(t *testing.T) {
	c := NewController()
	var wg sync.WaitGroup
	const n = 20

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := c.RegisterSuspendFn(func(bool) {})
			c.Pause()
			c.UnregisterSuspendFn(id)
			c.Resume()
		}()
	}
	wg.Wait()
}

// ── Benchmark ─────────────────────────────────────────────────────────────────

func BenchmarkAcquireWorkerTurnUncontested(b *testing.B) {
	c := NewController()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.AcquireWorkerTurn()
			c.ReleaseWorkerTurn()
		}
	})
}

// Stopping while paused must resume suspended FFmpeg processes, otherwise
// "finish current jobs" can never complete.
func TestStopWhilePausedResumesSuspendedProcesses(t *testing.T) {
	for name, stop := range map[string]func(*Controller){
		"StopAfterCurrent": (*Controller).StopAfterCurrent,
		"StopNow":          (*Controller).StopNow,
	} {
		t.Run(name, func(t *testing.T) {
			c := NewController()
			suspended := false
			c.RegisterSuspendFn(func(s bool) { suspended = s })
			c.Pause()
			if !suspended {
				t.Fatal("precondition: process should be suspended after Pause")
			}
			stop(c)
			if suspended {
				t.Error("process still suspended after stop")
			}
			if c.IsPaused() {
				t.Error("controller still paused after stop")
			}
		})
	}
}

func TestAutoPausePreservesManualPause(t *testing.T) {
	c := NewController()
	var events []bool
	c.RegisterSuspendFn(func(s bool) { events = append(events, s) })

	// 1. Auto-pause suspends active processes.
	c.SetAutoPaused(true)
	if !c.IsPaused() || !c.autoPaused || c.paused {
		t.Fatalf("unexpected state after SetAutoPaused(true): paused=%v auto=%v manual=%v",
			c.IsPaused(), c.autoPaused, c.paused)
	}
	if len(events) != 1 || !events[0] {
		t.Fatalf("expected suspend(true), got %v", events)
	}

	// 2. Manual pause while already auto-paused must keep manual pause sticky when PC goes idle.
	c.Pause()
	if !c.paused {
		t.Fatal("expected a manual pause after Pause()")
	}
	c.SetAutoPaused(false)
	if !c.IsPaused() || !c.paused {
		t.Fatal("clearing auto-pause must NOT clear an explicit manual Pause()")
	}
	if len(events) != 1 {
		t.Fatalf("expected no resume event while manual pause remains active, got %v", events)
	}

	// 3. Explicit Resume clears manual pause and unsuspends processes.
	c.Resume()
	if c.IsPaused() || c.paused || c.autoPaused {
		t.Fatal("expected controller fully resumed after Resume()")
	}
	if len(events) != 2 || events[1] != false {
		t.Fatalf("expected suspend(false) on Resume(), got %v", events)
	}
}

func TestEcoThrottledCapsWorkersToOne(t *testing.T) {
	c := NewController()
	c.SetEcoThrottled(true)
	if !c.ecoThrottled {
		t.Fatal("expected Eco throttling")
	}

	// First worker acquires immediately.
	if !c.AcquireWorkerTurn() {
		t.Fatal("first worker should acquire turn")
	}

	// Second worker must block while Eco mode is active and 1 worker is in flight.
	secondAcquired := make(chan bool, 1)
	go func() {
		secondAcquired <- c.AcquireWorkerTurn()
	}()

	select {
	case <-secondAcquired:
		t.Fatal("second worker should be parked while Eco mode caps concurrency to 1")
	case <-time.After(60 * time.Millisecond):
	}

	// Disabling Eco mode immediately unblocks the parked worker even while worker 1 runs.
	c.SetEcoThrottled(false)
	select {
	case ok := <-secondAcquired:
		if !ok {
			t.Fatal("second worker AcquireWorkerTurn returned false")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("second worker did not unblock when Eco mode was disabled")
	}

	c.ReleaseWorkerTurn()
	c.ReleaseWorkerTurn()
}
