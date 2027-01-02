// Package tui provides a Bubble Tea–based terminal UI for Reforge.
//
// Layout of a run (the same from 40 columns to a full screen):
//
//	Reforge  http://192.168.1.20:8300                 0:42:18
//	1:28:40 left   40 of 48 files                         76%
//	━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━────────────────
//
//	alpine_lake_dawn_4k.mp4                               74%
//	━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━──────────────────
//	2160p, Encode                        1:48 elapsed, ~0:38 left
//
//	─ Log ───────────────────────────────────────────────────
//	✓ KEPT    film_a.mkv   234.5 MB → 156.2 MB  (-33.3%)
//	[ Pause p ] [ Eco e ] [ Finish s ] [ Stop q ]
//
// The buttons at the bottom can be clicked or tapped, see package theme.
//
// External goroutines (FFmpeg workers) drive the UI by calling methods on [UI].
// Those methods are thread-safe and send messages to the Bubble Tea program via
// [tea.Program.Send].
package tui

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/logging"
	"github.com/ydakilux/reforge/internal/outcome"
	"github.com/ydakilux/reforge/internal/progress"
	"github.com/ydakilux/reforge/internal/theme"
	"github.com/ydakilux/reforge/internal/types"
)

// ── Message types ─────────────────────────────────────────────────────────────

type msgJobStart struct {
	id           uint64
	label        string
	fileNum      int
	totalFiles   int
	heightP      int // video height in pixels (for resolution label)
	totalSeconds float64
}

type msgJobProgress struct {
	id  uint64
	pct int
}

type msgSetWebURL struct {
	url string
}

type msgJobStage struct {
	id         uint64
	stage      string
	resetStart bool
}

type msgJobComplete struct {
	id      uint64
	summary string
	kind    completionKind
}

type msgLog struct{ text string }

// msgShowSummary is sent when all conversions are done.  The lines are appended
// to the log and the TUI enters "summary ready" mode where Enter/q quits.
type msgShowSummary struct {
	lines  []string
	offers Offers
}

// msgFreed tells how large the converted files were and are.
type msgFreed struct{ before, after int64 }

type msgStartTimer struct{}

type msgTick time.Time

// msgSetConversionStats is sent once before the conversion loop starts to give
// the TUI enough context to compute a global ETA.
type msgSetConversionStats struct {
	totalFiles int
	totalBytes int64 // sum of sizes of all files that will be processed
}

// msgFileFinished is sent each time an encode ends, whatever its result.
type msgFileFinished struct {
	sizeBytes int64 // original size
}

type msgStats struct{ stats *types.Stats }

type msgCheck types.Check

// msgFileSkipped is sent each time a file turns out not to need encoding.
type msgFileSkipped struct {
	sizeBytes int64 // original size
}

// msgControlState updates the displayed control state (paused / stopping).
type msgControlState struct {
	paused   bool
	stopping StopKind
}

// msgActivityState updates the displayed PC user-activity throttling indicator.
type msgActivityState struct {
	badge      string
	autoPaused bool
	idleMins   int
}

// StopKind distinguishes the three control states visible in the status bar.
type StopKind int

const (
	StopKindNone         StopKind = iota
	StopKindAfterCurrent          // "stopping after current…"
	StopKindNow                   // "cancelling…"
)

type completionKind int

const (
	kindKept completionKind = iota
	kindDiscard
	kindError
	kindSkipped
	kindWarn    // a warning or an error of the log
	kindSummary // used for the final stats block — rendered in bright heading colour
)

// tickCmd fires a repaint message every repaintInterval.
const repaintInterval = 250 * time.Millisecond

func tickCmd() tea.Cmd {
	return tea.Tick(repaintInterval, func(t time.Time) tea.Msg {
		return msgTick(t)
	})
}

// ── Job state ─────────────────────────────────────────────────────────────────

type jobState struct {
	id           uint64
	label        string
	stage        string
	fileNum      int
	totalFiles   int
	heightP      int
	pct          int
	startedAt    time.Time
	totalSeconds float64
}

// pauseSpan is one pause interval; to is zero while the pause is ongoing.
type pauseSpan struct{ from, to time.Time }

// activeDuration returns the time between from and to excluding every pause,
// so timers and ETAs do not keep counting while processing is suspended.
func (m model) activeDuration(from, to time.Time) time.Duration {
	if from.IsZero() || !to.After(from) {
		return 0
	}
	total := to.Sub(from)
	for _, p := range m.pauses {
		s, e := p.from, p.to
		if e.IsZero() || e.After(to) {
			e = to
		}
		if s.Before(from) {
			s = from
		}
		if e.After(s) {
			total -= e.Sub(s)
		}
	}
	return total
}

func (m model) jobElapsed(j *jobState) time.Duration {
	return m.activeDuration(j.startedAt, time.Now()).Round(time.Second)
}

func (m model) jobETA(j *jobState) string {
	if j.pct <= 0 {
		return "–"
	}
	elapsed := m.activeDuration(j.startedAt, time.Now())
	remaining := time.Duration(float64(elapsed) * float64(100-j.pct) / float64(j.pct))
	return "~" + fmtDuration(remaining.Round(time.Second))
}

// ── Phase enum ────────────────────────────────────────────────────────────────

type tuiPhase int

const (
	phaseSetup      tuiPhase = iota // setup questions (folder picker + yes/no + numeric)
	phaseConverting                 // main conversion display
)

// ── Model ─────────────────────────────────────────────────────────────────────

const maxLogLines = 200

