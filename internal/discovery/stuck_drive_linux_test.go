package discovery_test

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// A file on a network drive that does not answer must not hold up a stop, nor
// count as a video that failed. A named pipe without writer blocks the same way.
func TestProduce_StopsDuringBlockedRead(t *testing.T) {
	stops := map[string]func(*pipeline.Pipeline, context.CancelFunc){
		"now":           func(p *pipeline.Pipeline, _ context.CancelFunc) { p.Controller().StopNow() },
		"after current": func(p *pipeline.Pipeline, _ context.CancelFunc) { p.Controller().StopAfterCurrent() },
		"program exit":  func(_ *pipeline.Pipeline, cancel context.CancelFunc) { cancel() },
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			e := newProduceEnv(t)
			if err := os.Remove(e.file); err != nil {
				t.Fatal(err)
			}
			if err := syscall.Mkfifo(e.file, 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			pipe := pipeline.NewPipeline(ctx, 1, 1)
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
			select {
			case <-finished:
				t.Fatal("the read did not block")
			case <-time.After(300 * time.Millisecond):
			}
			stop(pipe, cancel)
			select {
			case <-finished:
			case <-time.After(3 * time.Second):
				t.Fatal("the scan still waits for the drive")
			}
			if e.stats.FilesErrored != 0 {
				t.Errorf("%d files counted as failed, want 0", e.stats.FilesErrored)
			}
		})
	}
}
