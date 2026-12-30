package discovery_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// Files that need no conversion must be known while the first file is still
// encoding: the progress and the remaining time leave them out.
func TestProduce_FindsSkippedFilesWithoutWaitingForEncoder(t *testing.T) {
	const files, done = 40, 30 // the last 30 files are already converted
	e := newProduceEnv(t)
	dir := t.TempDir()
	var paths []string
	baseDirs := map[string]string{}
	for i := range files {
		p := filepath.Join(dir, fmt.Sprintf("f%02d.mkv", i))
		if err := os.WriteFile(p, []byte(p), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
		baseDirs[p] = dir
		if i >= files-done {
			hash, err := fileutil.GetFileHash(p, true)
			if err != nil {
				t.Fatal(err)
			}
			rec := types.Record{Output: "/out/x.mkv", OriginalSize: 1, ConvertedSize: 1, TargetCodec: "hevc"}
			if err := e.store.UpdateRecord(context.Background(), fileutil.GetDriveRoot(p), hash, rec); err != nil {
				t.Fatal(err)
			}
		}
	}

	encoder := make(chan struct{}) // closed to let the encoder continue
	pipe := pipeline.NewPipeline(context.Background(), 1, 2)
	pipe.Start(func(_ context.Context, job types.Job) pipeline.ConversionResult {
		<-encoder
		return pipeline.ConversionResult{Job: job}
	})
	skipped := make(chan int64, files)
	go discovery.Produce(paths, baseDirs, pipe, false, true, discovery.ProducerConfig{
		Config:        &types.Config{UsePartialHash: true, FFprobePath: e.probe},
		DB:            e.store,
		Stats:         e.stats,
		Log:           newTestLogger(),
		OnFileSkipped: func(size int64) { skipped <- size },
	})

	timeout := time.After(30 * time.Second)
	for i := range done {
		select {
		case <-skipped:
		case <-timeout:
			t.Fatalf("only %d of %d skipped files found while the encoder is busy", i, done)
		}
	}
	close(encoder)
	encoded := 0
	for range pipe.Results() {
		encoded++
	}
	if encoded != files-done {
		t.Errorf("encoded %d files, want %d", encoded, files-done)
	}
}

// A stop request ends the run although the scan is far ahead of the encoder.
func TestProduce_StopEndsScan(t *testing.T) {
	e := newProduceEnv(t)
	pipe := pipeline.NewPipeline(context.Background(), 1, 1)
	pipe.Controller().Pause()
	pipe.Start(func(_ context.Context, job types.Job) pipeline.ConversionResult {
		return pipeline.ConversionResult{Job: job}
	})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		discovery.Produce([]string{e.file}, map[string]string{e.file: filepath.Dir(e.file)}, pipe, false, true,
			discovery.ProducerConfig{
				Config: &types.Config{UsePartialHash: true, FFprobePath: e.probe},
				DB:     e.store, Stats: e.stats, Log: newTestLogger(),
			})
	}()
	time.Sleep(50 * time.Millisecond)
	if e.stats.FilesAnalyzed != 0 {
		t.Error("the scan should wait while paused")
	}
	pipe.Controller().StopNow()
	pipe.Stop()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("Produce did not end after a stop")
	}
}
