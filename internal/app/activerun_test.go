package app

import (
	"fmt"
	"sync"
	"testing"

	"github.com/ydakilux/reforge/internal/webui"
)

// Every accepted request must run exactly once, never two at a time, however
// the starts and the ends of batches interleave.
func TestActiveRunLosesNoRequest(t *testing.T) {
	const requests = 200
	hub := webui.NewHub("test", "serve")
	active := &activeHeadlessRun{}

	var mu sync.Mutex
	running := 0
	ran := map[string]int{}
	runAll := func(req webui.StartRunRequest) {
		for ok := true; ok; req, ok = active.nextOrRelease(hub, true) {
			mu.Lock()
			running++
			if running > 1 {
				t.Error("two batches run at the same time")
			}
			ran[req.Paths[0]]++
			mu.Unlock()
			mu.Lock()
			running--
			mu.Unlock()
		}
	}

	var clients sync.WaitGroup
	for i := range requests {
		clients.Go(func() {
			req := webui.StartRunRequest{Paths: []string{fmt.Sprint(i)}}
			active.startOrQueue(hub, req, func() { go runAll(req) })
		})
	}
	clients.Wait()
	active.wg.Wait()

	for i := range requests {
		if n := ran[fmt.Sprint(i)]; n != 1 {
			t.Errorf("request %d ran %d times, want once", i, n)
		}
	}
}

// Requests made during the terminal's own run wait for it, then run.
func TestActiveRunQueuesBehindMainRun(t *testing.T) {
	hub := webui.NewHub("test", "companion")
	active := &activeHeadlessRun{}
	active.reserveForMainRun()

	req := webui.StartRunRequest{Paths: []string{"a"}}
	queued := active.startOrQueue(hub, req, func() { t.Error("started during the main run") })
	if queued == nil {
		t.Fatal("request was not queued")
	}
	next, ok := active.nextOrRelease(hub, true)
	if !ok || next.Paths[0] != "a" {
		t.Fatalf("next = %+v, %v", next, ok)
	}
	if _, ok := active.nextOrRelease(hub, true); ok {
		t.Fatal("queue should be empty")
	}
	active.wg.Wait() // must not block: the reservation is back
}
