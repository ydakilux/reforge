// Package progress estimates how long a conversion run still takes.
package progress

import "time"

// Job is a file that is being encoded.
type Job struct {
	Pct     int           // progress of the current stage, 0 to 100
	Elapsed time.Duration // time spent in the current stage
}

// Run describes a run. Its totals cover only the files that get encoded:
// skipped files take almost no time and would make the estimate far too short.
type Run struct {
	Elapsed    time.Duration // since the first encode started, without pauses
	TotalFiles int
	DoneFiles  int
	TotalBytes int64
	DoneBytes  int64
	Active     []Job
}

// Remaining estimates the time until every file is encoded. It is false while
// there is not enough data.
func Remaining(r Run) (time.Duration, bool) {
	started, slowest := 0.0, 0.0 // files' worth of active work; seconds
	for _, j := range r.Active {
		if j.Pct <= 0 {
			continue
		}
		started += float64(j.Pct) / 100
		slowest = max(slowest, j.Elapsed.Seconds()*float64(100-j.Pct)/float64(j.Pct))
	}

	// Measure work in bytes when the sizes are known, else in files.
	filesLeft := float64(r.TotalFiles - r.DoneFiles)
	total, done, perFile := float64(r.TotalFiles), float64(r.DoneFiles), 1.0
	if r.TotalBytes > 0 && filesLeft > 0 {
		total, done = float64(r.TotalBytes), float64(r.DoneBytes)
		perFile = max(0, total-done) / filesLeft
	}
	done += started * perFile
	if done <= 0 || r.Elapsed <= 0 {
		return 0, false
	}
	seconds := max(0, total-done) * r.Elapsed.Seconds() / done

	// The run cannot end before the file that needs the longest.
	return time.Duration(max(seconds, slowest) * float64(time.Second)), true
}