type model struct {
	phase tuiPhase
	setup setupModel
	// answersCh receives the SetupAnswers once setup completes and is then closed.
	answersCh chan<- SetupAnswers

	width       int
	height      int
	webURL      string               // optional live Web UI URL shown in header
	jobs        []*jobState          // active jobs, in insertion order
	jobIndex    map[uint64]*jobState // fast lookup
	logLines    []logLine
	vp          viewport.Model
	vpReady     bool
	timerStart  time.Time
	timerActive bool
	// scroll state: true when the user has manually scrolled up
	userScrolled bool
	// summaryReady is true after ShowSummary has delivered its lines; in this
	// state Enter/q quits the TUI instead of triggering control actions.
	summaryReady bool
	freed        msgFreed
	check        types.Check
	checkAt      time.Time    // when check last moved
	stats        *types.Stats // for the files that were not converted
	fullLog      bool         // show every line of the log, not only the results
	endedAt      time.Time    // when the summary came: the clock stops
	// offers are the next steps that the summary proposes; offerTaken
	// tells whether the user accepted it with Enter.
	offers     Offers
	offerTaken Offered
	// control state
	paused        bool
	autoPaused    bool
	activityBadge string
	idleMins      int
	stopKind      StopKind
	onControl     func(action controlAction) // called on key press
	// confirmQuit is true while waiting for the user to confirm an immediate
	// cancel (q / Ctrl+C), so a stray keypress cannot kill running encodes.
	confirmQuit bool
	// pauses records every pause interval so elapsed/ETA exclude paused time.
	pauses []pauseSpan
	// onScreenReady is called once on the first WindowSizeMsg (either phase).
	onScreenReady func()
	// onReady is called once after the converting phase viewport is initialised.
	onReady func()

	// global ETA tracking
	etaTotalFiles int       // files to encode, without skipped ones (0 = unknown)
	etaTotalBytes int64     // total bytes across all files (0 = unknown)
	etaDoneFiles  int       // files encoded (or failed while encoding)
	etaDoneBytes  int64     // bytes of completed files
	firstJobStart time.Time // when the first encode started
}

type controlAction int

const (
	actionPause controlAction = iota // toggle pause/resume
	actionStopAfterCurrent
	actionStopNow
	actionCycleActivity
	actionCloseNow
)

func (m *model) syncPauseSpan(effPaused bool) {
	now := time.Now()
	openSpan := len(m.pauses) > 0 && m.pauses[len(m.pauses)-1].to.IsZero()
	if effPaused && !openSpan {
		m.pauses = append(m.pauses, pauseSpan{from: now})
	} else if !effPaused && openSpan {
		m.pauses[len(m.pauses)-1].to = now
	}
}

type logLine struct {
	text string
	kind completionKind
}

func initialModel(setupOpts SetupOptions, answersCh chan<- SetupAnswers) model {
	sm := newSetupModel(setupOpts)
	phase := phaseSetup
	// If setup has nothing to ask, skip straight to converting and deliver
	// zero-value answers immediately.
	if sm.done() {
		close(answersCh)
		phase = phaseConverting
	}
	return model{
		phase:     phase,
		setup:     sm,
		answersCh: answersCh,
		width:     80,
		height:    24,
		jobIndex:  make(map[uint64]*jobState),
	}
}

