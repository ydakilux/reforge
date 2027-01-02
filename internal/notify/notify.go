// Package notify sends short messages to the user's phone through an ntfy
// server (https://ntfy.sh, or one of their own).
//
// The messages pass through a third party, so they never contain a file name, a
// path or an error text: only what happened, counts, sizes and durations.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
)

// DefaultServer is the public ntfy server, used when none is configured.
const DefaultServer = "https://ntfy.sh"

const (
	priorityHigh = 4 // ntfy: 3 is normal, 5 the maximum

	// gpuLostInterval limits the messages of a graphics card that fails again
	// and again during a long run.
	gpuLostInterval = 6 * time.Hour
)

var (
	validTopic = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`) // the rule of ntfy

	client = &http.Client{Timeout: 15 * time.Second}

	// retryDelays are the waits before each new attempt when the network or the
	// server is unavailable. Replaced in tests.
	retryDelays = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute}

	pending sync.WaitGroup // messages being sent, by all notifiers
)

// message is the JSON format of ntfy, posted to the root of the server. The
// topic stays out of the URL, and so out of error texts and logs.
type message struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Tags     []string `json:"tags,omitempty"` // shown as an emoji before the title
	Priority int      `json:"priority,omitempty"`
}

// ValidTopic reports whether ntfy accepts topic as a channel name.
func ValidTopic(topic string) bool { return validTopic.MatchString(topic) }

// Server returns the server that cfg uses, without a final slash.
func Server(cfg types.NotifyConfig) string {
	if s := strings.TrimRight(strings.TrimSpace(cfg.Server), "/"); s != "" {
		return s
	}
	return DefaultServer
}

// Notifier announces the events of a run. Its methods return at once: messages
// are sent in the background, and a failure is only logged. A nil Notifier
// sends nothing.
type Notifier struct {
	settings func() types.NotifyConfig
	log      *logrus.Logger

	mu        sync.Mutex
	gpuLostAt time.Time
}

// New returns a Notifier that reads settings again for each message, so that a
// change in the Web UI applies to the active run.
func New(settings func() types.NotifyConfig, log *logrus.Logger) *Notifier {
	return &Notifier{settings: settings, log: log}
}

// RunEnd describes a run that is over.
type RunEnd struct {
	Stopped    bool // stopped on request before the last file
	Closed     bool // the program was closed before the last file
	Converted  int
	NotKept    int
	Failed     int
	SavedBytes int64
	Elapsed    time.Duration
}

// RunEnded announces that a run finished, was stopped, or ended with the program.
func (n *Notifier) RunEnded(r RunEnd) {
	title, tag := i18n.T("Reforge: run finished"), "white_check_mark"
	switch {
	case r.Closed:
		title, tag = i18n.T("Reforge: closed during a run"), "warning"
	case r.Stopped:
		title, tag = i18n.T("Reforge: run stopped"), "warning"
	}
	n.send(message{Title: title, Message: r.text(), Tags: []string{tag}})
}

func (r RunEnd) text() string {
	if r.Converted+r.NotKept+r.Failed == 0 {
		if r.Stopped || r.Closed {
			return i18n.T("No video was converted.")
		}
		return i18n.T("There was nothing left to convert.")
	}
	lines := []string{i18n.T("Converted: %d, not kept: %d, failed: %d", r.Converted, r.NotKept, r.Failed)}
	if r.SavedBytes > 0 {
		lines = append(lines, i18n.T("Space saved: %s", fileutil.FormatBytes(r.SavedBytes)))
	}
	return strings.Join(append(lines, i18n.T("Duration: %s", fileutil.FmtElapsed(r.Elapsed))), "\n")
}

// RunFailed announces that a run could not start.
func (n *Notifier) RunFailed() {
	n.warn(i18n.T("Reforge: run failed"), i18n.T("The run could not start. Open Reforge to see the reason."))
}

// GPULost announces that the graphics card failed and the CPU takes over.
func (n *Notifier) GPULost() {
	if n == nil {
		return
	}
	n.mu.Lock()
	recent := !n.gpuLostAt.IsZero() && time.Since(n.gpuLostAt) < gpuLostInterval
	if !recent {
		n.gpuLostAt = time.Now()
	}
	n.mu.Unlock()
	if recent {
		return
	}
	n.warn(i18n.T("Reforge: graphics card lost"), i18n.T("The graphics card stopped working. The run continues on the CPU, which is much slower, until the card works again."))
}

// DriveFull announces that the run waits for free space on the output drive.
func (n *Notifier) DriveFull() {
	n.warn(i18n.T("Reforge: drive full"), i18n.T("The run is paused until there is enough free space."))
}

func (n *Notifier) warn(title, text string) {
	n.send(message{Title: title, Message: text, Tags: []string{"warning"}, Priority: priorityHigh})
}

func (n *Notifier) send(m message) {
	if n == nil {
		return
	}
	cfg := n.settings()
	if !cfg.Enabled {
		return
	}
	if !ValidTopic(cfg.Topic) {
		n.log.Warn(i18n.T("The message for your phone was not sent: choose a channel in Settings first."))
		return
	}
	m.Topic = cfg.Topic
	pending.Go(func() {
		for attempt := 0; ; attempt++ {
			retry, err := post(context.Background(), Server(cfg), m)
			if err == nil {
				return
			}
			if !retry || attempt == len(retryDelays) {
				n.log.Warn(i18n.T("The message for your phone was not sent: %s. The conversion is not affected.", fileutil.Reason(err)))
				return
			}
			time.Sleep(retryDelays[attempt])
		}
	})
}

// Flush waits until all messages are sent, at most for timeout. Call it before
// the program exits.
func Flush(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		pending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

// SendTest sends a test message to cfg.Topic, also when notifications are off,
// and reports whether the server accepted it.
func SendTest(ctx context.Context, cfg types.NotifyConfig) error {
	if !ValidTopic(cfg.Topic) {
		return ErrTopic()
	}
	_, err := post(ctx, Server(cfg), message{
		Topic:   cfg.Topic,
		Title:   i18n.T("Reforge: test"),
		Message: i18n.T("Notifications from Reforge reach this phone."),
		Tags:    []string{"white_check_mark"},
	})
	return err
}

// ErrTopic is the error for a channel name that ntfy refuses.
func ErrTopic() error {
	return i18n.Errorf("The channel name needs 1 to 64 letters, digits, - or _, without spaces.")
}

// post sends m once. retry reports whether a later attempt may succeed.
func post(ctx context.Context, server string, m message) (retry bool, err error) {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return false, i18n.Errorf("the address of the message server in reforge.json (notify.server) is not a web address")
	}
	body, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "reforge")
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		return false, nil
	}
	retry = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
	return retry, fmt.Errorf("%s: %s", u.Host, resp.Status)
}
