package converter

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/pipeline"
)

// fakeDrive makes the drives of env report the free bytes in the result.
func fakeDrive(t *testing.T, env *procEnv, free int64) *atomic.Int64 {
	t.Helper()
	old := spacePoll
	spacePoll = 5 * time.Millisecond
	t.Cleanup(func() { spacePoll = old })
	left := &atomic.Int64{}
	left.Store(free)
	env.c.space.free = func(string) (uint64, uint64, bool) { return uint64(left.Load()), 1 << 40, true }
	return left
}

func process(env *procEnv, names ...string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, name := range names {
			env.c.Process(context.Background(), env.job(name, hashA), false)
		}
	}()
	return done
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the job did not end")
	}
}

func TestFullDriveWaitsBeforeTheEncode(t *testing.T) {
	env := newProcEnv(t, "libx265", fakeGPUFails) // the CPU encoder works
	left := fakeDrive(t, env, spaceMargin)
	calls := &atomic.Int64{}
	env.c.OnDriveFull = func() { calls.Add(1) }

	done := process(env, "a.mkv")
	time.Sleep(100 * time.Millisecond)
	if got := env.invocations(t); len(got) != 0 {
		t.Fatalf("FFmpeg ran on a full drive: %v", got)
	}
	left.Store(1 << 30)
	waitDone(t, done)
	if rec := env.record(t, hashA); rec == nil || rec.Output == "" {
		t.Errorf("record = %+v, want a converted file", rec)
	}
	if calls.Load() != 1 {
		t.Errorf("OnDriveFull ran %d times, want once", calls.Load())
	}
	if env.c.space.waiting != 0 || env.c.space.reserved[env.driveRoot] != 0 {
		t.Errorf("space guard not back to zero: %+v", &env.c.space)
	}
}

// A drive that fills up during the encode is not a failure of the file or GPU.
func TestDriveFullDuringEncodeTriesAgain(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeDiskFull)
	left := fakeDrive(t, env, spaceMargin+700) // enough for half of the 1000 bytes

	done := process(env, "a.mkv")
	waitForFile(t, env.marker)
	time.Sleep(100 * time.Millisecond)
	if got := encodes(env.invocations(t)); len(got) != 1 {
		t.Fatalf("%d encodes before there is room, want 1", len(got))
	}
	left.Store(1 << 30)
	waitDone(t, done)

	if rec := env.record(t, hashA); rec == nil || rec.Output == "" || rec.Error != "" {
		t.Errorf("record = %+v, want a converted file", rec)
	}
	if env.c.FallbackManager.CPUOnly() || env.errored() != 0 {
		t.Error("a full drive must not count as a GPU failure or an error")
	}
	if got := encodes(env.invocations(t)); len(got) != 2 {
		t.Errorf("%d encodes, want 2", len(got))
	}
}

func TestStopWhileTheDriveIsFull(t *testing.T) {
	for _, mode := range []string{fakeGPUFails, fakeDiskFull} { // before and during the encode
		t.Run(mode, func(t *testing.T) {
			env := newProcEnv(t, "libx265", mode)
			free := int64(0)
			if mode == fakeDiskFull {
				free = spaceMargin + 700
			}
			fakeDrive(t, env, free)
			env.c.Ctrl = pipeline.NewController()
			done := process(env, "a.mkv")
			if mode == fakeDiskFull {
				waitForFile(t, env.marker)
			}
			env.c.Ctrl.StopAfterCurrent()
			waitDone(t, done)
			if rec := env.record(t, hashA); rec != nil || env.errored() != 0 {
				t.Errorf("a stopped job left a record %+v or an error", rec)
			}
			if left := env.leftoverTemp(t); len(left) != 0 {
				t.Errorf("temp files left behind: %v", left)
			}
		})
	}
}

// Two files that fit only one after the other must not fill the drive together.
func TestParallelJobsShareTheSpace(t *testing.T) {
	g := &spaceGuard{free: func(string) (uint64, uint64, bool) { return spaceMargin + 1000, 0, true }}
	paths := []string{"D"}
	if ok, _, _ := g.take(paths, 600); !ok {
		t.Fatal("the first job fits")
	}
	if ok, full, _ := g.take(paths, 600); ok || full {
		t.Errorf("ok = %v, full = %v; the second job should wait for the first, not for a person", ok, full)
	}
	g.giveBack("D", 600)
	if ok, _, _ := g.take(paths, 600); !ok {
		t.Error("the second job fits after the first")
	}
}
