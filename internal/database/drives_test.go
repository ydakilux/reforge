package database

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ydakilux/reforge/internal/types"
)

func TestOpeningMergesLowerCaseDrives(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "conversions.db")
	store, err := NewSQLiteStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	kept := func(at string, run int64) types.Record {
		return types.Record{OriginalSize: 100, ConvertedSize: 40, Output: at + ".mp4", TargetCodec: "av1", ConvertedAt: at, RunID: run}
	}
	failed := types.Record{OriginalSize: 100, Error: "rc_1", ConvertedAt: "2026-05-01T00:00:00Z", RunID: 2}
	for _, r := range []struct {
		drive, hash string
		rec         types.Record
	}{
		{`d:\`, "only-lower", kept("2026-01-01T00:00:00Z", 1)},
		{`D:\`, "only-upper", kept("2026-01-01T00:00:00Z", 1)},
		{`d:\`, "lower-kept", kept("2026-01-01T00:00:00Z", 1)},
		{`D:\`, "lower-kept", failed},
		{`d:\`, "upper-newer", kept("2026-01-01T00:00:00Z", 1)},
		{`D:\`, "upper-newer", kept("2026-02-01T00:00:00Z", 1)},
		{`/mnt/d/`, "other", kept("2026-01-01T00:00:00Z", 1)},
	} {
		if err := store.UpdateRecord(ctx, r.drive, r.hash, r.rec); err != nil {
			t.Fatal(err)
		}
	}
	store.Close()

	// The second opening finds nothing left to do.
	for range 2 {
		if store, err = NewSQLiteStore(path, nil); err != nil {
			t.Fatal(err)
		}
		roots, err := store.GetDriveRoots(ctx)
		if want := []string{"/mnt/d/", `D:\`}; err != nil || !slices.Equal(roots, want) {
			t.Errorf("drives = %q, %v, want %q", roots, err, want)
		}
		for hash, output := range map[string]string{
			"only-lower":  "2026-01-01T00:00:00Z.mp4",
			"only-upper":  "2026-01-01T00:00:00Z.mp4",
			"lower-kept":  "2026-01-01T00:00:00Z.mp4",
			"upper-newer": "2026-02-01T00:00:00Z.mp4",
		} {
			rec, err := store.GetRecord(ctx, `D:\`, hash)
			if err != nil || rec == nil || rec.Output != output {
				t.Errorf("%s = %+v, %v, want output %s", hash, rec, err, output)
			}
		}
		// Rows of different runs are history and stay.
		var n int
		if err := store.db.QueryRow(`SELECT COUNT(*) FROM run_files WHERE file_hash = 'lower-kept' AND drive_root = 'D:\'`).Scan(&n); err != nil || n != 2 {
			t.Errorf("history rows = %d, %v, want 2", n, err)
		}
		store.Close()
	}
}

func TestStatsSizesPerCodec(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	for hash, rec := range map[string]types.Record{
		"old":      {OriginalSize: 1000, ConvertedSize: 400},
		"hevc":     {OriginalSize: 100, ConvertedSize: 50, TargetCodec: "hevc"},
		"av1":      {OriginalSize: 10, ConvertedSize: 3, TargetCodec: "av1"},
		"rejected": {OriginalSize: 7, ConvertedSize: 8, TargetCodec: "av1", Note: "not_beneficial"},
		"failed":   {OriginalSize: 7, TargetCodec: "hevc", Error: "rc_1"},
	} {
		if err := store.UpdateRecord(ctx, `D:\`, hash, rec); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.GetStats(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{st.KeptHEVCOriginal, st.KeptHEVCConverted, st.KeptAV1Original, st.KeptAV1Converted, st.KeptOriginal, st.KeptConverted}
	if want := []int64{1100, 450, 10, 3, 1110, 453}; !slices.Equal(got, want) {
		t.Errorf("sizes = %v, want %v", got, want)
	}
}
