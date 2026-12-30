//go:build windows

package fileutil

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileBasicInfo mirrors FILE_BASIC_INFO.
type fileBasicInfo struct {
	CreationTime, LastAccessTime, LastWriteTime, ChangeTime windows.Filetime
	FileAttributes                                          uint32
	_                                                       uint32
}

// changeTime returns the NTFS/ReFS change time of a file, 0 when there is none.
func changeTime(filePath string) (int64, time.Time, error) {
	path, err := windows.UTF16PtrFromString(filePath)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("path: %w", err)
	}
	h, err := windows.CreateFile(path, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("open: %w", err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck

	var info fileBasicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return 0, time.Time{}, fmt.Errorf("file information: %w", err)
	}
	ct := info.ChangeTime
	return int64(ct.HighDateTime)<<32 | int64(ct.LowDateTime), time.Unix(0, ct.Nanoseconds()), nil
}
