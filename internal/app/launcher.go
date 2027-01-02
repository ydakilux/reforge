// Package app — launcher.go
//
// When reforge is invoked with no CLI arguments at all, main.go calls
// RunLauncher() which displays an interactive bubbletea menu that lets the
// user either:
//
//   - Start a conversion (which falls through to the normal conversion flow)
//   - View any of the stats/reports normally accessible as subcommands
//   - Open the HTML dashboard in a browser
//   - Quit
//
// The menu loops until the user picks "Start conversion" or "Quit". Each
// stats view is rendered into a scrollable viewport; pressing any key
// returns to the menu.

package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/dashboard"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/theme"
	"github.com/ydakilux/reforge/internal/webui"
)

// LauncherResult tells main.go what to do after the launcher exits.
type LauncherResult int

const (
	// LauncherQuit means the user picked Quit (or pressed Esc/Ctrl+C).
	LauncherQuit LauncherResult = iota
	// LauncherStartConversion means the user picked "Start conversion" and the
	// caller should fall through to the regular conversion flow.
	LauncherStartConversion
	// LauncherStartServe means the user picked "Web Remote Server" and main.go
	// should start the persistent HTTP/SSE server mode.
	LauncherStartServe
	// launcherOpenRunsBrowser is an internal signal: the user picked "Recent
	// runs" and RunLauncher should launch the runs browser, then re-enter
	// the menu loop. Never returned from RunLauncher.
	launcherOpenRunsBrowser
	// launcherOpenOriginals does the same for the list of originals.
	launcherOpenOriginals
)

// RunLauncher displays the interactive menu and returns the user's choice.
// It opens the database read-only for rendering stats; failure to open the
// database is non-fatal (stats actions will display the error in the viewport).
func RunLauncher() LauncherResult {
	// IMPORTANT: NewSQLiteStore returns a concrete *SQLiteStore. Assigning
	// it to a database.Store interface variable would create a typed-nil
	// interface (interface value non-nil, concrete pointer nil) on error,
	// which then crashes any later `if store != nil { store.Foo() }` check.
	// Open via the concrete type first, then promote to the interface only
	// after we know the pointer is non-nil.
	concrete, openErr := database.NewSQLiteStore(defaultDBPath(), subcommandLogger())
	var (
		store    database.Store
		storeErr string
	)
	if openErr != nil {
		storeErr = fileutil.Reason(openErr)
	} else if concrete != nil {
		store = concrete
		defer concrete.Close()
	}

	for {
		m := newLauncherModel(store)
		m.storeErr = storeErr
		p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
		final, err := p.Run()
		if err != nil {
			fmt.Println(i18n.T("launcher error:"), err)
			return LauncherQuit
		}
		fm, ok := final.(launcherModel)
		if !ok {
			return LauncherQuit
		}
		switch fm.result {
		case launcherOpenRunsBrowser:
			// Hand off to the runs browser, then loop back into the menu.
			if runRunsBrowser(store) == runsBrowserQuit {
				return LauncherQuit
			}
			continue
		case launcherOpenOriginals:
			if runLauncherOriginals(store) {
				return LauncherQuit
			}
			continue
		case LauncherStartConversion:
			return LauncherStartConversion
		case LauncherStartServe:
			return LauncherStartServe
		default:
			return LauncherQuit
		}
	}
}

// ── Model ────────────────────────────────────────────────────────────────────

type launcherState int

const (
	launcherStateMenu launcherState = iota
	launcherStateView
)

type launcherAction int

const (
	actionStartConversion launcherAction = iota
	actionWebServer
	actionAdvisor
	actionStats
	actionRecent
	actionOriginals
	actionDashboard
	actionLanguage
	actionQuit
)

type launcherChoice struct {
	label  string
	hint   string
	action launcherAction
}

var launcherChoices = []launcherChoice{
	{i18n.N("Start conversion"), i18n.N("Choose folders and convert"), actionStartConversion},
	{i18n.N("Phone and browser"), i18n.N("Follow and control from a phone or browser"), actionWebServer},
	{i18n.N("History"), i18n.N("Runs and their files"), actionRecent},
	{i18n.N("Originals"), i18n.N("Swap them for the new files"), actionOriginals},
	{i18n.N("Stats"), i18n.N("Totals, formats, rejected files, errors"), actionStats},
	{i18n.N("Dashboard"), i18n.N("Charts in the browser"), actionDashboard},
	{i18n.N("Test this PC"), i18n.N("Find the best settings for this PC"), actionAdvisor},
	{i18n.N("Language"), "English / Français", actionLanguage},
	{i18n.N("Quit"), i18n.N("Exit reforge"), actionQuit},
}

