package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/originals"
	"github.com/ydakilux/reforge/internal/theme"
)

// runDuplicatesScreen lists the copies that can go to the Recycle Bin, of one
// run or, with 0, of all. Nothing is ticked at the start. It reports whether the
// user pressed Ctrl+C to leave Reforge altogether.
func runDuplicatesScreen(f *originals.Finder, run int64, log *logrus.Logger) (quit bool) {
	final, err := tea.NewProgram(newDuplicatesModel(f, run, log), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if err != nil {
		fmt.Println(couldNot(err))
		return false
	}
	fm, _ := final.(duplicatesModel)
	return fm.quit
}

type duplicatesModel struct {
	finder *originals.Finder
	log    *logrus.Logger
	run    int64
	state  originalsState

	ctx  context.Context // ends the comparison in progress
	stop context.CancelFunc

	items    []originals.Duplicate
	bins     []originals.Bin
	hidden   map[string]int
	ticked   map[string]bool
	failures map[string]originals.Result
	cursor   int
	message  string

	queue          []string
	total, removed int
	reading        *atomic.Pointer[originals.Progress]
	quit           bool

	width, height int
}

type (
	duplicatesLoadedMsg struct {
		list originals.DuplicateListing
		err  error
	}
	duplicateMovedMsg struct {
		result originals.Result
		err    error
	}
)

func newDuplicatesModel(f *originals.Finder, run int64, log *logrus.Logger) duplicatesModel {
	reading := new(atomic.Pointer[originals.Progress])
	f.OnProgress = func(p originals.Progress) { reading.Store(&p) }
	ctx, stop := context.WithCancel(context.Background())
	return duplicatesModel{
		finder: f, log: log, run: run, ctx: ctx, stop: stop, reading: reading,
		ticked: map[string]bool{}, failures: map[string]originals.Result{},
	}
}

func (m duplicatesModel) Init() tea.Cmd { return m.load() }

func (m duplicatesModel) load() tea.Cmd {
	return func() tea.Msg {
		list, err := m.finder.Duplicates(context.Background())
		return duplicatesLoadedMsg{list, err}
	}
}

func (m duplicatesModel) moveNext() tea.Cmd {
	id := m.queue[0]
	return func() tea.Msg {
		results, err := m.finder.TrashDuplicates(m.ctx, []string{id})
		if err != nil || len(results) != 1 {
			return duplicateMovedMsg{originals.Result{ID: id}, err}
		}
		logDuplicate(m.log, results[0])
		return duplicateMovedMsg{result: results[0]}
	}
}

func logDuplicate(log *logrus.Logger, res originals.Result) {
	if res.Reason == "" {
		log.Infof("Duplicate sent to the Recycle Bin: %s", res.Path)
	} else {
		log.Warnf("Duplicate not moved (%s %s): %s", res.Reason, res.Detail, res.Path)
	}
}

func (m duplicatesModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case duplicatesLoadedMsg:
		m.state = originalsList
		if msg.err != nil {
			m.message = couldNot(msg.err)
			return m, nil
		}
		m.items, m.bins, m.hidden = msg.list.Items, msg.list.Bins, msg.list.Hidden
		if m.run != 0 {
			m.items, m.hidden = originals.DuplicatesOfRun(m.items, m.run), nil
		}
		for id := range m.ticked {
			if !slices.ContainsFunc(m.items, func(x originals.Duplicate) bool { return x.ID == id }) {
				delete(m.ticked, id)
			}
		}
		m.moveCursor(0)
		if i := slices.IndexFunc(m.items, func(x originals.Duplicate) bool { return m.failures[x.ID].Reason != "" }); i >= 0 {
			m.cursor = i
		}
	case duplicateMovedMsg:
		return m.afterMove(msg)
	case originalTickMsg:
		if m.state == originalsMoving {
			return m, duplicatesTick()
		}
	case tea.MouseMsg:
		if m.state == originalsConfirm && tea.MouseEvent(msg).IsWheel() {
			return m, nil
		}
		key, zone := theme.Press(msg, m.frame())
		cursor := m.cursor
		if _, err := fmt.Sscanf(zone, "item:%d", &cursor); err == nil && m.state == originalsList {
			m.cursor = cursor
			next, cmd := m.updateKey(" ")
			after := next.(duplicatesModel)
			after.cursor = cursor // stay on the line that was pressed
			return after, cmd
		}
		if key != "" {
			return m.updateKey(key)
		}
	case tea.KeyMsg:
		return m.updateKey(msg.String())
	}
	return m, nil
}

func duplicatesTick() tea.Cmd {
	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return originalTickMsg{} })
}

