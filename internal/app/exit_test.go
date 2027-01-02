package app

import (
	"os"
	"testing"
	"time"
)

func TestLimitExit(t *testing.T) {
	for _, tc := range []struct {
		name          string
		signal        bool
		notice, limit time.Duration
		lines         int
	}{
		{"second Ctrl+C", true, time.Hour, time.Hour, 1},
		{"time limit", false, 10 * time.Millisecond, 50 * time.Millisecond, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			again := make(chan os.Signal, 1)
			closed := make(chan int, 1)
			lines := 0
			limitExit(again, tc.notice, tc.limit, func(string) { lines++ }, func(code int) { closed <- code })
			if tc.signal {
				again <- os.Interrupt
			}
			select {
			case <-closed:
			case <-time.After(5 * time.Second):
				t.Fatal("the program stays open")
			}
			if lines != tc.lines {
				t.Errorf("%d lines shown, want %d", lines, tc.lines)
			}
		})
	}
}
