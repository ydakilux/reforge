package discovery_test

import (
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/types"
)

// A run that continues after a restart does not convert again what it had
// already converted, even when it was asked to convert everything.
func TestProduce_ContinuedRunSkipsWhatItDid(t *testing.T) {
	start := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		since time.Time
		done  time.Time
		err   string
		want  int
	}{
		{"new run", time.Time{}, start, "", 1},
		{"converted before the run", start, start.Add(-time.Hour), "", 1},
		{"converted by the run", start, start.Add(time.Hour), "", 0},
		{"failed in the run", start, start.Add(time.Hour), "rc_1", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newProduceEnv(t)
			rec := types.Record{Output: "/out/movie.mkv", ConvertedSize: 9, TargetCodec: "hevc", SourceCodec: "h264",
				ConvertedAt: tc.done.Format(time.RFC3339), Error: tc.err}
			if tc.err != "" {
				rec.Output = ""
			}
			e.seed(t, rec)
			jobs := e.produceWith(t, true, true, discovery.ProducerConfig{TargetCodec: encoder.CodecHEVC, DoneSince: tc.since})
			if len(jobs) != tc.want {
				t.Errorf("%d jobs, want %d", len(jobs), tc.want)
			}
		})
	}
}
