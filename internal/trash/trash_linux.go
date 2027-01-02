//go:build linux

package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The layout follows the freedesktop.org trash specification 1.0, so that the
// file manager can restore the files.

func room(path string) (free, limit int64, err error) {
	if _, _, err := trashDir(path); err != nil {
		return 0, 0, err
	}
	return Unlimited, Unlimited, nil
}

func move(path string) error {
	dir, top, err := trashDir(path)
	if err != nil {
		return err
	}
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return fmt.Errorf("%w: %w", ErrNoBin, err)
		}
	}
	original := path
	if top != "" {
		if original, err = filepath.Rel(top, path); err != nil {
			return fmt.Errorf("path: %w", err)
		}
	}
	name, infoPath, err := reserveName(dir, filepath.Base(path), original)
	if err != nil {
		return err
	}
	// Only a rename: it fails instead of copying when the trash is elsewhere.
	if err := os.Rename(path, filepath.Join(dir, "files", name)); err != nil {
		_ = os.Remove(infoPath)
		if errors.Is(err, syscall.EXDEV) {
			return ErrNoBin
		}
		return fmt.Errorf("move to trash: %w", err)
	}
	return nil
}

// reserveName creates the information file for a free name in the trash.
func reserveName(dir, base, original string) (name, infoPath string, err error) {
	ext := filepath.Ext(base)
	name = base
	for i := 2; ; i++ {
		infoPath = filepath.Join(dir, "info", name+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			if _, statErr := os.Lstat(filepath.Join(dir, "files", name)); errors.Is(statErr, fs.ErrNotExist) {
				_, err = fmt.Fprintf(f, "[Trash Info]\nPath=%s\nDeletionDate=%s\n",
					(&url.URL{Path: original}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
				if err = errors.Join(err, f.Close()); err != nil {
					_ = os.Remove(infoPath)
					return "", "", fmt.Errorf("write trash information: %w", err)
				}
				return name, infoPath, nil
			}
			_ = f.Close()
			_ = os.Remove(infoPath)
		} else if !errors.Is(err, fs.ErrExist) {
			return "", "", fmt.Errorf("write trash information: %w", err)
		}
		name = strings.TrimSuffix(base, ext) + "." + strconv.Itoa(i) + ext
	}
}

// trashDir returns the trash for path, and the top folder of its drive when it
// is not the trash in the home folder.
func trashDir(path string) (dir, top string, err error) {
	device, err := deviceOf(path)
	if err != nil {
		return "", "", err
	}
	if home := homeTrash(); home != "" {
		if d, err := deviceOf(nearestExisting(home)); err == nil && d == device {
			return home, "", nil
		}
	}
	top = filepath.Dir(path)
	for top != filepath.Dir(top) {
		d, err := deviceOf(filepath.Dir(top))
		if err != nil || d != device {
			break
		}
		top = filepath.Dir(top)
	}
	uid := strconv.Itoa(os.Getuid())
	shared := filepath.Join(top, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&fs.ModeSticky != 0 {
		return filepath.Join(shared, uid), top, nil
	}
	dir = filepath.Join(top, ".Trash-"+uid)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", "", fmt.Errorf("%w: %w", ErrNoBin, err)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", "", ErrNoBin
	}
	return dir, top, nil
}

func homeTrash() string {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash")
}

func nearestExisting(path string) string {
	for path != filepath.Dir(path) {
		if _, err := os.Stat(path); err == nil {
			break
		}
		path = filepath.Dir(path)
	}
	return path
}

func deviceOf(path string) (uint64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, fmt.Errorf("stat: %w", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("no device number for %s", path)
	}
	return uint64(st.Dev), nil //nolint:unconvert // the type depends on the architecture
}
