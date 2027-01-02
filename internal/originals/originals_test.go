package originals

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/trash"
	"github.com/ydakilux/reforge/internal/types"
)

type fixture struct {
	*Finder
	t     *testing.T
	dir   string
	store database.Store
	moved []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	store, err := database.NewSQLiteStore(filepath.Join(dir, "test.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	f := &fixture{t: t, dir: dir, store: store}
	f.Finder = New(store, 92, true, func(context.Context, string, string) string { return "" })
	f.room = func(string) (int64, int64, error) { return 1000, 1000, nil }
	f.move = func(p string) error {
		f.moved = append(f.moved, filepath.Base(p))
		return os.Remove(p)
	}
	return f
}

// add converts a made-up video: 100 bytes become 40. edit changes the record.
func (f *fixture) add(hash string, edit func(r *types.Record)) types.Record {
	f.t.Helper()
	rec := types.Record{
		OriginalSize: 100, ConvertedSize: 40,
		SourcePath:  filepath.Join(f.dir, hash+".avi"),
		Output:      filepath.Join(f.dir, "out", hash+".mp4"),
		SourceCodec: "h264", TargetCodec: "hevc", ConvertedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if edit != nil {
		edit(&rec)
	}
	f.write(rec.SourcePath, 100)
	if rec.Output != "" {
		f.write(rec.Output, 40)
	}
	if err := f.store.UpdateRecord(context.Background(), "D:\\", hash, rec); err != nil {
		f.t.Fatal(err)
	}
	return rec
}

func (f *fixture) write(path string, size int) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) trashReason(hash string) string {
	f.t.Helper()
	res, err := f.Trash(context.Background(), []string{hash + ":D:\\"})
	if err != nil || len(res) != 1 {
		f.t.Fatalf("Trash = %v, %v", res, err)
	}
	return res[0].Reason
}

func TestOnlyOriginalsWithAGoodCopyAreOffered(t *testing.T) {
	f := newFixture(t)
	quality := func(metric string, score float64) func(*types.Record) {
		return func(r *types.Record) { r.QualityMetric, r.VMAFScore = metric, score }
	}
	f.add("unmeasured", nil)
	f.add("good", quality("vmaf", 95))
	f.add("ssim", quality("ssim", 0.98))
	f.add("low", quality("vmaf", 91))
	f.add("rejected", func(r *types.Record) { r.Output, r.Note = "", "not_beneficial" })
	f.add("error", func(r *types.Record) { r.Output, r.Error = "", "gpu_error" })
	os.Remove(f.add("gone", nil).SourcePath)
	os.Remove(f.add("nocopy", nil).Output)
	f.write(f.add("cutcopy", nil).Output, 39)
	f.write(f.add("edited", nil).SourcePath, 101)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(f.add("touched", nil).SourcePath, later, later); err != nil {
		t.Fatal(err)
	}
	same := f.add("samefile", nil)
	os.Remove(same.Output)
	if err := os.Truncate(same.SourcePath, 100); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(same.SourcePath, same.Output); err != nil {
		t.Skip(err)
	}

	list, err := f.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	metrics := map[string]string{}
	for _, it := range list.Items {
		metrics[filepath.Base(it.Path)] = it.Metric
	}
	want := map[string]string{"gone.avi": "", "unmeasured.avi": "", "good.avi": "vmaf", "ssim.avi": "ssim"}
	if len(metrics) != len(want) {
		t.Errorf("offered: %v", metrics)
	}
	for name, metric := range want {
		if got, ok := metrics[name]; !ok || got != metric {
			t.Errorf("%s: metric %q (offered: %t), want %q", name, got, ok, metric)
		}
	}
	for reason, n := range map[string]int{ReasonLowQuality: 1, ReasonCopyMissing: 1, ReasonCopyChanged: 2, ReasonChanged: 2, ReasonGone: 0} {
		if list.Hidden[reason] != n {
			t.Errorf("hidden[%s] = %d, want %d", reason, list.Hidden[reason], n)
		}
	}
	if len(list.Bins) != 1 || !list.Bins[0].Available || list.Bins[0].Room != 1000 {
		t.Errorf("bins = %+v", list.Bins)
	}

	// The server decides again: what is not offered cannot be moved either.
	for _, hash := range []string{"low", "rejected", "error", "gone", "nocopy", "cutcopy", "edited", "touched", "samefile", "nosuch"} {
		if f.trashReason(hash) == "" {
			t.Errorf("%s was moved", hash)
		}
	}
	if got := f.trashReason("good"); got != "" || len(f.moved) != 1 || f.moved[0] != "good.avi" {
		t.Errorf("good: reason %q, moved %v", got, f.moved)
	}
}

func TestOnlyTheLatestRecordOfAPathCounts(t *testing.T) {
	f := newFixture(t)
	old := f.add("old", func(r *types.Record) { r.ConvertedAt = "2026-01-01T00:00:00Z" })
	f.add("new", func(r *types.Record) { r.SourcePath, r.Output, r.Error = old.SourcePath, "", "incomplete" })
	past := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(old.SourcePath, past, past); err != nil {
		t.Fatal(err)
	}
	list, err := f.List(context.Background())
	if err != nil || len(list.Items) != 0 {
		t.Errorf("offered %v (%v), but the file there now has no copy", list.Items, err)
	}
}

func TestOriginalStaysWhenSomethingFails(t *testing.T) {
	f := newFixture(t)
	rec := f.add("a", nil)
	problem := "incomplete"
	f.CheckCopy = func(context.Context, string, string) string { return problem }
	if got := f.trashReason("a"); got != ReasonCopyBad {
		t.Errorf("bad copy: %q", got)
	}
	problem = ""
	for want, err := range map[string]error{ReasonNoBin: trash.ErrNoBin, ReasonBinFull: trash.ErrBinFull, ReasonDenied: os.ErrPermission} {
		f.move = func(string) error { return err }
		if got := f.trashReason("a"); got != want {
			t.Errorf("%v: reason %q, want %q", err, got, want)
		}
	}
	if _, err := os.Stat(rec.SourcePath); err != nil {
		t.Error(err)
	}
}

func TestOriginalsOfOneRun(t *testing.T) {
	f := newFixture(t)
	f.add("first", func(r *types.Record) { r.RunID = 1 })
	f.add("second", func(r *types.Record) { r.RunID = 2 })
	f.add("old", nil)
	list, err := f.List(context.Background())
	if err != nil || len(list.Items) != 3 {
		t.Fatalf("List = %v, %v", list.Items, err)
	}
	items := OfRun(list.Items, 2)
	if len(items) != 1 || filepath.Base(items[0].Path) != "second.avi" || TotalSize(items) != 100 {
		t.Errorf("OfRun(2) = %v", items)
	}
}
