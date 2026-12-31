//go:build windows

package power

import (
	"runtime"
	"testing"
)

func TestWindowsAcceptsTheRequest(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if setExecutionState(esContinuous|esSystemRequired) == 0 {
		t.Fatal("Windows refused the request to stay awake")
	}
	if got := setExecutionState(esContinuous); got != esContinuous|esSystemRequired {
		t.Fatalf("state = %#x, want the request to be active", got)
	}
}
