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
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/quality"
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
		storeErr = openErr.Error()
	} else if concrete != nil {
		store = concrete
		defer concrete.Close()
	}

	for {
		m := newLauncherModel(store)
		m.storeErr = storeErr
		p := tea.NewProgram(m, tea.WithAltScreen())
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
	actionErrors
	actionNotBeneficial
	actionFormats
	actionSpaceSaved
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
	{i18n.N("Start conversion"), i18n.N("Pick folders and convert videos to HEVC or AV1"), actionStartConversion},
	{i18n.N("Web remote server"), i18n.N("Start HTTP/SSE server for remote control & launching"), actionWebServer},
	{i18n.N("Test PC & Recommend"), i18n.N("Benchmark encoders and save best profile to reforge.json"), actionAdvisor},
	{i18n.N("Stats"), i18n.N("Aggregate conversion statistics"), actionStats},
	{i18n.N("Recent runs"), i18n.N("Browse previous conversion runs"), actionRecent},
	{i18n.N("Originals"), i18n.N("Send originals that are already converted to the Recycle Bin"), actionOriginals},
	{i18n.N("Errors"), i18n.N("List failed conversions"), actionErrors},
	{i18n.N("Not beneficial"), i18n.N("Conversions where the output was larger"), actionNotBeneficial},
	{i18n.N("Formats"), i18n.N("Source-format breakdown"), actionFormats},
	{i18n.N("Space saved"), i18n.N("Total space saved (all time)"), actionSpaceSaved},
	{i18n.N("Dashboard"), i18n.N("Generate HTML dashboard and open in browser"), actionDashboard},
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

func (m launcherModel) Init() tea.Cmd { return nil }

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
	case msgAdvisorDone:
		if msg.err != nil {
			m.advisorReport = nil
			m.vp.SetContent(i18n.T("Benchmark failed:\n\n  %v\n", msg.err))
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
						m.advisorStatus = i18n.T("Error saving config: %v", serr)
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
			m.vp.SetContent(i18n.T("Error saving config: %v", err))
			m.state = launcherStateView
		}
		return m, nil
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
		msg := i18n.T("Database unavailable.\n\nThe database file could not be opened:\n  %s", defaultDBPath())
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
		err = RenderStats(ctx, &buf, m.store, "")
	case actionRecent:
		err = RenderRecent(ctx, &buf, m.store, 20)
	case actionErrors:
		err = RenderErrors(ctx, &buf, m.store, "", "")
	case actionNotBeneficial:
		err = RenderNotBeneficial(ctx, &buf, m.store, "")
	case actionFormats:
		err = RenderFormats(ctx, &buf, m.store, "")
	case actionSpaceSaved:
		err = RenderSpaceSaved(ctx, &buf, m.store, "total")
	case actionDashboard:
		outPath, derr := dashboard.Generate(ctx, m.store, "")
		if derr != nil {
			err = derr
			break
		}
		fmt.Fprint(&buf, i18n.T("Dashboard generated: %s\n\n", outPath))
		if oerr := openURL(outPath); oerr != nil {
			fmt.Fprint(&buf, i18n.T("Could not open browser: %v\n", oerr))
		} else {
			fmt.Fprintln(&buf, i18n.T("Opened in your default browser."))
		}
	}
	if err != nil {
		fmt.Fprint(&buf, i18n.T("Error: %v\n", err))
	}
	return buf.String()
}

// ── View ─────────────────────────────────────────────────────────────────────

var (
	launcherStyleBorder = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#4B5563"))

	launcherStyleTitle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#7C3AED")).
				Bold(true)

	launcherStyleHint = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#6B7280"))

	launcherStyleItem = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#E5E7EB"))

	launcherStyleItemSel = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#7C3AED")).
				Bold(true)

	launcherStyleItemHint = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#6B7280"))

	launcherStyleHeader = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#A78BFA")).
				Bold(true)
)

func (m launcherModel) View() string {
	w := m.width - 2
	if w < 50 {
		w = 50
	}

	var b strings.Builder
	b.WriteString(launcherStyleTitle.Render("Reforge") +
		launcherStyleHint.Render(" v"+AppVersion) +
		launcherStyleTitle.Render(i18n.T("  —  Main Menu")) + "\n\n")

	switch m.state {
	case launcherStateMenu:
		b.WriteString(m.viewMenu())
	case launcherStateView:
		b.WriteString(m.viewReport())
	}

	return launcherStyleBorder.Width(w).MaxHeight(m.height).Render(b.String()) + "\n"
}

func (m launcherModel) viewMenu() string {
	var b strings.Builder
	b.WriteString(launcherStyleHint.Render(i18n.T("  [↑/k] [↓/j] navigate   [Enter] select   [1-9] shortcut   [q/Esc] quit")) + "\n\n")
	for i, c := range launcherChoices {
		cursor := "  "
		labelStyle := launcherStyleItem
		if i == m.cursor {
			cursor = launcherStyleItemSel.Render("❯ ")
			labelStyle = launcherStyleItemSel
		}
		num := fmt.Sprintf("%d. ", i+1)
		line := cursor + launcherStyleHint.Render(num) + labelStyle.Render(i18n.T(c.label))
		if c.hint != "" {
			line += launcherStyleItemHint.Render("  — " + i18n.T(c.hint))
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (m launcherModel) viewReport() string {
	var b strings.Builder
	b.WriteString(launcherStyleHeader.Render("  "+m.viewTitle) + "\n")
	b.WriteString(launcherStyleHint.Render(i18n.T("  [↑/↓ / PgUp/PgDn] scroll   [Esc/q/Enter] back to menu   [Ctrl+C] quit")) + "\n\n")
	if m.viewReady {
		b.WriteString(m.vp.View())
	}
	return b.String()
}

// viewportSize returns the width/height available to the report viewport,
// leaving room for the border, title, and hint lines drawn around it.
func (m launcherModel) viewportSize() (int, int) {
	w := m.width - 6 // border + padding
	if w < 40 {
		w = 40
	}
	h := m.height - 8 // border + title + hint + spacing
	if h < 6 {
		h = 6
	}
	return w, h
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
	b.WriteString(i18n.T("\nRecommended profiles (press [1] or [2] to save to reforge.json):\n\n"))
	for i, rec := range rep.Recommendations {
		fmt.Fprintf(&b, "  [%d] %s\n      %s\n      %s\n\n", i+1, rec.Title, rec.Subtitle, rec.Summary)
	}
	if statusMsg != "" {
		b.WriteString(statusMsg + "\n\n")
		b.WriteString(i18n.T("Press [Enter], [Esc], or [q] to return to the main menu.\n"))
	}
	return b.String()
}