func (m model) Init() tea.Cmd {
	if m.phase == phaseSetup {
		return tea.Batch(m.setup.init(), tickCmd(), tea.EnableMouseCellMotion)
	}
	return tea.Batch(tickCmd(), tea.EnableMouseCellMotion)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if click, ok := msg.(tea.MouseMsg); ok {
		key, zone := theme.Press(click, m.frame())
		switch {
		case m.phase == phaseSetup && zone != "":
			msg = msgPressed(zone)
		case key != "":
			msg = theme.KeyMsg(key)
		default:
			return m, nil
		}
	}

	// ── Setup phase ───────────────────────────────────────────────────────────
	if m.phase == phaseSetup {
		if wu, ok := msg.(msgSetWebURL); ok {
			m.webURL = wu.url
			return m, nil
		}
		// Keep the repaint loop alive: if it dies here nothing restarts it, and
		// the converting phase would only repaint when some other message
		// arrives (timers/ETA frozen, nothing at all while paused).
		if _, ok := msg.(msgTick); ok {
			return m, tickCmd()
		}
		// Always propagate window size to setup sub-model.
		if ws, ok := msg.(tea.WindowSizeMsg); ok {
			m.width = ws.Width
			m.height = ws.Height
			// Signal alt-screen is ready.
			if m.onScreenReady != nil {
				fn := m.onScreenReady
				m.onScreenReady = nil
				go fn()
			}
			var cmd tea.Cmd
			m.setup, cmd = m.setup.update(msg)
			return m, cmd
		}

		var cmd tea.Cmd
		m.setup, cmd = m.setup.update(msg)

		if m.setup.done() {
			// Deliver answers and transition phase.
			if m.answersCh != nil {
				m.answersCh <- m.setup.answers
				close(m.answersCh)
				m.answersCh = nil
			}
			m.phase = phaseConverting
			// Fire onReady immediately if we already have a size; otherwise
			// wait for the first WindowSizeMsg in converting phase.
			if m.width > 0 && m.height > 0 {
				m.vp = viewport.New(m.logViewportWidth(), m.logViewportHeight())
				m.vp.SetContent(m.renderLogContent())
				m.vp.GotoBottom()
				m.vpReady = true
				if m.onReady != nil {
					fn := m.onReady
					m.onReady = nil
					return m, tea.Batch(cmd, func() tea.Msg { fn(); return nil })
				}
			}
		}
		return m, cmd
	}

	// ── Converting phase ──────────────────────────────────────────────────────
	switch msg := msg.(type) {

	case tea.KeyMsg:
		// In summary-ready mode the only action is to quit.
		if key := msg.String(); key == "l" || key == "L" {
			m.fullLog = !m.fullLog
			if m.vpReady {
				m.vp.SetContent(m.renderLogContent())
				m.vp.GotoBottom()
			}
			m.userScrolled = false
			return m, nil
		}
		if m.summaryReady {
			switch msg.String() {
			case "esc", "enter", "q", "Q", "ctrl+c", " ":
				if m.offers.Originals != "" && msg.String() == "enter" {
					m.offerTaken = OfferedOriginals
				}
				return m, tea.Quit
			case "d", "D":
				if m.offers.Duplicates != "" {
					m.offerTaken = OfferedDuplicates
					return m, tea.Quit
				}
			}
			// still allow scroll keys
		}
		// Waiting for confirmation of an immediate cancel: only y / Ctrl+C
		// confirm; any other key dismisses the prompt.
		if m.confirmQuit {
			m.confirmQuit = false
			switch msg.String() {
			case "y", "Y", "ctrl+c":
				if m.onControl != nil && m.stopKind != StopKindNow {
					fn := m.onControl
					return m, func() tea.Msg { fn(actionStopNow); return nil }
				}
			}
			return m, nil
		}
		// Scroll keys go to the viewport; all others go to control handler.
		switch msg.String() {
		case "up", "k":
			if m.vpReady {
				m.vp.ScrollUp(1)
				m.userScrolled = !m.vp.AtBottom()
			}
			return m, nil
		case "down", "j":
			if m.vpReady {
				m.vp.ScrollDown(1)
				m.userScrolled = !m.vp.AtBottom()
			}
			return m, nil
		case "pgup", "b":
			if m.vpReady {
				m.vp.HalfPageUp()
				m.userScrolled = !m.vp.AtBottom()
			}
			return m, nil
		case "pgdown", "f", " ":
			if m.vpReady {
				m.vp.HalfPageDown()
				m.userScrolled = !m.vp.AtBottom()
			}
			return m, nil
		case "G", "end":
			if m.vpReady {
				m.vp.GotoBottom()
				m.userScrolled = false
			}
			return m, nil
		}
		if m.onControl != nil {
			switch msg.String() {
			case "p", "P":
				fn := m.onControl
				return m, func() tea.Msg { fn(actionPause); return nil }
			case "e", "E":
				fn := m.onControl
				return m, func() tea.Msg { fn(actionCycleActivity); return nil }
			case "s", "S":
				if m.stopKind == StopKindNone {
					fn := m.onControl
					return m, func() tea.Msg { fn(actionStopAfterCurrent); return nil }
				}
			case "q", "Q", "ctrl+c":
				if m.stopKind != StopKindNow {
					m.confirmQuit = true
				} else if msg.String() == "ctrl+c" {
					fn := m.onControl
					return m, func() tea.Msg { fn(actionCloseNow); return nil }
				}
				return m, nil
			}
		}
		return m, nil

	case msgControlState:
		m.paused = msg.paused
		if msg.paused {
			// Manual pause cleared or superseded; sync effective pause span.
		} else if m.autoPaused {
			// Explicit resume from UI also clears autoPaused until next idle->active cycle.
			m.autoPaused = false
		}
		m.syncPauseSpan(m.paused || m.autoPaused)
		m.stopKind = msg.stopping
		if m.stopKind == StopKindNow {
			m.confirmQuit = false
		}
		return m, nil

	case msgActivityState:
		m.activityBadge = msg.badge
		m.autoPaused = msg.autoPaused
		if msg.idleMins > 0 {
			m.idleMins = msg.idleMins
		}
		m.syncPauseSpan(m.paused || m.autoPaused)
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Signal alt-screen is ready (first time only).
		if m.onScreenReady != nil {
			fn := m.onScreenReady
			m.onScreenReady = nil
			go fn()
		}
		if !m.vpReady {
			m.vp = viewport.New(m.logViewportWidth(), m.logViewportHeight())
			m.vp.SetContent(m.renderLogContent())
			m.vp.GotoBottom()
			m.vpReady = true
			// Signal that the TUI is ready to receive messages.
			if m.onReady != nil {
				fn := m.onReady
				m.onReady = nil // fire only once
				return m, func() tea.Msg { fn(); return nil }
			}
		} else {
			m.vp.Width = m.logViewportWidth()
			m.vp.Height = m.logViewportHeight()
			m.vp.SetContent(m.renderLogContent())
		}
		return m, nil

	case msgTick:
		// Rerender on each tick so elapsed/ETA update live.
		// Also keep viewport content fresh.
		if m.vpReady {
			m.vp.Height = m.logViewportHeight() // the buttons change with the state
			m.vp.SetContent(m.renderLogContent())
			if !m.userScrolled {
				m.vp.GotoBottom()
			}
		}
		return m, tickCmd()

	case msgStartTimer:
		m.timerStart = time.Now()
		m.timerActive = true
		return m, nil

	case msgJobStart:
		if m.firstJobStart.IsZero() {
			m.firstJobStart = time.Now()
		}
		js := &jobState{
			id:           msg.id,
			label:        msg.label,
			fileNum:      msg.fileNum,
			totalFiles:   msg.totalFiles,
			heightP:      msg.heightP,
			startedAt:    time.Now(),
			totalSeconds: msg.totalSeconds,
		}
		m.jobs = append(m.jobs, js)
		m.jobIndex[msg.id] = js
		if m.vpReady {
			m.vp.Height = m.logViewportHeight()
		}
		return m, nil

	case msgJobProgress:
		if js, ok := m.jobIndex[msg.id]; ok {
			js.pct = clampPct(msg.pct)
		}
		return m, nil

	case msgJobStage:
		if js, ok := m.jobIndex[msg.id]; ok {
			js.stage = msg.stage
			if msg.resetStart {
				js.startedAt = time.Now()
				js.pct = 0
			}
		}
		return m, nil

	case msgJobComplete:
		// Remove from active jobs
		if js, ok := m.jobIndex[msg.id]; ok {
			delete(m.jobIndex, msg.id)
			for i, j := range m.jobs {
				if j == js {
					m.jobs = append(m.jobs[:i], m.jobs[i+1:]...)
					break
				}
			}
		}
		// Append to log
		m.logLines = append(m.logLines, logLine{text: msg.summary, kind: msg.kind})
		if len(m.logLines) > maxLogLines {
			m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
		}
		if m.vpReady {
			m.vp.Height = m.logViewportHeight()
			m.vp.SetContent(m.renderLogContent())
			if !m.userScrolled {
				m.vp.GotoBottom()
			}
		}
		return m, nil

	case msgLog:
		kind := kindSkipped
		if strings.Contains(msg.text, logging.WarnSign) {
			kind = kindWarn
		}
		m.logLines = append(m.logLines, logLine{text: msg.text, kind: kind})
		if len(m.logLines) > maxLogLines {
			m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
		}
		if m.vpReady {
			m.vp.SetContent(m.renderLogContent())
			if !m.userScrolled {
				m.vp.GotoBottom()
			}
		}
		return m, nil

	case msgCheck:
		m.check, m.checkAt = types.Check(msg), time.Now()
		return m, nil

	case msgStats:
		m.stats = msg.stats
		return m, nil

	case msgFreed:
		m.freed = msg
		return m, nil

	case msgShowSummary:
		// The app wrote the summary to its log too: show it once.
		m.logLines = slices.DeleteFunc(m.logLines, func(ll logLine) bool {
			text := logTime.ReplaceAllString(ll.text, "")
			return slices.Contains(msg.lines, text) || slices.Contains(msg.lines, " "+text)
		})
		m.logLines = append(m.logLines, logLine{text: "", kind: kindSkipped})
		for _, l := range msg.lines {
			m.logLines = append(m.logLines, logLine{text: l, kind: kindSummary})
		}
		if len(m.logLines) > maxLogLines {
			m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
		}
		m.offers = msg.offers
		m.summaryReady = true
		m.endedAt = time.Now()
		if m.vpReady {
			m.vp.Height = m.logViewportHeight()
			m.vp.SetContent(m.renderLogContent())
			m.vp.GotoBottom()
			m.userScrolled = false
		}
		return m, nil

	case msgSetConversionStats:
		m.etaTotalFiles = msg.totalFiles
		m.etaTotalBytes = msg.totalBytes
		return m, nil

	case msgSetWebURL:
		m.webURL = msg.url
		return m, nil

	case msgFileFinished:
		m.etaDoneFiles++
		m.etaDoneBytes += msg.sizeBytes
		return m, nil

	case msgFileSkipped:
		m.etaTotalFiles = max(0, m.etaTotalFiles-1)
		m.etaTotalBytes = max(0, m.etaTotalBytes-msg.sizeBytes)
		return m, nil
	}

	return m, nil
}

