package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/theme"
)

func (m setupModel) updateStepStartup(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	if msg.String() == "ctrl+c" || msg.String() == "esc" {
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

func (m setupModel) updateStepConfirm(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	switch msg.String() {
	case "enter", " ":
		m.answers.Paths = make([]string, len(m.selectedPaths))
		copy(m.answers.Paths, m.selectedPaths)
		return m.advanceAndReturn()
	case "backspace", "b":
		if prev, ok := m.back(); ok {
			return prev, nil
		}
		m.step = stepFolder
		return m, nil
	case "ctrl+c", "esc", "q":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

type presetOption struct {
	id    string
	label string
	desc  string
}

func (m setupModel) availablePresetOptions() []presetOption {
	var opts []presetOption
	if m.opts.HasVMAF {
		opts = append(opts, presetOption{
			id:    "auto_vmaf",
			label: "Auto-VMAF 95",
			desc:  i18n.T("Automatically finds the smallest file keeping identical cinema quality (recommended)"),
		})
	}
	opts = append(opts,
		presetOption{id: "high_quality", label: i18n.T("High Quality"), desc: i18n.T("Fixed low CRF/CQ prioritizing visual transparency")},
		presetOption{id: "balanced", label: i18n.T("Balanced"), desc: i18n.T("Good balance between quality and size reduction")},
		presetOption{id: "space_saver", label: i18n.T("Space Saver"), desc: i18n.T("Aggressive compression for maximum disk space")},
	)
	return opts
}

func initialPresetCursor(defaultPreset string, hasVMAF bool) int {
	p := strings.ToLower(strings.TrimSpace(defaultPreset))
	if hasVMAF {
		switch p {
		case "auto_vmaf":
			return 0
		case "high_quality":
			return 1
		case "space_saver":
			return 3
		default:
			return 2
		}
	}
	switch p {
	case "high_quality":
		return 0
	case "space_saver":
		return 2
	default:
		return 1
	}
}

var filmGrainValues = []int{0, 6, 10}

func initialGrainCursor(defaultGrain int) int {
	switch {
	case defaultGrain >= 9:
		return 2
	case defaultGrain >= 3:
		return 1
	default:
		return 0
	}
}

func (m setupModel) updateStepCodec(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "up", "k":
		if m.codecCursor > 0 {
			m.codecCursor--
		}
	case "down", "j":
		if m.codecCursor < 1 {
			m.codecCursor++
		}
	case "1":
		m.answers.CodecFamily = "hevc"
		return m.advanceAndReturn()
	case "2":
		m.answers.CodecFamily = "av1"
		return m.advanceAndReturn()
	case "enter", " ":
		if m.codecCursor == 1 {
			m.answers.CodecFamily = "av1"
		} else {
			m.answers.CodecFamily = "hevc"
		}
		return m.advanceAndReturn()
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

func (m setupModel) updateStepRedoHEVC(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	key, moved := m.moveYesNo(strings.ToLower(msg.String()))
	if moved {
		return m, nil
	}
	switch key {
	case "y":
		m.answers.CodecFamily, m.answers.KeepHEVC = "av1", false
		return m.advanceAndReturn()
	case "n":
		m.answers.CodecFamily, m.answers.KeepHEVC = "hevc", true
		return m.advanceAndReturn()
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
	}
	return m, nil
}

func (m setupModel) updateStepQualityPreset(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	opts := m.availablePresetOptions()
	switch strings.ToLower(msg.String()) {
	case "up", "k":
		if m.presetCursor > 0 {
			m.presetCursor--
		}
	case "down", "j":
		if m.presetCursor < len(opts)-1 {
			m.presetCursor++
		}
	case "1", "2", "3", "4":
		idx := int(msg.String()[0] - '1')
		if idx >= 0 && idx < len(opts) {
			m.answers.QualityPreset = opts[idx].id
			return m.advanceAndReturn()
		}
	case "enter", " ":
		if m.presetCursor >= 0 && m.presetCursor < len(opts) {
			m.answers.QualityPreset = opts[m.presetCursor].id
		}
		return m.advanceAndReturn()
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

func (m setupModel) updateStepFilmGrain(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "up", "k":
		if m.grainCursor > 0 {
			m.grainCursor--
		}
	case "down", "j":
		if m.grainCursor < len(filmGrainValues)-1 {
			m.grainCursor++
		}
	case "0", "1":
		idx := 0
		if msg.String() == "1" {
			idx = 0
		}
		m.answers.FilmGrain = filmGrainValues[idx]
		m.answers.FilmGrainChosen = true
		return m.advanceAndReturn()
	case "2":
		m.answers.FilmGrain = filmGrainValues[1]
		m.answers.FilmGrainChosen = true
		return m.advanceAndReturn()
	case "3":
		m.answers.FilmGrain = filmGrainValues[2]
		m.answers.FilmGrainChosen = true
		return m.advanceAndReturn()
	case "enter", " ":
		m.answers.FilmGrain = filmGrainValues[m.grainCursor]
		m.answers.FilmGrainChosen = true
		return m.advanceAndReturn()
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

// moveYesNo handles the arrows in a list of yesNoChoices. It reports the key of
// the line that Enter chooses, and whether it used the key.
func (m *setupModel) moveYesNo(key string) (string, bool) {
	choices := m.yesNoChoices()
	at := m.yesNoAt()
	switch key {
	case "up", "k":
		m.yesNoCursor = max(0, at-1)
	case "down", "j":
		m.yesNoCursor = min(len(choices)-1, at+1)
	case "enter", " ":
		return choices[at].key, false
	default:
		return key, false
	}
	return "", true
}

// yesNoAt is the line of the cursor. "No", the last line, is the default.
func (m setupModel) yesNoAt() int {
	if last := len(m.yesNoChoices()) - 1; m.yesNoCursor < 0 || m.yesNoCursor > last {
		return last
	}
	return m.yesNoCursor
}

func (m setupModel) updateStepYesNo(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	key, moved := m.moveYesNo(strings.ToLower(msg.String()))
	if moved {
		return m, nil
	}
	switch key {
	case "y", "r", "n":
		if m.step == stepBypass {
			m.answers.Bypass, m.answers.RetryRejected = key == "y", key == "r"
		} else if key != "r" {
			m.answers.ForceHevc = key == "y"
		} else {
			return m, nil
		}
		return m.advanceAndReturn()
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
	}
	return m, nil
}

// parallelJobs is the number typed, or the recommended one.
func (m setupModel) parallelJobs() int {
	if v, err := strconv.Atoi(strings.TrimSpace(m.ti.Value())); err == nil && v >= 1 {
		return min(v, 8)
	}
	return m.opts.DefaultParallel
}

func (m setupModel) updateStepParallelJobs(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.answers.ParallelJobs = m.parallelJobs()
		return m.advanceAndReturn()
	case "up", "right", "+":
		m.ti.SetValue(strconv.Itoa(min(8, m.parallelJobs()+1)))
		m.ti.CursorEnd()
		return m, nil
	case "down", "left", "-":
		m.ti.SetValue(strconv.Itoa(max(1, m.parallelJobs()-1)))
		m.ti.CursorEnd()
		return m, nil
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	// Fall through to text-input delegation.
	var cmd tea.Cmd
	m.ti, cmd = m.ti.Update(msg)
	return m, cmd
}

func (m setupModel) updateStepOutputDrive(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	if !m.driveYesAsked {
		key, moved := m.moveYesNo(strings.ToLower(msg.String()))
		if moved {
			return m, nil
		}
		switch key {
		case "y":
			m.remember()
			m.driveYesAsked = true
			m.driveWantsDiff = true
			return m, nil
		case "n":
			m.answers.OutputDrive = ""
			return m.advanceAndReturn()
		case "ctrl+c", "esc":
			m.answers.Cancelled = true
			m.step = stepDone
			return m, nil
		}
		return m, nil
	}
	switch msg.String() {
	case "up", "k":
		if m.driveCursor > 0 {
			m.driveCursor--
		}
	case "down", "j":
		if m.driveCursor < len(m.opts.AvailableDrives)-1 {
			m.driveCursor++
		}
	case "enter":
		// The drive list is detected asynchronously. If it is still empty, stay
		// here: advancing would silently pick the source drive although the user
		// asked for a different one (Esc remains the explicit way out).
		if len(m.opts.AvailableDrives) == 0 {
			return m, nil
		}
		if m.driveCursor >= len(m.opts.AvailableDrives) {
			m.driveCursor = len(m.opts.AvailableDrives) - 1
		}
		m.answers.OutputDrive = m.opts.AvailableDrives[m.driveCursor].Root
		return m.advanceAndReturn()
	case "esc":
		m.answers.OutputDrive = ""
		return m.advanceAndReturn()
	case "ctrl+c":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

// updateStepDriveSpaceWarn handles the "destination may be full" confirmation.
// Y/Enter proceeds; N/Backspace returns to the drive selection step; Esc/Ctrl+C
// cancels setup.
func (m setupModel) updateStepDriveSpaceWarn(msg tea.KeyMsg) (setupModel, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "y", "enter":
		// User accepted the risk — clear risks so nextStepAfter skips this step
		// from now on, and advance to stepDone.
		m.spaceRisks = nil
		m.step = stepDone
		return m, nil
	case "n", "backspace", "b":
		// Re-open drive selection so the user can pick another drive.
		if m.opts.NeedOutputDrive {
			m.spaceRisks = nil
			m.past = slices.DeleteFunc(slices.Clone(m.past), func(p setupModel) bool { return p.step == stepOutputDrive })
			m.driveYesAsked = false
			m.driveWantsDiff = false
			m.answers.OutputDrive = ""
			m.step = stepOutputDrive
			return m, nil
		}
		// No drive selection available — treat as cancel.
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	case "ctrl+c", "esc":
		m.answers.Cancelled = true
		m.step = stepDone
		return m, nil
	}
	return m, nil
}

// computeSpaceRisks returns the list of destination drives whose free space is
// strictly less than the worst-case bytes that would be written to them.
//
// outputDrive == "" means "keep source drives" — risks are computed per source
// drive against its own files' total bytes.
// outputDrive != "" means everything is routed to that single drive — risk is
// computed against the sum of all source bytes.
//
// Worst-case assumption: converted output is the same size as the source. HEVC
// usually shrinks files, so the warning is conservative.
func (m *setupModel) computeSpaceRisks(outputDrive string) []driveSpaceRisk {
	bytesPerDrive := m.scan.bytesPerDrive
	if len(bytesPerDrive) == 0 {
		bytesPerDrive = m.opts.BytesPerDrive
	}

	// Build root → freeBytes map from AvailableDrives (case-insensitive on
	// Windows where the same root may differ in casing between sources).
	freeByRoot := make(map[string]int64, len(m.opts.AvailableDrives))
	for _, d := range m.opts.AvailableDrives {
		freeByRoot[strings.ToUpper(filepath.Clean(d.Root))] = d.FreeBytes
	}
	lookupFree := func(root string) (int64, bool) {
		v, ok := freeByRoot[strings.ToUpper(filepath.Clean(root))]
		return v, ok && v > 0
	}

	var risks []driveSpaceRisk

	if outputDrive == "" {
		// Per-drive check against bytes-on-that-drive.
		for root, need := range bytesPerDrive {
			if need <= 0 {
				continue
			}
			free, ok := lookupFree(root)
			if !ok {
				continue // unknown free space — don't warn
			}
			if free < need {
				risks = append(risks, driveSpaceRisk{root: root, freeBytes: free, needBytes: need})
			}
		}
		return risks
	}

	// Single destination drive — sum all source bytes.
	totalNeed := m.scan.totalSizeBytes
	if totalNeed == 0 {
		totalNeed = m.opts.TotalFileSizeBytes
	}
	if totalNeed <= 0 {
		return nil
	}
	free, ok := lookupFree(outputDrive)
	if !ok {
		return nil
	}
	if free < totalNeed {
		risks = append(risks, driveSpaceRisk{root: outputDrive, freeBytes: free, needBytes: totalNeed})
	}
	return risks
}

func (m setupModel) updateStepFolder(msg tea.Msg) (setupModel, tea.Cmd) {
	if km, isKey := msg.(tea.KeyMsg); isKey {
		// Goto-directory overlay takes highest priority.
		if m.fpGotoOverlay {
			switch km.String() {
			case "enter":
				raw := strings.TrimSpace(m.fpGotoInput.Value())
				if raw == "" {
					m.fpGotoOverlay = false
					return m, nil
				}
				target := filepath.Clean(raw)
				info, err := os.Stat(target)
				if err != nil || !info.IsDir() {
					return m, nil
				}
				m.fpGotoOverlay = false
				m.fp.CurrentDirectory = target
				m.fp = resetFilepickerView(m.fp)
				m.fpLoadDir(target)
				return m, m.fp.Init()
			case "esc":
				m.fpGotoOverlay = false
				return m, nil
			case "ctrl+c":
				m.answers.Cancelled = true
				m.step = stepDone
				return m, nil
			}
			var cmd tea.Cmd
			m.fpGotoInput, cmd = m.fpGotoInput.Update(msg)
			return m, cmd
		}
		// Drive-switcher overlay takes priority.
		if m.fpDriveOverlay {
			switch km.String() {
			case "up", "k":
				if m.fpDriveCursor > 0 {
					m.fpDriveCursor--
				}
			case "down", "j":
				if m.fpDriveCursor < len(m.opts.AvailableDrives)-1 {
					m.fpDriveCursor++
				}
			case "enter":
				return m, m.jumpToDrive()
			case "tab", "esc":
				m.fpDriveOverlay = false
			case "ctrl+c":
				m.answers.Cancelled = true
				m.step = stepDone
				return m, nil
			}
			return m, nil // swallow all keys while overlay is open
		}
		// Normal folder-picker keys.
		switch km.String() {
		case "tab":
			if len(m.opts.AvailableDrives) > 0 {
				m.fpDriveOverlay = true
				m.fpDriveCursor = 0
				cur := strings.ToUpper(m.fp.CurrentDirectory)
				for i, d := range m.opts.AvailableDrives {
					if strings.HasPrefix(cur, strings.ToUpper(d.Root)) {
						m.fpDriveCursor = i
						break
					}
				}
			}
			return m, nil
		case "ctrl+g":
			m.fpGotoOverlay = true
			m.fpGotoInput.SetValue(m.fp.CurrentDirectory)
			m.fpGotoInput.CursorEnd()
			m.fpGotoInput.Focus()
			return m, nil
		case "ctrl+c":
			m.answers.Cancelled = true
			m.step = stepDone
			return m, nil
		case "q":
			m.answers.Cancelled = true
			m.step = stepDone
			return m, nil
		case "enter": // a file cannot be opened: choose it
			if m.fpCursor >= 0 && m.fpCursor < len(m.fpFiles) && !m.fpFiles[m.fpCursor].IsDir() {
				return m.updateStepFolder(theme.KeyMsg(" "))
			}
		case " ":
			if m.fpCursor >= 0 && m.fpCursor < len(m.fpFiles) {
				entry := m.fpFiles[m.fpCursor]
				full := filepath.Join(m.fp.CurrentDirectory, entry.Name())
				m.selectedPaths = togglePath(m.selectedPaths, full)
				m.syncFpHeight()
			}
			return m, nil
		case "c":
			if len(m.selectedPaths) > 0 {
				m.scan = scanPaths(m.selectedPaths, m.opts.VideoExtensions)
				if m.opts.CountHEVC != nil {
					m.opts.HEVCDone = m.opts.CountHEVC(m.selectedPaths)
				}
				m.advance() // → stepConfirm
				return m, nil
			}
			return m, nil
		case "delete", "d":
			if len(m.selectedPaths) > 0 {
				m.selectedPaths = m.selectedPaths[:len(m.selectedPaths)-1]
				m.syncFpHeight()
			}
			return m, nil
		case "j", "down", "ctrl+n":
			if m.fpCursor < len(m.fpFiles)-1 {
				m.fpCursor++
				if m.fpCursor > m.fpMin+m.fp.Height-1 {
					m.fpMin++
				}
			}
		case "k", "up", "ctrl+p":
			if m.fpCursor > 0 {
				m.fpCursor--
				if m.fpCursor < m.fpMin {
					m.fpMin--
				}
			}
		case "g":
			m.fpCursor = 0
			m.fpMin = 0
		case "G":
			if len(m.fpFiles) > 0 {
				m.fpCursor = len(m.fpFiles) - 1
				m.fpMin = len(m.fpFiles) - m.fp.Height
				if m.fpMin < 0 {
					m.fpMin = 0
				}
			}
		case "J", "pgdown":
			m.fpCursor += m.fp.Height
			if m.fpCursor >= len(m.fpFiles) {
				m.fpCursor = len(m.fpFiles) - 1
			}
			m.fpMin += m.fp.Height
			if m.fpMin+m.fp.Height > len(m.fpFiles) {
				m.fpMin = len(m.fpFiles) - m.fp.Height
			}
			if m.fpMin < 0 {
				m.fpMin = 0
			}
		case "K", "pgup":
			m.fpCursor -= m.fp.Height
			if m.fpCursor < 0 {
				m.fpCursor = 0
			}
			m.fpMin -= m.fp.Height
			if m.fpMin < 0 {
				m.fpMin = 0
			}
		}
	}
	// Delegate to filepicker for navigation + directory loading.
	var cmd tea.Cmd
	prevDir := m.fp.CurrentDirectory
	m.fp, cmd = m.fp.Update(msg)
	if m.fp.CurrentDirectory != prevDir {
		m.fpLoadDir(m.fp.CurrentDirectory)
	}
	return m, cmd
}
