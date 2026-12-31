package fileutil

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

func renameNew(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	// Without flags, Windows neither replaces a file nor copies to another drive.
	err = windows.MoveFileEx(src, dst, 0)
	if errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		return fmt.Errorf("rename: %w: %w", ErrCrossDevice, err)
	}
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}
