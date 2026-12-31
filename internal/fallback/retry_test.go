package fallback

import (
	"errors"
	"testing"
	"time"
)

func TestBackToGPUWaitsLongerAfterEachFailure(t *testing.T) {
	clock := time.Now()
	now = func() time.Time { return clock }
	t.Cleanup(func() { now = time.Now })

	fm := NewFallbackManager(newTestLogger())
	enc := &mockEncoder{isGPU: true, msg: "gone"}
	tests := 0
	works := false
	test := func() error {
		tests++
		if works {
			return nil
		}
		return errors.New("still gone")
	}

	if !fm.BackToGPU(test) || tests != 0 {
		t.Fatal("a run on the GPU must stay there without a test")
	}
	fm.HandleGPUError("x", enc, &mockJob{name: "a"})
	fm.HandleGPUError("x", enc, &mockJob{name: "b"}) // a parallel job, same failure

	for i, wait := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
		clock = clock.Add(wait*time.Minute - time.Second)
		if fm.BackToGPU(test) || tests != i {
			t.Fatalf("test %d came before %d minutes", i+1, wait)
		}
		clock = clock.Add(time.Second)
		if fm.BackToGPU(test) || tests != i+1 {
			t.Fatalf("no test %d after %d minutes", i+1, wait)
		}
	}

	works = true
	clock = clock.Add(maxRetry)
	if !fm.BackToGPU(test) || fm.CPUOnly() {
		t.Fatal("the run should be back on the GPU")
	}
	// Without a successful encode the next wait stays long; after one it is short.
	fm.HandleGPUError("x", enc, &mockJob{name: "c"})
	if got := fm.retryAt.Sub(clock); got != maxRetry {
		t.Errorf("wait = %v, want %v", got, maxRetry)
	}
	clock = clock.Add(maxRetry)
	fm.BackToGPU(test)
	fm.GPUWorked()
	fm.HandleGPUError("x", enc, &mockJob{name: "d"})
	if got := fm.retryAt.Sub(clock); got != firstRetry {
		t.Errorf("wait = %v, want %v", got, firstRetry)
	}
}