// remaining returns the estimated time to the end of the run, or 0 when there
// is not enough data yet.
func (m model) remaining() time.Duration {
	if !m.timerActive || m.firstJobStart.IsZero() {
		return 0
	}
	now := time.Now()
	run := progress.Run{
		Elapsed:    m.activeDuration(m.firstJobStart, now),
		TotalFiles: m.etaTotalFiles,
		DoneFiles:  m.etaDoneFiles,
		TotalBytes: m.etaTotalBytes,
		DoneBytes:  m.etaDoneBytes,
	}
	for _, js := range m.jobs {
		run.Active = append(run.Active, progress.Job{Pct: js.pct, Elapsed: m.activeDuration(js.startedAt, now)})
	}
	left, ok := progress.Remaining(run)
	if !ok {
		return 0
	}
	return left.Round(time.Second)
}

// runPct tells how much of the run is done, by size when it is known.
func (m model) runPct() int {
	switch {
	case m.summaryReady && m.stopKind == StopKindNone:
		return 100
	case m.etaTotalFiles <= 0:
		return 0
	}
	done, total := int64(m.etaDoneFiles), int64(m.etaTotalFiles)
	part := int64(1) // what one file in progress counts for
	if m.etaTotalBytes > 0 {
		part = (m.etaTotalBytes - m.etaDoneBytes) / max(1, total-done)
		done, total = m.etaDoneBytes, m.etaTotalBytes
	}
	done *= 100
	for _, j := range m.jobs {
		done += part * int64(j.pct)
	}
	return clampPct(int(done / total))
}

func (m model) View() string { return theme.Strip(m.frame()) }

// frame draws the screen with the marks of its buttons.
func (m model) frame() string {
	if m.phase == phaseSetup {
		return m.setup.frame()
	}
	w := m.innerWidth()
	var b strings.Builder
	b.WriteString(theme.Spread(theme.Brand.Render("Reforge")+"  "+theme.Muted.Render(m.webURL), m.renderTimer(), w) + "\n")

	pct := m.runPct()
	lead := i18n.T("Starting…")
	switch left := m.remaining(); {
	case m.summaryReady && m.stopKind != StopKindNone:
		lead = i18n.T("Conversion stopped")
	case m.summaryReady:
		lead = i18n.T("Conversion complete")
	case left > 0:
		lead = i18n.T("%s left", fmtDuration(left))
	case len(m.jobs) > 0:
		lead = i18n.T("Estimating…")
	case m.check.Searching:
		lead = i18n.T("Looking for videos…")
	case m.check.Total > 0:
		lead = i18n.T("Checking the videos…")
	}
	counts := ""
	if m.etaTotalFiles > 0 {
		counts = theme.Muted.Render("   " + i18n.T("%d/%d files", m.etaDoneFiles, m.etaTotalFiles))
	}
	b.WriteString(theme.Spread(theme.Strong.Render(lead)+counts, theme.Strong.Render(fmt.Sprintf("%d%%", pct)), w) + "\n")
	if before, after := m.freed.before, m.freed.after; m.summaryReady && before > after {
		b.WriteString(theme.Shrink(before, after, w) + "\n")
		b.WriteString(theme.Spread(theme.Muted.Render(fileutil.FormatBytes(before)+" → ")+theme.Strong.Render(fileutil.FormatBytes(after)),
			theme.OK.Render(i18n.T("%s saved", fileutil.FormatBytes(before-after))), w) + "\n\n")
	} else {
		b.WriteString(theme.Temper(pct, w) + "\n\n")
	}
	b.WriteString(m.checkView(w) + m.notConverted(w))
	for _, js := range m.jobs {
		b.WriteString(m.renderJob(js, w))
	}
	if len(m.jobs) > 0 {
		b.WriteString("\n")
	}

	label := i18n.T("Finished files")
	if m.fullLog {
		label = i18n.T("Log")
	}
	if m.userScrolled && m.vpReady {
		label += fmt.Sprintf("  %d%%", int(m.vp.ScrollPercent()*100))
	}
	b.WriteString(m.renderSectionSep(label, w) + "\n")
	if m.vpReady {
		b.WriteString(m.vp.View())
	} else {
		for _, ll := range m.lastLogLines(m.logHeight()) {
			b.WriteString(m.renderLogLine(ll, w) + "\n")
		}
	}
	return indent(theme.Page(strings.TrimRight(b.String(), "\n"), "", m.renderControlBar(w), w, m.height))
}

// indent leaves one empty column on the left.
func indent(frame string) string { return " " + strings.ReplaceAll(frame, "\n", "\n ") }

// checkStalled is how long the check of a video may stand still before the user
// is told that the drive does not answer.
const checkStalled = 20 * time.Second

// checkView tells how many videos were found or checked, and a blank line.
func (m model) checkView(w int) string {
	c, text := m.check, ""
	switch {
	case m.summaryReady:
		return ""
	case c.Searching:
		text = i18n.T("Videos found: %d", c.Done)
	case c.Total > 0:
		text = i18n.T("Checked: %d of %d", c.Done, c.Total)
		if c.Read > 0 {
			text += ", " + i18n.T("reading %s of %s", fileutil.FormatBytes(c.Read), fileutil.FormatBytes(c.Size))
		}
		text += ", " + c.Name
		if wait := time.Since(m.checkAt); wait >= checkStalled && !m.paused && !m.autoPaused {
			text = i18n.T("No answer from the drive for %s. Is it connected?", fmtDuration(wait)) + " " + c.Name
		}
	default:
		return ""
	}
	return theme.Muted.Render(theme.Cut(text, w)) + "\n\n"
}

