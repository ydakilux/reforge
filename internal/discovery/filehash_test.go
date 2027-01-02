package discovery

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/types"
)

// The hash is only reused while the file is untouched: a change must be seen
// even when the size stays the same and the modification date is restored.
func TestFileHashOf_SeesEveryChange(t *testing.T) {
	log := logrus.New()
	log.SetOutput(io.Discard)
	store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "c.db"), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cfg := ProducerConfig{Config: &types.Config{UsePartialHash: true}, DB: store, Log: log}

	file := filepath.Join(t.TempDir(), "movie.mkv")
	if err := os.WriteFile(file, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond) // a file that just changed is always read
	stamp, ok := fileutil.GetStamp(file)
	if !ok {
		t.Skip("no change time on this file system")
	}

	hash := func() string {
		t.Helper()
		h, err := fileHashOf(t.Context(), file, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	first := hash()
	if known, err := store.KnownHash(t.Context(), file, true, stamp); err != nil || known != first {
		t.Fatalf("saved hash = %q, %v, want %q", known, err, first)
	}
	// A marker in place of the hash shows whether the file is read.
	if err := store.SaveHash(t.Context(), file, true, stamp, "marker"); err != nil {
		t.Fatal(err)
	}
	if got := hash(); got != "marker" {
		t.Errorf("unchanged file: got %q, want the saved hash", got)
	}
	cfg.Config.UsePartialHash = false
	if got := hash(); got == "marker" {
		t.Error("a partial hash must not be used as a full one")
	}
	cfg.Config.UsePartialHash = true

	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := hash(); got == "marker" || got == first {
		t.Errorf("changed file: got the old hash %q", got)
	}
}