type launcherModel struct {
	store    database.Store
	storeErr string // populated when NewSQLiteStore failed; shown in report views
	state    launcherState
	cursor   int

	// stateView
	vp            viewport.Model
	viewTitle     string
	viewReady     bool
	advisorReport *webui.AdvisorReport
	advisorStatus string

	// What the menu shows by itself, loaded in the background.
	totals   *database.Stats
	previews map[launcherAction]string

	width  int
	height int

	result LauncherResult
}

func newLauncherModel(store database.Store) launcherModel {
	return launcherModel{
		store:  store,
		state:  launcherStateMenu,
		result: LauncherQuit,
	}
}

func (m launcherModel) Init() tea.Cmd { return m.loadPreviews }

// previewed are the reports that only read the history.
var previewed = []launcherAction{actionStats, actionRecent}

type previewsMsg struct {
	totals   *database.Stats
	previews map[launcherAction]string
}

func (m launcherModel) loadPreviews() tea.Msg {
	msg := previewsMsg{previews: map[launcherAction]string{}}
	if m.store == nil {
		return msg
	}
	if st, err := m.store.GetStats(context.Background(), ""); err == nil {
		msg.totals = st
	}
	for _, a := range previewed {
		msg.previews[a] = m.runAction(a)
	}
	return msg
}

type msgAdvisorDone struct {
	report *webui.AdvisorReport
	err    error
}

func runAdvisorCmd() tea.Cmd {
	return func() tea.Msg {
		exePath, err := os.Executable()
		if err != nil {
			return msgAdvisorDone{err: err}
		}
		execDir := filepath.Dir(exePath)
		cfgPath := filepath.Join(execDir, "reforge.json")
		cfg, _ := cfgpkg.LoadConfig(cfgPath)
		ffmpegExe := cfgpkg.ResolveExecutable(cfg.FFmpegPath, cfgpkg.ExeName("ffmpeg"), execDir)
		rep, err := RunPCAdvisor(context.Background(), ffmpegExe, cfgPath, "", "", quality.Capabilities{}, subcommandLogger(), nil)
		return msgAdvisorDone{report: rep, err: err}
	}
}

func (m launcherModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case previewsMsg:
		m.totals, m.previews = msg.totals, msg.previews
		return m, nil

	case tea.MouseMsg:
		key, zone := theme.Press(msg, m.frame())
		if _, err := fmt.Sscanf(zone, "item:%d", &m.cursor); err == nil {
			return m.activate()
		}
		if key != "" {
			return m.Update(theme.KeyMsg(key))
		}
		return m, nil

	case msgAdvisorDone:
		if msg.err != nil {
			m.advisorReport = nil
			m.vp.SetContent(i18n.T("The test of this PC did not work:\n\n  %s\n\nYour settings have not changed.\n", fileutil.Reason(msg.err)))
		} else {
			m.advisorReport = msg.report
			m.advisorStatus = ""
			m.vp.SetContent(renderAdvisorText(msg.report, ""))
		}
		m.vp.GotoTop()
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		vpW, vpH := m.viewportSize()
		if !m.viewReady {
			m.vp = viewport.New(vpW, vpH)
			m.vp.SetHorizontalStep(8) // wide reports on a phone
			m.viewReady = true
		} else {
			m.vp.Width = vpW
			m.vp.Height = vpH
		}

	case tea.KeyMsg:
		switch m.state {
		case launcherStateMenu:
			return m.updateMenu(msg)
		case launcherStateView:
			return m.updateView(msg)
		}
	}
	return m, nil
}

func (m launcherModel) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(launcherChoices)-1 {
			m.cursor++
		}
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(launcherChoices) - 1
	case "ctrl+c", "q", "esc":
		m.result = LauncherQuit
		return m, tea.Quit
	case "enter", " ":
		return m.activate()
	}
	// Number shortcuts 1..9
	if n := msg.String(); len(n) == 1 && n[0] >= '1' && n[0] <= '9' {
		idx := int(n[0] - '1')
		if idx < len(launcherChoices) {
			m.cursor = idx
			return m.activate()
		}
	}
	return m, nil
}

