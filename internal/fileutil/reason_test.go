package fileutil

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestReason(t *testing.T) {
	_, missing := os.Open(t.TempDir() + "/missing")
	for want, err := range map[string]error{
		"": nil,
		"it no longer exists, or its drive is not connected": fmt.Errorf("open: %w", missing),
		"access is refused":                         os.ErrPermission,
		"another Reforge is writing to the history": errors.New("update: database is locked (5) (SQLITE_BUSY)"),
		"something new":                             errors.New("something new."),
	} {
		if got := Reason(err); got != want {
			t.Errorf("Reason(%v) = %q, want %q", err, got, want)
		}
	}
}