func (m duplicatesModel) afterMove(msg duplicateMovedMsg) (tea.Model, tea.Cmd) {
	m.reading.Store(nil)
	m.queue = m.queue[1:]
	delete(m.ticked, msg.result.ID)
	stopped := m.ctx.Err() != nil
	switch {
	case msg.err != nil:
		m.queue = nil
	case msg.result.Reason != "" && !stopped:
		m.failures[msg.result.ID] = msg.result
	case msg.result.Reason == "":
		m.removed++
	}
	if m.quit {
		return m, tea.Quit
	}
	if len(m.queue) > 0 && !stopped {
		return m, m.moveNext()
	}
	m.queue = nil
	m.message = i18n.T("%d done", m.removed)
	if left := m.total - m.removed; left > 0 {
		m.message += ", " + i18n.T("%d left in place", left)
	}
	if msg.err != nil && !stopped {
		m.message += ", " + couldNot(msg.err)
	}
	m.state = originalsLoading
	return m, m.load()
}

func (m *duplicatesModel) moveCursor(by int) {
	m.cursor = max(0, min(m.cursor+by, len(m.items)-1))
}

func (m duplicatesModel) selected() []originals.Duplicate {
	return slices.DeleteFunc(slices.Clone(m.items), func(x originals.Duplicate) bool { return !m.ticked[x.ID] })
}

func (m duplicatesModel) updateKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" {
		m.quit = true
	}
	switch m.state {
	case originalsMoving:
		if key == "ctrl+c" || key == "esc" || key == "q" {
			m.stop() // a comparison changes nothing, so it can end at once
		}
		return m, nil
	case originalsConfirm:
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "y", "Y":
			m.queue, m.removed = nil, 0
			for _, x := range m.selected() {
				m.queue = append(m.queue, x.ID)
			}
			m.ctx, m.stop = context.WithCancel(context.Background())
			m.state, m.total, m.failures = originalsMoving, len(m.queue), map[string]originals.Result{}
			return m, tea.Batch(m.moveNext(), duplicatesTick())
		}
		m.state = originalsList
		return m, nil
	}
	switch key {
	case "ctrl+c", "esc", "q":
		return m, tea.Quit
	}
	if m.state == originalsLoading || len(m.items) == 0 {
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
		m.moveCursor(-len(m.items))
	case "end", "G":
		m.moveCursor(len(m.items))
	case " ", "x":
		id := m.items[m.cursor].ID
		m.ticked[id] = !m.ticked[id]
		m.moveCursor(1)
	case "a":
		all := len(m.selected()) < len(m.items)
		for _, x := range m.items {
			m.ticked[x.ID] = all
		}
	case "enter":
		if len(m.selected()) == 0 {
			m.message = i18n.T("Select videos first.")
			break
		}
		m.state = originalsConfirm
	}
	return m, nil
}

// ── View ─────────────────────────────────────────────────────────────────────

func (m duplicatesModel) View() string { return theme.Strip(m.frame()) }

func (m duplicatesModel) innerWidth() int { return max(20, m.width-2) }

func (m duplicatesModel) listHeight() int {
	return max(1, m.height-1-lipgloss.Height(m.header())-lipgloss.Height(m.footer()))
}

func (m duplicatesModel) frame() string {
	if m.width == 0 {
		return i18n.T("Loading…")
	}
	w := m.innerWidth()
	body := m.confirmView(w)
	if m.state != originalsConfirm {
		body = m.rowsView(w)
	}
	return indentFrame(theme.Page(m.header(), body, m.footer(), w, m.height-1))
}

func (m duplicatesModel) header() string {
	title := theme.Brand.Render(i18n.T("Remove duplicates")) + "\n"
	if m.state == originalsConfirm || m.height < 16 {
		return title
	}
	return title + theme.Muted.Width(m.innerWidth()).Render(i18n.T("These videos have the same content as another one, which stays. Do this before you replace the originals.")) + "\n"
}

func (m duplicatesModel) footer() string {
	w := m.innerWidth()
	out := "\n"
	if m.state != originalsConfirm {
		if m.height >= 16 {
			out += m.detailView(w)
		}
		if m.state == originalsMoving && len(m.queue) > 0 {
			out += m.progressView(w)
		} else {
			out += theme.Strong.Width(w).Render(m.statusText()) + "\n"
		}
	}
	return out + theme.Bar(w, m.height, m.buttons()...)
}

