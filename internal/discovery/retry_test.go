package discovery_test

import (
	"context"
	"testing"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/discovery"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/types"
)

// A retry converts what an earlier run rejected, and nothing else, even with
// bypass. The test source is HEVC, which only a forced run would have tried.
func TestProduce_RetryRejected(t *testing.T) {
	kept := func(codec string) types.Record {
		return types.Record{Output: "/out/movie.mkv", ConvertedSize: 9, TargetCodec: codec, SourceCodec: "hevc"}
	}
	discarded := func(codec, note, source string) types.Record {
		return types.Record{Note: note, ConvertedSize: 30, TargetCodec: codec, SourceCodec: source}
	}
	const hevc, av1 = encoder.CodecHEVC, encoder.CodecAV1
	for _, tc := range []struct {
		name    string
		history []types.Record // one run each, oldest first
		target  encoder.CodecFamily
		want    int
	}{
		{"never seen", nil, hevc, 0},
		{"kept", []types.Record{kept("hevc")}, hevc, 0},
		{"kept HEVC, AV1 never tried", []types.Record{kept("hevc")}, av1, 0},
		{"failed", []types.Record{{Error: "rc_1", TargetCodec: "hevc"}}, hevc, 0},
		{"already HEVC", []types.Record{{Note: "already_hevc"}}, hevc, 0},
		{"Dolby Vision", []types.Record{{Note: "dolby_vision"}}, hevc, 0},
		{"not beneficial", []types.Record{discarded("hevc", "not_beneficial", "hevc")}, hevc, 1},
		{"low quality", []types.Record{discarded("av1", "low_quality", "hevc")}, av1, 1},
		{"not beneficial in HEVC, now AV1", []types.Record{discarded("hevc", "not_beneficial", "hevc")}, av1, 1},
		{"kept HEVC, AV1 rejected, AV1", []types.Record{kept("hevc"), discarded("av1", "low_quality", "hevc")}, av1, 1},
		{"kept HEVC, AV1 rejected, HEVC", []types.Record{kept("hevc"), discarded("av1", "low_quality", "hevc")}, hevc, 0},
		{"AV1 rejected, then kept, then HEVC kept", []types.Record{discarded("av1", "low_quality", "hevc"), kept("av1"), kept("hevc")}, av1, 0},
		{"rejected, then kept", []types.Record{discarded("hevc", "low_quality", "hevc"), kept("hevc")}, hevc, 0},
		{"AV1 source, HEVC target", []types.Record{discarded("av1", "low_quality", "av01")}, hevc, 0},
	} {
		for _, bypass := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) {
				e := newProduceEnv(t)
				for _, rec := range tc.history {
					id, err := e.store.CreateRun(context.Background(), database.RunInfo{StartedAt: "2026-01-01T10:00:00Z"})
					if err != nil {
						t.Fatal(err)
					}
					rec.RunID = id
					e.seed(t, rec)
				}
				before := e.record(t)
				var skipped int
				jobs := e.produceWith(t, bypass, false, discovery.ProducerConfig{
					TargetCodec: tc.target, RetryRejected: true,
					OnFileSkipped: func(int64) { skipped++ },
				})
				if len(jobs) != tc.want || skipped != 1-tc.want {
					t.Errorf("bypass=%v: %d jobs and %d skipped, want %d jobs", bypass, len(jobs), skipped, tc.want)
				}
				if after := e.record(t); (after == nil) != (before == nil) || after != nil && *after != *before {
					t.Errorf("record changed from %+v to %+v", before, after)
				}
			})
		}
	}
}

// Without the option, rejected files stay rejected.
func TestProduce_RejectedNotRetriedUnasked(t *testing.T) {
	e := newProduceEnv(t)
	e.seed(t, types.Record{Note: "not_beneficial", ConvertedSize: 30, TargetCodec: "hevc"})
	if jobs := e.produceFor(t, false, true, encoder.CodecHEVC); len(jobs) != 0 {
		t.Errorf("got %d jobs, want 0", len(jobs))
	}
}
