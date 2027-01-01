package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/theme"
)

// folderChrome counts the lines around the folder list: header, steps, blank,
// question, current folder, and the blank before the buttons.
const folderChrome = 7

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m setupModel) innerWidth() int { return max(20, m.width-2) }

func (m setupModel) view() string { return theme.Strip(m.frame()) }

// frame draws the screen with the marks of what can be pressed.
func (m setupModel) frame() string {
	w := m.innerWidth()
	header := theme.Spread(theme.Brand.Render("Reforge"), theme.Muted.Render(m.stepCount()), w) + "\n" + m.stepBar(w) + "\n"
	var body string
	switch m.step {
	case stepStartup:
		body = m.viewStepStartup()
	case stepFolder:
		body = m.viewStepFolder(w)
	case stepConfirm:
		body = m.viewStepConfirm(w)
	case stepCodec:
		body = m.viewStepCodec(w)
	case stepRedoHEVC:
		body = m.viewStepRedoHEVC(w)
	case stepQualityPreset:
		body = m.viewStepQualityPreset(w)
	case stepFilmGrain:
		body = m.viewStepFilmGrain(w)
	case stepBypass, stepForceHevc:
		body = m.viewStepYesNo(w)
	case stepParallelJobs:
		body = m.viewStepParallelJobs(w)
	case stepOutputDrive:
		body = m.viewStepOutputDrive(w)
	case stepDriveSpaceWarn:
		body = m.viewStepDriveSpaceWarn(w)
	}
	return indent(theme.Page(header, body, "\n"+m.footer(w), w, max(1, m.height)))
}

// ── Where the user is ────────────────────────────────────────────────────────

// steps lists the questions of this setup, as far as they are known.
func (m setupModel) steps() []setupStep {
	m.spaceRisks = nil
	var out []setupStep
	for s := stepStartup; ; {
		if s = m.nextStepAfter(s); s == stepDone {
			return out
		}
		out = append(out, s)
	}
}

func (m setupModel) stepAt() (at, total int) {
	all := m.steps()
	for i, s := range all {
		if s <= m.step {
			at = i + 1
		}
	}
	return at, len(all)
}

func (m setupModel) stepCount() string {
	at, total := m.stepAt()
	if m.step == stepStartup || total == 0 {
		return ""
	}
	return i18n.T("Step %d of %d", at, total)
}

func (m setupModel) stepBar(w int) string {
	at, total := m.stepAt()
	if m.step == stepStartup || total == 0 {
		return theme.Temper(0, w)
	}
	return theme.Temper(at*100/total, w)
}

// ── Buttons ──────────────────────────────────────────────────────────────────

func (m setupModel) footer(w int) string { return theme.Bar(w, m.height, m.buttons()...) }

func (m setupModel) buttons() []theme.Button {
	cancel := theme.Button{Key: "esc", Label: i18n.T("Cancel")}
	next := theme.Button{Key: "enter", Label: i18n.T("Continue"), Primary: true}
	var out []theme.Button
	if len(m.past) > 0 && !m.fpGotoOverlay && !m.fpDriveOverlay {
		out = append(out, theme.Button{Key: "shift+tab", Label: i18n.T("Back")})
	}
	switch m.step {
	case stepStartup:
		return []theme.Button{cancel}
	case stepFolder:
		if m.fpGotoOverlay || m.fpDriveOverlay {
			return []theme.Button{{Key: "enter", Label: i18n.T("Open"), Primary: true}, {Key: "esc", Label: i18n.T("Back")}}
		}
		if n := len(m.selectedPaths); n > 0 {
			out = append(out, theme.Button{Key: "c", Label: i18n.T("Continue (%d)", n), Primary: true})
		} else {
			out = append(out, theme.Button{Key: " ", Label: i18n.T("Choose")})
		}
		if len(m.opts.AvailableDrives) > 0 {
			out = append(out, theme.Button{Key: "tab", Label: i18n.T("Drives")})
		}
		return append(out, theme.Button{Key: "ctrl+g", Label: i18n.T("Type a path")}, theme.Button{Key: "q", Label: i18n.T("Cancel")})
	case stepDriveSpaceWarn:
		if m.opts.NeedOutputDrive {
			out = []theme.Button{{Key: "n", Label: i18n.T("Other drive")}}
		}
		return append(out, theme.Button{Key: "y", Label: i18n.T("Convert anyway"), Primary: true}, cancel)
	case stepOutputDrive:
		if m.driveYesAsked {
			return append(out, next, theme.Button{Key: "esc", Label: i18n.T("Keep the source drive")})
		}
	}
	return append(out, next, cancel)
}