func (m duplicatesModel) buttons() []theme.Button {
	switch m.state {
	case originalsMoving:
		return []theme.Button{{Key: "esc", Label: i18n.T("Stop")}}
	case originalsConfirm:
		return []theme.Button{{Key: "y", Label: i18n.T("Remove"), Primary: true}, {Key: "esc", Label: i18n.T("Back")}}
	}
	out := []theme.Button{{Key: "esc", Label: i18n.T("Back")}}
	if len(m.items) > 0 {
		n, all := len(m.selected()), i18n.T("Select all")
		if n == len(m.items) {
			all = i18n.T("Select none")
		}
		out = append(out, theme.Button{Key: "a", Label: all})
		if n > 0 {
			out = append(out, theme.Button{Key: "enter", Label: i18n.T("Remove (%d)", n), Primary: true})
		}
	}
	return out
}

func (m duplicatesModel) rowsView(w int) string {
	if len(m.items) == 0 {
		text := i18n.T("There is no duplicate to remove.")
		if m.state == originalsLoading {
			text = i18n.T("Checking the files…")
		}
		return theme.Muted.Render(theme.Cut(text, w))
	}
	h := m.listHeight()
	start := max(0, min(m.cursor-h/2, len(m.items)-h))
	var rows []string
	for i := start; i < min(len(m.items), start+h); i++ {
		x := m.items[i]
		mark := "  "
		if i == m.cursor {
			mark = "▌ "
		}
		switch _, failed := m.failures[x.ID]; {
		case m.ticked[x.ID]:
			mark += "[✓] "
		case failed:
			mark += "[!] "
		default:
			mark += "[ ] "
		}
		size := fmt.Sprintf("  %9s", formatBytes(x.Size))
		nameW := max(8, w-lipgloss.Width(mark+size))
		name := truncate(filepath.Base(x.Path), nameW)
		name += strings.Repeat(" ", max(0, nameW-lipgloss.Width(name)))
		rows = append(rows, theme.Row(fmt.Sprintf("item:%d", i), i == m.cursor, theme.Strong.Render(mark+name)+theme.Muted.Render(size), w))
	}
	return strings.Join(rows, "\n")
}

func (m duplicatesModel) detailView(w int) string {
	if len(m.items) == 0 {
		return ""
	}
	x := m.items[m.cursor]
	out := theme.Muted.Render(pathLine(i18n.N("Can go: %s"), x.Path, w)) + "\n" +
		theme.Muted.Render(pathLine(i18n.N("Stays: %s"), x.Kept, w)) + "\n"
	if res, ok := m.failures[x.ID]; ok {
		out += theme.Caution.Width(w).Render(res.Text) + "\n"
	}
	return out
}

func (m duplicatesModel) statusText() string {
	if m.message != "" {
		return m.message
	}
	if n := m.hidden[originals.ReasonReplaced]; n > 0 && len(m.items) == 0 {
		return i18n.T("%d other copies stay, because the video they match was changed or replaced: Reforge can no longer compare them.", n)
	}
	if len(m.items) == 0 {
		return ""
	}
	list := m.selected()
	return i18n.T("Selected: %d of %d (%s)", len(list), len(m.items), formatBytes(duplicatesSize(list)))
}

func duplicatesSize(list []originals.Duplicate) (total int64) {
	for _, x := range list {
		total += x.Size
	}
	return total
}

func (m duplicatesModel) progressView(w int) string {
	var x originals.Duplicate
	if i := slices.IndexFunc(m.items, func(x originals.Duplicate) bool { return x.ID == m.queue[0] }); i >= 0 {
		x = m.items[i]
	}
	var read int64
	if p := m.reading.Load(); p != nil && p.ID == x.ID {
		read = p.Copied
	}
	pct := int(read * 100 / max(1, x.Size))
	percent := fmt.Sprintf(" %3d %%", pct)
	return theme.Strong.Render(theme.Cut(i18n.T("Video %d of %d: %s", m.total-len(m.queue)+1, m.total, filepath.Base(x.Path)), w)) + "\n" +
		theme.Temper(pct, w-lipgloss.Width(percent)) + percent + "\n" +
		theme.Muted.Render(theme.Cut(i18n.T("Comparing with the one that stays, %s of %s", formatBytes(read), formatBytes(x.Size)), w)) + "\n"
}

func (m duplicatesModel) confirmView(w int) string {
	line := func(style lipgloss.Style, s string) string { return style.Width(w).Render(s) + "\n\n" }
	list := m.selected()
	out := line(runsStyleHeader, i18n.T("Send %d duplicate(s) (%s) to the Recycle Bin?", len(list), formatBytes(duplicatesSize(list))))
	perDrive := map[string]int64{}
	for _, x := range list {
		perDrive[x.Drive] += x.Size
	}
	for _, bin := range m.bins {
		if warning := originals.DuplicatesBinWarning(bin, perDrive[bin.Drive]); warning != "" {
			out += line(originalsStyleWarn, warning)
		}
	}
	return out + line(runsStyleDim, i18n.T("Reforge first compares each one completely with the video that stays, which can take a while. Nothing is deleted for good."))
}