func (m launcherModel) updateView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.result = LauncherQuit
		return m, tea.Quit
	case "esc", "q", "enter", "backspace", "b":
		m.advisorReport = nil
		m.advisorStatus = ""
		m.state = launcherStateMenu
		return m, nil
	case "1", "2":
		if m.advisorReport != nil {
			idx := int(msg.String()[0] - '1')
			if idx >= 0 && idx < len(m.advisorReport.Recommendations) {
				rec := m.advisorReport.Recommendations[idx]
				if exePath, err := os.Executable(); err == nil {
					cfgPath := filepath.Join(filepath.Dir(exePath), "reforge.json")
					if _, serr := applyAdvisorRecommendationToDisk(cfgPath, rec); serr != nil {
						m.advisorStatus = i18n.T("The settings could not be saved: %s. Nothing has changed.", fileutil.Reason(serr))
					} else {
						m.advisorStatus = i18n.T("✓ Saved \"%s\" to %s", rec.Title, cfgPath)
					}
					m.vp.SetContent(renderAdvisorText(m.advisorReport, m.advisorStatus))
					m.vp.GotoBottom()
				}
				return m, nil
			}
		}
	}
	// Forward navigation keys to the viewport for scrolling.
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// activate runs the action selected by m.cursor.
func (m launcherModel) activate() (tea.Model, tea.Cmd) {
	choice := launcherChoices[m.cursor]
	switch choice.action {
	case actionStartConversion:
		m.result = LauncherStartConversion
		return m, tea.Quit
	case actionWebServer:
		m.result = LauncherStartServe
		return m, tea.Quit
	case actionQuit:
		m.result = LauncherQuit
		return m, tea.Quit
	case actionRecent:
		// Hand off to the runs browser via RunLauncher's outer loop.
		m.result = launcherOpenRunsBrowser
		return m, tea.Quit
	case actionOriginals:
		if m.store != nil {
			m.result = launcherOpenOriginals
			return m, tea.Quit
		}
		m.viewTitle = i18n.T(choice.label)
		m.vp.SetContent(m.runAction(choice.action))
		m.state = launcherStateView
		return m, nil
	case actionLanguage:
		if err := toggleSavedLanguage(); err != nil {
			m.viewTitle = i18n.T(choice.label)
			m.vp.SetContent(i18n.T("The settings could not be saved: %s. Nothing has changed.", fileutil.Reason(err)))
			m.state = launcherStateView
		}
		return m, m.loadPreviews // in the new language
	case actionAdvisor:
		m.viewTitle = i18n.T(choice.label)
		m.advisorReport = nil
		m.advisorStatus = ""
		m.vp.SetContent(i18n.T("Testing this PC's encoders (4s 1080p encode, VMAF check, and 1–4 GPU parallel sweep)...\n\nPlease wait (~20–30 seconds)..."))
		m.vp.GotoTop()
		m.state = launcherStateView
		return m, runAdvisorCmd()
	default:
		m.viewTitle = i18n.T(choice.label)
		m.vp.SetContent(m.runAction(choice.action))
		m.vp.GotoTop()
		m.state = launcherStateView
		return m, nil
	}
}

// runAction executes a read-only action and returns its captured output.
func (m launcherModel) runAction(a launcherAction) string {
	if m.store == nil {
		msg := i18n.T("Reforge cannot open its history:\n  %s\n\nYour videos are not affected. Close any other Reforge, then start it again.", defaultDBPath())
		if m.storeErr != "" {
			msg += i18n.T("\n\nReason:\n  %s", m.storeErr)
		} else {
			msg += i18n.T("\n\nNo conversions have been recorded yet.")
		}
		return msg
	}
	var buf bytes.Buffer
	ctx := context.Background()
	var err error
	switch a {
	case actionStats:
		for _, render := range []func() error{
			func() error { return RenderStats(ctx, &buf, m.store, "") },
			func() error { return RenderFormats(ctx, &buf, m.store, "") },
			func() error { return RenderNotBeneficial(ctx, &buf, m.store, "") },
			func() error { return RenderErrors(ctx, &buf, m.store, "", "") },
		} {
			if err = render(); err != nil {
				break
			}
			buf.WriteString("\n\n")
		}
	case actionRecent:
		err = RenderRecent(ctx, &buf, m.store, 20)
	case actionDashboard:
		outPath, derr := dashboard.Generate(ctx, m.store, "")
		if derr != nil {
			err = derr
			break
		}
		fmt.Fprint(&buf, i18n.T("Dashboard generated: %s\n\n", outPath))
		if oerr := openURL(outPath); oerr != nil {
			fmt.Fprint(&buf, i18n.T("The browser did not open: %s. Open the file above yourself.\n", fileutil.Reason(oerr)))
		} else {
			fmt.Fprintln(&buf, i18n.T("Opened in your default browser."))
		}
	}
	if err != nil {
		fmt.Fprintln(&buf, couldNot(err))
	}
	return buf.String()
}

