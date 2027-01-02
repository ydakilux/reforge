package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/theme"
	"github.com/ydakilux/reforge/internal/types"
)

// TestSetupStepsFitTheTerminal draws every question on small and large screens.
func TestSetupStepsFitTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 20}, {45, 42}, {80, 24}, {140, 40}} {
		for step := stepFolder; step <= stepDone; step++ {
			m := newSetupModel(SetupOptions{NeedFolder: true, HasVMAF: true, StartDir: t.TempDir(), DefaultParallel: 2})
			m.step = step
			next, _ := m.update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := next.view()
			if got := lipgloss.Height(view); got > size[1] {
				t.Errorf("step %d at %v: %d lines", step, size, got)
			}
			for _, line := range strings.Split(view, "\n") {
				if got := lipgloss.Width(line); got > size[0] {
					t.Errorf("step %d at %v: a line of %d cells: %q", step, size, got, line)
				}
			}
		}
	}
}

func TestSetupGoesBackToThePreviousQuestion(t *testing.T) {
	m := newSetupModel(SetupOptions{NeedCodec: true, NeedBypass: true})
	m, _ = m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	first := m.step
	m, _ = m.update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.step == first {
		t.Fatal("Enter did not go to the next question")
	}
	m, _ = m.update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if got := m.step; got != first {
		t.Errorf("step = %d after going back, want %d", got, first)
	}
}

func TestSetupAsksBeforeConvertingHEVCAgain(t *testing.T) {
	count := func([]string) int { return 3 }
	opts := SetupOptions{DefaultCodec: "av1", CountHEVC: count, HEVCDone: 3, NeedOutputDrive: true}
	for key, want := range map[string]string{"y": "av1", "n": "hevc", "enter": "hevc"} {
		m := newSetupModel(opts)
		if m.step != stepRedoHEVC {
			t.Fatalf("step = %d, want the question about H.265 (%d)", m.step, stepRedoHEVC)
		}
		m, _ = m.update(theme.KeyMsg(key))
		if m.answers.CodecFamily != want || m.step != stepOutputDrive {
			t.Errorf("%s: codec %q and step %d, want %q and %d", key, m.answers.CodecFamily, m.step, want, stepOutputDrive)
		}
	}
	opts.DefaultCodec = "hevc"
	if m := newSetupModel(opts); m.step != stepOutputDrive {
		t.Errorf("with H.265, step = %d, want no question", m.step)
	}
}

func TestFilesNotConvertedAreCounted(t *testing.T) {
	stats := &types.Stats{FilesDiscarded: 1, FilesErrored: 2}
	m := initialModel(SetupOptions{}, make(chan SetupAnswers, 1))
	m.phase, m.width, m.height = phaseConverting, 80, 24
	m.stats = &types.Stats{}
	if text := m.notConverted(78); text != "" {
		t.Errorf("nothing to tell: %q", text)
	}
	m.stats = stats
	for range 3 {
		stats.AddSkipped("cached")
	}
	stats.AddSkipped("already_av1")
	want := "Not converted: 4 skipped (Already converted: 3, Already AV1: 1), 1 rejected, 2 failed"
	for _, size := range [][2]int{{44, 24}, {80, 16}, {100, 30}} {
		m.width, m.height = size[0], size[1]
		view := m.View()
		if got := strings.Join(strings.Fields(view), " "); size[1] >= 20 && !strings.Contains(got, want) {
			t.Errorf("%v:\n%s", size, view)
		}
		if h := lipgloss.Height(view); h > size[1] {
			t.Errorf("%v: %d lines", size, h)
		}
	}
}

func TestTheCheckOfTheVideosIsVisible(t *testing.T) {
	m := initialModel(SetupOptions{}, make(chan SetupAnswers, 1))
	m.phase = phaseConverting
	for _, tc := range []struct {
		check types.Check
		ago   time.Duration
		want  []string
	}{
		{types.Check{Searching: true, Done: 12}, 0, []string{"Looking for videos", "Videos found: 12"}},
		{types.Check{Done: 3, Total: 345, Name: "lake.mkv"}, 0, []string{"Checking the videos", "Checked: 3 of 345, lake.mkv"}},
		{types.Check{Done: 3, Total: 345, Name: "lake.mkv", Read: 1 << 20, Size: 4 << 20}, 0, []string{"reading 1.0 MB of 4.0 MB"}},
		{types.Check{Done: 3, Total: 345, Name: "lake.mkv"}, time.Minute, []string{"No answer from the drive for 1:0"}},
	} {
		for _, size := range [][2]int{{44, 16}, {80, 24}} {
			m.width, m.height = size[0], size[1]
			m.check, m.checkAt = tc.check, time.Now().Add(-tc.ago)
			view := m.View()
			if h := lipgloss.Height(view); h > size[1] {
				t.Errorf("%v: %d lines", size, h)
			}
			for _, want := range tc.want {
				if size[0] == 80 && !strings.Contains(view, want) {
					t.Errorf("%q is missing:\n%s", want, view)
				}
			}
		}
	}
}
