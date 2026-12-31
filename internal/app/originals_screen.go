// Package app — originals_screen.go
//
// Full-screen list of the originals that have a converted copy. It opens from
// the end of a run (originals of that run) and from the main menu (all of them).
// The new files take the places of the ticked originals, which go to the
// Recycle Bin.
// Nothing is ticked at the start, and nothing moves without a confirmation.
package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/originals"
)

// runOriginalsScreen shows the list until the user leaves. It reports whether
// they pressed Ctrl+C to leave Reforge altogether, and whether files were replaced.
func runOriginalsScreen(f *originals.Finder, run int64, log *logrus.Logger) (quit, replaced bool) {
	final, err := tea.NewProgram(newOriginalsModel(f, run, log), tea.WithAltScreen()).Run()
	if err != nil {
		fmt.Println(i18n.T("Error: %v\n", err))
		return false, false
	}
	fm, _ := final.(originalsModel)
	return fm.quit, fm.replaced
}

type originalsState int

const (
	originalsLoading originalsState = iota
	originalsList
	originalsConfirm
	originalsMoving
)

type originalsModel struct {
	finder  *originals.Finder
	log     *logrus.Logger
	run     int64 // the run that just ended, 0 when opened from the menu
	onlyRun bool  // show the originals of that run only
	state   originalsState

	listing  originals.Listing
	shown    []originals.Item
	ticked   map[string]bool
	failures map[string]originals.Result
	cursor   int
	message  string

	binOnly       bool     // leave the new files where they are
	replaced      bool     // at least one new file took its place
	queue         []string // originals still to move
	total         int
	moved, failed int
	leaving       bool // leave after the move in progress
	quit          bool

	width, height int
}

type (
	originalsLoadedMsg struct {
		listing originals.Listing
		err     error
	}
	originalMovedMsg struct {
		result originals.Result
		err    error
	}
	copyOpenedMsg struct{ err error }
)

func newOriginalsModel(f *originals.Finder, run int64, log *logrus.Logger) originalsModel {
	return originalsModel{
		finder: f, log: log, run: run, onlyRun: run != 0,
		ticked: map[string]bool{}, failures: map[string]originals.Result{},
	}
}

func (m originalsModel) Init() tea.Cmd { return m.load() }

func (m originalsModel) load() tea.Cmd {
	return func() tea.Msg {
		listing, err := m.finder.List(context.Background())
		return originalsLoadedMsg{listing: listing, err: err}
	}
}

// moveNext moves one original at a time, so that the screen can show progress
// and the user can stop between two files.
func (m originalsModel) moveNext() tea.Cmd {
	id := m.queue[0]
	action, done := m.finder.Replace, "Original replaced with its converted file"
	if m.binOnly {
		action, done = m.finder.Trash, "Original sent to the Recycle Bin"
	}
	return func() tea.Msg {
		results, err := action(context.Background(), []string{id})
		if err != nil || len(results) != 1 {
			return originalMovedMsg{result: originals.Result{ID: id}, err: err}
		}
		logTrashed(m.log, done, results[0])
		return originalMovedMsg{result: results[0]}
	}
}

func (m originalsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case originalsLoadedMsg:
		m.state = originalsList
		if msg.err != nil {
			m.message = i18n.T("Error: %v", msg.err)
			return m, nil
		}
		m.listing = msg.listing
		m.refresh()
	case copyOpenedMsg:
		if msg.err != nil {
			m.message = i18n.T("Error: %v", msg.err)
		}
	case originalMovedMsg:
		return m.afterMove(msg)
	case tea.KeyMsg:
		return m.updateKey(msg.String())
	}
	return m, nil
}

func (m originalsModel) afterMove(msg originalMovedMsg) (tea.Model, tea.Cmd) {
	m.queue = m.queue[1:]
	switch {
	case msg.err != nil:
		m.queue = nil
	case msg.result.Reason != "":
		m.failed++
		m.failures[msg.result.ID] = msg.result
		delete(m.ticked, msg.result.ID)
	default:
		m.moved++
		m.replaced = m.replaced || !m.binOnly
		delete(m.ticked, msg.result.ID)
	}
	if m.leaving {
		return m, tea.Quit
	}
	if len(m.queue) > 0 {
		return m, m.moveNext()
	}
	m.message = i18n.T("%d done", m.moved)
	if m.failed > 0 {
		m.message += " · " + i18n.T("%d left in place", m.failed)
	}
	if msg.err != nil {
		m.message += " · " + i18n.T("Error: %v", msg.err)
	}
	m.state = originalsLoading
	return m, m.load()
}