// ── View ─────────────────────────────────────────────────────────────────────

// launcherGroups are the first entries of the groups of the menu.
var launcherGroups = map[launcherAction]bool{actionRecent: true, actionAdvisor: true}

const previewMinWidth = 110 // from here on, a report shows next to the menu

func (m launcherModel) View() string { return theme.Strip(m.frame()) }

// frame draws the screen with the marks of what can be pressed.
func (m launcherModel) frame() string {
	w := m.innerWidth()
	if m.state == launcherStateView {
		return m.viewReport(w)
	}
	header := theme.Spread(theme.Brand.Render("Reforge"), theme.Muted.Render(AppVersion), w) + "\n" + m.viewTotals(w)
	footer := "\n" + theme.Bar(w, m.height,
		theme.Button{Key: "enter", Label: i18n.T("Open"), Primary: true}, theme.Button{Key: "q", Label: i18n.T("Quit")})
	room := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	body := m.viewMenu(w, room)
	if w >= previewMinWidth {
		left := 48
		right := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(theme.Line).
			Padding(0, 2).Width(w - left - 4).Height(max(1, room-2)).
			Render(cutBlock(m.viewPreview(), w-left-8, room-2))
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.viewMenu(left, room), "  ", right)
	}
	return indentFrame(theme.Page(header, body, footer, w, m.height))
}

// viewTotals shows what Reforge freed so far.
func (m launcherModel) viewTotals(w int) string {
	if m.totals == nil || m.totals.KeptOriginal == 0 || m.height < 20 {
		return ""
	}
	before, after := m.totals.KeptOriginal, m.totals.KeptConverted
	return "\n" + theme.Spread(
		theme.Muted.Render(formatBytes(before)+" → ")+theme.Strong.Render(formatBytes(after)),
		theme.OK.Render(i18n.T("%s saved", formatBytes(before-after))), w) + "\n" +
		theme.Shrink(before, after, w) + "\n"
}

func (m launcherModel) viewMenu(w, h int) string {
	var lines []string
	at := 0
	gaps := h >= len(launcherChoices)+len(launcherGroups)
	tall := w < 70 && h >= 2*len(launcherChoices)+len(launcherGroups) // comfortable for a finger
	for i, c := range launcherChoices {
		if launcherGroups[c.action] && gaps {
			lines = append(lines, "")
		}
		mark, num := "  ", "   "
		if i < 9 {
			num = fmt.Sprintf("%d  ", i+1)
		}
		if i == m.cursor {
			mark, at = "▌ ", len(lines)
		}
		label := i18n.T(c.label)
		text := mark + theme.Muted.Render(num) + theme.Strong.Render(label)
		if w >= 70 {
			text += strings.Repeat(" ", max(2, 24-lipgloss.Width(label))) + theme.Muted.Render(i18n.T(c.hint))
		}
		id := fmt.Sprintf("item:%d", i)
		lines = append(lines, theme.Row(id, i == m.cursor, text, w))
		if tall {
			under := "     "
			if i == m.cursor {
				under = "▌    "
			}
			lines = append(lines, theme.Row(id, i == m.cursor, under+theme.Muted.Render(i18n.T(c.hint)), w))
		}
	}
	return strings.Join(theme.Window(lines, at, h), "\n")
}

// viewPreview shows the report of the current entry without opening it.
func (m launcherModel) viewPreview() string {
	c := launcherChoices[m.cursor]
	text, ok := m.previews[c.action]
	if !ok {
		// Nothing to show for this entry itself: the latest runs are always useful.
		text = theme.Muted.Render(i18n.T(c.hint)) + "\n\n" + m.previews[actionRecent]
	}
	return theme.Brand.Render(i18n.T(c.label)) + "\n\n" + text
}