// ── Lists of answers ─────────────────────────────────────────────────────────

// choice is one answer. Its key answers at once, as a press on it does.
type choice struct{ key, title, desc string }

// choices draws the answers, with the description on a second line when the
// screen is narrow.
func choices(list []choice, cursor, w int) string {
	titleW := 0
	for _, c := range list {
		titleW = max(titleW, lipgloss.Width(c.title))
	}
	var lines []string
	for i, c := range list {
		mark := "  "
		if i == cursor {
			mark = "▌ "
		}
		title := mark + c.title
		if w >= 76 {
			title += strings.Repeat(" ", titleW-lipgloss.Width(c.title)+3)
			if i == cursor {
				lines = append(lines, theme.Row("key:"+c.key, true, title+c.desc, w))
			} else {
				lines = append(lines, theme.Row("key:"+c.key, false, theme.Strong.Render(title)+theme.Muted.Render(c.desc), w))
			}
		} else {
			style := theme.Strong
			if i == cursor {
				style = theme.Brand
			}
			lines = append(lines, theme.Row("key:"+c.key, i == cursor, style.Render(title), w))
			for _, l := range strings.Split(lipgloss.NewStyle().Width(w-4).Render(c.desc), "\n") {
				if c.desc != "" {
					lines = append(lines, theme.KeyZone(c.key, theme.Muted.Render("  "+l)))
				}
			}
		}
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func question(text string, w int) string {
	return theme.Strong.Width(w).Render(text) + "\n\n"
}

func hint(text string, w int) string { return theme.Muted.Width(w).Render(text) + "\n" }

// ── Steps ────────────────────────────────────────────────────────────────────

func (m setupModel) viewStepStartup() string {
	var b strings.Builder
	spinner := theme.Brand.Render(spinnerFrames[m.startupTick%len(spinnerFrames)])
	b.WriteString(spinner + " " + theme.Strong.Render(i18n.T("Initialising…")) + "\n\n")
	for i, line := range m.startupLines {
		style := theme.Muted
		if i == len(m.startupLines)-1 {
			style = theme.Text
		}
		b.WriteString("  " + style.Render(line) + "\n")
	}
	return b.String()
}

func (m setupModel) viewStepFolder(w int) string {
	var b strings.Builder
	if m.fpGotoOverlay {
		return question(i18n.T("Go to which folder?"), w) + m.fpGotoInput.View()
	}
	if m.fpDriveOverlay {
		b.WriteString(question(i18n.T("Which drive?"), w))
		b.WriteString(driveRows(m.opts.AvailableDrives, m.fpDriveCursor, 0, w))
		return b.String()
	}
	b.WriteString(theme.Strong.Render(i18n.T("What do you want to convert?")) + "\n")
	up := theme.KeyZone("left", lipgloss.NewStyle().Foreground(theme.Ink).Background(theme.Raise).Render(" ← "))
	b.WriteString(up + " " + theme.Muted.Render(cutLeft(m.fp.CurrentDirectory, w-5)) + "\n\n")
	b.WriteString(m.folderRows(w))
	if n := len(m.selectedPaths); n > 0 {
		_, rows := m.splitHeights()
		b.WriteString(theme.Strong.Render(i18n.T("Chosen: %d", n)) + "\n")
		for _, p := range m.selectedPaths[max(0, n-rows):] {
			b.WriteString(theme.Zone("drop:"+p, theme.OK.Render("✓ "+cutLeft(p, w-6))+theme.Muted.Render("  ✕")) + "\n")
		}
	}
	return b.String()
}

// folderRows draws the open folder. A press on the box chooses a folder, and a
// press on its name opens it.
func (m setupModel) folderRows(w int) string {
	h := m.fp.Height
	var b strings.Builder
	for i := m.fpMin; i < m.fpMin+h; i++ {
		if i < 0 || i >= len(m.fpFiles) {
			if i == m.fpMin && len(m.fpFiles) == 0 {
				b.WriteString(theme.Muted.Render(i18n.T("This folder is empty.")))
			}
			b.WriteString("\n")
			continue
		}
		e := m.fpFiles[i]
		box := "[ ] "
		full := filepath.Join(m.fp.CurrentDirectory, e.Name())
		chosen := slices.ContainsFunc(m.selectedPaths, func(p string) bool { return strings.EqualFold(p, full) })
		if chosen {
			box = "[✓] "
		}
		name, id := e.Name(), "file:"
		if e.IsDir() {
			name, id = name+" ›", "open:"
		}
		id += strconv.Itoa(i)
		name = theme.Cut(name, w-7)
		style := theme.Text
		if !e.IsDir() {
			style = theme.Muted
		}
		mark, boxStyle := "  ", theme.Muted
		if chosen {
			boxStyle = theme.OK
		}
		if i == m.fpCursor {
			mark, style = "▌ ", theme.Selected
			boxStyle = theme.Selected
			name += strings.Repeat(" ", max(0, w-6-lipgloss.Width(name)))
		}
		b.WriteString(theme.Zone("pick:"+strconv.Itoa(i), boxStyle.Render(mark+box)) + theme.Zone(id, style.Render(name)) + "\n")
	}
	return b.String()
}

// pressed handles a press on a folder, a file or a chosen path.
func (m setupModel) pressed(zone string) (setupModel, tea.Cmd) {
	what, arg, _ := strings.Cut(zone, ":")
	if what == "drop" {
		m.selectedPaths = togglePath(slices.Clone(m.selectedPaths), arg)
		m.syncFpHeight()
		return m, nil
	}
	i, err := strconv.Atoi(arg)
	if err != nil {
		return m, nil
	}
	if what == "drive" {
		if m.step == stepFolder {
			m.fpDriveCursor = i
		} else {
			m.driveCursor = i
		}
		return m.update(theme.KeyMsg("enter"))
	}
	if i >= len(m.fpFiles) {
		return m, nil
	}
	// The file picker keeps its own cursor: walk to the line that was pressed.
	for m.fpCursor != i {
		key := "down"
		if m.fpCursor > i {
			key = "up"
		}
		m, _ = m.updateStepFolder(theme.KeyMsg(key))
	}
	if what == "open" {
		return m.updateStepFolder(theme.KeyMsg("right"))
	}
	return m.updateStepFolder(theme.KeyMsg(" "))
}

func (m setupModel) viewStepConfirm(w int) string {
	var b strings.Builder
	size := fileutil.FormatBytes(m.scan.totalSizeBytes)
	text := i18n.T("%d videos to check, %s", m.scan.totalFiles, size)
	if m.scan.totalFiles == 1 {
		text = i18n.T("1 video to check, %s", size)
	}
	b.WriteString(question(text, w))
	if m.scan.totalFiles == 0 {
		b.WriteString(theme.Caution.Render(i18n.T("There is no video in these folders.")) + "\n\n")
	}
	for _, d := range m.scan.baseDirs {
		b.WriteString(theme.OK.Render("✓ ") + theme.Text.Render(cutLeft(d, w-2)) + "\n")
	}
	b.WriteString("\n" + hint(i18n.T("The originals stay where they are. The new files go to a REFORGED folder."), w))
	return b.String()
}

func (m setupModel) viewStepCodec(w int) string {
	hevc, av1 := i18n.T("Plays everywhere, fast to convert"), i18n.T("Smaller files, for recent devices")
	if m.opts.HEVCEncoderLabel != "" {
		hevc += " (" + m.opts.HEVCEncoderLabel + ")"
	}
	if m.opts.AV1EncoderLabel != "" {
		av1 += " (" + m.opts.AV1EncoderLabel + ")"
	}
	return m.renderAnsweredAbove(w) + question(i18n.T("Which format?"), w) +
		choices([]choice{{"1", "1  H.265 (HEVC)", hevc}, {"2", "2  AV1", av1}}, m.codecCursor, w)
}

func (m setupModel) viewStepRedoHEVC(w int) string {
	text := i18n.T("%d of these videos are already converted to H.265. Convert them again to AV1?", m.opts.HEVCDone)
	if m.opts.HEVCDone == 1 {
		text = i18n.T("1 of these videos is already converted to H.265. Convert it again to AV1?")
	}
	return m.renderAnsweredAbove(w) + question(text, w) + choices(m.yesNoChoices(), m.yesNoAt(), w)
}

func (m setupModel) viewStepQualityPreset(w int) string {
	var list []choice
	for i, opt := range m.availablePresetOptions() {
		n := strconv.Itoa(i + 1)
		list = append(list, choice{n, n + "  " + opt.label, opt.desc})
	}
	return m.renderAnsweredAbove(w) + question(i18n.T("Which quality?"), w) + choices(list, m.presetCursor, w)
}

func (m setupModel) viewStepFilmGrain(w int) string {
	return m.renderAnsweredAbove(w) + question(i18n.T("Rebuild the film grain? It saves 15 to 25% more on grainy films."), w) +
		choices([]choice{
			{"1", i18n.T("1  No"), i18n.T("Clean videos, animation, screen recordings")},
			{"2", i18n.T("2  Light"), i18n.T("Recent films and series")},
			{"3", i18n.T("3  Strong"), i18n.T("Old 35 mm films with heavy grain")},
		}, m.grainCursor, w)
}

func (m setupModel) yesNoChoices() []choice {
	yes, no := i18n.T("Yes"), i18n.T("No")
	switch m.step {
	case stepRedoHEVC:
		return []choice{
			{"y", i18n.T("Yes, use AV1"), i18n.T("Smaller files, but it takes the time of a new conversion")},
			{"n", i18n.T("No, use H.265"), i18n.T("Only the other videos are converted")},
		}
	case stepBypass:
		return []choice{
			{"y", yes, i18n.T("Convert them all again")},
			{"r", i18n.T("Only the rejected ones"), i18n.T("Those without a gain or with a low quality")},
			{"n", no, i18n.T("Only the new videos")},
		}
	case stepForceHevc:
		return []choice{{"y", yes, ""}, {"n", no, i18n.T("Leave them as they are")}}
	}
	return []choice{{"y", yes, i18n.T("Choose the drive next")}, {"n", no, i18n.T("Keep each video on its drive")}}
}

func (m setupModel) viewStepYesNo(w int) string {
	text := i18n.T("Compress the videos that are already H.265 again?")
	if m.step == stepBypass {
		text = i18n.T("Redo the videos that Reforge already handled?")
	} else if m.activeCodecFamily() == "av1" {
		text = i18n.T("Convert the videos that are already H.265 to AV1?")
	}
	return m.renderAnsweredAbove(w) + question(text, w) + choices(m.yesNoChoices(), m.yesNoAt(), w)
}

func (m setupModel) viewStepParallelJobs(w int) string {
	side := lipgloss.NewStyle().Background(theme.Raise).Foreground(theme.Ink).Bold(true)
	pad := func(s string) string {
		return side.Render(strings.Repeat(" ", 7)) + "\n" + side.Render("   "+s+"   ") + "\n" + side.Render(strings.Repeat(" ", 7))
	}
	value := lipgloss.NewStyle().Foreground(theme.Accent).Bold(true).Width(9).Align(lipgloss.Center).Render(strconv.Itoa(m.parallelJobs()))
	return m.renderAnsweredAbove(w) + question(i18n.T("How many videos at once?"), w) +
		lipgloss.JoinHorizontal(lipgloss.Center, theme.KeyZone("-", pad("−")), value, theme.KeyZone("+", pad("+"))) + "\n\n" +
		hint(i18n.T("From 1 to 8. %d is recommended for this PC.", m.opts.DefaultParallel), w)
}

// driveRows lists drives; need is the space that the output may take.
func driveRows(drives []DriveInfo, cursor int, need int64, w int) string {
	var b strings.Builder
	for i, d := range drives {
		mark, style := "  ", theme.Text
		switch {
		case need > 0 && d.FreeBytes >= need:
			style = theme.OK
		case need > 0 && d.FreeBytes > 0:
			style = theme.Problem
		}
		if i == cursor {
			mark = "▌ "
		}
		b.WriteString(theme.Row("drive:"+strconv.Itoa(i), i == cursor, style.Render(theme.Cut(mark+d.Label, w)), w) + "\n\n")
	}
	return b.String()
}

func (m setupModel) viewStepOutputDrive(w int) string {
	total := m.scan.totalSizeBytes
	if total == 0 {
		total = m.opts.TotalFileSizeBytes
	}
	out := m.renderAnsweredAbove(w)
	if !m.driveYesAsked {
		out += question(i18n.T("Write the new files to another drive?"), w)
		if total > 0 {
			out += hint(i18n.T("The videos take %s.", fileutil.FormatBytes(total)), w) + "\n"
		}
		return out + choices(m.yesNoChoices(), m.yesNoAt(), w)
	}
	out += question(i18n.T("Which drive?"), w)
	if total > 0 {
		out += hint(i18n.T("Up to %s are needed.", fileutil.FormatBytes(total)), w) + "\n"
	}
	if len(m.opts.AvailableDrives) == 0 {
		return out + hint(i18n.T("Looking for the drives…"), w)
	}
	return out + driveRows(m.opts.AvailableDrives, m.driveCursor, total, w)
}

func (m setupModel) viewStepDriveSpaceWarn(w int) string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove(w))
	b.WriteString(theme.Caution.Bold(true).Render(i18n.T("The drive may become full")) + "\n\n")
	for _, r := range m.spaceRisks {
		b.WriteString(theme.Strong.Render(r.root) + "\n")
		b.WriteString(theme.Muted.Render(i18n.T("  Free: %s", fileutil.FormatBytes(r.freeBytes))) + "\n")
		b.WriteString(theme.Muted.Render(i18n.T("  Needed at most: %s", fileutil.FormatBytes(r.needBytes))) + "\n\n")
	}
	b.WriteString(hint(i18n.T("This counts the new files as large as the originals. They are usually much smaller."), w))
	return b.String()
}

