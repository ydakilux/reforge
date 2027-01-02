package originals

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/trash"
	"github.com/ydakilux/reforge/internal/types"
)

const replaceID = "h:D:\\"

// video is an original with this extension and its copy in REFORGED.
func (f *fixture) video(ext string) types.Record {
	f.t.Helper()
	rec := f.add("h", func(r *types.Record) {
		r.SourcePath = filepath.Join(f.dir, "Holidays", "a"+ext)
		r.Output = filepath.Join(f.dir, "REFORGED", "v", "Holidays", "a.mp4")
		r.RunID = 5
	})
	for path, text := range map[string]string{rec.SourcePath: strings.Repeat("o", 100), rec.Output: strings.Repeat("c", 40)} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	return rec
}

// files lists every video with its size.
func (f *fixture) files() map[string]int64 {
	found := map[string]int64{}
	_ = filepath.WalkDir(f.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.Contains(path, "test.db") {
			info, _ := d.Info()
			rel, _ := filepath.Rel(f.dir, path)
			found[filepath.ToSlash(rel)] = info.Size()
		}
		return nil
	})
	return found
}

func (f *fixture) replace() Result {
	f.t.Helper()
	res, err := f.Replace(context.Background(), []string{replaceID})
	if err != nil || len(res) != 1 {
		f.t.Fatalf("Replace = %v, %v", res, err)
	}
	return res[0]
}

func (f *fixture) output() string {
	f.t.Helper()
	rec, err := f.store.GetRecord(context.Background(), "D:\\", "h")
	if err != nil || rec == nil {
		f.t.Fatal(rec, err)
	}
	files, err := f.store.GetRunFiles(context.Background(), 5)
	if err != nil || len(files) != 1 || files[0].OutputPath != rec.Output {
		f.t.Errorf("run history %v (%v) differs from %s", files, err, rec.Output)
	}
	return rec.Output
}

// otherDrive makes renames between REFORGED and the other folders fail.
func (f *fixture) otherDrive() {
	f.rename = func(from, to string) error {
		if strings.Contains(from, "REFORGED") != strings.Contains(to, "REFORGED") {
			return fmt.Errorf("test: %w", fileutil.ErrCrossDevice)
		}
		return fileutil.RenameNew(from, to)
	}
}

func TestReplacePutsTheCopyInPlace(t *testing.T) {
	for _, ext := range []string{".avi", ".mp4"} {
		for _, crossDrive := range []bool{false, true} {
			f := newFixture(t)
			f.video(ext)
			if crossDrive {
				f.otherDrive()
			}
			if res := f.replace(); res.Reason != "" || res.Detail != "" {
				t.Fatalf("%s, other drive %t: %+v", ext, crossDrive, res)
			}
			if got, want := f.files(), map[string]int64{"Holidays/a.mp4": 40}; !maps.Equal(got, want) {
				t.Errorf("%s, other drive %t: files %v, want %v", ext, crossDrive, got, want)
			}
			if _, err := os.Stat(filepath.Join(f.dir, "REFORGED")); !errors.Is(err, fs.ErrNotExist) {
				t.Error("empty folders are left")
			}
			want := map[string]string{".avi": "a.avi", ".mp4": "a (original).mp4"}[ext]
			if len(f.moved) != 1 || f.moved[0] != want {
				t.Errorf("in the bin: %v, want %s", f.moved, want)
			}
			placed := filepath.Join(f.dir, "Holidays", "a.mp4")
			if got := f.output(); got != placed {
				t.Errorf("history says %s", got)
			}
			hash, _ := fileutil.GetFileHash(placed, true)
			if own, err := f.store.IsOwnOutput(context.Background(), hash); !own || err != nil {
				t.Errorf("a later run would convert the new file again (%v)", err)
			}
			if list, _ := f.List(context.Background()); len(list.Items)+len(list.Hidden) != 0 {
				t.Errorf("still listed: %+v", list)
			}
			if res := f.replace(); res.Reason != ReasonGone || len(f.moved) != 1 {
				t.Errorf("second time: %+v, bin %v", res, f.moved)
			}
		}
	}
}

