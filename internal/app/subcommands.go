package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"text/tabwriter"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/dashboard"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/outcome"
)

func defaultDBPath() string {
	exePath, err := os.Executable()
	if err != nil {
		return "conversions.db"
	}
	return filepath.Join(filepath.Dir(exePath), "conversions.db")
}

func subcommandLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

func openStore(dbPath string) (database.Store, func()) {
	store, err := database.NewSQLiteStore(dbPath, subcommandLogger())
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("Reforge cannot open its history (%s): %s.\nYour videos are not affected. Close any other Reforge, then start it again.\n", dbPath, fileutil.Reason(err)))
		os.Exit(1)
	}
	return store, func() { store.Close() }
}

// couldNot tells that reading or writing failed.
func couldNot(err error) string {
	return i18n.T("Reforge could not do this: %s. Your videos are not affected. Try again, and restart Reforge if it happens again.", fileutil.Reason(err))
}

func formatBytes(b int64) string { return fileutil.FormatBytes(b) }

// ── Renderers ────────────────────────────────────────────────────────────────
// Each Render* writes a human-readable report to w. They are reused both by
// the CLI subcommands and by the interactive launcher menu.

// RenderStats writes the aggregate statistics report.
func RenderStats(ctx context.Context, w io.Writer, store database.Store, drive string) error {
	st, err := store.GetStats(ctx, drive)
	if err != nil {
		return err
	}

	fmt.Fprintln(w, i18n.T("Conversion Statistics"))
	fmt.Fprintln(w, "─────────────────────────────────")
	fmt.Fprint(w, i18n.T("Total files:      %d\n", st.TotalFiles))
	if st.KeptAV1 > 0 || st.KeptHEVC > 0 {
		fmt.Fprint(w, i18n.T("  Successful:     %d  (HEVC: %d, AV1: %d)\n", st.SuccessCount, st.KeptHEVC, st.KeptAV1))
	} else {
		fmt.Fprint(w, i18n.T("  Successful:     %d\n", st.SuccessCount))
	}
	fmt.Fprint(w, i18n.T("  Errors:         %d\n", st.ErrorCount))
	fmt.Fprint(w, i18n.T("  Not beneficial: %d\n", st.NotBeneficial))
	if st.LowQuality > 0 {
		_, _ = fmt.Fprint(w, i18n.T("  Low quality:    %d\n", st.LowQuality))
	}
	fmt.Fprint(w, i18n.T("  Already HEVC:   %d\n", st.AlreadyHEVC))
	if st.AlreadyAV1 > 0 {
		fmt.Fprint(w, i18n.T("  Already AV1:    %d\n", st.AlreadyAV1))
	}
	if st.SkippedDolbyVision > 0 {
		fmt.Fprint(w, i18n.T("  Dolby Vision:   %d\n", st.SkippedDolbyVision))
	}
	fmt.Fprintln(w, "─────────────────────────────────")
	renderSizesByCodec(w, st)
	if st.VMAFCount > 0 {
		fmt.Fprint(w, i18n.T("Quality (VMAF):   avg %.1f  (min %.1f across %d file(s))\n", st.AvgVMAF, st.MinVMAF, st.VMAFCount))
	}
	return nil
}

// renderSizesByCodec writes a table with the size of the kept conversions before
// and after, for each codec and in total.
func renderSizesByCodec(w io.Writer, st *database.Stats) {
	// fmt pads by characters, so translated titles with accents stay aligned.
	const columns = "%-12s %8s %10s %10s   %s\n"
	row := func(name string, files int, before, after int64) {
		pct := 0.0
		if before > 0 {
			pct = float64(before-after) / float64(before) * 100
		}
		fmt.Fprintf(w, columns, name, strconv.Itoa(files), formatBytes(before), formatBytes(after),
			fmt.Sprintf("%s (%.1f%%)", formatBytes(before-after), pct))
	}
	fmt.Fprintf(w, columns, i18n.T("Converted to"), i18n.T("Files"), i18n.T("Before"), i18n.T("After"), i18n.T("Saved"))
	row("H265 (HEVC)", st.KeptHEVC, st.KeptHEVCOriginal, st.KeptHEVCConverted)
	row("AV1", st.KeptAV1, st.KeptAV1Original, st.KeptAV1Converted)
	row("Total", st.SuccessCount, st.KeptOriginal, st.KeptConverted)
}

// RenderErrors writes the list of failed conversions.
func RenderErrors(ctx context.Context, w io.Writer, store database.Store, drive, pathFilter string) error {
	records, err := store.GetErrors(ctx, drive, pathFilter)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(w, i18n.T("No errors found."))
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, i18n.T("Hash\tDrive\tSource Path\tSize\tError\tDate\n"))
	fmt.Fprintf(tw, "────\t─────\t───────────\t────\t─────\t────\n")
	for _, r := range records {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			r.FileHash, r.DriveRoot, r.SourcePath,
			formatBytes(r.OriginalSize), outcome.Label(r.Error), r.ConvertedAt)
	}
	return tw.Flush()
}

