package database

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/types"
)

func TestCountKeptHEVC(t *testing.T) {
	log := logrus.New()
	log.SetOutput(io.Discard)
	dir := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(dir, "c.db"), log)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close() //nolint:errcheck
	ctx := context.Background()
	run, err := store.CreateRun(ctx, RunInfo{})
	if err != nil {
		t.Fatal(err)
	}

	add := func(name string, size int64, recs ...types.Record) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, 10), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, r := range recs {
			r.SourcePath, r.OriginalSize, r.RunID = path, size, run
			if err := store.UpdateRecord(ctx, "/", name, r); err != nil {
				t.Fatal(err)
			}
		}
	}
	hevc := types.Record{Output: "/out.mp4", TargetCodec: "hevc"}
	add("a/one.mp4", 10, hevc)
	add("a/sub/old.mp4", 10, types.Record{Output: "/out.mp4"}) // before AV1 support
	add("a/av1.mp4", 10, types.Record{Output: "/out.mp4", TargetCodec: "av1"})
	add("a/av1_rejected.mp4", 10, hevc, types.Record{Note: "not_beneficial", TargetCodec: "av1"})
	add("a/hevc_rejected.mp4", 10, types.Record{Note: "not_beneficial", TargetCodec: "hevc"})
	add("a/replaced.mp4", 99, hevc) // the file there is another one now
	add("ab/other.mp4", 10, hevc)
	add("b/source.mp4", 10, types.Record{Note: "already_hevc"})
	add("b/source_av1.mp4", 10, types.Record{Note: "already_av1"})
	add("b/mine.mp4", 10, types.Record{Note: "already_hevc"}) // took the place of its original
	add("c/mine.avi", 10, types.Record{Output: filepath.Join(dir, "b", "mine.mp4"), TargetCodec: "hevc"})

	for path, want := range map[string]int{"a": 2, "a/sub": 1, "a/one.mp4": 1, "ab": 1, "b": 1, "none": 0} {
		got, err := CountKeptHEVC(ctx, store, []string{filepath.Join(dir, path)})
		if err != nil || got != want {
			t.Errorf("%s: %d (%v), want %d", path, got, err, want)
		}
	}
}
