package app

import (
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/webui"
)

func TestWebQueueSurvivesARestart(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "reforge.json")
	log := logrus.New()
	log.SetOutput(io.Discard)

	// start returns what a new process finds, in order.
	start := func() (*webui.Hub, *pendingRuns, []webui.StartRunRequest) {
		hub := webui.NewHub("test", "serve")
		var got []webui.StartRunRequest
		p := restorePendingRuns(cfgPath, hub, log, func(r webui.StartRunRequest) {
			if len(got) == 0 {
				hub.SetCurrentBatch(&r)
			} else {
				hub.EnqueueBatch(r)
			}
			got = append(got, r)
		})
		return hub, p, got
	}
	names := func(reqs []webui.StartRunRequest) (s string) {
		for _, r := range reqs {
			s += r.Paths[0]
		}
		return s
	}
	req := func(name string) webui.StartRunRequest {
		return webui.StartRunRequest{Paths: []string{name}, Bypass: true, Encoder: "auto_av1"}
	}

	hub, p, got := start()
	if len(got) != 0 {
		t.Fatalf("found %v in a new folder", got)
	}
	if other := openPendingRuns(cfgPath, log); other != nil {
		t.Fatal("a second Reforge must not use the same queue")
	}
	a := req("a")
	hub.SetCurrentBatch(&a)
	hub.EnqueueBatch(req("b"))
	hub.EnqueueBatch(req("c"))
	p.close() // power cut

	hub, p, got = start()
	if names(got) != "abc" || !got[0].Bypass || got[0].Encoder != "auto_av1" || !got[0].Restored {
		t.Fatalf("found %+v, want a, b and c", got)
	}
	began := got[0].DoneSince
	if time.Since(began) > time.Minute || !got[1].DoneSince.IsZero() {
		t.Errorf("DoneSince = %v and %v", began, got[1].DoneSince)
	}
	hub.PopNextBatch() // a is finished, b runs
	hub.KeepQueue()    // the server is stopped
	hub.FinishRun(true)
	hub.SetCurrentBatch(nil)
	p.close()

	hub, p, got = start()
	if names(got) != "bc" {
		t.Fatalf("found %+v, want b and c", got)
	}
	hub.FinishRun(true) // the user cancels everything
	hub.SetCurrentBatch(nil)
	p.close()

	_, p, got = start()
	defer p.close()
	if len(got) != 0 {
		t.Errorf("found %+v after a cancel", got)
	}
}
