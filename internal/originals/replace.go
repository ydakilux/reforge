package originals

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
)

const (
	outputDirName = "REFORGED"      // converter.OutputDirName, which this package cannot import
	partSuffix    = ".reforge-part" // not a video extension, so that no run picks it up
	spareSpace    = 64 << 20        // left free on the drive of the original
	syncEvery     = 64 << 20        // so that the progress is what the drive has, not what is in memory
)

// Replace sends the originals with these IDs to the Recycle Bin and moves their
// converted copies into their folders. An original that is already gone only
// gets its copy moved.
func (f *Finder) Replace(ctx context.Context, ids []string) ([]Result, error) {
	return f.each(ctx, ids, f.replaceOne)
}

// placeOf is where the copy goes: the path of the original, with the extension
// of the copy.
func placeOf(rec database.RecentRecord) string {
	return strings.TrimSuffix(rec.SourcePath, filepath.Ext(rec.SourcePath)) + filepath.Ext(rec.OutputPath)
}

// steps undoes what was done so far, the last step first.
type steps []func() error

func (s *steps) add(undo func() error) { *s = append(*s, undo) }

func (s steps) undo() (err error) {
	for i := len(s) - 1; i >= 0; i-- {
		err = errors.Join(err, s[i]())
	}
	return err
}

// replaceOne gives up the original last, when everything else has worked, since
// this is the only step that cannot be undone from here.
func (f *Finder) replaceOne(ctx context.Context, rec database.RecentRecord) Result {
	res := Result{ID: idOf(rec), Path: rec.SourcePath}
	var item Item
	if item, res.Reason = f.inspect(rec, driveCheck{}); res.Reason != "" {
		return res
	}
	if f.busy(rec) {
		res.Reason = ReasonInUse
		return res
	}
	compareWith := rec.SourcePath
	if item.Gone {
		compareWith = ""
	}
	if problem := f.CheckCopy(ctx, compareWith, rec.OutputPath); problem != "" {
		res.Reason, res.Detail = ReasonCopyBad, problem
		return res
	}
	if !item.Gone {
		room, _, err := f.room(rec.SourcePath)
		if err != nil {
			res.Reason, res.Detail = f.refusal(err)
			return res
		}
		if room >= 0 && item.Size > room {
			res.Reason = ReasonBinFull
			return res
		}
	}

	var done steps
	fail := func(reason, detail string) Result {
		// A deleted original cannot be put back, and that matters more.
		if err := done.undo(); err != nil && reason != ReasonDeleted {
			reason, detail = ReasonStuck, strings.TrimPrefix(detail+"; "+err.Error(), "; ")
		}
		res.Reason, res.Detail = reason, detail
		return res
	}

	target := placeOf(rec)
	sameName, err := sameFile(rec.SourcePath, target)
	if err != nil {
		return fail(f.refusal(err))
	}
	if !sameName {
		if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			return fail(ReasonTaken, filepath.Base(target))
		}
	}
	hash, err := fileutil.GetFileHash(rec.OutputPath, f.PartialHash)
	if err != nil {
		return fail(ReasonCopyBad, err.Error())
	}

	from, copied := rec.OutputPath, false
	original, err := f.place(&done, rec.SourcePath, from, target, sameName)
	if errors.Is(err, fileutil.ErrCrossDevice) {
		part := target + partSuffix
		if free, _, ok := fileutil.DiskSpace(filepath.Dir(target)); ok && free < uint64(item.CopySize)+spareSpace {
			return fail(ReasonNoRoom, "")
		}
		if err := f.copyFile(ctx, res.ID, from, part); err != nil {
			return fail(f.refusal(err))
		}
		done.add(func() error { return removeIfThere(part) })
		from, copied = part, true
		original, err = f.place(&done, rec.SourcePath, from, target, sameName)
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return fail(ReasonTaken, filepath.Base(target))
	case err != nil:
		return fail(f.refusal(err))
	case ctx.Err() != nil:
		return fail(ReasonFailed, ctx.Err().Error())
	}

	// From here on, a visitor who leaves must not interrupt the last steps.
	ctx = context.WithoutCancel(ctx)
	if err := f.Store.MoveOutput(ctx, rec.DriveRoot, rec.FileHash, rec.OutputPath, target); err != nil {
		return fail(f.refusal(err))
	}
	done.add(func() error {
		return f.Store.MoveOutput(ctx, rec.DriveRoot, rec.FileHash, target, rec.OutputPath)
	})
	// Not undone: it stays true that Reforge made this file.
	if err := f.Store.AddOwnOutput(ctx, hash); err != nil {
		return fail(f.refusal(err))
	}
	if !item.Gone {
		if err := f.move(original); err != nil {
			return fail(f.refusal(err))
		}
	}
	if copied {
		if err := os.Remove(rec.OutputPath); err != nil {
			res.Detail = "the file in " + outputDirName + " could not be removed: " + err.Error()
		}
	}
	removeEmptyDirs(filepath.Dir(rec.OutputPath))
	return res
}

