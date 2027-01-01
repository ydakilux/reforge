// Package theme holds what the terminal screens share: the colors, the buttons
// and bars, and the zones that a mouse or a finger can press.
//
// The colors are the temper colors of heated steel, as in the web interface:
// straw, bronze, violet, blue. They have a light and a dark version, and Bubble
// Tea asks the terminal which one it needs before a program starts.
package theme

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	Ink      = lipgloss.AdaptiveColor{Light: "#161B22", Dark: "#E8ECF2"}
	Dim      = lipgloss.AdaptiveColor{Light: "#4C5663", Dark: "#98A3B3"}
	Line     = lipgloss.AdaptiveColor{Light: "#B9C0CB", Dark: "#3A4350"}
	Raise    = lipgloss.AdaptiveColor{Light: "#DCE0E8", Dark: "#2B3340"}
	Accent   = lipgloss.AdaptiveColor{Light: "#5733D1", Dark: "#AE9BFF"}
	OnAccent = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#16112B"}
	Soft     = lipgloss.AdaptiveColor{Light: "#E3DCFA", Dark: "#332C57"}
	Good     = lipgloss.AdaptiveColor{Light: "#0B7045", Dark: "#5BD69B"}
	Warn     = lipgloss.AdaptiveColor{Light: "#8A5300", Dark: "#F0BE58"}
	Bad      = lipgloss.AdaptiveColor{Light: "#B3261E", Dark: "#FF8A80"}
	Steel    = lipgloss.AdaptiveColor{Light: "#2B5FD9", Dark: "#5E9DFF"}
)

var (
	Text     = lipgloss.NewStyle().Foreground(Ink)
	Strong   = lipgloss.NewStyle().Foreground(Ink).Bold(true)
	Muted    = lipgloss.NewStyle().Foreground(Dim)
	Faint    = lipgloss.NewStyle().Foreground(Line)
	Brand    = lipgloss.NewStyle().Foreground(Accent).Bold(true)
	OK       = lipgloss.NewStyle().Foreground(Good)
	Caution  = lipgloss.NewStyle().Foreground(Warn)
	Problem  = lipgloss.NewStyle().Foreground(Bad)
	Selected = lipgloss.NewStyle().Foreground(Ink).Background(Soft).Bold(true)
)

// temper is the scale that a progress bar goes through, from cold to done.
var temper = map[bool][4][3]int{
	true:  {{240, 199, 84}, {226, 130, 85}, {167, 123, 255}, {94, 157, 255}},
	false: {{196, 145, 16}, {191, 90, 47}, {107, 69, 217}, {43, 95, 217}},
}

// Temper draws a progress bar. The color of a cell tells how far it is.
func Temper(pct, width int) string {
	if width <= 0 {
		return ""
	}
	filled := min(width, max(0, width*pct/100))
	stops := temper[lipgloss.HasDarkBackground()]
	var b strings.Builder
	for i := range filled {
		pos := float64(i) / float64(max(1, width-1)) * 3
		k := min(2, int(pos))
		mix := func(c int) int {
			return stops[k][c] + int(float64(stops[k+1][c]-stops[k][c])*(pos-float64(k)))
		}
		color := lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(0), mix(1), mix(2)))
		b.WriteString(lipgloss.NewStyle().Foreground(color).Render("━"))
	}
	return b.String() + Faint.Render(strings.Repeat("─", width-filled))
}

// Shrink draws a size before and after: the part that stays, then the part that
// was freed.
func Shrink(before, after int64, width int) string {
	kept := width
	if before > 0 && after < before {
		kept = int(float64(width) * float64(after) / float64(before))
	}
	kept = min(width, max(0, kept))
	return lipgloss.NewStyle().Foreground(Steel).Render(strings.Repeat("█", kept)) + OK.Render(strings.Repeat("╱", width-kept))
}

// ── Buttons ──────────────────────────────────────────────────────────────────

// Button is a key that can also be pressed with the mouse or a finger.
type Button struct {
	Key     string // as Bubble Tea names it, such as "enter"
	Label   string
	Primary bool
}

var keyCaps = map[string]string{
	"enter": "↵", " ": "␣", "backspace": "⌫", "shift+tab": "⇧⇥", "tab": "⇥", "up": "↑", "down": "↓", "left": "←", "right": "→", "ctrl+g": "^G",
}

func (b Button) render(tall, cap bool) string {
	bg, fg, key := Raise, Ink, Dim
	if b.Primary {
		bg, fg, key = Accent, OnAccent, OnAccent
	}
	text := lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(true).Render("  " + b.Label)
	if cap {
		name := b.Key
		if c, ok := keyCaps[name]; ok {
			name = c
		}
		text += lipgloss.NewStyle().Background(bg).Foreground(key).Render(" " + name)
	}
	text += lipgloss.NewStyle().Background(bg).Render("  ")
	if tall {
		edge := lipgloss.NewStyle().Foreground(bg)
		w := lipgloss.Width(text)
		text = edge.Render(strings.Repeat("▄", w)) + "\n" + text + "\n" + edge.Render(strings.Repeat("▀", w))
	}
	return KeyZone(b.Key, text)
}

// Bar lays buttons out in a row and continues on the next line when they do not
// fit. A high terminal gets buttons of three rows, easier to hit with a finger.
func Bar(width, height int, buttons ...Button) string {
	tall := height >= 32
	total := 0
	for _, b := range buttons {
		total += lipgloss.Width(b.render(false, true)) + 1
	}
	caps := total-1 <= width || width >= 60 // on a phone, where one taps, the key names go first
	var rows, row []string
	used := 0
	for _, b := range buttons {
		s := b.render(tall, caps)
		w := lipgloss.Width(s)
		if used > 0 && used+1+w > width {
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))
			row, used = nil, 0
		}
		if used > 0 {
			row = append(row, " ")
			used++
		}
		row = append(row, s)
		used += w
	}
	if len(row) > 0 {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))
	}
	return strings.Join(rows, "\n")
}

// ── Layout ───────────────────────────────────────────────────────────────────

// Spread puts left and right at the two ends of a line of the given width, and
// drops what does not fit on the right.
func Spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return Cut(left, width)
	}
	return left + strings.Repeat(" ", gap) + right
}

// Row draws one line of a list, over the whole width when it is the current one.
func Row(id string, current bool, text string, width int) string {
	text = Cut(text, width)
	if current {
		pad := strings.Repeat(" ", max(0, width-lipgloss.Width(text)))
		text = Selected.Render(plain(text) + pad)
	}
	return Zone(id, text)
}

// Page fills the screen: a header, the body, and a footer on the last lines.
// What does not fit is cut from the end of the body.
func Page(header, body, footer string, width, height int) string {
	room := height - lipgloss.Height(header) - lipgloss.Height(footer)
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if len(lines) > room {
		lines = lines[:max(0, room)]
	}
	for len(lines) < room {
		lines = append(lines, "")
	}
	all := strings.Split(strings.Join(append(append([]string{header}, lines...), footer), "\n"), "\n")
	for i := range all {
		all[i] = Cut(all[i], width)
	}
	return strings.Join(all[max(0, len(all)-max(1, height)):], "\n")
}

// Window returns the part of lines that keeps line cursor visible.
func Window(lines []string, cursor, height int) []string {
	if len(lines) <= height || height <= 0 {
		return lines
	}
	start := max(0, min(cursor-height/2, len(lines)-height))
	return lines[start : start+height]
}
