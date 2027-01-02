package theme

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestZonesSurviveLayoutAndStayInvisible(t *testing.T) {
	list := Zone("row:0", "first") + "\n" + Zone("row:1", "é "+KeyZone("x", "box")+" end")
	frame := lipgloss.JoinHorizontal(lipgloss.Top, "left   ", lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(list))
	for _, c := range []struct {
		x, y int
		want string
	}{{9, 1, "row:0"}, {13, 1, "row:0"}, {14, 1, ""}, {0, 1, ""}, {9, 2, "row:1"}, {11, 2, "key:x"}, {13, 2, "key:x"}, {14, 2, "row:1"}, {9, 9, ""}} {
		if got := Hit(frame, c.x, c.y); got != c.want {
			t.Errorf("Hit(%d, %d) = %q, want %q", c.x, c.y, got, c.want)
		}
	}
	shown := Strip(frame)
	if strings.Contains(shown, "7001") || strings.Contains(shown, "7000") || lipgloss.Width(shown) != lipgloss.Width(frame) {
		t.Errorf("marks are left in the frame: %q", shown)
	}
}

func TestButtonsWrapAndActAsKeys(t *testing.T) {
	buttons := []Button{{Key: "enter", Label: "Start", Primary: true}, {Key: "p", Label: "Pause"}, {Key: "esc", Label: "Leave"}}
	for _, width := range []int{14, 24, 80} {
		for _, height := range []int{24, 40} {
			bar := Bar(width, height, buttons...)
			if w := lipgloss.Width(bar); w > width {
				t.Errorf("bar of %d cells in a width of %d", w, width)
			}
			seen := map[string]bool{}
			for y := range lipgloss.Height(bar) {
				for x := range width {
					key, _ := Press(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, bar)
					seen[key] = true
				}
			}
			for _, b := range buttons {
				if !seen[b.Key] || KeyMsg(b.Key).String() != b.Key {
					t.Errorf("width %d: %q cannot be pressed", width, b.Key)
				}
			}
		}
	}
}

func TestPageHasTheSizeOfTheTerminal(t *testing.T) {
	for _, h := range []int{3, 10, 30} {
		page := Page("head", strings.Repeat(strings.Repeat("x", 90)+"\n", 20), "foot", 40, h)
		if lipgloss.Height(page) != h || lipgloss.Width(page) > 40 || !strings.HasSuffix(page, "foot") {
			t.Errorf("page of %d x %d in 40 x %d", lipgloss.Width(page), lipgloss.Height(page), h)
		}
	}
}
