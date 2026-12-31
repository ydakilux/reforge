//go:build windows

package power

import (
	"runtime"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var procSetThreadExecutionState = syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")

func setExecutionState(flags uintptr) (previous uintptr) {
	previous, _, _ = procSetThreadExecutionState.Call(flags)
	return previous
}

// preventSleep holds the request on a thread of its own: Windows ties it to the
// thread that made it, and goroutines move between threads.
func preventSleep() (allow func()) {
	done, set, cleared := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(cleared)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		setExecutionState(esContinuous | esSystemRequired)
		close(set)
		<-done
		setExecutionState(esContinuous)
	}()
	<-set
	return func() {
		close(done)
		<-cleared
	}
}