// renderAnsweredAbove recalls the earlier answers on one line, or on one line
// each when there is room.
func (m setupModel) renderAnsweredAbove(w int) string {
	var parts []string
	add := func(asked bool, step setupStep, value string) {
		if asked && m.step > step && value != "" {
			parts = append(parts, value)
		}
	}
	if n := len(m.answers.Paths); n > 0 {
		name := filepath.Base(m.answers.Paths[0])
		if n > 1 {
			name = fmt.Sprintf("%s +%d", name, n-1)
		}
		parts = append(parts, name)
	}
	add(m.opts.NeedCodec, stepCodec, map[string]string{"hevc": "H.265", "av1": "AV1"}[m.answers.CodecFamily])
	for _, opt := range m.availablePresetOptions() {
		if opt.id == m.answers.QualityPreset {
			add(m.opts.NeedQualityPreset, stepQualityPreset, opt.label)
		}
	}
	if m.answers.FilmGrainChosen {
		add(m.opts.NeedFilmGrain, stepFilmGrain, i18n.T("grain %d", m.answers.FilmGrain))
	}
	if m.answers.Bypass {
		add(m.opts.NeedBypass, stepBypass, i18n.T("redo all"))
	} else if m.answers.RetryRejected {
		add(m.opts.NeedBypass, stepBypass, i18n.T("rejected ones only"))
	}
	if len(parts) == 0 {
		return ""
	}
	return theme.OK.Render("✓ ") + theme.Muted.Render(theme.Cut(strings.Join(parts, ", "), w-2)) + "\n\n"
}

// cutLeft shortens a path and keeps its end, which says the most.
func cutLeft(s string, w int) string {
	r := []rune(s)
	for len(r) > 1 && lipgloss.Width(string(r))+1 > w && lipgloss.Width(s) > w {
		r = r[1:]
		if lipgloss.Width(string(r))+1 <= w {
			return "…" + string(r)
		}
	}
	return string(r)
}