func TestReplacePutsEverythingBackWhenAStepFails(t *testing.T) {
	for _, ext := range []string{".avi", ".mp4"} {
		for _, crossDrive := range []bool{false, true} {
			// Step 0 is the bin, the others are the first, second... rename.
			for step := range 6 {
				f := newFixture(t)
				rec := f.video(ext)
				before := f.files()
				if crossDrive {
					f.otherDrive()
				}
				failed := false
				if step == 0 {
					f.move = func(string) error { failed = true; return trash.ErrBinFull }
				} else {
					rename, n := f.rename, 0
					f.rename = func(from, to string) error {
						if n++; n == step {
							failed = true
							return os.ErrPermission
						}
						return rename(from, to)
					}
				}
				res := f.replace()
				name := fmt.Sprintf("%s, other drive %t, step %d", ext, crossDrive, step)
				if !failed {
					if res.Reason != "" {
						t.Errorf("%s: %+v", name, res)
					}
					continue
				}
				if res.Reason == "" && crossDrive && ext == ".mp4" && step == 3 {
					continue // putting the original back worked at the second attempt
				}
				if res.Reason == "" || len(f.moved) != 0 || !maps.Equal(f.files(), before) {
					t.Errorf("%s: %+v, bin %v, files %v", name, res, f.moved, f.files())
				}
				if f.output() != rec.Output {
					t.Errorf("%s: history was not put back", name)
				}
			}
		}
	}
}

func TestReplaceNeverOverwrites(t *testing.T) {
	f := newFixture(t)
	f.video(".avi")
	f.write(filepath.Join(f.dir, "Holidays", "a.mp4"), 7)
	before := f.files()
	if res := f.replace(); res.Reason != ReasonTaken || !maps.Equal(f.files(), before) || len(f.moved) != 0 {
		t.Errorf("%+v, files %v", res, f.files())
	}
}

func TestReplaceWhenTheOriginalIsAlreadyGone(t *testing.T) {
	f := newFixture(t)
	rec := f.video(".avi")
	os.Remove(rec.SourcePath)
	f.CheckCopy = func(_ context.Context, original, _ string) string { return original }
	list, err := f.List(context.Background())
	if err != nil || len(list.Items) != 1 || !list.Items[0].Gone || list.Items[0].Size != 0 {
		t.Fatalf("%+v, %v", list.Items, err)
	}
	if got := f.trashReason("h"); got != ReasonGone {
		t.Errorf("Trash without an original: %q", got)
	}
	if res := f.replace(); res.Reason != "" || !maps.Equal(f.files(), map[string]int64{"Holidays/a.mp4": 40}) || len(f.moved) != 0 {
		t.Errorf("%+v, files %v", res, f.files())
	}
}

func TestReplaceStopsACopyWhenTheVisitorLeaves(t *testing.T) {
	f := newFixture(t)
	f.video(".avi")
	f.otherDrive()
	before := f.files()
	ctx, cancel := context.WithCancel(context.Background())
	f.CheckCopy = func(context.Context, string, string) string { cancel(); return "" }
	res, err := f.Replace(ctx, []string{replaceID})
	if err != nil || res[0].Reason != ReasonFailed || !maps.Equal(f.files(), before) {
		t.Errorf("%+v, %v, files %v", res, err, f.files())
	}
}

func TestFileInUseIsNamedAsTheReason(t *testing.T) {
	f := newFixture(t)
	f.video(".avi")
	f.inUse = func(err error) bool { return errors.Is(err, os.ErrPermission) }
	f.move = func(string) error { return os.ErrPermission }
	before := f.files()
	if res := f.replace(); res.Reason != ReasonInUse || !maps.Equal(f.files(), before) {
		t.Errorf("Replace: %+v, files %v", res, f.files())
	}
	if got := f.trashReason("h"); got != ReasonInUse {
		t.Errorf("Trash: %q", got)
	}
}

func TestReplaceReportsOnlyRealCopies(t *testing.T) {
	for _, crossDrive := range []bool{false, true} {
		f := newFixture(t)
		f.video(".avi")
		if crossDrive {
			f.otherDrive()
		}
		var got []Progress
		f.OnProgress = func(p Progress) { got = append(got, p) }
		if res := f.replace(); res.Reason != "" {
			t.Fatalf("%+v", res)
		}
		var want []Progress
		if crossDrive {
			want = []Progress{{replaceID, 0, 40}, {replaceID, 40, 40}}
		}
		if !slices.Equal(got, want) {
			t.Errorf("other drive %t: %+v", crossDrive, got)
		}
	}
}
