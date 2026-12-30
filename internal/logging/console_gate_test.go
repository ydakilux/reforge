package logging

import (
	"bytes"
	"testing"
)

// Once the TUI owns the terminal, early log lines must not reach it.
func TestConsoleGateStopsAfterClose(t *testing.T) {
	var terminal bytes.Buffer
	gate := NewConsoleGate(&terminal)
	log, flush := SetupEarlyLogging("info", gate, t.TempDir())
	log.Info("before")
	gate.Close()
	log.Info("after")
	_, cleanup := flush("", "", t.TempDir(), false, &bytes.Buffer{})
	cleanup()

	if got := terminal.String(); !bytes.Contains([]byte(got), []byte("before")) || bytes.Contains([]byte(got), []byte("after")) {
		t.Errorf("terminal received %q", got)
	}
}