// place renames the copy to its final path. When the original has that same
// name, it steps aside first. The result is where the original is now.
func (f *Finder) place(done *steps, original, from, target string, sameName bool) (string, error) {
	var own steps
	if sameName {
		aside, err := f.stepAside(original)
		if err != nil {
			return original, err
		}
		path := original
		own.add(func() error { return f.renameBack(aside, path) })
		original = aside
	}
	if err := f.rename(from, target); err != nil {
		if back := own.undo(); back != nil {
			// Not the cross-drive error any more: the caller must not go on.
			return original, fmt.Errorf("%w: %v; %v", errStuck, err, back)
		}
		return original, err
	}
	own.add(func() error { return f.renameBack(target, from) })
	*done = append(*done, own...)
	return original, nil
}

// renameBack tries several times: on Windows, a virus scanner may hold a file
// for a moment.
func (f *Finder) renameBack(from, to string) (err error) {
	for range 5 {
		if err = f.rename(from, to); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// stepAside renames "a.mp4" to "a (original).mp4". It keeps that name in the
// Recycle Bin, so that restoring it does not collide with the new file.
func (f *Finder) stepAside(path string) (string, error) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		aside := base + " (original)" + ext
		if i > 1 {
			aside = fmt.Sprintf("%s (original %d)%s", base, i, ext)
		}
		err := f.rename(path, aside)
		if err == nil || !errors.Is(err, fs.ErrExist) || i == 100 {
			return aside, err
		}
	}
}

func sameFile(a, b string) (bool, error) {
	x, err := os.Lstat(a)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat: %w", err)
	}
	y, err := os.Lstat(b)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat: %w", err)
	}
	return os.SameFile(x, y), nil
}

// copyFile copies to another drive and makes sure the data is on the disk. A
// part file left by a crash is overwritten: its source is still complete.
func (f *Finder) copyFile(ctx context.Context, id, from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeIfThere(to))
		}
	}()
	report := func(n int64) {
		if f.OnProgress != nil {
			f.OnProgress(Progress{ID: id, Copied: n, Size: info.Size()})
		}
	}
	report(0)
	n, err := io.Copy(&countingWriter{out: out, report: report}, contextReader{ctx, in})
	if err == nil && n != info.Size() {
		err = io.ErrUnexpectedEOF
	}
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	_ = os.Chtimes(to, info.ModTime(), info.ModTime()) // only the date shown in folders
	return nil
}

// countingWriter reports what it wrote, and sends it to the disk regularly.
type countingWriter struct {
	out             *os.File
	written, synced int64
	report          func(int64)
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.out.Write(p)
	c.written += int64(n)
	if err == nil && c.written-c.synced >= syncEvery {
		err = c.out.Sync()
		c.synced = c.written
	}
	c.report(c.written)
	return n, err
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove: %w", err)
	}
	return nil
}

// removeEmptyDirs removes dir and its parents up to the output folder, as long
// as they are empty.
func removeEmptyDirs(dir string) {
	inside := false
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		inside = inside || filepath.Base(d) == outputDirName
	}
	for inside {
		if os.Remove(dir) != nil || filepath.Base(dir) == outputDirName {
			return
		}
		dir = filepath.Dir(dir)
	}
}
