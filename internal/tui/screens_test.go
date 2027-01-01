package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/theme"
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
