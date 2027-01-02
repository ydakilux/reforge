package discovery_test

import (
	"context"
	"testing"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/types"
)

// An earlier conversion blocks a new one, unless the new codec is more
// efficient and was not tried yet.
func TestProduce_ReconvertsOnlyToBetterCodec(t *testing.T) {
	kept := func(codec string) types.Record {
		return types.Record{Output: "/out/movie.mkv", ConvertedSize: 9, TargetCodec: codec}
	}
	discarded := func(codec, note string) types.Record {
		return types.Record{Note: note, ConvertedSize: 30, TargetCodec: codec}
	}
	for _, tc := range []struct {
		name    string
		history []types.Record // one run each, oldest first
		target  encoder.CodecFamily
		want    int
	}{
		{"HEVC then AV1", []types.Record{kept("hevc")}, encoder.CodecAV1, 1},
		{"HEVC then HEVC", []types.Record{kept("hevc")}, encoder.CodecHEVC, 0},
		{"AV1 then HEVC", []types.Record{kept("av1")}, encoder.CodecHEVC, 0},
		{"AV1 then AV1", []types.Record{kept("av1")}, encoder.CodecAV1, 0},
		{"before AV1 support, then AV1", []types.Record{kept("")}, encoder.CodecAV1, 1},
		{"HEVC not beneficial, then AV1", []types.Record{discarded("hevc", "not_beneficial")}, encoder.CodecAV1, 1},
		{"AV1 discarded, then AV1", []types.Record{discarded("av1", "low_quality")}, encoder.CodecAV1, 0},
		{"HEVC kept, AV1 discarded, then AV1", []types.Record{kept("hevc"), discarded("av1", "not_beneficial")}, encoder.CodecAV1, 0},
		{"HEVC kept, AV1 failed, then AV1", []types.Record{kept("hevc"), {Error: "rc_1", TargetCodec: "av1"}}, encoder.CodecAV1, 1},
	} {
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
			if jobs := e.produceFor(t, false, true, tc.target); len(jobs) != tc.want {
				t.Errorf("got %d jobs, want %d", len(jobs), tc.want)
			}
			if tc.history[0].Output != "" {
				if rec := e.record(t); rec.Output == "" {
					t.Errorf("link to the existing output lost: %+v", rec)
				}
			}
		})
	}
}

// A video that arrives in HEVC follows the same rule: a run to AV1 converts it,
// once, also when a run to HEVC skipped it before.
func TestProduce_ConvertsHEVCSourceToAV1(t *testing.T) {
	for _, skippedBefore := range []bool{false, true} {
		e := newProduceEnv(t)
		if skippedBefore && len(e.produceFor(t, false, false, encoder.CodecHEVC)) != 0 {
			t.Fatal("a run to HEVC converted an HEVC video")
		}
		if jobs := e.produceFor(t, false, false, encoder.CodecAV1); len(jobs) != 1 {
			t.Fatalf("skipped before %t: %d jobs, want 1", skippedBefore, len(jobs))
		}
		e.seed(t, types.Record{Note: "not_beneficial", ConvertedSize: 30, TargetCodec: "av1"})
		stats, err := e.store.GetStats(t.Context(), "")
		if err != nil || stats.TotalFiles != 1 || stats.NotBeneficial != 1 {
			t.Errorf("skipped before %t: one video must have one record: %+v, %v", skippedBefore, stats, err)
		}
		for _, target := range []encoder.CodecFamily{encoder.CodecAV1, encoder.CodecHEVC} {
			if jobs := e.produceFor(t, false, false, target); len(jobs) != 0 {
				t.Errorf("rejected in AV1, then %s: %d jobs, want 0", target, len(jobs))
			}
		}
	}
}

// Skipping a source must not erase the record of its kept output either.
func TestProduce_SkipKeepsRecordOfOutput(t *testing.T) {
	e := newProduceEnv(t) // the test source is HEVC
	e.seed(t, types.Record{Output: "/out/movie.mkv", ConvertedSize: 9, TargetCodec: "hevc"})
	if jobs := e.produceFor(t, false, false, encoder.CodecHEVC); len(jobs) != 0 {
		t.Fatalf("got %d jobs, want 0 (HEVC source, not forced)", len(jobs))
	}
	if rec := e.record(t); rec.Output != "/out/movie.mkv" {
		t.Errorf("record = %+v, want the kept output", rec)
	}
}

// A converted file that took the place of its original is not converted again,
// even when the run forces sources that are already HEVC.
func TestProduce_SkipsOwnOutput(t *testing.T) {
	for _, bypass := range []bool{false, true} {
		e := newProduceEnv(t)
		if err := e.store.AddOwnOutput(context.Background(), e.hash); err != nil {
			t.Fatal(err)
		}
		want := 0
		if bypass {
			want = 1
		}
		if jobs := e.produceFor(t, bypass, true, encoder.CodecAV1); len(jobs) != want {
			t.Errorf("bypass %t: got %d jobs, want %d", bypass, len(jobs), want)
		}
	}
}
