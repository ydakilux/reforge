package originals

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/trash"
)

// copies writes files with the same content and records them as copies of the
// first, as a run does.
func (f *fixture) copies(names ...string) []string {
	f.t.Helper()
	var paths []string
	for _, name := range names {
		path := filepath.Join(f.dir, name)
		f.write(path, 100)
		paths = append(paths, path)
	}
	for _, path := range paths[1:] {
		if err := f.store.SaveDuplicate(context.Background(), database.Duplicate{
			Path: path, SameAs: paths[0], FileHash: names[0], DriveRoot: "D:\\", Size: 100, RunID: 7,
		}); err != nil {
			f.t.Fatal(err)
		}
	}
	return paths
}

func (f *fixture) duplicates() DuplicateListing {
	f.t.Helper()
	list, err := f.Duplicates(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return list
}

func (f *fixture) removeCopy(path string) Result {
	f.t.Helper()
	res, err := f.TrashDuplicates(context.Background(), []string{duplicateID(path)})
	if err != nil || len(res) != 1 {
		f.t.Fatalf("TrashDuplicates = %v, %v", res, err)
	}
	if (res[0].Reason == "") != (res[0].Text == "") {
		f.t.Errorf("reason %q has text %q", res[0].Reason, res[0].Text)
	}
	return res[0]
}

func TestDuplicatesNeverLeaveWithoutAnIdenticalVideo(t *testing.T) {
	change := func(path string, at int) {
		data, err := os.ReadFile(path)
		must(t, err)
		info, err := os.Stat(path)
		must(t, err)
		data[at]++
		must(t, os.WriteFile(path, data, 0o600))
		must(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
	}
	for name, tc := range map[string]struct {
		prepare func(f *fixture, p []string)
		want    string
	}{
		"identical":                    {func(*fixture, []string) {}, ""},
		"last byte differs":            {func(f *fixture, p []string) { change(p[1], 99) }, ReasonDifferent},
		"the other one is gone":        {func(f *fixture, p []string) { must(t, os.Remove(p[0])) }, ReasonLast},
		"the other one was converted":  {func(f *fixture, p []string) { must(t, os.Remove(p[0])); f.write(filepath.Join(f.dir, "a.mp4"), 40) }, ReasonReplaced},
		"the other one has a new size": {func(f *fixture, p []string) { f.write(p[0], 40) }, ReasonReplaced},
		"this one was edited since": {func(f *fixture, p []string) {
			later := time.Now().Add(time.Hour)
			must(t, os.Chtimes(p[1], later, later))
		}, ReasonReplaced},
		"hard link": {func(f *fixture, p []string) { must(t, os.Remove(p[1])); must(t, os.Link(p[0], p[1])) }, ReasonLast},
		"link": {func(f *fixture, p []string) {
			must(t, os.Remove(p[1]))
			if err := os.Symlink(p[0], p[1]); err != nil {
				t.Skip("links need a right that this user does not have on Windows")
			}
		}, ReasonReplaced},
		"no bin": {func(f *fixture, p []string) {
			f.room = func(string) (int64, int64, error) { return 0, 0, trash.ErrNoBin }
		}, ReasonNoBin},
		"bin full": {func(f *fixture, p []string) {
			f.room = func(string) (int64, int64, error) { return 50, 1000, nil }
		}, ReasonBinFull},
		"changed during the comparison": {func(f *fixture, p []string) {
			f.OnProgress = func(Progress) { change(p[0], 3); must(t, os.Chtimes(p[0], time.Time{}, time.Now().Add(time.Minute))) }
		}, ReasonDifferent},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			p := f.copies("a.avi", "a (2).avi")
			tc.prepare(f, p)
			if res := f.removeCopy(p[1]); res.Reason != tc.want {
				t.Errorf("reason = %q (%s), want %q", res.Reason, res.Detail, tc.want)
			}
			if moved := len(f.moved) > 0; moved != (tc.want == "") {
				t.Errorf("moved = %v", f.moved)
			}
		})
	}
}

func TestOneCopyAlwaysStays(t *testing.T) {
	f := newFixture(t)
	p := f.copies("a.avi", "b.avi", "c.avi")
	list := f.duplicates()
	if len(list.Items) != 2 || list.Items[0].Kept != p[0] || list.Items[1].Kept != p[0] || list.Items[0].Run != 7 {
		t.Fatalf("list = %+v", list.Items)
	}
	// Without the first, the second one stays, whatever is asked.
	must(t, os.Remove(p[0]))
	var ids []string
	for _, path := range p {
		ids = append(ids, duplicateID(path))
	}
	if _, err := f.TrashDuplicates(context.Background(), append(ids, ids...)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p[1]); err != nil || len(f.moved) != 1 {
		t.Errorf("moved = %v, second copy: %v", f.moved, err)
	}
	if got := f.duplicates().Items; len(got) != 0 {
		t.Errorf("still listed: %+v", got)
	}
	if res := f.removeCopy(filepath.Join(f.dir, "unknown.avi")); res.Reason != ReasonUnknown {
		t.Errorf("unknown ID: %+v", res)
	}
}

func TestStoppedComparisonRemovesNothing(t *testing.T) {
	f := newFixture(t)
	p := f.copies("a.avi", "b.avi")
	big := bytes.Repeat([]byte{1}, 100)
	must(t, os.WriteFile(p[1], big, 0o600))
	must(t, os.WriteFile(p[0], big, 0o600))
	ctx, stop := context.WithCancel(context.Background())
	f.OnProgress = func(Progress) { stop() }
	if _, err := f.TrashDuplicates(ctx, []string{duplicateID(p[1])}); err != nil || len(f.moved) != 0 {
		t.Errorf("moved = %v, err = %v", f.moved, err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
