package discovery_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

func lookupRealBin(name string) string {
	if p, err := exec.LookPath(name + ".exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

func TestProduce_AV1Handling(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real ffmpeg AV1 discovery test in -short mode")
	}
	ffmpegExe := lookupRealBin("ffmpeg")
	ffprobeExe := lookupRealBin("ffprobe")
	if ffmpegExe == "" || ffprobeExe == "" {
		t.Skip("ffmpeg/ffprobe not on PATH")
	}

	tmp := t.TempDir()
	av1Path := filepath.Join(tmp, "clip_av1.mkv")
	cmd := exec.Command(ffmpegExe,
		"-hide_banner", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=24:duration=1",
		"-c:v", "libsvtav1", "-preset", "10", "-crf", "35",
		av1Path,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("libsvtav1 unavailable in ffmpeg (%v): %s", err, string(out))
	}

	driveRoot := fileutil.GetDriveRoot(av1Path)

	runProduce := func(target encoder.CodecFamily, forceHevc, forceAV1 bool) ([]types.Job, *types.Record) {
		store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"), newTestLogger())
		if err != nil {
			t.Fatalf("NewSQLiteStore: %v", err)
		}
		defer store.Close()

		pipe := pipeline.NewPipeline(context.Background(), 1, 4)
		var (
			mu   sync.Mutex
			jobs []types.Job
		)
		pipe.Start(func(_ context.Context, j types.Job) pipeline.ConversionResult {
			mu.Lock()
			jobs = append(jobs, j)
			mu.Unlock()
			return pipeline.ConversionResult{Job: j}
		})
		go func() {
			for range pipe.Results() {
			}
		}()

		stats := &types.Stats{TouchedDrives: map[string]bool{}}
		discovery.Produce(
			[]string{av1Path},
			map[string]string{av1Path: tmp},
			pipe,
			false,
			forceHevc,
			discovery.ProducerConfig{
				Config:      &types.Config{UsePartialHash: true, FFmpegPath: ffmpegExe, FFprobePath: ffprobeExe},
				DB:          store,
				Stats:       stats,
				TargetCodec: target,
				ForceAV1:    forceAV1,
				Log:         newTestLogger(),
			},
		)

		info, err := os.Stat(av1Path)
		if err != nil {
			t.Fatal(err)
		}
		key, err := store.RecordedHash(context.Background(), av1Path, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		rec, err := store.GetRecord(context.Background(), driveRoot, key)
		if err != nil {
			t.Fatalf("GetRecord: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		return jobs, rec
	}

	// 1. Targeting HEVC must NEVER regress an AV1 file to HEVC, even with --force-hevc!
	jobs, rec := runProduce(encoder.CodecHEVC, true, false)
	if len(jobs) != 0 {
		t.Errorf("AV1 -> HEVC with forceHevc produced %d jobs, want 0", len(jobs))
	}
	if rec == nil || rec.Note != "already_av1" {
		t.Errorf("record = %+v, want Note='already_av1'", rec)
	}

	// 2. Targeting AV1 without --force-av1 skips already-AV1 files.
	jobs, rec = runProduce(encoder.CodecAV1, true, false)
	if len(jobs) != 0 {
		t.Errorf("AV1 -> AV1 without forceAV1 produced %d jobs, want 0", len(jobs))
	}
	if rec == nil || rec.Note != "already_av1" {
		t.Errorf("record = %+v, want Note='already_av1'", rec)
	}

	// 3. Targeting AV1 WITH --force-av1 enqueues the AV1 file.
	jobs, _ = runProduce(encoder.CodecAV1, false, true)
	if len(jobs) != 1 {
		t.Errorf("AV1 -> AV1 with forceAV1 produced %d jobs, want 1", len(jobs))
	}
}
