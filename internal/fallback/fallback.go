// Package fallback provides GPU-to-CPU fallback logic when a hardware encoder
// fails mid-conversion.
package fallback

import (
	"fmt"
	"sync"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/i18n"

	"github.com/sirupsen/logrus"
)

// FallbackManager switches a run to the CPU encoder after a GPU encoding
// failure. The switch is automatic: the terminal UI owns the keyboard while
// files are converted, so a question on stdin could never be answered.
type FallbackManager struct {
	logger *logrus.Logger

	// OnGPULost, if set, is called each time the run switches to the CPU.
	OnGPULost func()

	// mu guards useCPU: the first GPU failure settles the question for the
	// whole run, so later files do not retry the GPU.
	mu     sync.Mutex
	useCPU bool
}

// NewFallbackManager creates a FallbackManager that reports switches to logger.
func NewFallbackManager(logger *logrus.Logger) *FallbackManager {
	return &FallbackManager{logger: logger}
}

// CPUOnly reports whether a GPU failure has already switched the run to the
// CPU, in which case callers should use the CPU encoder directly.
func (fm *FallbackManager) CPUOnly() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.useCPU
}

// HandleGPUError reports whether the file should be retried on the CPU, which
// is the case when stderr describes a GPU-specific failure. The first such
// failure is logged and switches the rest of the run to the CPU.
func (fm *FallbackManager) HandleGPUError(stderr string, enc encoder.Encoder, job fmt.Stringer) bool {
	isGPUError, msg := enc.ParseError(stderr)
	if !isGPUError {
		return false
	}

	fm.mu.Lock()
	switched := !fm.useCPU
	if switched {
		fm.logger.Warn(i18n.T("GPU encoding failed for %s: %s — using the CPU for the rest of this run", job, msg))
		fm.useCPU = true
	}
	fm.mu.Unlock()
	if switched && fm.OnGPULost != nil {
		fm.OnGPULost()
	}
	return true
}
