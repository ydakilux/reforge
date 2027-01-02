// Package trash moves files to the Recycle Bin (the trash on Linux). It never
// deletes: when a file cannot be recovered afterwards, Move refuses it.
package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var (
	// ErrNoBin means that the drive of the file has no Recycle Bin, or that it is turned off.
	ErrNoBin = errors.New("no Recycle Bin on this drive")
	// ErrBinFull means that the file does not fit in the Recycle Bin. Windows
	// would delete it, or older files in the bin, for good.
	ErrBinFull = errors.New("not enough room in the Recycle Bin")
	// ErrDeleted means that the system deleted the file for good all the same.
	ErrDeleted = errors.New("the system deleted the file without the Recycle Bin")
)

// Unlimited is the room of a trash without a maximum size.
const Unlimited = -1

// Room returns how many bytes the bin of the drive that holds path can still
// take without losing older files, and how many it holds when it is empty. Both
// can be Unlimited.
func Room(path string) (free, limit int64, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, 0, fmt.Errorf("path: %w", err)
	}
	return room(abs)
}

// Move sends one regular file to the Recycle Bin. When it returns an error, the
// file is still in place, except for ErrDeleted.
func Move(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("path: %w", err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", abs)
	}
	free, _, err := room(abs)
	if err != nil {
		return err
	}
	if free != Unlimited && info.Size() > free {
		return ErrBinFull
	}
	return move(abs)
}
