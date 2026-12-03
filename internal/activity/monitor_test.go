package activity

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitor_TransitionsAndLiveConfigure(t *testing.T) {
	var fakeIdleNs atomic.Int64
	fakeIdleNs.Store(int64(5 * time.Second)) // user active (< 3 min)

	probe := func() (time.Duration, bool) {
		return time.Duration(fakeIdleNs.Load()), true
	}

	changes := make(chan Status, 8)
	mon := NewMonitor(ModeEco, 3, func(st Status) {
		changes <- st
	}, probe)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mon.Start(ctx, 25*time.Millisecond)

	// 1. Initial emission: user active in ModeEco -> "eco_throttled"
	st1 := <-changes
	if st1.Effective != "eco_throttled" || !st1.UserActive {
		t.Fatalf("initial status = %+v, want eco_throttled & UserActive=true", st1)
	}

	// 2. Simulate 4 minutes of inactivity -> transitions to "full"
	fakeIdleNs.Store(int64(4 * time.Minute))
	select {
	case st2 := <-changes:
		if st2.Effective != "full" || st2.UserActive {
			t.Fatalf("idle status = %+v, want full & UserActive=false", st2)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for idle transition")
	}

	// 3. Simulate mouse movement + live switch to ModePause -> "auto_paused"
	fakeIdleNs.Store(int64(1 * time.Second))
	st3 := mon.Configure(ModePause, 2)
	if st3.Effective != "auto_paused" || st3.IdleMinutes != 2 {
		t.Fatalf("ModePause status = %+v, want auto_paused & IdleMinutes=2", st3)
	}

	// 4. Switch to ModeOff while user is active -> "full"
	st4 := mon.Configure(ModeOff, 2)
	if st4.Effective != "full" {
		t.Fatalf("ModeOff status = %+v, want full", st4)
	}
}
