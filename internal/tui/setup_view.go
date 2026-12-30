package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
)

func (m setupModel) viewStepStartup() string {
	var b strings.Builder
	spinner := setupStyleSpinner.Render(spinnerFrames[m.startupTick%len(spinnerFrames)])
	b.WriteString(spinner + "  " + setupStyleLabel.Render(i18n.T("Initialising…")) + "\n\n")
	for i, line := range m.startupLines {
		if i == len(m.startupLines)-1 {
			b.WriteString("  " + setupStyleStartupLine.Render(line) + "\n")
		} else {
			b.WriteString("  " + setupStyleStartupDim.Render(line) + "\n")
		}
	}
	b.WriteString("\n" + setupStyleHint.Render(i18n.T("  [Esc] cancel")) + "\n")
	return b.String()
}

func (m setupModel) viewStepFolder(w int) string {
	inner := w - 4
	var b strings.Builder
	b.WriteString(setupStyleLabel.Render(i18n.T("Select input folder")) + "\n")
	if m.fpGotoOverlay {
		hint := setupStyleHint.Render(i18n.T("[Enter] go   [Esc] cancel"))
		b.WriteString(hint + "\n\n")
		b.WriteString(setupStyleHint.Render(i18n.T("  Path: ")) + m.fpGotoInput.View() + "\n")
	} else if m.fpDriveOverlay {
		hint := setupStyleHint.Render(i18n.T("[↑/k][↓/j] navigate drives   [Enter] jump   [Tab/Esc] close"))
		b.WriteString(hint + "\n")
		b.WriteString(setupStyleCurrent.Render("  "+m.fp.CurrentDirectory) + "\n\n")
		for i, d := range m.opts.AvailableDrives {
			cursor := "  "
			style := setupStyleDriveNormal
			if i == m.fpDriveCursor {
				cursor = setupStyleCursor.Render("❯ ")
				style = setupStyleDriveSelected
			}
			b.WriteString(style.Render(truncate(cursor+d.Label, inner)) + "\n")
		}
	} else {
		hint := setupStyleHint.Render(m.folderHint())
		b.WriteString(hint + "\n")
		b.WriteString(setupStyleCurrent.Render("  "+m.fp.CurrentDirectory) + "\n\n")
		b.WriteString(m.renderFpWithScrollbar(inner))
		if len(m.selectedPaths) > 0 {
			_, selH := m.splitHeights()
			itemRows := selH - 1
			if itemRows < 1 {
				itemRows = 1
			}
			paths := m.selectedPaths
			if len(paths) > itemRows {
				paths = paths[len(paths)-itemRows:]
			}
			b.WriteString("\n")
			label := i18n.T("  Selected (%d)", len(m.selectedPaths))
			if len(m.selectedPaths) > itemRows {
				label += i18n.T("  [showing last %d]", itemRows)
			}
			b.WriteString(setupStyleLabel.Render(label+i18n.T("  [d] remove last  [c] Confirm")) + "\n")
			for _, p := range paths {
				b.WriteString(setupStyleAnswer.Render("  ✓ "+truncate(p, inner-4)) + "\n")
			}
		}
	}
	return b.String()
}

func (m setupModel) viewStepConfirm(w int) string {
	inner := w - 4
	var b strings.Builder
	b.WriteString(setupStyleLabel.Render(i18n.T("Conversion overview")) + "\n\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  Directories : ")) +
		setupStyleAnswer.Render(strconv.Itoa(m.scan.totalDirs)) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  Video files : ")) +
		setupStyleAnswer.Render(strconv.Itoa(m.scan.totalFiles)) + "\n\n")
	b.WriteString(setupStyleLabel.Render(i18n.T("  Source paths:")) + "\n")
	for _, d := range m.scan.baseDirs {
		b.WriteString(setupStyleAnswer.Render("    • "+truncate(d, inner-6)) + "\n")
	}
	b.WriteString("\n" + setupStyleHint.Render(i18n.T("  [Enter/Space] Start   [b/Backspace] Back   [q] Cancel")) + "\n")
	return b.String()
}

// folderHint lists the keys of the folder picker.
func (m setupModel) folderHint() string {
	tab := ""
	if len(m.opts.AvailableDrives) > 0 {
		tab = i18n.T("  [Tab] switch drive")
	}
	return i18n.T("[Space] toggle highlighted  [←/h] up  [→/l/Enter] open  [d] remove last  [q] cancel%s  [Ctrl+G] go to path", tab)
}

