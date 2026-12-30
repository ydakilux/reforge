//go:build !windows && !linux

package fileutil

import "time"

// changeTime reports that there is no change time, so files are always hashed.
func changeTime(string) (int64, time.Time, error) {
	return 0, time.Time{}, nil
}