// notConverted counts the files that the progress leaves out or that kept their
// original, with the reasons, and a blank line. It is "" when there are none.
func (m model) notConverted(w int) string {
	if m.stats == nil {
		return ""
	}
	reasons, rejected, failed := m.stats.NotConverted()
	var parts, why []string
	skipped := 0
	for _, code := range slices.SortedFunc(maps.Keys(reasons), func(a, b string) int {
		return cmp.Or(reasons[b]-reasons[a], strings.Compare(a, b))
	}) {
		skipped += reasons[code]
		why = append(why, i18n.T("%s: %d", outcome.Label(code), reasons[code]))
	}
	if skipped > 0 {
		parts = append(parts, i18n.T("%d skipped (%s)", skipped, strings.Join(why, ", ")))
	}
	if rejected > 0 {
		parts = append(parts, i18n.T("%d rejected", rejected))
	}
	if failed > 0 {
		parts = append(parts, i18n.T("%d failed", failed))
	}
	if len(parts) == 0 {
		return ""
	}
	text := i18n.T("Not converted: %s", strings.Join(parts, ", "))
	if m.height < 20 {
		return theme.Muted.Render(theme.Cut(text, w)) + "\n\n"
	}
	return theme.Muted.Width(w).Render(text) + "\n\n"
}

func (m model) renderTimer() string {
	if !m.timerActive {
		return ""
	}
	end := m.endedAt
	if end.IsZero() {
		end = time.Now()
	}
	return theme.Muted.Render(fmtDuration(m.activeDuration(m.timerStart, end).Round(time.Second)))
}

// renderControlBar draws the state of the run and, below it, the buttons.
func (m model) renderControlBar(w int) string {
	status, buttons := m.controls()
	if len(buttons) > 0 && !m.confirmQuit {
		label := i18n.T("Log")
		if m.fullLog {
			label = i18n.T("Finished files")
		}
		buttons = append(buttons, theme.Button{Key: "l", Label: label})
	}
	if m.userScrolled && !m.confirmQuit {
		buttons = append(buttons, theme.Button{Key: "G", Label: i18n.T("Latest lines")})
	}
	if len(buttons) == 0 {
		return status
	}
	return lipgloss.NewStyle().Width(w).Render(status) + "\n" + theme.Bar(w, m.height, buttons...)
}

func (m model) controls() (status string, buttons []theme.Button) {
	quit := theme.Button{Key: "q", Label: i18n.T("Stop")}
	pause := theme.Button{Key: "p", Label: i18n.T("Pause")}
	resume := theme.Button{Key: "p", Label: i18n.T("Resume"), Primary: true}
	mode := m.activityBadge
	if mode == "" {
		mode = i18n.T("go slower")
	}
	activity := theme.Button{Key: "e", Label: i18n.T("PC in use: %s", mode)}
	finish := theme.Button{Key: "s", Label: i18n.T("Finish files")}
	switch {
	case m.summaryReady && m.offers != Offers{}:
		var texts []string
		var buttons []theme.Button
		if m.offers.Duplicates != "" {
			texts = append(texts, m.offers.Duplicates)
			buttons = append(buttons, theme.Button{Key: "d", Label: i18n.T("Duplicates"), Primary: m.offers.Originals == ""})
		}
		if m.offers.Originals != "" {
			texts = append(texts, m.offers.Originals)
			buttons = append(buttons, theme.Button{Key: "enter", Label: i18n.T("Replace the originals"), Primary: true})
		}
		return theme.OK.Width(m.innerWidth()).Render(strings.Join(texts, "\n")), append(buttons, theme.Button{Key: "esc", Label: i18n.T("Exit")})
	case m.summaryReady:
		if m.webURL != "" {
			status = theme.OK.Render(i18n.T("The web page stays open until you exit."))
		}
		return status, []theme.Button{{Key: "esc", Label: i18n.T("Exit"), Primary: true}}
	case m.confirmQuit:
		return theme.Problem.Render(i18n.T("Stop now? The work on the current files is lost.")), []theme.Button{
			{Key: "y", Label: i18n.T("Yes, stop")}, {Key: "esc", Label: i18n.T("Keep converting"), Primary: true}}
	case m.stopKind == StopKindNow:
		return theme.Problem.Render(i18n.T("Stopping the current step…")), []theme.Button{{Key: "ctrl+c", Label: i18n.T("Close now")}}
	case m.stopKind == StopKindAfterCurrent:
		return theme.Caution.Render(i18n.T("Finishing the current files, then stopping…")), []theme.Button{quit}
	case m.paused:
		return theme.Caution.Render(i18n.T("Paused")), []theme.Button{resume, activity, finish, quit}
	case m.autoPaused:
		mins := m.idleMins
		if mins <= 0 {
			mins = 3
		}
		return theme.Caution.Render(i18n.T("Paused while the PC is in use, resumes after %d min without activity", mins)), []theme.Button{resume, activity, quit}
	}
	return "", []theme.Button{pause, activity, finish, quit}
}

// renderJob draws one file in progress, in jobRows lines.
func (m model) renderJob(js *jobState, w int) string {
	pct := fmt.Sprintf("  %d%%", js.pct)
	name := theme.Strong.Render(truncate(js.label, max(10, w-len(pct))))
	var meta []string
	if js.heightP > 0 {
		meta = append(meta, fmt.Sprintf("%dp", js.heightP))
	}
	if js.stage != "" {
		meta = append(meta, js.stage)
	}
	times := fmtDuration(m.jobElapsed(js))
	if js.pct > 0 {
		times = i18n.T("%s elapsed, %s left", times, m.jobETA(js))
	}
	return theme.Spread(name, theme.Strong.Render(pct), w) + "\n" +
		renderBar(js.pct, w) + "\n" +
		theme.Spread(theme.Muted.Render(strings.Join(meta, ", ")), theme.Muted.Render(times), w) + "\n"
}

const jobRows = 3

func (m model) renderLogLine(ll logLine, w int) string {
	text := ll.text
	if w < 60 {
		text = logTime.ReplaceAllString(text, "")
	}
	text = truncate(text, w)
	switch ll.kind {
	case kindKept:
		return theme.OK.Render(text)
	case kindDiscard, kindWarn:
		return theme.Caution.Render(text)
	case kindError:
		return theme.Problem.Render(text)
	case kindSummary:
		return theme.Text.Render(text)
	default:
		return theme.Muted.Render(text)
	}
}

// shownLines are the results and the warnings, or the whole log on demand.
func (m model) shownLines() []logLine {
	if m.fullLog {
		return m.logLines
	}
	var out []logLine
	for _, ll := range m.logLines {
		if ll.kind != kindSkipped {
			out = append(out, ll)
		}
	}
	if len(out) == 0 && len(m.logLines) > 0 {
		out = []logLine{{text: i18n.T("The finished files show here."), kind: kindSkipped}}
	}
	return out
}