func (m setupModel) viewStepCodec() string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())
	b.WriteString(setupStyleLabel.Render(i18n.T("Select target video codec")) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  [↑/k] [↓/j] navigate   [1-2 / Enter] confirm   [Esc] cancel")) + "\n\n")

	hevcSub := i18n.T("Fast hardware/CPU encoding, universal compatibility")
	if m.opts.HEVCEncoderLabel != "" {
		hevcSub = i18n.T("Encoder: %s  —  fast encoding, universal compatibility", m.opts.HEVCEncoderLabel)
	}
	av1Sub := i18n.T("Maximum space savings (25–35% smaller at identical quality)")
	if m.opts.AV1EncoderLabel != "" {
		av1Sub = i18n.T("Encoder: %s  —  maximum space savings at identical quality", m.opts.AV1EncoderLabel)
	}

	choices := []struct{ title, sub string }{
		{"1. HEVC / H.265", hevcSub},
		{"2. AV1", av1Sub},
	}
	for i, ch := range choices {
		cursor := "  "
		style := setupStyleDriveNormal
		if i == m.codecCursor {
			cursor = setupStyleCursor.Render("❯ ")
			style = setupStyleDriveSelected
		}
		b.WriteString(cursor + style.Render(ch.title) + "  " + setupStyleHint.Render(ch.sub) + "\n")
	}
	return b.String()
}

func (m setupModel) viewStepQualityPreset() string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())
	b.WriteString(setupStyleLabel.Render(i18n.T("Select quality mode")) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  [↑/k] [↓/j] navigate   [1-4 / Enter] confirm   [Esc] cancel")) + "\n\n")

	opts := m.availablePresetOptions()
	for i, opt := range opts {
		cursor := "  "
		style := setupStyleDriveNormal
		if i == m.presetCursor {
			cursor = setupStyleCursor.Render("❯ ")
			style = setupStyleDriveSelected
		}
		title := fmt.Sprintf("%d. %s", i+1, opt.label)
		b.WriteString(cursor + style.Render(title) + "  " + setupStyleHint.Render(opt.desc) + "\n")
	}
	return b.String()
}

func (m setupModel) viewStepFilmGrain() string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())
	b.WriteString(setupStyleLabel.Render(i18n.T("AV1 Film Grain Synthesis (libsvtav1)")) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  Preserves natural cinema texture while saving 15–25% extra space on grainy movies")) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  [↑/k] [↓/j] navigate   [1-3 / Enter] confirm   [Esc] cancel")) + "\n\n")

	items := []struct{ title, desc string }{
		{i18n.T("1. None (0)"), i18n.T("Clean videos, animation / CGI, screen recordings (safe default)")},
		{i18n.T("2. Light (6)"), i18n.T("Modern movies & streaming (recommended for cinema — prevents banding)")},
		{i18n.T("3. Strong (10)"), i18n.T("Classic 35mm film / heavy grain")},
	}
	for i, it := range items {
		cursor := "  "
		style := setupStyleDriveNormal
		if i == m.grainCursor {
			cursor = setupStyleCursor.Render("❯ ")
			style = setupStyleDriveSelected
		}
		b.WriteString(cursor + style.Render(it.title) + "  " + setupStyleHint.Render(it.desc) + "\n")
	}
	return b.String()
}

func (m setupModel) viewStepYesNo() string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())
	var question string
	if m.step == stepBypass {
		question = i18n.T("Force re-conversion of already-processed files? (bypass DB check)")
	} else if m.activeCodecFamily() == "av1" {
		question = i18n.T("Convert files that are already HEVC/H.265 to AV1?")
	} else {
		question = i18n.T("Re-compress files that are already HEVC/H.265?")
	}
	b.WriteString(setupStyleLabel.Render(question) + "\n")
	hint := i18n.T("  [y] Yes   [n / Enter] No   [Esc] cancel")
	if m.step == stepBypass {
		hint = i18n.T("  [y] Yes, all   [r] Only the rejected ones (no gain or low quality)   [n / Enter] No   [Esc] cancel")
	}
	b.WriteString(setupStyleHint.Render(hint) + "\n")
	return b.String()
}

func (m setupModel) viewStepParallelJobs() string {
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())
	b.WriteString(setupStyleLabel.Render(
		i18n.T("Parallel conversion jobs  (recommended: %d)", m.opts.DefaultParallel),
	) + "\n")
	b.WriteString(setupStyleHint.Render(i18n.T("  Enter a number 1–8, or press Enter to accept the recommendation")) + "\n  ")
	b.WriteString(m.ti.View() + "\n")
	return b.String()
}

