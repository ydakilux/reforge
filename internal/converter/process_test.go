package converter

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/fallback"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
)

// ── harness ──────────────────────────────────────────────────────────────────

type procEnv struct {
	c         *Converter
	store     *database.SQLiteStore
	driveRoot string // also the output root, so every artefact stays in a temp dir
	srcDir    string
	marker    string // created by the fake ffmpeg once it is running
	log       string // one line appended per fake ffmpeg invocation
}

// The modes select what the test binary does when it runs as FFmpeg.
const (
	fakeEnv    = "REFORGE_FAKE_FFMPEG"
	fakeMarker = "REFORGE_FAKE_MARKER"
	fakeLog    = "REFORGE_FAKE_LOG"

	fakeHang     = "hang"      // starts writing, then never ends
	fakeFail     = "fail"      // exits with code 3
	fakeGPUHang  = "gpu-hang"  // reports a GPU error, then never ends
	fakeGPUFails = "gpu-fails" // fails with NVENC, works with other encoders
	fakeMinSize  = "min-size"  // NVENC refuses pictures of 100x100
	fakeDiskFull = "disk-full" // the first encode fills the drive
	fakeCropped  = "cropped"   // the picture is too large when frames stay on the GPU
)

// TestMain lets the test binary act as FFmpeg, which works on every system.
func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		os.Exit(runFakeFFmpeg(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runFakeFFmpeg(mode string, args []string) int {
	line := strings.Join(args, " ")
	if len(args) == 0 || strings.Contains(line, "-h full") {
		return 0
	}
	output := args[len(args)-1]
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(99)
		}
	}
	log, err := os.OpenFile(os.Getenv(fakeLog), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 99
	}
	fmt.Fprintln(log, line)
	log.Close()

	if strings.Contains(line, "-show_streams") { // called as FFprobe
		width := 1920
		if data, err := os.ReadFile(output); err == nil && string(data) == "cuda" {
			width = 1936
		}
		fmt.Printf(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":%d,"height":1080}]}`, width)
		return 0
	}

	switch mode {
	case fakeCropped:
		if strings.Contains(line, "-hwaccel cuda") {
			write(output, "cuda")
		} else {
			write(output, "auto")
		}
	case fakeDiskFull:
		if _, err := os.Stat(os.Getenv(fakeMarker)); err != nil && output != "-" {
			write(output, "partial")
			write(os.Getenv(fakeMarker), "full")
			// The second line looks like an error of an AMD card.
			fmt.Fprintln(os.Stderr, "av_interleaved_write_frame(): No space left on device\n[hevc_amf] Error writing")
			return 1
		}
		if output != "-" {
			write(output, "smalldata")
		}
	case fakeFail:
		write(output, "partial")
		return 3
	case fakeHang, fakeGPUHang:
		if mode == fakeGPUHang {
			fmt.Fprintln(os.Stderr, "OpenEncodeSessionEx failed")
		} else {
			write(output, "partial")
		}
		write(os.Getenv(fakeMarker), "started")
		time.Sleep(30 * time.Second)
	case fakeMinSize:
		// The size shows in the trial encode; the conversion itself reads small.mkv.
		if strings.Contains(line, "hevc_nvenc") && (strings.Contains(line, "s=100x100") || strings.Contains(line, "small.mkv")) {
			fmt.Fprintln(os.Stderr, "[hevc_nvenc @ 0x1] InitializeEncoder failed: invalid param (8): Frame Dimension less than the minimum supported value.")
			return 1
		}
		if output != "-" {
			write(output, "smalldata")
		}
	case fakeGPUFails:
		if strings.Contains(line, "hevc_nvenc") {
			fmt.Fprintln(os.Stderr, "[hevc_nvenc @ 0x1] EncodePicture failed!: device not exist (4)")
			return 1
		}
		write(output, "smalldata")
	}
	return 0
}

// newProcEnv builds a Converter whose FFmpeg is this test binary in fakeMode.
func newProcEnv(t *testing.T, encoderName, fakeMode string) *procEnv {
	t.Helper()
	root := t.TempDir()
	env := &procEnv{
		driveRoot: filepath.Join(root, "drive"),
		srcDir:    filepath.Join(root, "src"),
		marker:    filepath.Join(root, "started"),
		log:       filepath.Join(root, "invocations.log"),
	}
	for _, d := range []string{env.driveRoot, env.srcDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, fakeMode)
	t.Setenv(fakeMarker, env.marker)
	t.Setenv(fakeLog, env.log)

	log := logrus.New()
	log.SetOutput(io.Discard)

	reg := encoder.NewRegistry()
	reg.Register(encoder.NewLibx265Encoder())
	reg.Register(encoder.NewNvencEncoder())
	sel, ok := reg.Get(encoderName)
	if !ok {
		t.Fatalf("unknown encoder %q", encoderName)
	}

	store, err := database.NewSQLiteStore(filepath.Join(root, "c.db"), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	env.store = store

	env.c = &Converter{
		Config:          &types.Config{FFmpegPath: self, VideoEncoder: encoderName, QualityPreset: "balanced"},
		ExecDir:         root,
		SelectedEncoder: sel,
		EncoderRegistry: reg,
		FallbackManager: fallback.NewFallbackManager(log),
		DB:              store,
		UI:              tui.NewPlain(io.Discard),
		Stats:           &types.Stats{TouchedDrives: map[string]bool{}},
		Log:             log,
	}
	return env
}

func (e *procEnv) job(name, hash string) types.Job {
	return types.Job{
		FilePath: filepath.Join(e.srcDir, name), BaseDir: e.srcDir, DriveRoot: e.driveRoot,
		FileHash: hash, OriginalSize: 1000, FileNumber: 1, TotalFiles: 1, Width: 1920, Height: 1080,
	}
}

func (e *procEnv) errored() int {
	e.c.Stats.Mu.Lock()
	defer e.c.Stats.Mu.Unlock()
	return e.c.Stats.FilesErrored
}

func (e *procEnv) record(t *testing.T, hash string) *types.Record {
	t.Helper()
	rec, err := e.store.GetRecord(context.Background(), e.driveRoot, hash)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func (e *procEnv) invocations(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(e.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// leftoverTemp lists any __tmp__ files still present under the output root.
func (e *procEnv) leftoverTemp(t *testing.T) []string {
	t.Helper()
	var found []string
	filepath.Walk(e.driveRoot, func(p string, info os.FileInfo, err error) error { //nolint:errcheck
		if err == nil && !info.IsDir() && strings.HasPrefix(info.Name(), TempFilePrefix) {
			found = append(found, p)
		}
		return nil
	})
	return found
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

// runAndCancel starts Process, waits until the fake ffmpeg is running, cancels
// the context and requires Process to return promptly.
func (e *procEnv) runAndCancel(t *testing.T, job types.Job) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		e.c.Process(ctx, job, false)
		close(done)
	}()
	waitForFile(t, e.marker)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Process did not return after cancellation")
	}
}

const hashA = "aaaaaaaa11111111"
const hashB = "bbbbbbbb22222222"

// ── cancellation ─────────────────────────────────────────────────────────────

// A user-requested stop kills FFmpeg; that is not a conversion failure.
func TestProcess_CancelIsNotAnError(t *testing.T) {
	env := newProcEnv(t, "libx265", fakeHang)

	env.runAndCancel(t, env.job("a.mkv", hashA))

	if n := env.errored(); n != 0 {
		t.Errorf("FilesErrored = %d, want 0 for a cancelled job", n)
	}
	if rec := env.record(t, hashA); rec != nil {
		t.Errorf("a record was written for a cancelled job: %+v", rec)
	}
	if left := env.leftoverTemp(t); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
	env.c.Stats.Mu.Lock()
	processed := env.c.Stats.FilesProcessed
	env.c.Stats.Mu.Unlock()
	if processed != 0 {
		t.Errorf("FilesProcessed = %d, want 0", processed)
	}
}

// Control: a genuine FFmpeg failure is still recorded and counted.
func TestProcess_RealFailureStillRecorded(t *testing.T) {
	env := newProcEnv(t, "libx265", fakeFail)

	env.c.Process(context.Background(), env.job("a.mkv", hashA), false)

	if n := env.errored(); n != 1 {
		t.Errorf("FilesErrored = %d, want 1", n)
	}
	rec := env.record(t, hashA)
	if rec == nil || rec.Error != "rc_3" {
		t.Fatalf("record = %+v, want error rc_3", rec)
	}
	if left := env.leftoverTemp(t); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

// Cancelling while FFmpeg is reporting a GPU error must NOT trigger the
// GPU->CPU fallback (no second encode, no sticky CPU decision).
func TestProcess_CancelDoesNotTriggerGPUFallback(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeGPUHang)

	env.runAndCancel(t, env.job("a.mkv", hashA))

	if got := env.invocations(t); len(got) != 1 {
		t.Errorf("ffmpeg ran %d times, want 1 (no CPU retry after cancel): %v", len(got), got)
	}
	if env.c.FallbackManager.CPUOnly() {
		t.Error("a cancelled job must not switch the run to CPU-only")
	}
	if n := env.errored(); n != 0 {
		t.Errorf("FilesErrored = %d, want 0", n)
	}
	if rec := env.record(t, hashA); rec != nil {
		t.Errorf("unexpected record for cancelled job: %+v", rec)
	}
}

// Control for the test above, and coverage of the sticky fallback: without a
// cancel the GPU error falls back to CPU once, and later files go straight to CPU.
func TestProcess_GPUFailureFallsBackOnceThenStaysOnCPU(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeGPUFails)

	env.c.Process(context.Background(), env.job("a.mkv", hashA), false)

	runs := encodes(env.invocations(t))
	if len(runs) != 2 || !strings.Contains(runs[0], "hevc_nvenc") || !strings.Contains(runs[1], "libx265") {
		t.Fatalf("first file: invocations = %v, want nvenc then libx265", runs)
	}
	if !env.c.FallbackManager.CPUOnly() {
		t.Fatal("CPUOnly should be set after the fallback")
	}
	if rec := env.record(t, hashA); rec == nil || rec.Output == "" {
		t.Fatalf("first file not converted via CPU fallback: %+v", rec)
	}

	env.c.Process(context.Background(), env.job("b.mkv", hashB), false)
	runs = encodes(env.invocations(t))
	if len(runs) != 3 || strings.Contains(runs[2], "hevc_nvenc") || !strings.Contains(runs[2], "libx265") {
		t.Fatalf("second file: invocations = %v, want a single libx265 run (no GPU retry)", runs)
	}
}

// A picture size that the GPU refuses concerns that file only: the next one
// still uses the GPU.
func TestProcess_SizeRefusedByGPUOnlyMovesThatFileToCPU(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeMinSize)
	small := env.job("small.mkv", hashA)
	small.Width, small.Height = 100, 100

	env.c.Process(context.Background(), small, false)

	if env.c.FallbackManager.CPUOnly() {
		t.Error("a refused picture size must not switch the run to the CPU")
	}
	runs := env.invocations(t)
	if last := runs[len(runs)-1]; !strings.Contains(last, "libx265") {
		t.Errorf("small file: last invocation = %q, want libx265", last)
	}
	if rec := env.record(t, hashA); rec == nil || rec.Output == "" {
		t.Errorf("small file not converted: %+v", rec)
	}

	env.c.Process(context.Background(), env.job("b.mkv", hashB), false)
	runs = env.invocations(t)
	if last := runs[len(runs)-1]; !strings.Contains(last, "hevc_nvenc") {
		t.Errorf("second file: last invocation = %q, want hevc_nvenc", last)
	}
}

// A GPU that encodes in 8 bits only would lose colours of a 10-bit file, so that
// file goes to the CPU and the 8-bit ones still use the GPU.
func TestProcess_TenBitFileOnEightBitGPU(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeMinSize)
	env.c.SelectedEncoder.(encoder.GPUEncoder).SetMissing([]encoder.Option{encoder.OptionTenBit})

	for _, tt := range []struct{ file, hash, format, encoder, pixFmt string }{
		{"hdr.mkv", hashA, "yuv420p10le", "libx265", "yuv420p10le"},
		{"sdr.mkv", hashB, "yuv420p", "hevc_nvenc", "nv12"},
	} {
		job := env.job(tt.file, tt.hash)
		job.VideoInfo = &types.VideoInfo{Width: 1920, Height: 1080, PixelFormat: tt.format}
		env.c.Process(context.Background(), job, false)
		runs := env.invocations(t)
		last := runs[len(runs)-1]
		if !strings.Contains(last, "-c:v "+tt.encoder) || !strings.Contains(last, "-pix_fmt "+tt.pixFmt) {
			t.Errorf("%s: last invocation = %q, want %s in %s", tt.file, last, tt.encoder, tt.pixFmt)
		}
	}
	if env.c.FallbackManager.CPUOnly() {
		t.Error("a 10-bit file must not switch the run to the CPU")
	}
}

// Cancelling while queued for a GPU slot returns without running FFmpeg or
// leaving any record.
func TestProcess_CancelWhileWaitingForGPUSlot(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeGPUFails)
	slots := pipeline.NewGPUSlots([]int{0}, 1)
	env.c.GPUSlots = slots

	_, release, err := slots.Acquire(context.Background(), 0) // occupy the only slot
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() {
		env.c.Process(ctx, env.job("a.mkv", hashA), false)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Process did not return while waiting for a GPU slot")
	}

	if got := env.invocations(t); len(got) != 0 {
		t.Errorf("ffmpeg should never start without a slot, ran %d times", len(got))
	}
	if n := env.errored(); n != 0 {
		t.Errorf("FilesErrored = %d, want 0", n)
	}
	if rec := env.record(t, hashA); rec != nil {
		t.Errorf("unexpected record: %+v", rec)
	}
}
