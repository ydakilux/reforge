package originals

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
)

// More reasons, for duplicates.
const (
	ReasonDifferent = "different" // the two files are not the same byte for byte
	ReasonLast      = "last"      // no other copy is left
	ReasonReplaced  = "replaced"  // the other copy was converted and replaced, so nothing can be compared
	ReasonKeptLost  = "kept_lost" // the copy that stays disappeared during the move
)

// Duplicate is a video with the same content as another one, which stays.
type Duplicate struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Kept  string `json:"kept"`
	Size  int64  `json:"size"`
	Drive string `json:"drive"`
	Run   int64  `json:"run"` // latest run that found it
}

// DuplicateListing is the answer to "which copies can go?".
type DuplicateListing struct {
	Items  []Duplicate    `json:"items"` // copies of the same video follow each other
	Hidden map[string]int `json:"hidden"`
	Bins   []Bin          `json:"bins"`
}

// DuplicatesOfRun returns the items that one run found.
func DuplicatesOfRun(items []Duplicate, run int64) []Duplicate {
	return slices.DeleteFunc(slices.Clone(items), func(x Duplicate) bool { return x.Run != run })
}

// Duplicates lists the copies that can go. It only looks at sizes and dates:
// the contents are compared just before a copy goes.
func (f *Finder) Duplicates(ctx context.Context) (DuplicateListing, error) {
	out := DuplicateListing{Items: []Duplicate{}, Hidden: map[string]int{}, Bins: []Bin{}}
	groups, err := f.duplicateGroups(ctx)
	if err != nil {
		return out, err
	}
	drives, binFor := driveCheck{}, map[string]string{}
	for _, g := range groups {
		items, hidden := g.inspect(drives)
		out.Items = append(out.Items, items...)
		for reason, n := range hidden {
			out.Hidden[reason] += n
		}
		for _, x := range items {
			binFor[x.Drive] = x.Path
		}
	}
	for drive, path := range binFor {
		out.Bins = append(out.Bins, f.binOf(drive, path))
	}
	slices.SortFunc(out.Bins, func(a, b Bin) int { return strings.Compare(a.Drive, b.Drive) })
	return out, nil
}

// duplicateGroup is every known place of one content on one drive. The first
// that is still there stays, so the one that was converted comes first.
type duplicateGroup struct {
	places []database.Duplicate // SameAs is not used here
}

func (f *Finder) duplicateGroups(ctx context.Context) ([]*duplicateGroup, error) {
	rows, err := f.Store.GetDuplicates(ctx)
	if err != nil {
		return nil, fmt.Errorf("read duplicates: %w", err)
	}
	var groups []*duplicateGroup
	byContent := map[string]*duplicateGroup{}
	// All the videos that were there first, then their copies.
	for _, first := range []bool{true, false} {
		for _, row := range rows {
			key := row.DriveRoot + "|" + row.FileHash
			g := byContent[key]
			if g == nil {
				g = &duplicateGroup{}
				byContent[key], groups = g, append(groups, g)
			}
			if first {
				row.Path = row.SameAs
			}
			known := slices.IndexFunc(g.places, func(p database.Duplicate) bool { return pathKey(p.Path) == pathKey(row.Path) })
			if known < 0 {
				g.places = append(g.places, row)
			} else if row.FoundAt > g.places[known].FoundAt {
				g.places[known].FoundAt = row.FoundAt
			}
		}
	}
	slices.SortStableFunc(groups, func(a, b *duplicateGroup) int {
		return cmp.Or(-cmp.Compare(a.places[0].Size, b.places[0].Size), strings.Compare(a.places[0].Path, b.places[0].Path))
	})
	return groups, nil
}

// inspect compares the group with the files on disk. hidden counts the copies
// that are there but cannot be offered.
func (g *duplicateGroup) inspect(drives driveCheck) (items []Duplicate, hidden map[string]int) {
	hidden = map[string]int{}
	type file struct {
		database.Duplicate
		info fs.FileInfo
		real string
	}
	var present []file
	offline, replaced := 0, false
	for _, p := range g.places {
		if !drives.online(p.Path) {
			offline++
			continue
		}
		info, err := os.Lstat(p.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// The new file can have another extension than the original.
			_, err := os.Lstat(strings.TrimSuffix(p.Path, filepath.Ext(p.Path)) + ".mp4")
			replaced = replaced || err == nil
			continue
		case err != nil:
			offline++
			continue
		case !info.Mode().IsRegular() || info.Size() != p.Size || info.Size() == 0 || changedSince(info, p.FoundAt):
			replaced = true
			continue
		}
		real, err := filepath.EvalSymlinks(p.Path)
		if err != nil {
			offline++
			continue
		}
		// Two names of one file, such as a hard link: removing one frees nothing,
		// and can remove the other.
		if slices.ContainsFunc(present, func(o file) bool { return os.SameFile(o.info, info) || pathKey(o.real) == pathKey(real) }) {
			continue
		}
		present = append(present, file{p, info, real})
	}
	switch {
	case len(present) == 0:
	case len(present) == 1 && offline > 0:
		hidden[ReasonOffline]++
	case len(present) == 1 && replaced:
		hidden[ReasonReplaced]++
	case len(present) > 1:
		for _, x := range present[1:] {
			items = append(items, Duplicate{
				ID: duplicateID(x.Path), Path: x.Path, Kept: present[0].Path, Size: x.Size, Drive: x.DriveRoot, Run: x.RunID,
			})
		}
	}
	return items, hidden
}

func duplicateID(path string) string {
	sum := sha256.Sum256([]byte(pathKey(path)))
	return fmt.Sprintf("%x", sum[:12])
}

