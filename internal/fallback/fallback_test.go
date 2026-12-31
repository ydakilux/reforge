package fallback

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ydakilux/reforge/internal/encoder"

	"github.com/sirupsen/logrus"
)

type mockEncoder struct {
	isGPU bool
	msg   string
}

func (m *mockEncoder) Name() string                              { return "mock_encoder" }
func (m *mockEncoder) QualityArgs(preset string, w int) []string { return nil }
func (m *mockEncoder) DeviceArgs(gpuIndex int) []string          { return nil }
func (m *mockEncoder) IsAvailable(ffmpegPath string) bool        { return true }
func (m *mockEncoder) ParseError(stderr string) (bool, string) {
	return m.isGPU, m.msg
}

type mockJob struct {
	name string
}

func (j *mockJob) String() string { return j.name }

var _ encoder.Encoder = (*mockEncoder)(nil)

func newTestLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(&bytes.Buffer{})
	l.SetLevel(logrus.DebugLevel)
	return l
}

func TestHandleGPUErrorSwitchesToCPU(t *testing.T) {
	fm := NewFallbackManager(newTestLogger())
	if fm.CPUOnly() {
		t.Fatal("CPUOnly should start false")
	}
	enc := &mockEncoder{isGPU: true, msg: "OpenEncodeSessionEx failed"}
	if !fm.HandleGPUError("error: OpenEncodeSessionEx failed", enc, &mockJob{name: "a.mkv"}) {
		t.Error("expected a retry on the CPU after a GPU error")
	}
	if !fm.CPUOnly() {
		t.Error("CPUOnly should be true after a GPU failure")
	}
}

func TestHandleGPUErrorIgnoresOtherErrors(t *testing.T) {
	fm := NewFallbackManager(newTestLogger())
	enc := &mockEncoder{isGPU: false}
	if fm.HandleGPUError("some random ffmpeg error", enc, &mockJob{name: "file.avi"}) {
		t.Error("expected no CPU retry for an error unrelated to the GPU")
	}
	if fm.CPUOnly() {
		t.Error("an unrelated error must not switch the run to the CPU")
	}
}

// Parallel files that fail together all retry on the CPU, with one log line.
func TestHandleGPUErrorConcurrentFailuresLogOnce(t *testing.T) {
	var out bytes.Buffer
	logger := newTestLogger()
	logger.SetOutput(&out)
	fm := NewFallbackManager(logger)
	enc := &mockEncoder{isGPU: true, msg: "gpu failure"}
	var lost atomic.Int32
	fm.OnGPULost = func() { lost.Add(1) }

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			if !fm.HandleGPUError("x", enc, &mockJob{name: fmt.Sprintf("vid_%d.mp4", i)}) {
				t.Errorf("file %d: expected a retry on the CPU", i)
			}
		})
	}
	wg.Wait()
	if n := strings.Count(out.String(), "gpu failure"); n != 1 {
		t.Errorf("logged %d times, want once:\n%s", n, out.String())
	}
	if n := lost.Load(); n != 1 {
		t.Errorf("OnGPULost called %d times, want once", n)
	}
}