// refresh applies the filter and forgets ticks on originals that are gone.
func (m *originalsModel) refresh() {
	m.shown = m.listing.Items
	if m.onlyRun {
		m.shown = originals.OfRun(m.listing.Items, m.run)
	}
	present := make(map[string]bool, len(m.listing.Items))
	for _, x := range m.shown {
		present[x.ID] = true
	}
	for id := range m.ticked {
		if !present[id] {
			delete(m.ticked, id) // never move what the list does not show
		}
	}
	m.moveCursor(0)
}

func (m *originalsModel) moveCursor(by int) {
	m.cursor = max(0, min(m.cursor+by, len(m.shown)-1))
}

func (m originalsModel) selected() []originals.Item {
	return slices.DeleteFunc(slices.Clone(m.shown), func(x originals.Item) bool { return !m.ticked[x.ID] })
}

func (m originalsModel) updateKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" {
		m.quit = true
	}
	switch m.state {
	case originalsMoving:
		if key == "ctrl+c" || key == "esc" || key == "q" {
			// Let the system finish the file in progress.
			m.queue = m.queue[:1]
			m.leaving = key == "ctrl+c"
		}
		return m, nil
	case originalsConfirm:
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "y", "Y", "b", "B":
			m.binOnly = key == "b" || key == "B"
			m.queue = nil
			for _, x := range m.selected() {
				if !x.Gone || !m.binOnly {
					m.queue = append(m.queue, x.ID)
				}
			}
			if len(m.queue) == 0 {
				m.state = originalsList
				return m, nil
			}
			m.state, m.total, m.moved, m.failed = originalsMoving, len(m.queue), 0, 0
			m.failures = map[string]originals.Result{}
			return m, m.moveNext()
		}
		m.state = originalsList
		return m, nil
	}
	switch key {
	case "ctrl+c", "esc", "q":
		return m, tea.Quit
	}
	if m.state == originalsLoading {
		return m, nil
	}
	m.message = ""
	switch key {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.listHeight())
	case "pgdown":
		m.moveCursor(m.listHeight())
	case "home", "g":
		m.moveCursor(-len(m.shown))
	case "end", "G":
		m.moveCursor(len(m.shown))
	case " ", "x":
		if len(m.shown) > 0 {
			id := m.shown[m.cursor].ID
			if m.ticked[id] {
				delete(m.ticked, id)
			} else {
				m.ticked[id] = true
			}
			m.moveCursor(1)
		}
	case "a":
		// A second press unticks everything.
		if len(m.selected()) == len(m.shown) {
			clear(m.ticked)
			break
		}
		for _, x := range m.shown {
			m.ticked[x.ID] = true
		}
	case "v":
		if len(m.shown) > 0 {
			path := m.shown[m.cursor].CopyPath
			return m, func() tea.Msg { return copyOpenedMsg{err: openFile(path)} }
		}
	case "tab":
		if m.run != 0 {
			m.onlyRun = !m.onlyRun
			m.refresh()
		}
	case "enter":
		if len(m.selected()) == 0 {
			m.message = i18n.T("Select videos first: [a] for all, [Space] for one.")
			break
		}
		m.state = originalsConfirm
	}
	return m, nil
}

// ── View ─────────────────────────────────────────────────────────────────────

var originalsStyleWarn = lipgloss.NewStyle().Foreground(lipgloss.Color("#F59E0B"))

const originalsChrome = 14 // lines around the list, plus the last row of the terminal

func (m originalsModel) listHeight() int { return max(1, m.height-originalsChrome) }

