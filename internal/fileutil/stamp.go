package fileutil

import (
	"os"
	"time"
)

// stampSettleTime is how old the last change of a file must be for its stamp to
// be reliable: two writes within the resolution of the clock look the same.
const stampSettleTime = 2 * time.Second

// Stamp identifies the state of a file without reading it. ChangeTime is set by
// the file system on every change, also when a program restores the
// modification date afterwards.
type Stamp struct {
	Size       int64
	ModTime    int64 // Unix nanoseconds
	ChangeTime int64 // in the unit of the operating system
}

// GetStamp returns the stamp of a file. ok is false when it cannot prove that
// the file is unchanged: no change time on this file system (FAT, exFAT), or a
// change that is too recent.
func GetStamp(filePath string) (stamp Stamp, ok bool) {
	info, err := os.Stat(filePath)
	if err != nil {
		return Stamp{}, false
	}
	changed, changedAt, err := changeTime(filePath)
	if err != nil || changed == 0 || time.Since(changedAt) < stampSettleTime {
		return Stamp{}, false
	}
	return Stamp{Size: info.Size(), ModTime: info.ModTime().UnixNano(), ChangeTime: changed}, true
}
