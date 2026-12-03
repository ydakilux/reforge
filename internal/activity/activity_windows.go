//go:build windows

package activity

import (
	"syscall"
	"time"
	"unsafe"
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

const (
	qunsBusy                 = 2 // Fullscreen app or presentation/video
	qunsRunningD3DFullScreen = 3 // Direct3D exclusive fullscreen game
	qunsPresentationMode     = 4 // Presentation mode
)

var (
	user32                        = syscall.NewLazyDLL("user32.dll")
	procGetLastInputInfo          = user32.NewProc("GetLastInputInfo")
	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procGetTickCount              = kernel32.NewProc("GetTickCount")
	shell32                       = syscall.NewLazyDLL("shell32.dll")
	procSHQueryUserNotificationSt = shell32.NewProc("SHQueryUserNotificationState")
)

// IdleDuration returns how long the local user has been inactive (no keyboard,
// mouse, or fullscreen video/game activity) and true when supported.
func IdleDuration() (time.Duration, bool) {
	if isFullscreenOrBusyAppActive() {
		return 0, true
	}
	if err := procGetLastInputInfo.Find(); err != nil {
		return 0, false
	}
	var lii lastInputInfo
	lii.cbSize = uint32(unsafe.Sizeof(lii))
	r1, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if r1 == 0 {
		return 0, false
	}
	nowTick, _, _ := procGetTickCount.Call()
	// Unsigned 32-bit subtraction handles the 49.7-day GetTickCount wraparound cleanly.
	elapsedMs := uint32(nowTick) - lii.dwTime
	return time.Duration(elapsedMs) * time.Millisecond, true
}

func isFullscreenOrBusyAppActive() bool {
	if err := procSHQueryUserNotificationSt.Find(); err != nil {
		return false
	}
	var state int32
	hr, _, _ := procSHQueryUserNotificationSt.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return false
	}
	return state == qunsRunningD3DFullScreen || state == qunsPresentationMode || state == qunsBusy
}
