package fileutil

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func renameNew(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		return renameChecked(from, to) // the file system does not know the flag
	}
	if errors.Is(err, unix.EXDEV) {
		return fmt.Errorf("rename: %w: %w", ErrCrossDevice, err)
	}
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}
