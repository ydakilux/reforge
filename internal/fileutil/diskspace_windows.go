//go:build windows

package fileutil

import (
	"errors"
	"syscall"
	"unsafe"
)

var procGetDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// DiskSpace returns the free and total bytes of the drive that holds path.
func DiskSpace(path string) (freeBytes, totalBytes uint64, ok bool) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, false
	}
	var avail, total, free uint64
	ret, _, _ := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&free)),
	)
	return avail, total, ret != 0
}

const (
	errorHandleDiskFull = syscall.Errno(39)
	errorDiskFull       = syscall.Errno(112)
)

// IsDiskFull reports whether err means that a drive has no space left.
func IsDiskFull(err error) bool {
	return errors.Is(err, errorDiskFull) || errors.Is(err, errorHandleDiskFull)
}

// IsInUse reports whether err means that another program has a file open.
func IsInUse(err error) bool {
	for _, code := range []syscall.Errno{
		32,         // ERROR_SHARING_VIOLATION
		33,         // ERROR_LOCK_VIOLATION
		0x80070020, // the first one, from the Windows shell
		0x80270027, // COPYENGINE_E_SHARING_VIOLATION_SRC
	} {
		if errors.Is(err, code) {
			return true
		}
	}
	return false
}