func (m originalsModel) View() string {
	if m.width == 0 {
		return i18n.T("Loading…")
	}
	w := m.width - 1
	line := func(style lipgloss.Style, s string) string {
		return style.Render(cutRight(s, w)) + "\n"
	}
	title := i18n.T("Replace the originals")
	if m.onlyRun {
		title = i18n.T("Replace the originals of this run")
	}
	var b strings.Builder
	b.WriteString(line(runsStyleTitle, "Reforge  —  "+title))
	b.WriteString(line(runsStyleHint, m.keysHint()))
	if m.state == originalsConfirm {
		b.WriteString("\n" + m.confirmView(line))
		return clampLines(b.String(), m.height-1)
	}
	b.WriteString(line(runsStyleHint, m.tickHint()))
	b.WriteString("\n")
	b.WriteString(line(runsStyleDim, i18n.T("The original goes to the Recycle Bin and the new file takes its place.")))
	b.WriteString(line(runsStyleDim, i18n.T("Only what you select moves. Watch a few of the new files first.")))
	b.WriteString(line(runsStyleDim, m.binsText()))
	b.WriteString("\n" + m.rowsView(w) + "\n")
	b.WriteString(m.detailView(line))
	b.WriteString(line(runsStyleHeader, m.statusText()))
	return clampLines(b.String(), m.height-1)
}

func (m originalsModel) keysHint() string {
	switch m.state {
	case originalsMoving:
		return i18n.T("[Esc] stop after this file")
	case originalsConfirm:
		return i18n.T("[y] replace   [b] only the Recycle Bin   [any other key] go back")
	}
	return i18n.T("[Enter] replace with the new files   [Esc/q] leave")
}

func (m originalsModel) tickHint() string {
	hint := i18n.T("[a] select all   [Space] select one   [v] watch")
	if m.run != 0 {
		hint += "   " + i18n.T("[Tab] this run / all runs")
	}
	return hint
}

func (m originalsModel) binsText() string {
	var parts []string
	for _, bin := range m.listing.Bins {
		text := i18n.T("Recycle Bin available")
		if !bin.Available {
			text = i18n.T("no Recycle Bin, its originals stay")
		} else if bin.Room >= 0 {
			text = i18n.T("room in the Recycle Bin: %s", formatBytes(bin.Room))
		}
		parts = append(parts, bin.Drive+" "+text)
	}
	return strings.Join(parts, " · ")
}