func (m setupModel) viewStepOutputDrive(w int) string {
	inner := w - 4
	var b strings.Builder
	b.WriteString(m.renderAnsweredAbove())

	// Total file size for display — prefer scan result; fall back to pre-computed value.
	totalBytes := m.scan.totalSizeBytes
	if totalBytes == 0 {
		totalBytes = m.opts.TotalFileSizeBytes
	}

	if !m.driveYesAsked {
		b.WriteString(setupStyleLabel.Render(i18n.T("Write output to a different drive?")) + "\n")
		if totalBytes > 0 {
			b.WriteString(setupStyleHint.Render(i18n.T("  Total video size to convert: %s", fileutil.FormatBytes(totalBytes))) + "\n")
		}
		b.WriteString(setupStyleHint.Render(i18n.T("  [y] Yes   [n / Enter] No — use source drive   [Esc] cancel")) + "\n")
	} else {
		b.WriteString(setupStyleLabel.Render(i18n.T("Select output drive")) + "\n")
		if totalBytes > 0 {
			b.WriteString(setupStyleHint.Render(i18n.T("  Space needed: %s", fileutil.FormatBytes(totalBytes))) + "\n")
		}
		b.WriteString(setupStyleHint.Render(i18n.T("  [↑/k] [↓/j] navigate   [Enter] confirm   [Esc] use source drive")) + "\n\n")
		if len(m.opts.AvailableDrives) == 0 {
			b.WriteString(setupStyleHint.Render(i18n.T("  Detecting drives…  (press Esc to use the source drive)")) + "\n")
		}
		for i, d := range m.opts.AvailableDrives {
			cursor := "  "
			var style lipgloss.Style
			if i == m.driveCursor {
				cursor = setupStyleCursor.Render("❯ ")
				style = setupStyleDriveSelected
			} else if totalBytes > 0 && d.FreeBytes > 0 {
				if d.FreeBytes >= totalBytes {
					style = setupStyleDriveEnough
				} else {
					style = setupStyleDriveInsufficient
				}
			} else {
				style = setupStyleDriveNormal
			}
			line := truncate(cursor+d.Label, inner)
			b.WriteString(style.Render(line) + "\n")
		}
	}
	return b.String()
}

// renderAnsweredAbove renders a compact summary of questions already answered.
func (m *setupModel) renderAnsweredAbove() string {
	var b strings.Builder
	if !m.opts.NeedFolder && len(m.answers.Paths) == 0 {
		// paths came from CLI — nothing to show
	} else if len(m.answers.Paths) > 0 {
		label := i18n.T("Paths")
		if len(m.answers.Paths) == 1 {
			label = i18n.T("Folder")
		}
		b.WriteString(setupStyleHint.Render("  "+label+"  ") +
			setupStyleAnswer.Render(strings.Join(m.answers.Paths, ", ")) + "\n")
	}
	if m.step > stepCodec && m.opts.NeedCodec && m.answers.CodecFamily != "" {
		b.WriteString(setupStyleHint.Render(i18n.T("  Target codec  ")) +
			setupStyleAnswer.Render(strings.ToUpper(m.answers.CodecFamily)) + "\n")
	}
	if m.step > stepQualityPreset && m.opts.NeedQualityPreset && m.answers.QualityPreset != "" {
		b.WriteString(setupStyleHint.Render(i18n.T("  Quality mode  ")) +
			setupStyleAnswer.Render(m.answers.QualityPreset) + "\n")
	}
	if m.step > stepFilmGrain && m.opts.NeedFilmGrain && m.answers.FilmGrainChosen {
		b.WriteString(setupStyleHint.Render(i18n.T("  Film grain  ")) +
			setupStyleAnswer.Render(strconv.Itoa(m.answers.FilmGrain)) + "\n")
	}
	if m.step > stepBypass && m.opts.NeedBypass {
		val := i18n.T("No")
		if m.answers.Bypass {
			val = i18n.T("Yes")
		} else if m.answers.RetryRejected {
			val = i18n.T("Only the rejected ones")
		}
		b.WriteString(setupStyleHint.Render(i18n.T("  Bypass DB check  ")) +
			setupStyleAnswer.Render(val) + "\n")
	}
	if m.step > stepForceHevc && m.opts.NeedForceHevc && !m.answers.RetryRejected {
		val := i18n.T("No")
		if m.answers.ForceHevc {
			val = i18n.T("Yes")
		}
		b.WriteString(setupStyleHint.Render(i18n.T("  Re-compress HEVC  ")) +
			setupStyleAnswer.Render(val) + "\n")
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

var (
	scrollThumbStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7C3AED"))
	scrollTrackStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#374151"))
)

func (m setupModel) renderFpWithScrollbar(maxWidth int) string {
	raw := m.fp.View()
	lines := strings.Split(raw, "\n")
	// The filepicker pads with trailing newlines up to Height; trim the final
	// empty element from the split but keep blank padding lines.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	total := len(m.fpFiles)
	visible := m.fp.Height
	needScroll := total > visible && visible > 0

	if !needScroll {
		return raw
	}

	scrollOffset := m.fpMin

	thumbSize := visible * visible / total
	if thumbSize < 1 {
		thumbSize = 1
	}

	maxOff := total - visible
	scrollRange := visible - thumbSize
	thumbStart := 0
	if maxOff > 0 {
		thumbStart = scrollOffset * scrollRange / maxOff
	}
	thumbEnd := thumbStart + thumbSize

	contentWidth := maxWidth - 2
	if contentWidth < 10 {
		contentWidth = 10
	}

	var b strings.Builder
	for i := 0; i < visible; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		visWidth := lipgloss.Width(line)
		if visWidth < contentWidth {
			line += strings.Repeat(" ", contentWidth-visWidth)
		}

		glyph := "░"
		style := scrollTrackStyle
		if i >= thumbStart && i < thumbEnd {
			glyph = "█"
			style = scrollThumbStyle
		}
		b.WriteString(line + style.Render(glyph) + "\n")
	}
	return b.String()
}
