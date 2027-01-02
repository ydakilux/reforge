// Package fallback provides GPU-to-CPU fallback logic when a hardware encoder
// fails mid-conversion.
package fallback

import (
	"fmt"
	"sync"
	"time"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/i18n"

	"github.com/sirupsen/logrus"
)

// FallbackManager switches a run to the CPU encoder after a GPU encoding
// failure. The switch is automatic: the terminal UI owns the keyboard while
// files are converted, so a question on stdin could never be answered. The GPU
// is tested again from time to time: a driver that restarted works again.
type FallbackManager struct {
	logger *logrus.Logger

	// OnGPULost, if set, is called each time the run switches to the CPU.
	OnGPULost func()

	mu       sync.Mutex
	useCPU   bool
	failures int       // in a row, without a file encoded on the GPU in between
	retryAt  time.Time // when the GPU may be tested again
	testing  bool
}

// The time between two tests of a failed GPU doubles from the first to the
// second value.
const (
	firstRetry = time.Minute
	maxRetry   = 30 * time.Minute
)

var now = time.Now // replaced by tests

// NewFallbackManager creates a FallbackManager that reports switches to logger.
func NewFallbackManager(logger *logrus.Logger) *FallbackManager {
	return &FallbackManager{logger: logger}
}

// CPUOnly reports whether a GPU failure has switched the run to the
// CPU, in which case callers should use the CPU encoder directly.
func (fm *FallbackManager) CPUOnly() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.useCPU
}

// HandleGPUError reports whether the file should be retried on the CPU, which
// is the case when stderr describes a GPU-specific failure. The first such
// failure is logged and switches the run to the CPU until the GPU works again.
func (fm *FallbackManager) HandleGPUError(stderr string, enc encoder.Encoder, job fmt.Stringer) bool {
	isGPUError, msg := enc.ParseError(stderr)
	if !isGPUError {
		return false
	}

	fm.mu.Lock()
	switched := !fm.useCPU
	if switched {
		fm.logger.Warn(i18n.T("The graphics card stopped working during %s (%s). Nothing is lost: the processor continues, more slowly, and Reforge tries the card again by itself.", job, msg))
		fm.useCPU = true
		fm.postponeLocked()
	}
	fm.mu.Unlock()
	if switched && fm.OnGPULost != nil {
		fm.OnGPULost()
	}
	return true
}

func (fm *FallbackManager) postponeLocked() {
	wait := maxRetry
	if fm.failures < 5 {
		wait = firstRetry << fm.failures
	}
	fm.failures++
	fm.retryAt = now().Add(wait)
}

// BackToGPU reports whether a run that was switched to the CPU can use the GPU
// again. It calls test, which encodes something on the GPU, when enough time
// has passed. Other callers do not wait for a test that is going on.
func (fm *FallbackManager) BackToGPU(test func() error) bool {
	fm.mu.Lock()
	if !fm.useCPU || fm.testing || now().Before(fm.retryAt) {
		defer fm.mu.Unlock()
		return !fm.useCPU
	}
	fm.testing = true
	fm.mu.Unlock()

	err := test()

	fm.mu.Lock()
	defer fm.mu.Unlock()
	fm.testing = false
	if err != nil {
		fm.postponeLocked()
		fm.logger.Debugf("The GPU still does not work: %v", err)
		return false
	}
	fm.useCPU = false
	fm.logger.Info(i18n.T("The GPU works again — the next files use it"))
	return true
}

// GPUWorked records that a file was encoded on the GPU, so that a later failure
// is followed by an early test again.
func (fm *FallbackManager) GPUWorked() {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if !fm.useCPU {
		fm.failures = 0
	}
}
