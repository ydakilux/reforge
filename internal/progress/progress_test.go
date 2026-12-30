package progress

import (
	"testing"
	"time"
)

func TestRemaining(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  Run
		want time.Duration
		ok   bool
	}{
		{"nothing known", Run{TotalFiles: 10}, 0, false},
		{"first file half done", Run{
			Elapsed: time.Minute, TotalFiles: 10, TotalBytes: 1000,
			Active: []Job{{Pct: 50, Elapsed: time.Minute}},
		}, 19 * time.Minute, true},
		{"one of ten done", Run{
			Elapsed: 2 * time.Minute, TotalFiles: 10, DoneFiles: 1, TotalBytes: 1000, DoneBytes: 100,
		}, 18 * time.Minute, true},
		{"a big file is left", Run{
			Elapsed: time.Minute, TotalFiles: 2, DoneFiles: 1, TotalBytes: 1000, DoneBytes: 100,
		}, 9 * time.Minute, true},
		{"two at a time", Run{
			Elapsed: time.Minute, TotalFiles: 10, TotalBytes: 1000,
			Active: []Job{{Pct: 50, Elapsed: time.Minute}, {Pct: 50, Elapsed: time.Minute}},
		}, 9 * time.Minute, true},
		{"unknown sizes", Run{Elapsed: time.Minute, TotalFiles: 4, DoneFiles: 1}, 3 * time.Minute, true},
		{"last file is slow", Run{
			Elapsed: 10 * time.Minute, TotalFiles: 10, DoneFiles: 9, TotalBytes: 1000, DoneBytes: 990,
			Active: []Job{{Pct: 10, Elapsed: time.Minute}},
		}, 9 * time.Minute, true},
		{"finished", Run{Elapsed: time.Minute, TotalFiles: 3, DoneFiles: 3, TotalBytes: 9, DoneBytes: 9}, 0, true},
	} {
		got, ok := Remaining(tc.run)
		if ok != tc.ok || got.Round(time.Second) != tc.want {
			t.Errorf("%s: got %v, %v, want %v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