func (m model) renderLogContent() string {
	w := m.innerWidth()
	var lines []string
	for _, ll := range m.shownLines() {
		lines = append(lines, m.renderLogLine(ll, w))
	}
	return strings.Join(lines, "\n")
}

func (m model) renderSectionSep(label string, w int) string {
	rest := max(0, w-lipgloss.Width(label)-4)
	return theme.Faint.Render("─ ") + theme.Muted.Render(label) + theme.Faint.Render(" "+strings.Repeat("─", rest+1))
}

// innerWidth is the usable width, with one empty column on each side.
func (m model) innerWidth() int { return max(20, m.width-2) }

// logHeight is what the other parts of the screen leave to the log.
func (m model) logHeight() int {
	used := 5 // header, time, bar, blank, log title
	if m.summaryReady && m.freed.before > m.freed.after {
		used++ // the sizes under the bar
	}
	used += lipgloss.Height(m.renderControlBar(m.innerWidth()))
	used += strings.Count(m.checkView(m.innerWidth())+m.notConverted(m.innerWidth()), "\n")
	if len(m.jobs) > 0 {
		used += len(m.jobs)*jobRows + 1
	}
	return max(3, m.height-used)
}

func (m model) logViewportWidth() int  { return m.innerWidth() }
func (m model) logViewportHeight() int { return m.logHeight() }

func (m model) lastLogLines(n int) []logLine {
	lines := m.shownLines()
	return lines[max(0, len(lines)-n):]
}

// clampPct bounds a progress percentage to [0, 100]. FFmpeg can report more
// than 100% when the probed duration is slightly short, which would otherwise
// show "103%" and produce a negative ETA.
func clampPct(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// renderBar renders a progress bar of the given width.
func renderBar(pct, width int) string { return theme.Temper(pct, width) }

func fmtDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// truncate clips s to maxLen terminal cells (no ANSI awareness needed here
// since we apply styles after truncation). It counts display width rather than
// runes so wide characters (CJK, emoji) cannot overflow the line.
func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxLen {
		return s
	}
	return cutWidth(s, maxLen-1) + "…"
}

// cutWidth returns the longest prefix of s that fits in w terminal cells.
func cutWidth(s string, w int) string {
	var b strings.Builder
	cur := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if cur+rw > w {
			break
		}
		b.WriteRune(r)
		cur += rw
	}
	return b.String()
}

// ── UI (thread-safe façade) ───────────────────────────────────────────────────

// Observer receives live UI telemetry events from [UI] in both interactive
// Bubble Tea mode and headless plain-text mode.
type Observer interface {
	OnStartTimer()
	OnConversionStats(totalFiles int, totalBytes int64)
	OnFileFinished(sizeBytes int64)
	OnFileSkipped(sizeBytes int64)
	OnCheck(c types.Check)
	OnJobStart(id uint64, label string, fileNum, totalFiles, heightP int, totalSeconds float64)
	OnJobProgress(id uint64, pct int)
	OnJobStage(id uint64, stage string, resetStart bool)
	OnJobComplete(id uint64, result, summary, kind string)
	OnLog(line string)
	OnControlState(paused bool, stopping StopKind)
	OnSummary(lines []string)
}

func kindToString(k completionKind) string {
	switch k {
	case kindKept:
		return "kept"
	case kindDiscard:
		return "discard"
	case kindError:
		return "error"
	case kindSummary:
		return "summary"
	default:
		return "info"
	}
}

// UI wraps a Bubble Tea program and exposes a thread-safe API for worker
// goroutines to drive the display.
type UI struct {
	searchedAt atomic.Int64 // when Searching last reported, in ms
	prog       *tea.Program
	nextID     atomic.Uint64
	mu         sync.Mutex
	observer   Observer
	logW       *tuiWriter
	timerStart time.Time
	offerTaken chan Offered // one value when the program ends, see ShowSummary
	// plain mode: used when stdout is not a TTY
	plain  bool
	plainW io.Writer
}

func (u *UI) notify(fn func(Observer)) {
	u.mu.Lock()
	obs := u.observer
	u.mu.Unlock()
	if obs != nil {
		fn(obs)
	}
}

// SetObserver attaches (or replaces) a live telemetry Observer on u.
func (u *UI) SetObserver(obs Observer) {
	u.mu.Lock()
	u.observer = obs
	u.mu.Unlock()
}

// SetWebURL displays the active Web UI URL in the TUI title bar when wide enough.
func (u *UI) SetWebURL(url string) {
	if u.plain {
		return
	}
	u.prog.Send(msgSetWebURL{url: url})
}

// New creates and starts a Bubble Tea UI writing to stdout.
// When stdout is not a TTY (e.g. redirected to a file), the TUI is skipped
// and a plain-text fallback is used instead.
//
// opts describes which setup questions to ask before conversion begins.
// The returned channel receives exactly one SetupAnswers value (then closes)
// when the user finishes the setup phase.  If setup is entirely skipped (all
// flags pre-filled), the channel is closed immediately with zero-value answers.
//
// onControl is called (from the Bubble Tea goroutine) when the user presses
// p/s/q during conversion. It must be non-blocking. Pass nil to disable key handling.
//
// Call [UI.Wait] (or defer it) to block until the program exits.
func New(opts SetupOptions, onControl func(action ControlAction)) (*UI, <-chan SetupAnswers) {
	answersCh := make(chan SetupAnswers, 1)

	// If stdout is not a terminal, skip Bubble Tea entirely — it requires a TTY.
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		// Deliver zero-value answers (NOT Cancelled) so callers proceed using
		// their CLI flags/config; a missing input path is reported by the caller.
		go func() {
			answersCh <- SetupAnswers{}
			close(answersCh)
		}()
		return NewPlain(os.Stdout), answersCh
	}

	// screenReady is closed as soon as the alt-screen gets its first
	// WindowSizeMsg.  convertReady is closed when the converting phase is
	// initialised (may be much later when setup phase is active).
	screenReady := make(chan struct{})
	convertReady := make(chan struct{})

	m := initialModel(opts, answersCh)
	m.onReady = func() {
		select {
		case <-convertReady:
		default:
			close(convertReady)
		}
	}
	m.onScreenReady = func() {
		select {
		case <-screenReady:
		default:
			close(screenReady)
		}
	}
	if onControl != nil {
		m.onControl = func(a controlAction) { onControl(ControlAction(a)) }
	}
	prog := tea.NewProgram(m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	w := &tuiWriter{prog: prog}
	u := &UI{prog: prog, logW: w, offerTaken: make(chan Offered, 1)}
	w.onLine = func(line string) {
		u.notify(func(o Observer) { o.OnLog(line) })
	}
	go func() {
		final, _ := prog.Run()
		fm, ok := final.(model)
		if !ok {
			fm.offerTaken = OfferedNothing
		}
		u.offerTaken <- fm.offerTaken
	}()

	// Wait for the alt-screen to be ready (first WindowSizeMsg).
	// When setup is active the caller then waits on answersCh independently;
	// when setup is skipped we additionally wait for convertReady.
	select {
	case <-screenReady:
	case <-time.After(2 * time.Second):
	}
	if m.phase == phaseConverting {
		// No setup — also wait for the viewport to initialise.
		select {
		case <-convertReady:
		case <-time.After(2 * time.Second):
		}
	}
	return u, answersCh
}

