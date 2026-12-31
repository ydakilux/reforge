//go:build !windows

package fileutil

import (
	"errors"
	"syscall"
)

// DiskSpace returns the free and total bytes of the drive that holds path.
func DiskSpace(path string) (freeBytes, totalBytes uint64, ok bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, false
	}
	blockSize := uint64(stat.Bsize)
	return stat.Bavail * blockSize, stat.Blocks * blockSize, true
}

// IsDiskFull reports whether err means that a drive has no space left.
func IsDiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }

// IsInUse reports whether err means that another program has a file open. Only
// Windows refuses to move such a file.
func IsInUse(error) bool { return false }
