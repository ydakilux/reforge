//go:build linux

package fileutil

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// changeTime returns the status change time (ctime) of a file.
func changeTime(filePath string) (int64, time.Time, error) {
	var st unix.Stat_t
	if err := unix.Stat(filePath, &st); err != nil {
		return 0, time.Time{}, fmt.Errorf("stat: %w", err)
	}
	return st.Ctim.Nano(), time.Unix(0, st.Ctim.Nano()), nil
}
