//go:build !windows

package fileutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// renameChecked looks for the target first, where the system cannot do both in
// one step.
func renameChecked(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("rename to %s: %w", to, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("rename: %w", err)
	}
	err := os.Rename(from, to)
	if errors.Is(err, syscall.EXDEV) {
		return fmt.Errorf("rename: %w: %w", ErrCrossDevice, err)
	}
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}