// RenderRecent writes the most recent conversion records, preceded by a header
// summarising the unique source/destination drive roots and aggregate space
// totals across the displayed records.
func RenderRecent(ctx context.Context, w io.Writer, store database.Store, limit int) error {
	records, err := store.GetRecent(ctx, "", limit)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(w, i18n.T("No data found."))
		return nil
	}

	// ── Header: aggregate sources, destinations, and space totals ──────────
	sourceRoots := make(map[string]bool)
	destRoots := make(map[string]bool)
	var (
		totalOriginal  int64
		totalConverted int64
		convertedCount int // records with a non-zero converted size (i.e. real conversions)
	)
	for _, r := range records {
		if r.SourcePath != "" {
			sourceRoots[fileutil.GetDriveRoot(r.SourcePath)] = true
		} else if r.DriveRoot != "" {
			sourceRoots[r.DriveRoot] = true
		}
		if r.OutputPath != "" {
			destRoots[fileutil.GetDriveRoot(r.OutputPath)] = true
			totalOriginal += r.OriginalSize
			totalConverted += r.ConvertedSize
			convertedCount++
		}
	}

	fmt.Fprint(w, i18n.T("Recent conversions (%d)\n", len(records)))
	fmt.Fprintln(w, "─────────────────────────────────────────────────────────────")

	writeRootList := func(label string, set map[string]bool) {
		if len(set) == 0 {
			return
		}
		roots := make([]string, 0, len(set))
		for r := range set {
			roots = append(roots, r)
		}
		sort.Strings(roots)
		if len(roots) == 1 {
			fmt.Fprintf(w, "%-14s %s\n", label+":", roots[0])
			return
		}
		fmt.Fprintf(w, "%s (%d):\n", label, len(roots))
		for _, r := range roots {
			fmt.Fprintf(w, "  • %s\n", r)
		}
	}
	writeRootList(i18n.T("Source drive"), sourceRoots)
	writeRootList(i18n.T("Destination"), destRoots)

	saved := totalOriginal - totalConverted
	savedPct := 0.0
	if totalOriginal > 0 {
		savedPct = float64(saved) / float64(totalOriginal) * 100
	}
	fmt.Fprintln(w, "")
	fmt.Fprint(w, i18n.T("Totals across %d record(s), %d with a converted output:\n", len(records), convertedCount))
	fmt.Fprint(w, i18n.T("  Original:    %s\n", formatBytes(totalOriginal)))
	fmt.Fprint(w, i18n.T("  Converted:   %s\n", formatBytes(totalConverted)))
	if totalOriginal > 0 {
		fmt.Fprint(w, i18n.T("  Space saved: %s  (%.1f%% reduction)\n", formatBytes(saved), savedPct))
	}
	fmt.Fprintln(w, "─────────────────────────────────────────────────────────────")
	fmt.Fprintln(w, "")

	// ── Table: per-record details ───────────────────────────────────────────
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, i18n.T("Drive\tSource Path\tOriginal\tConverted\tNote/Error\tCodec\tCRF\tQuality\tDate\n"))
	fmt.Fprintf(tw, "─────\t───────────\t────────\t─────────\t──────────\t─────\t───\t───────\t────\n")
	for _, r := range records {
		noteOrErr := outcome.Label(r.Note)
		if r.Error != "" {
			noteOrErr = outcome.Label(r.Error)
		}
		codecCol := r.SourceCodec
		if r.TargetCodec != "" {
			if codecCol != "" {
				codecCol = codecCol + "→" + r.TargetCodec
			} else {
				codecCol = r.TargetCodec
			}
		}
		crfCol := "—"
		if r.EffectiveCRF > 0 {
			crfCol = fmt.Sprintf("%d", r.EffectiveCRF)
		}
		qualCol := "—"
		if r.VMAFScore > 0 {
			if r.QualityMetric == "ssim" {
				qualCol = fmt.Sprintf("SSIM %.3f", r.VMAFScore)
			} else {
				qualCol = fmt.Sprintf("%.1f", r.VMAFScore)
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.DriveRoot, r.SourcePath,
			formatBytes(r.OriginalSize), formatBytes(r.ConvertedSize),
			noteOrErr, codecCol, crfCol, qualCol, r.ConvertedAt)
	}
	return tw.Flush()
}

// RenderNotBeneficial writes conversions where the output was larger.
func RenderNotBeneficial(ctx context.Context, w io.Writer, store database.Store, drive string) error {
	records, err := store.GetNotBeneficial(ctx, drive)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(w, i18n.T("No not-beneficial conversions found."))
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, i18n.T("Drive\tSource Path\tOriginal\tConverted\tIncrease %%\n"))
	fmt.Fprintf(tw, "─────\t───────────\t────────\t─────────\t──────────\n")
	for _, r := range records {
		increase := 0.0
		if r.OriginalSize > 0 {
			increase = float64(r.ConvertedSize-r.OriginalSize) / float64(r.OriginalSize) * 100
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.1f%%\n",
			r.DriveRoot, r.SourcePath,
			formatBytes(r.OriginalSize), formatBytes(r.ConvertedSize),
			increase)
	}
	return tw.Flush()
}

