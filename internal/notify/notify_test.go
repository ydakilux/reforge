package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
)

// ntfyServer answers with the given statuses in turn, then with 200, and
// passes the accepted messages on.
func ntfyServer(t *testing.T, statuses ...int) (string, chan message, *atomic.Int32) {
	t.Helper()
	i18n.Set(i18n.English)
	old := retryDelays
	retryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	got, calls := make(chan message, 10), &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n := int(calls.Add(1)); n <= len(statuses) {
			w.WriteHeader(statuses[n-1])
			return
		}
		var m message
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil || r.Method != http.MethodPost || r.URL.Path != "/" {
			t.Errorf("unexpected request %s %s: %v", r.Method, r.URL, err)
		}
		got <- m
	}))
	t.Cleanup(func() {
		pending.Wait()
		retryDelays = old
		srv.Close()
	})
	return srv.URL + "/", got, calls
}

func newTestNotifier(cfg types.NotifyConfig) (*Notifier, *bytes.Buffer) {
	var out bytes.Buffer
	log := logrus.New()
	log.SetOutput(&out)
	return New(func() types.NotifyConfig { return cfg }, log), &out
}

func TestRunEndTexts(t *testing.T) {
	url, got, _ := ntfyServer(t)
	n, _ := newTestNotifier(types.NotifyConfig{Enabled: true, Server: url, Topic: "secret"})
	for _, tc := range []struct {
		end         RunEnd
		title, text string
	}{
		{RunEnd{Converted: 12, NotKept: 3, Failed: 1, SavedBytes: 5 << 30, Elapsed: 90 * time.Minute},
			"Reforge: run finished", "Converted: 12, not kept: 3, failed: 1\nSpace saved: 5.0 GB\nDuration: 1h 30m 00s"},
		{RunEnd{Stopped: true, Failed: 2, Elapsed: time.Second},
			"Reforge: run stopped", "Converted: 0, not kept: 0, failed: 2\nDuration: 1s"},
		{RunEnd{Closed: true}, "Reforge: closed during a run", "No video was converted."},
		{RunEnd{}, "Reforge: run finished", "There was nothing left to convert."},
	} {
		n.RunEnded(tc.end)
		if m := <-got; m.Title != tc.title || m.Message != tc.text || m.Topic != "secret" {
			t.Errorf("got %+v, want %q / %q", m, tc.title, tc.text)
		}
	}
}

func TestNothingIsSentWhenOff(t *testing.T) {
	url, _, calls := ntfyServer(t)
	off, _ := newTestNotifier(types.NotifyConfig{Server: url, Topic: "secret"})
	noTopic, out := newTestNotifier(types.NotifyConfig{Enabled: true, Server: url})
	for _, n := range []*Notifier{nil, off, noTopic} {
		n.RunEnded(RunEnd{})
		n.GPULost()
	}
	Flush(time.Second)
	if calls.Load() != 0 {
		t.Errorf("%d requests sent, want none", calls.Load())
	}
	if !strings.Contains(out.String(), "choose a channel") {
		t.Errorf("a missing channel is not logged: %s", out)
	}
}

func TestRepeatedGPULossIsAnnouncedOnce(t *testing.T) {
	url, _, calls := ntfyServer(t)
	n, _ := newTestNotifier(types.NotifyConfig{Enabled: true, Server: url, Topic: "secret"})
	n.GPULost()
	n.GPULost()
	Flush(time.Second)
	if calls.Load() != 1 {
		t.Errorf("%d messages, want 1", calls.Load())
	}
	n.gpuLostAt = time.Now().Add(-gpuLostInterval)
	n.GPULost()
	Flush(time.Second)
	if calls.Load() != 2 {
		t.Errorf("%d messages after the interval, want 2", calls.Load())
	}
}

func TestRetries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []int
		calls    int32
		warns    bool
	}{
		{"server back", []int{503, 429}, 3, false},
		{"server stays down", []int{500, 500, 500}, 3, true},
		{"refused", []int{403}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url, _, calls := ntfyServer(t, tc.statuses...)
			n, out := newTestNotifier(types.NotifyConfig{Enabled: true, Server: url, Topic: "secret-channel"})
			n.DriveFull()
			Flush(time.Second)
			if calls.Load() != tc.calls || (out.Len() > 0) != tc.warns {
				t.Errorf("%d calls, log %q", calls.Load(), out)
			}
			if strings.Contains(out.String(), "secret-channel") {
				t.Errorf("the channel is in the log: %s", out)
			}
		})
	}
}

func TestSendTest(t *testing.T) {
	url, got, _ := ntfyServer(t)
	if err := SendTest(context.Background(), types.NotifyConfig{Server: url, Topic: "secret"}); err != nil {
		t.Fatal(err)
	}
	if m := <-got; m.Title != "Reforge: test" {
		t.Errorf("got %+v", m)
	}
	for _, cfg := range []types.NotifyConfig{
		{Server: url}, {Server: url, Topic: "a/b"}, {Server: "ntfy.sh", Topic: "secret"}, {Server: "file:///x", Topic: "secret"},
	} {
		if err := SendTest(context.Background(), cfg); err == nil {
			t.Errorf("%+v: no error", cfg)
		}
	}
}
