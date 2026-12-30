package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ydakilux/reforge/internal/database"
)

type DashboardData struct {
	GeneratedAt     string                         `json:"generatedAt"`
	Stats           *database.Stats                `json:"stats"`
	DriveRoots      []string                       `json:"driveRoots"`
	Errors          []database.ErrorRecord         `json:"errors"`
	Recent          []database.RecentRecord        `json:"recent"`
	NotBeneficial   []database.NotBeneficialRecord `json:"notBeneficial"`
	Formats         []database.FormatStat          `json:"formats"`
	SpaceSaved      *database.SpaceSavedResult     `json:"spaceSaved"`
	SpaceSavedWeek  *database.SpaceSavedResult     `json:"spaceSavedWeek"`
	SpaceSavedMonth *database.SpaceSavedResult     `json:"spaceSavedMonth"`
	Timeline        []database.TimelinePoint       `json:"timeline"`
}

// CollectData gathers the metrics of the dashboard page and of its JSON API.
// driveRoot limits them to one drive, "" means all. The list of drives and the
// timeline, which names the drive of each point, always hold all drives.
func CollectData(ctx context.Context, store database.Store, driveRoot string) (*DashboardData, error) {
	data := &DashboardData{
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
	}

	var err error

	data.DriveRoots, err = store.GetDriveRoots(ctx)
	if err != nil {
		return nil, fmt.Errorf("get drive roots: %w", err)
	}

	data.Stats, err = store.GetStats(ctx, driveRoot)
	if err != nil {
		return nil, fmt.Errorf("get stats: %w", err)
	}

	data.Errors, err = store.GetErrors(ctx, driveRoot, "")
	if err != nil {
		return nil, fmt.Errorf("get errors: %w", err)
	}

	data.Recent, err = store.GetRecent(ctx, driveRoot, 100)
	if err != nil {
		return nil, fmt.Errorf("get recent: %w", err)
	}

	data.NotBeneficial, err = store.GetNotBeneficial(ctx, driveRoot)
	if err != nil {
		return nil, fmt.Errorf("get not beneficial: %w", err)
	}

	data.Formats, err = store.GetFormatBreakdown(ctx, driveRoot)
	if err != nil {
		return nil, fmt.Errorf("get formats: %w", err)
	}

	data.SpaceSaved, err = store.GetSpaceSaved(ctx, driveRoot, "total")
	if err != nil {
		return nil, fmt.Errorf("get space saved total: %w", err)
	}

	data.SpaceSavedWeek, err = store.GetSpaceSaved(ctx, driveRoot, "week")
	if err != nil {
		return nil, fmt.Errorf("get space saved week: %w", err)
	}

	data.SpaceSavedMonth, err = store.GetSpaceSaved(ctx, driveRoot, "month")
	if err != nil {
		return nil, fmt.Errorf("get space saved month: %w", err)
	}

	data.Timeline, err = store.GetConversionTimeline(ctx)
	if err != nil {
		return nil, fmt.Errorf("get timeline: %w", err)
	}

	return data, nil
}

func Generate(ctx context.Context, store database.Store, outputPath string) (string, error) {
	data, err := CollectData(ctx, store, "")
	if err != nil {
		return "", fmt.Errorf("collect dashboard data: %w", err)
	}

	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("marshal dashboard data: %w", err)
	}

	html := renderHTML(string(jsonBytes))

	if outputPath == "" {
		exePath, err := os.Executable()
		if err != nil {
			outputPath = "dashboard.html"
		} else {
			outputPath = filepath.Join(filepath.Dir(exePath), "dashboard.html")
		}
	}

	tmpPath := outputPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(html), 0644); err != nil {
		return "", fmt.Errorf("write dashboard: %w", err)
	}
	if err := os.Rename(tmpPath, outputPath); err != nil {
		os.Remove(tmpPath)
		return "", fmt.Errorf("rename dashboard: %w", err)
	}

	return outputPath, nil
}
