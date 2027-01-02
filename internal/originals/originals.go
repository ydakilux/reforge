// Package originals finds the source videos that are no longer needed because
// their converted copy is in place, and sends the chosen ones to the Recycle Bin.
package originals

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/trash"
)

// Reasons why an original is not offered, or was not moved.
const (
	ReasonGone        = "gone"         // the original is no longer there
	ReasonChanged     = "changed"      // the original is not the file that was converted
	ReasonCopyMissing = "copy_missing" // the copy is not where Reforge saved it
	ReasonCopyChanged = "copy_changed" // the copy is not the file that Reforge wrote
	ReasonLowQuality  = "low_quality"  // the measured quality is below the minimum
	ReasonOffline     = "offline"      // a drive is not connected
	ReasonCopyBad     = "copy_bad"     // the copy cannot be read or lacks footage
	ReasonNoBin       = "no_bin"       // the drive has no Recycle Bin
	ReasonBinFull     = "bin_full"     // the file does not fit in the Recycle Bin
	ReasonFailed      = "failed"       // the system refused the move
	ReasonTaken       = "taken"        // another file has the name that the copy would get
	ReasonNoRoom      = "no_room"      // the drive of the original has no room for the copy
	ReasonInUse       = "in_use"       // another program has one of the files open
	ReasonDenied      = "denied"       // Reforge may not change these files
	ReasonStuck       = "stuck"        // a step failed, and so did putting everything back
	ReasonDeleted     = "deleted"      // the system deleted the original for good
	ReasonUnknown     = "unknown"      // no such conversion
)

const (
	clockTolerance = 2 * time.Second // FAT stores times in steps of two seconds
	allRecords     = -1
	metricVMAF     = "vmaf"
)

var (
	errStuck       = errors.New("could not put everything back")
	errShellDenied = syscall.Errno(0x80070005) // E_ACCESSDENIED, from the Windows shell
)

// Item is a conversion whose copy still has to take the place of its original.
type Item struct {
	ID          string  `json:"id"`
	Path        string  `json:"path"`
	CopyPath    string  `json:"copyPath"`
	Size        int64   `json:"size"`
	CopySize    int64   `json:"copySize"`
	SourceCodec string  `json:"sourceCodec"`
	TargetCodec string  `json:"targetCodec"`
	Metric      string  `json:"metric"` // "vmaf", "ssim", or "" when the quality was not measured
	Score       float64 `json:"score"`
	ScoreMin    float64 `json:"scoreMin"`
	ConvertedAt string  `json:"convertedAt"`
	Drive       string  `json:"drive"`
	Run         int64   `json:"run"`  // run that made the copy, 0 when not known
	Gone        bool    `json:"gone"` // the original is not there any more: only the copy can be moved
}

// Bin describes the Recycle Bin of a drive that holds originals.
type Bin struct {
	Drive     string `json:"drive"`
	Available bool   `json:"available"`
	Room      int64  `json:"room"`  // bytes, or trash.Unlimited
	Limit     int64  `json:"limit"` // room when the bin is empty
}

// Listing is the answer to "what can go?".
type Listing struct {
	Items  []Item         `json:"items"`
	Hidden map[string]int `json:"hidden"` // number of originals held back, by reason
	Bins   []Bin          `json:"bins"`
}