// RenderFormats writes the source-format breakdown.
func RenderFormats(ctx context.Context, w io.Writer, store database.Store, drive string) error {
	records, err := store.GetFormatBreakdown(ctx, drive)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(w, i18n.T("No data found."))
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, i18n.T("Codec\tContainer\tCount\tTotal Original\tTotal Converted\n"))
	fmt.Fprintf(tw, "─────\t─────────\t─────\t──────────────\t───────────────\n")
	for _, r := range records {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n",
			r.SourceCodec, r.SourceContainer, r.Count,
			formatBytes(r.TotalOriginal), formatBytes(r.TotalConverted))
	}
	return tw.Flush()
}

// periodLabels names the periods of the space-saved report.
var periodLabels = map[string]string{
	"week":  i18n.N("last 7 days"),
	"month": i18n.N("last 30 days"),
	"total": i18n.N("all time"),
}

// RenderSpaceSaved writes the space-saved report for the given period.
func RenderSpaceSaved(ctx context.Context, w io.Writer, store database.Store, period string) error {
	result, err := store.GetSpaceSaved(ctx, "", period)
	if err != nil {
		return err
	}
	fmt.Fprint(w, i18n.T("Space Saved (%s)\n", i18n.T(periodLabels[result.Period])))
	fmt.Fprintln(w, "─────────────────────────────────")
	fmt.Fprint(w, i18n.T("Files:      %d\n", result.FileCount))
	fmt.Fprint(w, i18n.T("Saved:      %s\n", formatBytes(result.BytesSaved)))
	return nil
}

// ── CLI subcommand wrappers ─────────────────────────────────────────────────
// Each Run* parses subcommand flags, opens the store, and delegates to the
// matching Render* function.

func RunStats(args []string) {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	drive := fs.String("drive", "", "Filter by drive root (e.g. D:\\)")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderStats(context.Background(), os.Stdout, store, fileutil.NormalizeDriveRoot(*drive)); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunErrors(args []string) {
	fs := flag.NewFlagSet("errors", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	drive := fs.String("drive", "", "Filter by drive root (e.g. D:\\)")
	pathFilter := fs.String("path", "", "Filter by source path (SQL LIKE pattern, e.g. %Movies%)")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderErrors(context.Background(), os.Stdout, store, fileutil.NormalizeDriveRoot(*drive), *pathFilter); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunRecent(args []string) {
	fs := flag.NewFlagSet("recent", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	limit := fs.Int("limit", 10, "Number of recent records to show")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderRecent(context.Background(), os.Stdout, store, *limit); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunNotBeneficial(args []string) {
	fs := flag.NewFlagSet("not-beneficial", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	drive := fs.String("drive", "", "Filter by drive root (e.g. D:\\)")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderNotBeneficial(context.Background(), os.Stdout, store, fileutil.NormalizeDriveRoot(*drive)); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunFormats(args []string) {
	fs := flag.NewFlagSet("formats", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	drive := fs.String("drive", "", "Filter by drive root (e.g. D:\\)")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderFormats(context.Background(), os.Stdout, store, fileutil.NormalizeDriveRoot(*drive)); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunSpaceSaved(args []string) {
	fs := flag.NewFlagSet("space-saved", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	period := fs.String("period", "total", "Time period: week, month, total")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	if err := RenderSpaceSaved(context.Background(), os.Stdout, store, *period); err != nil {
		fmt.Fprintln(os.Stderr, couldNot(err))
		os.Exit(1)
	}
}

func RunDashboard(args []string) {
	fs := flag.NewFlagSet("dashboard", flag.ExitOnError)
	dbPath := fs.String("db-path", defaultDBPath(), "Path to SQLite database")
	output := fs.String("output", "", "Output HTML file path (default: dashboard.html next to executable)")
	noBrowser := fs.Bool("no-browser", false, "Don't open the dashboard in a browser")
	fs.Parse(args)

	store, cleanup := openStore(*dbPath)
	defer cleanup()

	outPath, err := dashboard.Generate(context.Background(), store, *output)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.T("The page could not be made: %s.\n", fileutil.Reason(err)))
		os.Exit(1)
	}

	fmt.Print(i18n.T("Dashboard generated: %s\n", outPath))

	if !*noBrowser {
		if err := openURL(outPath); err != nil {
			fmt.Fprint(os.Stderr, i18n.T("The browser did not open: %s. Open the file above yourself.\n", fileutil.Reason(err)))
		}
	}
}
