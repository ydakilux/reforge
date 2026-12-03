//go:build !windows

package activity

import "time"

// IdleDuration returns (0, false) on platforms without desktop input idle polling.
func IdleDuration() (time.Duration, bool) {
	return 0, false
}
