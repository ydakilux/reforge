package discovery_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// A copy is remembered when one run meets both files, and also when an earlier
// run converted the other one.
func TestProduce_RemembersCopies(t *testing.T) {
	e := newProduceEnv(t)
	second := filepath.Join(filepath.Dir(e.file), "second.mkv")
	data, err := os.ReadFile(e.file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, data, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(id int64, files ...string) (sameAs string) {
		pipe := pipeline.NewPipeline(context.Background(), 1, 4)
		pipe.Start(func(_ context.Context, job types.Job) pipeline.ConversionResult {
			return pipeline.ConversionResult{Job: job}
		})
		go func() {
			for range pipe.Results() {
			}
		}()
		bases := map[string]string{}
		for _, f := range files {
			bases[f] = filepath.Dir(f)
		}
		discovery.Produce(files, bases, pipe, false, true, discovery.ProducerConfig{
			Config: &types.Config{UsePartialHash: true, FFprobePath: e.probe}, TargetCodec: encoder.CodecHEVC,
			DB: e.store, Stats: e.stats, Log: newTestLogger(), RunID: id,
			OnDuplicate: func(_ int, path string) { sameAs = path },
		})
		return sameAs
	}
	check := func(wantRun int64) {
		t.Helper()
		got, err := e.store.GetDuplicates(t.Context())
		if err != nil || len(got) != 1 || got[0].Path != second || got[0].SameAs != e.file || got[0].RunID != wantRun || got[0].Size != 18 {
			t.Errorf("remembered %+v, %v", got, err)
		}
	}
	if got := run(1, e.file, second); got != e.file {
		t.Errorf("same as %q, want the first file", got)
	}
	check(1)
	e.seed(t, types.Record{ConvertedSize: 9, Output: "x.mp4", TargetCodec: "hevc", SourceCodec: "h264"})
	run(2, second)
	check(2)
}
