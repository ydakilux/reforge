package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/database"
)

// screenSizes go from a phone held upright to a large window.
var screenSizes = [][2]int{{40, 20}, {45, 42}, {80, 24}, {140, 40}}

func checkFits(t *testing.T, name, view string, w, h int) {
	t.Helper()
	if got := lipgloss.Height(view); got > h {
		t.Errorf("%s at %dx%d: %d lines", name, w, h, got)
	}
	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > w {
			t.Errorf("%s at %dx%d: a line of %d cells: %q", name, w, h, got, line)
			return
		}
	}
}

func testRuns() []database.RunSummary {
	return []database.RunSummary{
		{ID: 2, StartedAt: "2026-12-28T11:18:00Z", FileCount: 3, OriginalBytes: 9e9, ConvertedBytes: 5e9, SourcePaths: []string{"/videos/Holidays", "/videos/A very long folder name that does not fit"}},
		{ID: 1, StartedAt: "2026-12-20T11:18:00Z", FileCount: 1, SourcePaths: []string{"/videos/Archive"}},
	}
}

func TestScreensFitTheTerminal(t *testing.T) {
	for _, size := range screenSizes {
		w, h := size[0], size[1]
		msg := tea.WindowSizeMsg{Width: w, Height: h}

		menu, _ := launcherModel{totals: &database.Stats{KeptOriginal: 9e9, KeptConverted: 5e9}}.Update(msg)
		checkFits(t, "menu", menu.View(), w, h)
		report := menu.(launcherModel)
		report.state, report.viewReady, report.viewTitle = launcherStateView, true, "Stats"
		report.vp = viewport.New(report.viewportSize())
		checkFits(t, "report", report.View(), w, h)

		for _, pane := range []runsBrowserPane{paneRuns, paneFiles} {
			runs, _ := runsBrowserModel{runs: testRuns(), loadedFor: -1, collapsedFolders: map[string]bool{}}.Update(msg)
			m := runs.(runsBrowserModel)
			m.pane = pane
			checkFits(t, "runs", m.View(), w, h)
		}
	}
}

// press clicks the first cell that shows text.
func tap(t *testing.T, m tea.Model, text string) tea.Model {
	t.Helper()
	for y, line := range strings.Split(m.View(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			next, _ := m.Update(tea.MouseMsg{X: lipgloss.Width(before), Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			return next
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, m.View())
	return nil
}

func TestMenuEntriesCanBePressed(t *testing.T) {
	m, _ := launcherModel{}.Update(tea.WindowSizeMsg{Width: 45, Height: 42})
	if got := tap(t, m, "Phone and browser").(launcherModel).result; got != LauncherStartServe {
		t.Errorf("result = %v, want the web server", got)
	}
}

func TestRunOpensOnPhoneAndEscComesBack(t *testing.T) {
	var m tea.Model = runsBrowserModel{runs: testRuns(), loadedFor: -1, collapsedFolders: map[string]bool{}}
	m, _ = m.Update(tea.WindowSizeMsg{Width: 45, Height: 42})
	m = tap(t, m, "Archive")
	if got := m.(runsBrowserModel); got.runCursor != 1 || got.pane != paneFiles {
		t.Fatalf("run %d, pane %d: want the files of the second run", got.runCursor, got.pane)
	}
	m = tap(t, m, "Back")
	if m.(runsBrowserModel).pane != paneRuns {
		t.Error("Back did not return to the list")
	}
}