// NewPlain returns a UI that writes plain text to w instead of driving a
// Bubble Tea program. It is what New uses when stdout is not a terminal, and it
// lets callers (and tests) run the conversion code without a TTY.
func NewPlain(w io.Writer) *UI {
	tw := &tuiWriter{plain: true, plainW: w}
	u := &UI{plain: true, plainW: w, logW: tw}
	tw.onLine = func(line string) {
		u.notify(func(o Observer) { o.OnLog(line) })
	}
	return u
}

// ControlAction mirrors the internal controlAction for external callers.
type ControlAction int

const (
	// ActionPause requests the pipeline to pause/resume.
	ActionPause ControlAction = ControlAction(actionPause)
	// ActionStopAfterCurrent requests a graceful stop after the current job finishes.
	ActionStopAfterCurrent ControlAction = ControlAction(actionStopAfterCurrent)
	// ActionStopNow requests an immediate pipeline abort.
	ActionStopNow ControlAction = ControlAction(actionStopNow)
	// ActionCycleActivity cycles the PC user-activity mode (Eco -> Pause -> Off -> Eco).
	ActionCycleActivity ControlAction = ControlAction(actionCycleActivity)
	// ActionCloseNow requests to end the program while a stop takes too long.
	ActionCloseNow ControlAction = ControlAction(actionCloseNow)
)

// SendControlState pushes updated pause/stop state into the TUI so the
// status bar reflects the current reality.
func (u *UI) SendControlState(paused bool, stopping StopKind) {
	u.notify(func(o Observer) { o.OnControlState(paused, stopping) })
	if u.plain {
		return
	}
	u.prog.Send(msgControlState{paused: paused, stopping: stopping})
}

// SendActivityState updates the PC user-activity badge and auto-pause state in the TUI.
func (u *UI) SendActivityState(badge string, autoPaused bool, idleMins int) {
	if u.plain {
		return
	}
	u.prog.Send(msgActivityState{badge: badge, autoPaused: autoPaused, idleMins: idleMins})
}

// Wait shuts down the Bubble Tea program and waits for it to finish.
// Call this before the process exits (typically via defer).
func (u *UI) Wait() {
	if u.plain {
		return
	}
	u.prog.Quit()
	// small grace period so the final frame is flushed
	time.Sleep(100 * time.Millisecond)
}

// Kill gives the terminal back at once.
func (u *UI) Kill() {
	if u.plain {
		return
	}
	u.prog.Kill()
	u.prog.Wait()
}

// Offers are the questions for the next steps after a run, "" for none.
type Offers struct {
	Originals  string
	Duplicates string
}

// Offered is the offer that the user accepted.
type Offered int

const (
	OfferedNothing Offered = iota
	OfferedOriginals
	OfferedDuplicates
)

// ShowSummary appends the summary lines to the TUI log viewport, switches the
// control bar to "press Enter to exit" mode, and blocks until the user quits
// (Enter / q / ctrl+c) or the program exits for any other reason. Without
// waitForUser it closes the screen at once, for runs started by a script.
//
// The result tells which of the offers the user accepted. Without a user none is
// shown, so they cannot hold up a script.
//
// Call this instead of Wait() when you want the user to read the summary before
// the alt-screen is torn down.  After ShowSummary returns the alt-screen has
// been restored and it is safe to print to stdout normally.
func (u *UI) ShowSummary(lines []string, offers Offers, waitForUser bool) Offered {
	u.notify(func(o Observer) { o.OnSummary(lines) })
	if u.plain {
		// Plain mode: just print the lines directly.
		for _, l := range lines {
			fmt.Fprintln(u.plainW, l)
		}
		return OfferedNothing
	}
	if !waitForUser {
		offers = Offers{}
	}
	u.prog.Send(msgShowSummary{lines: lines, offers: offers})
	if !waitForUser {
		u.prog.Quit()
	}
	// prog.Run() returns when the program quits (user pressed Enter/q or
	// tea.Quit was sent).  We already launched it in a goroutine in New(), so
	// we just wait for that goroutine via the program's built-in wait.
	u.prog.Wait()
	return <-u.offerTaken
}

// Freed tells how large the converted files were and are, for the summary.
func (u *UI) Freed(before, after int64) {
	if !u.plain {
		u.prog.Send(msgFreed{before, after})
	}
}

// StartTimer signals that work has begun — starts the global elapsed timer.
func (u *UI) StartTimer() {
	u.timerStart = time.Now()
	u.notify(func(o Observer) { o.OnStartTimer() })
	if u.plain {
		return
	}
	u.prog.Send(msgStartTimer{})
}

// SetConversionStats informs the TUI of the total file count and total byte
// size for all files that will be processed, enabling a global ETA estimate.
func (u *UI) SetConversionStats(totalFiles int, totalBytes int64) {
	u.notify(func(o Observer) { o.OnConversionStats(totalFiles, totalBytes) })
	if u.plain {
		return
	}
	u.prog.Send(msgSetConversionStats{totalFiles: totalFiles, totalBytes: totalBytes})
}

// SetStats gives the counters of the run, to show the files not converted.
func (u *UI) SetStats(stats *types.Stats) {
	if !u.plain {
		u.prog.Send(msgStats{stats})
	}
}

// Searching tells how many videos were found so far.
func (u *UI) Searching(found int) {
	if last := u.searchedAt.Load(); found == 0 || time.Now().UnixMilli()-last >= repaintInterval.Milliseconds() {
		u.searchedAt.Store(time.Now().UnixMilli())
		u.Check(types.Check{Searching: true, Done: found})
	}
}

