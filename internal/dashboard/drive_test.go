package dashboard

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/types"
)

func TestCollectDataOfOneDrive(t *testing.T) {
	ctx := context.Background()
	store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "c.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for drive, size := range map[string]int64{`C:\`: 1000, `D:\`: 100} {
		if err := store.UpdateRecord(ctx, drive, "hash", types.Record{
			OriginalSize: size, ConvertedSize: size / 2, TargetCodec: "av1", SourceCodec: "h264",
			ConvertedAt: time.Now().UTC().Format(time.RFC3339),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for drive, want := range map[string]struct {
		files int
		saved int64
	}{"": {2, 550}, `C:\`: {1, 500}, `D:\`: {1, 50}, `E:\`: {0, 0}} {
		d, err := CollectData(ctx, store, drive)
		if err != nil {
			t.Fatal(err)
		}
		if d.Stats.TotalFiles != want.files || len(d.Recent) != want.files ||
			d.Stats.KeptAV1Original-d.Stats.KeptAV1Converted != want.saved ||
			d.SpaceSaved.BytesSaved != want.saved || d.SpaceSavedWeek.BytesSaved != want.saved || d.SpaceSavedMonth.BytesSaved != want.saved {
			t.Errorf("%q: stats %+v, %d recent, saved %+v", drive, *d.Stats, len(d.Recent), *d.SpaceSaved)
		}
		if len(d.DriveRoots) != 2 || len(d.Timeline) != 2 {
			t.Errorf("%q: drives %q and %d timeline points, want all", drive, d.DriveRoots, len(d.Timeline))
		}
	}
}