func (m originalsModel) rowsView(w int) string {
	h := m.listHeight()
	if len(m.shown) == 0 {
		text := i18n.T("There is nothing to replace.")
		if m.state == originalsLoading {
			text = i18n.T("Checking the files…")
		}
		return runsStyleDim.Render(cutRight(text, w)) + strings.Repeat("\n", h)
	}
	start := max(0, min(m.cursor-h/2, len(m.shown)-h))
	var b strings.Builder
	for i := start; i < start+h; i++ {
		if i < len(m.shown) {
			b.WriteString(m.row(i, w))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m originalsModel) row(i, w int) string {
	x := m.shown[i]
	mark, style := "  ", lipgloss.NewStyle()
	if i == m.cursor {
		mark, style = "❯ ", runsStyleSelected
	}
	switch _, failed := m.failures[x.ID]; {
	case m.ticked[x.ID]:
		mark += "[x] "
	case failed:
		mark += "[!] "
	default:
		mark += "[ ] "
	}
	before := formatBytes(x.Size)
	if x.Gone {
		before = i18n.T("gone")
	}
	size := fmt.Sprintf("  %10s → %-10s  ", before, formatBytes(x.CopySize))
	quality := fmt.Sprintf("%-12s", qualityText(x))
	nameW := max(8, w-lipgloss.Width(mark+size+quality))
	name := truncate(filepath.Base(x.Path), nameW)
	name += strings.Repeat(" ", max(0, nameW-lipgloss.Width(name)))
	qualityStyle := runsStyleSaved
	if x.Metric == "" {
		qualityStyle = originalsStyleWarn
	}
	return style.Render(mark+name) + runsStyleDim.Render(size) + qualityStyle.Render(quality)
}

func qualityText(x originals.Item) string {
	switch x.Metric {
	case "":
		return i18n.T("Not measured")
	case "vmaf":
		return fmt.Sprintf("VMAF %.1f", x.Score)
	}
	return fmt.Sprintf("%s %.3f", strings.ToUpper(x.Metric), x.Score)
}

func (m originalsModel) detailView(line func(lipgloss.Style, string) string) string {
	if len(m.shown) == 0 {
		return "\n\n\n"
	}
	x := m.shown[m.cursor]
	note := i18n.T("Converted: %s", shortTimestamp(x.ConvertedAt))
	style := runsStyleDim
	if res, ok := m.failures[x.ID]; ok {
		note, style = trashReasonText(res), originalsStyleWarn
	} else if x.Metric == "vmaf" && x.ScoreMin > 0 {
		note += fmt.Sprintf(" · min VMAF %.1f", x.ScoreMin)
	}
	return line(runsStyleDim, i18n.T("Original: %s", x.Path)) +
		line(runsStyleDim, i18n.T("New file: %s", x.CopyPath)) +
		line(style, note)
}

func (m originalsModel) statusText() string {
	switch {
	case m.state == originalsMoving:
		return i18n.T("Video %d of %d…", m.total-len(m.queue)+1, m.total)
	case m.message != "":
		return m.message
	}
	list := m.selected()
	text := i18n.T("Selected: %d of %d (%s)", len(list), len(m.shown), formatBytes(originals.TotalSize(list)))
	if n := unmeasuredCount(list); n > 0 {
		text += " · " + i18n.T("%d not measured", n)
	}
	if hidden := m.hiddenCount(); hidden > 0 {
		text += " · " + i18n.T("%d more not offered: a file changed, is missing, or has a low quality", hidden)
	}
	return text
}

func (m originalsModel) hiddenCount() (n int) {
	if m.onlyRun {
		return 0 // the count is for all runs
	}
	for _, c := range m.listing.Hidden {
		n += c
	}
	return n
}

func (m originalsModel) confirmView(line func(lipgloss.Style, string) string) string {
	list := m.selected()
	out := line(runsStyleHeader, i18n.T("Replace %d original(s) (%s) with the new files?", len(list), formatBytes(originals.TotalSize(list))))
	unmeasured, gone := unmeasuredCount(list), 0
	perDrive := map[string]int64{}
	for _, x := range list {
		perDrive[x.Drive] += x.Size
		if x.Gone {
			gone++
		}
	}
	if gone > 0 {
		out += line(runsStyleDim, i18n.T("%d original(s) already gone: only the new file moves.", gone))
	}
	if unmeasured > 0 {
		out += line(originalsStyleWarn, i18n.T("%d without a quality score: watch these new files first.", unmeasured))
	}
	for _, bin := range m.listing.Bins {
		if size := perDrive[bin.Drive]; size > 0 && (!bin.Available || bin.Room >= 0 && size > bin.Room) {
			out += line(originalsStyleWarn, i18n.T("%s: the Recycle Bin is missing or too small for all of them. What does not fit stays in place.", bin.Drive))
		}
	}
	return out + "\n" +
		line(runsStyleDim, i18n.T("Reforge checks each new file first, and puts everything back if a step fails.")) +
		line(runsStyleDim, i18n.T("Nothing is deleted for good."))
}

func unmeasuredCount(list []originals.Item) (n int) {
	for _, x := range list {
		if x.Metric == "" {
			n++
		}
	}
	return n
}

func trashReasonText(res originals.Result) string {
	text := map[string]string{
		originals.ReasonGone:        i18n.N("The original is no longer there"),
		originals.ReasonChanged:     i18n.N("The original changed since the conversion"),
		originals.ReasonCopyMissing: i18n.N("The converted copy is no longer there"),
		originals.ReasonCopyChanged: i18n.N("The converted copy changed"),
		originals.ReasonLowQuality:  i18n.N("Quality below the minimum"),
		originals.ReasonOffline:     i18n.N("The drive cannot be reached"),
		originals.ReasonCopyBad:     i18n.N("Left in place: the copy failed the check"),
		originals.ReasonNoBin:       i18n.N("Left in place: this drive has no Recycle Bin"),
		originals.ReasonBinFull:     i18n.N("Left in place: not enough room in the Recycle Bin. Empty it or make it larger"),
		originals.ReasonFailed:      i18n.N("Left in place: the system refused"),
		originals.ReasonTaken:       i18n.N("Left in place: another file already has that name"),
		originals.ReasonInUse:       i18n.N("Left in place: the video is open in another program. Close it and try again"),
		originals.ReasonNoRoom:      i18n.N("Left in place: not enough room on the drive of the original"),
		originals.ReasonUnknown:     i18n.N("Conversion not found"),
	}[res.Reason]
	if res.Detail != "" {
		return i18n.T(text) + " (" + res.Detail + ")"
	}
	return i18n.T(text)
}

// cutRight shortens plain text to w cells.
func cutRight(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > w {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}
