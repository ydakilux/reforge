package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Parts of the program created before the TUI keep the early logger: what they
// log later must still reach the screen and the log file.
func TestEarlyLoggerKeepsLoggingAfterFlush(t *testing.T) {
	dir := t.TempDir()
	early, flush := SetupEarlyLogging("info", NewConsoleGate(&bytes.Buffer{}), dir)
	early.Info("before the TUI")
	var screen bytes.Buffer
	_, cleanup := flush("", "", dir, false, &screen)
	early.Warn("GPU failed")
	early.Info(FileOnlyPrefix + "details")
	cleanup()

	files, err := filepath.Glob(filepath.Join(dir, "logs", "*.log"))
	if err != nil || len(files) == 0 {
		t.Fatalf("log files = %v, %v", files, err)
	}
	stored, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"before the TUI", "GPU failed"} {
		if !strings.Contains(screen.String(), want) || !bytes.Contains(stored, []byte(want)) {
			t.Errorf("%q is missing: screen %q, file %q", want, screen.String(), stored)
		}
	}
	if !bytes.Contains(stored, []byte("] details\n")) || bytes.Contains(stored, []byte("FILEONLY")) {
		t.Errorf("the marker must not be stored: %q", stored)
	}
}