// Result is the outcome for one chosen original. Reason is "" when it was moved.
type Result struct {
	ID     string `json:"id"`
	Path   string `json:"-"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
	Text   string `json:"text,omitempty"` // the reason and what to do, for the user

	need int64 // size of an original that does not fit in bin
	bin  Bin
}

// Progress is how far the copy of a new file to another drive is.
type Progress struct {
	ID     string `json:"id"`
	Copied int64  `json:"copied"`
	Size   int64  `json:"size"`
}

// Finder looks for originals in the conversion history.
type Finder struct {
	Store   database.Store
	MinVMAF float64
	// CheckCopy returns what is wrong with a converted copy, or "". Without an
	// original it only checks that the copy can be read.
	CheckCopy func(ctx context.Context, original, copyPath string) string

	// PartialHash is the use_partial_hash setting.
	PartialHash bool

	// OnProgress, if set, follows a copy to another drive. Moves on one drive
	// are immediate and never call it.
	OnProgress func(Progress)

	room   func(string) (free, limit int64, err error) // replaced in tests
	move   func(string) error
	rename func(from, to string) error
	inUse  func(error) bool
}

// New returns a Finder that uses the Recycle Bin of the system.
func New(store database.Store, minVMAF float64, partialHash bool, checkCopy func(ctx context.Context, original, copyPath string) string) *Finder {
	return &Finder{Store: store, MinVMAF: minVMAF, CheckCopy: checkCopy, PartialHash: partialHash, room: trash.Room, move: trash.Move, rename: fileutil.RenameNew, inUse: fileutil.IsInUse}
}

// List returns the originals that can go, the largest first.
func (f *Finder) List(ctx context.Context) (Listing, error) {
	records, err := f.records(ctx)
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Items: []Item{}, Hidden: map[string]int{}, Bins: []Bin{}}
	drives := driveCheck{}
	binFor := map[string]string{} // drive -> one original on it
	for _, rec := range records {
		item, reason := f.inspect(rec, drives)
		switch reason {
		case "":
			out.Items = append(out.Items, item)
			if !item.Gone {
				binFor[item.Drive] = item.Path
			}
		case ReasonGone: // nothing left to do
		default:
			out.Hidden[reason]++
		}
	}
	slices.SortStableFunc(out.Items, func(a, b Item) int {
		switch {
		case a.Size > b.Size:
			return -1
		case a.Size < b.Size:
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	for drive, path := range binFor {
		out.Bins = append(out.Bins, f.binOf(drive, path))
	}
	slices.SortFunc(out.Bins, func(a, b Bin) int { return strings.Compare(a.Drive, b.Drive) })
	return out, nil
}

func (f *Finder) binOf(drive, path string) Bin {
	free, limit, err := f.room(path)
	return Bin{Drive: drive, Available: err == nil, Room: free, Limit: limit}
}

// OfRun returns the items that one run converted.
func OfRun(items []Item, run int64) []Item {
	return slices.DeleteFunc(slices.Clone(items), func(x Item) bool { return x.Run != run })
}

// TotalSize returns the size of the originals together.
func TotalSize(items []Item) (total int64) {
	for _, x := range items {
		total += x.Size
	}
	return total
}

// Trash sends the originals with these IDs to the Recycle Bin. Each one is
// checked again just before, because the page may have been open for days.
func (f *Finder) Trash(ctx context.Context, ids []string) ([]Result, error) {
	return f.each(ctx, ids, f.trashOne)
}

func (f *Finder) each(ctx context.Context, ids []string, fn func(context.Context, database.RecentRecord) Result) ([]Result, error) {
	records, err := f.records(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]database.RecentRecord, len(records))
	for _, rec := range records {
		byID[idOf(rec)] = rec
	}
	results := make([]Result, 0, len(ids))
	for _, id := range ids {
		if ctx.Err() != nil {
			break // the visitor left: do not go on unseen
		}
		res := Result{ID: id, Reason: ReasonUnknown}
		if rec, ok := byID[id]; ok {
			res = fn(ctx, rec)
		}
		if res.Reason == ReasonBinFull {
			res.need, res.bin = byID[id].OriginalSize, f.binOf(byID[id].DriveRoot, res.Path)
		}
		res.Text = explain(res)
		results = append(results, res)
	}
	return results, nil
}

func (f *Finder) trashOne(ctx context.Context, rec database.RecentRecord) Result {
	res := Result{ID: idOf(rec), Path: rec.SourcePath}
	item, reason := f.inspect(rec, driveCheck{})
	if item.Gone {
		reason = ReasonGone
	}
	if res.Reason = reason; reason != "" {
		return res
	}
	if f.busy(rec) {
		res.Reason = ReasonInUse
		return res
	}
	if problem := f.CheckCopy(ctx, rec.SourcePath, rec.OutputPath); problem != "" {
		res.Reason, res.Detail = ReasonCopyBad, problem
		return res
	}
	if ctx.Err() != nil {
		res.Reason, res.Detail = ReasonFailed, ctx.Err().Error()
		return res
	}
	if err := f.move(rec.SourcePath); err != nil {
		res.Reason, res.Detail = f.refusal(err)
	}
	return res
}

// busy reports whether another program keeps the original or its copy from
// being read. The check of the copy would give a misleading reason.
func (f *Finder) busy(rec database.RecentRecord) bool {
	for _, path := range []string{rec.SourcePath, rec.OutputPath} {
		file, err := os.Open(path)
		if err == nil {
			_ = file.Close()
		} else if f.inUse(err) {
			return true
		}
	}
	return false
}

// refusal turns an error into the reason for the user.
func (f *Finder) refusal(err error) (reason, detail string) {
	switch {
	case errors.Is(err, errStuck):
		return ReasonStuck, err.Error()
	case errors.Is(err, trash.ErrDeleted):
		return ReasonDeleted, ""
	case errors.Is(err, trash.ErrBinFull):
		return ReasonBinFull, ""
	case errors.Is(err, trash.ErrNoBin):
		return ReasonNoBin, ""
	case f.inUse(err):
		return ReasonInUse, ""
	case errors.Is(err, fs.ErrPermission), errors.Is(err, errShellDenied):
		return ReasonDenied, ""
	}
	return ReasonFailed, err.Error()
}

// records returns the kept conversions. When a path was converted several times
// with different contents, only the latest record describes the file that is
// there now, so the older ones are left out.
func (f *Finder) records(ctx context.Context) ([]database.RecentRecord, error) {
	all, err := f.Store.GetRecent(ctx, "", allRecords)
	if err != nil {
		return nil, fmt.Errorf("read conversions: %w", err)
	}
	seen := make(map[string]bool, len(all))
	kept := make([]database.RecentRecord, 0, len(all))
	for _, rec := range all {
		key := pathKey(rec.SourcePath)
		if rec.SourcePath == "" || seen[key] {
			continue
		}
		seen[key] = true
		if rec.Error == "" && rec.OutputPath != "" && !database.IsSkipNote(rec.Note) && !database.IsDiscardNote(rec.Note) {
			kept = append(kept, rec)
		}
	}
	return kept, nil
}

// inspect compares a record with the files on disk. The reason is "" when the
// original can go.
func (f *Finder) inspect(rec database.RecentRecord, drives driveCheck) (Item, string) {
	if pathKey(placeOf(rec)) == pathKey(rec.OutputPath) {
		return Item{}, ReasonGone // replaced earlier
	}
	if !drives.online(rec.SourcePath) {
		return Item{}, ReasonOffline
	}
	src, err := os.Lstat(rec.SourcePath)
	if errors.Is(err, fs.ErrNotExist) {
		return f.inspectCopyOnly(rec, drives)
	}
	if err != nil {
		return Item{}, ReasonOffline
	}
	if !src.Mode().IsRegular() || src.Size() != rec.OriginalSize || changedSince(src, rec.ConvertedAt) {
		return Item{}, ReasonChanged
	}
	if !drives.online(rec.OutputPath) {
		return Item{}, ReasonOffline
	}
	dst, err := os.Lstat(rec.OutputPath)
	if errors.Is(err, fs.ErrNotExist) {
		return Item{}, ReasonCopyMissing
	}
	if err != nil {
		return Item{}, ReasonOffline
	}
	if !dst.Mode().IsRegular() || dst.Size() == 0 || dst.Size() != rec.ConvertedSize || os.SameFile(src, dst) {
		return Item{}, ReasonCopyChanged
	}
	item := newItem(rec, dst)
	item.Size = src.Size()
	if item.Metric == metricVMAF && item.Score < f.MinVMAF {
		return Item{}, ReasonLowQuality
	}
	return item, ""
}

// inspectCopyOnly handles an original that is gone. Its copy is offered when it
// still is where Reforge saved it and its place next to the others is free.
// Otherwise the user has already sorted it out, and nothing is reported.
func (f *Finder) inspectCopyOnly(rec database.RecentRecord, drives driveCheck) (Item, string) {
	if !drives.online(rec.OutputPath) {
		return Item{}, ReasonGone
	}
	dst, err := os.Lstat(rec.OutputPath)
	if err != nil || !dst.Mode().IsRegular() || dst.Size() == 0 || dst.Size() != rec.ConvertedSize {
		return Item{}, ReasonGone
	}
	if dir, err := os.Stat(filepath.Dir(rec.SourcePath)); err != nil || !dir.IsDir() {
		return Item{}, ReasonGone
	}
	if _, err := os.Lstat(placeOf(rec)); !errors.Is(err, fs.ErrNotExist) {
		return Item{}, ReasonGone
	}
	item := newItem(rec, dst)
	item.Gone = true
	return item, ""
}

func newItem(rec database.RecentRecord, copyInfo fs.FileInfo) Item {
	item := Item{
		ID: idOf(rec), Path: rec.SourcePath, CopyPath: rec.OutputPath, CopySize: copyInfo.Size(),
		SourceCodec: rec.SourceCodec, TargetCodec: rec.TargetCodec,
		ConvertedAt: rec.ConvertedAt, Drive: rec.DriveRoot, Run: rec.RunID,
	}
	if rec.VMAFScore > 0 {
		item.Metric, item.Score, item.ScoreMin = rec.QualityMetric, rec.VMAFScore, rec.VMAFMin
		if item.Metric == "" {
			item.Metric = metricVMAF
		}
	}
	return item
}

func changedSince(info fs.FileInfo, convertedAt string) bool {
	at, err := time.Parse(time.RFC3339, convertedAt)
	return err == nil && info.ModTime().After(at.Add(clockTolerance))
}

func idOf(rec database.RecentRecord) string {
	return rec.FileHash + ":" + rec.DriveRoot
}

func pathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// driveCheck remembers which Windows drives answer, so that a disconnected
// network drive is waited for once instead of once per file.
type driveCheck map[string]bool

func (d driveCheck) online(path string) bool {
	vol := filepath.VolumeName(path)
	if vol == "" {
		return true
	}
	online, known := d[vol]
	if !known {
		_, err := os.Stat(vol + string(filepath.Separator))
		online = err == nil
		d[vol] = online
	}
	return online
}