// Check shows what happens before the conversions, and next to the first ones.
func (u *UI) Check(c types.Check) {
	u.notify(func(o Observer) { o.OnCheck(c) })
	if !u.plain {
		u.prog.Send(msgCheck(c))
	}
}

// FileSkipped takes one file that needs no encoding out of the progress and of
// the global ETA. sizeBytes is its size (0 if unknown).
func (u *UI) FileSkipped(sizeBytes int64) {
	u.notify(func(o Observer) { o.OnFileSkipped(sizeBytes) })
	if u.plain {
		return
	}
	u.prog.Send(msgFileSkipped{sizeBytes: sizeBytes})
}

// FileFinished notifies the TUI that the encode of one file ended, updating the
// global ETA.
// sizeBytes should be the original file size (0 if unknown).
func (u *UI) FileFinished(sizeBytes int64) {
	u.notify(func(o Observer) { o.OnFileFinished(sizeBytes) })
	if u.plain {
		return
	}
	u.prog.Send(msgFileFinished{sizeBytes: sizeBytes})
}

// Elapsed returns the wall-clock duration since StartTimer was called.
// Returns 0 if StartTimer was never called.
func (u *UI) Elapsed() time.Duration {
	if u.timerStart.IsZero() {
		return 0
	}
	return time.Since(u.timerStart).Round(time.Second)
}

// StartJob registers a new conversion job and returns an opaque job ID.
// fileNum/totalFiles are used for the "[N/M]" counter.
// heightP is the video vertical resolution (0 to omit).
// totalSeconds is the video duration (used for ETA; 0 = unknown).
func (u *UI) StartJob(label string, fileNum, totalFiles, heightP int, totalSeconds float64) uint64 {
	id := u.nextID.Add(1)
	u.notify(func(o Observer) { o.OnJobStart(id, label, fileNum, totalFiles, heightP, totalSeconds) })
	if u.plain {
		fmt.Fprint(u.plainW, i18n.T("[%d/%d] Converting: %s (%dp)\n", fileNum, totalFiles, label, heightP))
		return id
	}
	u.prog.Send(msgJobStart{
		id:           id,
		label:        label,
		fileNum:      fileNum,
		totalFiles:   totalFiles,
		heightP:      heightP,
		totalSeconds: totalSeconds,
	})
	return id
}

// UpdateProgress updates the progress for a running job (0–100).
// Thread-safe; can be called from any goroutine.
func (u *UI) UpdateProgress(id uint64, pct int) {
	u.notify(func(o Observer) { o.OnJobProgress(id, pct) })
	if u.plain {
		return // no progress output in plain mode
	}
	u.prog.Send(msgJobProgress{id: id, pct: pct})
}

// SetJobStage updates the live stage subtitle shown next to resolution for a
// running job (e.g. "Calibrating VMAF…", "AV1 CRF 25", "Verifying VMAF…").
// When resetStart is true, the job's elapsed/ETA clock restarts from now.
func (u *UI) SetJobStage(id uint64, stage string, resetStart bool) {
	u.notify(func(o Observer) { o.OnJobStage(id, stage, resetStart) })
	if u.plain {
		return
	}
	u.prog.Send(msgJobStage{id: id, stage: stage, resetStart: resetStart})
}

// CompleteJob removes the active bar and appends a completion summary line.
// result is why the file was not converted, for package outcome, or "".
func (u *UI) CompleteJob(id uint64, result, summary string, kind completionKind) {
	u.notify(func(o Observer) { o.OnJobComplete(id, result, summary, kindToString(kind)) })
	if u.plain {
		fmt.Fprintln(u.plainW, summary)
		return
	}
	u.prog.Send(msgJobComplete{id: id, summary: summary, kind: kind})
}

// CompleteKept is a helper for kept files.
func (u *UI) CompleteKept(id uint64, summary string) {
	u.CompleteJob(id, "", summary, kindKept)
}

// CompleteDiscard is a helper for discarded files.
func (u *UI) CompleteDiscard(id uint64, result, summary string) {
	u.CompleteJob(id, result, summary, kindDiscard)
}

// CompleteError is a helper for errored files.
func (u *UI) CompleteError(id uint64, result, summary string) {
	u.CompleteJob(id, result, summary, kindError)
}

// Writer returns an io.Writer that routes lines into the TUI log panel.
// Suitable for use as the logrus output writer.
func (u *UI) Writer() io.Writer {
	return u.logW
}

// PrintSummary writes the final summary block directly (after TUI exits).
// Call this AFTER Wait() so the alternate screen has been restored.
func (u *UI) PrintSummary(lines []string) {
	for _, l := range lines {
		fmt.Println(l)
	}
}

// ── tuiWriter ─────────────────────────────────────────────────────────────────

// tuiWriter adapts io.Writer to route log lines into the TUI via Send.
type tuiWriter struct {
	prog   *tea.Program
	buf    strings.Builder
	mu     sync.Mutex
	onLine func(string)
	// plain mode: write directly instead of sending to Bubble Tea
	plain  bool
	plainW io.Writer
}

// Write implements io.Writer. Lines marked with logging.FileOnlyPrefix are
// dropped from the screen.
// logTime matches the time at the start of a log line.
var logTime = regexp.MustCompile(`^\[[0-9:.]+\] `)

// emptyLogLine matches a line with nothing after its time.
var emptyLogLine = regexp.MustCompile(`^(\[[0-9:.]+\])?\s*$`)

func (w *tuiWriter) Write(p []byte) (n int, err error) {
	w.mu.Lock()
	var emitted []string
	w.buf.Write(p)
	for {
		s := w.buf.String()
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(s[:idx], "\r")
		w.buf.Reset()
		w.buf.WriteString(s[idx+1:])
		if !emptyLogLine.MatchString(line) && !strings.Contains(line, logging.FileOnlyPrefix) {
			emitted = append(emitted, line)
		}
	}
	if w.plain {
		out := strings.ReplaceAll(string(p), logging.FileOnlyPrefix, "")
		if out != "" && out != "\n" {
			_, err = w.plainW.Write([]byte(out))
		}
	} else {
		for _, line := range emitted {
			w.prog.Send(msgLog{text: line})
		}
	}
	onLine := w.onLine
	w.mu.Unlock()

	if onLine != nil {
		for _, line := range emitted {
			onLine(line)
		}
	}
	return len(p), err
}
