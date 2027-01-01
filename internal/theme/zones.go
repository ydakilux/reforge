package theme

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// A zone is a part of a screen that can be pressed. Its marks are escape
// sequences without width, so that they go through every layout function, and
// Strip removes them before the frame reaches the terminal. To find what was
// pressed, a program draws its frame again and asks Hit: nothing is kept
// between two events.

const (
	markStart = "\x1b[7001;"
	markEnd   = "\x1b[7000z"
	keyPrefix = "key:"
)

// Zone marks s, line by line, as the zone id.
func Zone(id, s string) string {
	var b strings.Builder
	b.WriteString(markStart)
	for i, c := range []byte(id) {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(strconv.Itoa(int(c)))
	}
	b.WriteByte('z')
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = b.String() + lines[i] + markEnd
	}
	return strings.Join(lines, "\n")
}

// KeyZone marks s so that pressing it does the same as the key.
func KeyZone(key, s string) string { return Zone(keyPrefix+key, s) }

// Cut shortens styled text to width cells.
func Cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	return ansi.Truncate(s, max(0, width), "…")
}

// plain removes the styles of s and keeps its text.
func plain(s string) string { return ansi.Strip(s) }

type mark struct {
	at, end int // bytes of the sequence in the frame
	id      string
	closing bool
}

func marks(line string) []mark {
	var out []mark
	for i := 0; i < len(line); {
		rest := line[i:]
		k := strings.Index(rest, "\x1b[700")
		if k < 0 {
			break
		}
		i += k
		rest = line[i:]
		switch {
		case strings.HasPrefix(rest, markEnd):
			out = append(out, mark{at: i, end: i + len(markEnd), closing: true})
			i += len(markEnd)
		case strings.HasPrefix(rest, markStart):
			z := strings.IndexByte(rest, 'z')
			if z < 0 {
				return out
			}
			var id []byte
			for _, n := range strings.Split(rest[len(markStart):z], ";") {
				c := 0
				for _, d := range n {
					c = c*10 + int(d-'0')
				}
				id = append(id, byte(c))
			}
			out = append(out, mark{at: i, end: i + z + 1, id: string(id)})
			i += z + 1
		default:
			i++
		}
	}
	return out
}

// Strip removes the marks of the zones from a frame.
func Strip(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		found := marks(line)
		if len(found) == 0 {
			continue
		}
		var b strings.Builder
		at := 0
		for _, m := range found {
			b.WriteString(line[at:m.at])
			at = m.end
		}
		b.WriteString(line[at:])
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// Hit returns the innermost zone at column x of row y, or "".
func Hit(frame string, x, y int) string {
	lines := strings.Split(frame, "\n")
	if y < 0 || y >= len(lines) {
		return ""
	}
	var open []string
	line := lines[y]
	at, col := 0, 0
	for _, m := range marks(line) {
		col += lipgloss.Width(line[at:m.at])
		at = m.end
		if col > x {
			break
		}
		if !m.closing {
			open = append(open, m.id)
		} else if len(open) > 0 {
			open = open[:len(open)-1]
		}
	}
	if len(open) == 0 || x >= lipgloss.Width(line) {
		return ""
	}
	return open[len(open)-1]
}

// Press turns a click or a tap into what it means on this frame: the key of a
// button, or the id of another zone. The wheel acts as the arrow keys. Both
// results are empty for the other mouse events.
func Press(msg tea.MouseMsg, frame string) (key, zone string) {
	switch {
	case msg.Button == tea.MouseButtonWheelUp:
		return "up", ""
	case msg.Button == tea.MouseButtonWheelDown:
		return "down", ""
	case msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress:
		return "", ""
	}
	id := Hit(frame, msg.X, msg.Y)
	if k, ok := strings.CutPrefix(id, keyPrefix); ok {
		return k, ""
	}
	return "", id
}

var keyTypes = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, " ": tea.KeySpace, "ctrl+g": tea.KeyCtrlG, "ctrl+c": tea.KeyCtrlC,
}

// KeyMsg returns the message that Bubble Tea sends for a key.
func KeyMsg(key string) tea.KeyMsg {
	if t, ok := keyTypes[key]; ok {
		if t == tea.KeySpace {
			return tea.KeyMsg{Type: t, Runes: []rune{' '}}
		}
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}
