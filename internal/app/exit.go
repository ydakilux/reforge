package app

import (
	"os"
	"time"

	"github.com/ydakilux/reforge/internal/i18n"
)

const (
	exitNotice = 3 * time.Second  // before the program says why it is still open
	exitLimit  = 20 * time.Second // before it closes without waiting
)

// limitExit closes the program with exit when its normal end takes longer than
// limit, for example because a network drive does not answer, or when a second
// signal comes on again. Nothing is lost then: FFmpeg ends with Reforge, an
// unfinished file keeps its temporary name, and the run is already saved.
// The returned function ends the watch.
func limitExit(again <-chan os.Signal, notice, limit time.Duration, say func(string), exit func(code int)) (finished func()) {
	done := make(chan struct{})
	go func() {
		slow, tooLong := time.After(notice), time.After(limit)
		for {
			select {
			case <-done:
				return
			case <-slow:
				say(i18n.T("Finishing the current step, at most %d seconds. Press Ctrl+C again to close now.", int((limit-notice+time.Second/2)/time.Second)))
				continue
			case <-again:
			case <-tooLong:
			}
			say(i18n.T("Reforge closes without waiting any longer."))
			exit(1)
			return
		}
	}()
	return func() { close(done) }
}