// TrashDuplicates sends the copies with these IDs to the Recycle Bin, each after
// a comparison of every byte with the copy that stays. That one is chosen here,
// so that no request can remove the last copy.
func (f *Finder) TrashDuplicates(ctx context.Context, ids []string) ([]Result, error) {
	results := make([]Result, 0, len(ids))
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		// Read again each time: the previous one may have changed the group.
		groups, err := f.duplicateGroups(ctx)
		if err != nil {
			return nil, err
		}
		res := Result{ID: id, Reason: ReasonUnknown}
		for _, g := range groups {
			i := slices.IndexFunc(g.places, func(p database.Duplicate) bool { return duplicateID(p.Path) == id })
			if i < 0 {
				continue
			}
			items, hidden := g.inspect(driveCheck{})
			at := slices.IndexFunc(items, func(x Duplicate) bool { return x.ID == id })
			if at >= 0 {
				res = f.trashDuplicate(ctx, items[at])
				break
			}
			res.Path, res.Reason = g.places[i].Path, ReasonLast
			for reason := range hidden {
				res.Reason = reason
			}
		}
		res.Text = explainDuplicate(res)
		results = append(results, res)
	}
	return results, nil
}

func (f *Finder) trashDuplicate(ctx context.Context, x Duplicate) Result {
	res := Result{ID: x.ID, Path: x.Path}
	fail := func(reason, detail string) Result {
		res.Reason, res.Detail = reason, detail
		if reason == ReasonBinFull {
			res.need, res.bin = x.Size, f.binOf(x.Drive, x.Path)
		}
		return res
	}
	// Before the comparison, which takes long: a network drive has no bin.
	room, _, err := f.room(x.Path)
	if err != nil {
		return fail(f.refusal(err))
	}
	if room >= 0 && x.Size > room {
		return fail(ReasonBinFull, "")
	}
	before, err := statAll(x.Path, x.Kept)
	if err != nil {
		return fail(f.refusal(err))
	}
	same, err := fileutil.SameContent(ctx, x.Path, x.Kept, func(read int64) {
		if f.OnProgress != nil {
			f.OnProgress(Progress{ID: x.ID, Copied: read, Size: x.Size})
		}
	})
	if err != nil {
		return fail(f.refusal(err))
	}
	if !same {
		return fail(ReasonDifferent, "")
	}
	after, err := statAll(x.Path, x.Kept)
	if err != nil {
		return fail(f.refusal(err))
	}
	for i := range after {
		if !os.SameFile(before[i], after[i]) || before[i].Size() != after[i].Size() || !before[i].ModTime().Equal(after[i].ModTime()) {
			return fail(ReasonDifferent, "")
		}
	}
	if ctx.Err() != nil {
		return fail(ReasonFailed, ctx.Err().Error())
	}
	if err := f.move(x.Path); err != nil {
		return fail(f.refusal(err))
	}
	if _, err := os.Lstat(x.Kept); err != nil {
		return fail(ReasonKeptLost, "")
	}
	return res
}

func statAll(paths ...string) ([]fs.FileInfo, error) {
	infos := make([]fs.FileInfo, len(paths))
	for i, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("stat: %w", err)
		}
		infos[i] = info
	}
	return infos, nil
}

// explainDuplicate is explain for a copy that stayed.
func explainDuplicate(res Result) string {
	switch res.Reason {
	case "", ReasonBinFull:
		if res.Reason == ReasonBinFull && !res.bin.Available {
			return explainDuplicate(Result{Reason: ReasonNoBin})
		}
		return explain(res)
	case ReasonNoBin:
		return i18n.T("The drive of this copy has no Recycle Bin, as on network drives and USB sticks, or it is turned off. The copy could not be restored, so nothing was removed. Delete it by hand if you are sure.")
	case ReasonInUse:
		return i18n.T("One of the two videos is open in another program, often a video player. Nothing was removed. Close that program, then try again.")
	case ReasonDifferent:
		return i18n.T("The two videos are not exactly the same, or one was changed meanwhile. Nothing was removed. Watch both before you delete one.")
	case ReasonLast:
		return i18n.T("No other copy of this video is left, so it stays.")
	case ReasonReplaced:
		return i18n.T("The other copy was changed, or replaced by its converted file, so Reforge can no longer compare them. Nothing was removed. Watch both before you delete one.")
	case ReasonKeptLost:
		return i18n.T("The copy that had to stay disappeared during the move. Open the Recycle Bin and restore this video.")
	case ReasonDeleted:
		return i18n.T("Windows deleted this copy without using the Recycle Bin. The other copy is safe.")
	case ReasonOffline:
		return i18n.T("Reforge cannot reach one of the two videos. Nothing was removed. Connect the drive, then try again.")
	case ReasonDenied:
		return explain(res)
	case ReasonUnknown:
		return i18n.T("This copy is no longer in the list. Nothing was removed.")
	}
	return i18n.T("The comparison or the move did not finish. Nothing was removed. Try again later. Details: %s", res.Detail)
}

// DuplicatesBinWarning is BinWarning for copies.
func DuplicatesBinWarning(bin Bin, need int64) string {
	switch {
	case need <= 0 || bin.Available && (bin.Room < 0 || need <= bin.Room):
		return ""
	case !bin.Available:
		return i18n.T("%s has no Recycle Bin: its duplicates stay in place, because they could not be restored.", bin.Drive)
	}
	return i18n.T("%s: these duplicates need %s in the Recycle Bin, which has %s left. Those that do not fit stay as they are.",
		bin.Drive, fileutil.FormatBytes(need), fileutil.FormatBytes(bin.Room)) + " " + binTip(bin, need)
}