func (m launcherModel) viewReport(w int) string {
	buttons := []theme.Button{{Key: "esc", Label: i18n.T("Back")}}
	if m.advisorReport != nil {
		for i := range m.advisorReport.Recommendations {
			if i < 2 {
				buttons = append(buttons, theme.Button{Key: fmt.Sprint(i + 1), Label: i18n.T("Use profile %d", i+1), Primary: i == 0})
			}
		}
	}
	header := theme.Brand.Render(m.viewTitle) + "\n"
	body := ""
	if m.viewReady {
		body = m.vp.View()
	}
	return indentFrame(theme.Page(header, body, "\n"+theme.Bar(w, m.height, buttons...), w, m.height))
}

func (m launcherModel) innerWidth() int { return max(20, m.width-2) }

// viewportSize returns what the title and the buttons leave to a report.
func (m launcherModel) viewportSize() (int, int) {
	buttons := 1
	if m.height >= 32 {
		buttons = 3
	}
	return m.innerWidth(), max(3, m.height-3-buttons)
}

// indentFrame leaves one empty column on the left.
func indentFrame(frame string) string { return " " + strings.ReplaceAll(frame, "\n", "\n ") }

// cutBlock cuts a text to w cells and h lines.
func cutBlock(s string, w, h int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	lines = lines[:min(len(lines), max(1, h))]
	for i := range lines {
		lines[i] = theme.Cut(lines[i], w)
	}
	return strings.Join(lines, "\n")
}

func renderAdvisorText(rep *webui.AdvisorReport, statusMsg string) string {
	var b strings.Builder
	fmt.Fprint(&b, i18n.T("CPU logical threads: %d   |   VMAF supported: %v   |   Test duration: %.1fs\n\n",
		rep.CPUCores, rep.HasVMAF, float64(rep.DurationMs)/1000.0))
	fmt.Fprintf(&b, "%-14s %-6s %-18s %-26s %-7s %s\n",
		i18n.T("Encoder"), i18n.T("Type"), i18n.T("1-Job Speed"), i18n.T("4s 1080p Size"), "VMAF", i18n.T("Parallel Throughput"))
	b.WriteString(strings.Repeat("─", 108) + "\n")
	for _, r := range rep.Results {
		if r.Error != "" {
			fmt.Fprint(&b, i18n.T("%-14s %-6s ERROR: %s\n", r.Encoder, r.Kind, r.Error))
			continue
		}
		speed := fmt.Sprintf("%.1f fps (%.1fx)", r.FPS, r.SpeedX)
		size := fmt.Sprintf("%.2f MB", float64(r.OutputBytes)/(1024*1024))
		if r.Encoder == rep.BestHEVC {
			size += i18n.T(" (HEVC baseline)")
		} else if r.SizeVsHevcPct < -0.5 || r.SizeVsHevcPct > 0.5 {
			size += i18n.T(" (%+.0f%% vs HEVC)", r.SizeVsHevcPct)
		}
		vmaf := "—"
		if r.VMAF > 0 {
			vmaf = fmt.Sprintf("%.1f", r.VMAF)
		}
		par := "1 job"
		if r.ParallelJobs > 1 {
			par = i18n.T("%d jobs", r.ParallelJobs)
			if r.ParallelFPS > 0 {
				if r.ParallelGainPct >= 1 {
					par = i18n.T("%d jobs (%.0f fps total, +%.0f%% vs 1 job)", r.ParallelJobs, r.ParallelFPS, r.ParallelGainPct)
				} else {
					par = i18n.T("%d jobs (%.0f fps total)", r.ParallelJobs, r.ParallelFPS)
				}
			}
		}
		fmt.Fprintf(&b, "%-14s %-6s %-18s %-26s %-7s %s\n", r.Encoder, r.Kind, speed, size, vmaf, par)
	}
	b.WriteString(i18n.T("\nRecommended profiles:\n\n"))
	for i, rec := range rep.Recommendations {
		fmt.Fprintf(&b, "  [%d] %s\n      %s\n      %s\n\n", i+1, rec.Title, rec.Subtitle, rec.Summary)
	}
	if statusMsg != "" {
		b.WriteString(statusMsg + "\n")
	}
	return b.String()
}
