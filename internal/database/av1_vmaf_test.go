package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/ydakilux/reforge/internal/types"
)

func TestLegacyMigrationAddsAV1AndVMAFColumnsAndBackfillsHEVC(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_pre_av1.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	// Create a pre-AV1 schema lacking target_codec, effective_crf, vmaf_score, vmaf_min, quality_metric, film_grain.
	_, err = rawDB.Exec(`
		CREATE TABLE conversions (
			file_hash TEXT NOT NULL,
			drive_root TEXT NOT NULL,
			source_path TEXT,
			original_size INTEGER NOT NULL,
			converted_size INTEGER,
			output_path TEXT,
			note TEXT,
			error TEXT,
			source_codec TEXT,
			source_container TEXT,
			width INTEGER,
			height INTEGER,
			duration_secs REAL,
			converted_at TIMESTAMP,
			conversion_duration_secs REAL,
			run_id INTEGER,
			PRIMARY KEY (file_hash, drive_root)
		);
		CREATE TABLE runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			started_at TIMESTAMP NOT NULL,
			ended_at TIMESTAMP,
			source_paths TEXT,
			output_drive TEXT,
			encoder TEXT,
			quality_preset TEXT,
			parallel_jobs INTEGER,
			file_count INTEGER NOT NULL DEFAULT 0,
			original_bytes INTEGER NOT NULL DEFAULT 0,
			converted_bytes INTEGER NOT NULL DEFAULT 0,
			error_count INTEGER NOT NULL DEFAULT 0,
			not_beneficial INTEGER NOT NULL DEFAULT 0,
			note TEXT
		);
		INSERT INTO runs (id, started_at, encoder, quality_preset, parallel_jobs)
		VALUES (1, '2026-05-01T10:00:00Z', 'hevc_nvenc', 'balanced', 2);
		INSERT INTO conversions (file_hash, drive_root, source_path, original_size, converted_size, output_path, source_codec, converted_at, run_id)
		VALUES ('legacy_h1', 'D:\', 'D:\Movies\old.mkv', 10000, 5000, 'D:\REFORGED\old.mkv', 'h264', '2026-05-01T10:05:00Z', 1);
	`)
	rawDB.Close()
	if err != nil {
		t.Fatalf("seed legacy schema: %v", err)
	}

	store, err := NewSQLiteStore(dbPath, newTestLogger())
	if err != nil {
		t.Fatalf("NewSQLiteStore migration failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	got, err := store.GetRecord(ctx, `D:\`, "legacy_h1")
	if err != nil || got == nil {
		t.Fatalf("GetRecord after migration: rec=%+v err=%v", got, err)
	}
	if got.TargetCodec != "hevc" {
		t.Errorf("backfilled TargetCodec = %q, want %q", got.TargetCodec, "hevc")
	}

	files, err := store.GetRunFiles(ctx, 1)
	if err != nil || len(files) != 1 {
		t.Fatalf("GetRunFiles(1): files=%+v err=%v", files, err)
	}
	if files[0].TargetCodec != "hevc" {
		t.Errorf("run_files backfilled TargetCodec = %q, want %q", files[0].TargetCodec, "hevc")
	}
}

func TestStatsAndRunsWithAV1DolbyVisionAndVMAF(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()

	run1, err := store.CreateRun(ctx, RunInfo{
		StartedAt:     "2026-11-28T01:00:00Z",
		Encoder:       "libsvtav1",
		QualityPreset: "auto_vmaf",
		FilmGrain:     6,
		ParallelJobs:  1,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	entries := []struct {
		hash string
		rec  types.Record
	}{
		{"av1_ok1", types.Record{
			OriginalSize: 100000, ConvertedSize: 40000, Output: `D:\REFORGED\a.mkv`,
			SourceCodec: "h264", TargetCodec: "av1", EffectiveCRF: 25,
			VMAFScore: 95.8, VMAFMin: 93.2, QualityMetric: "vmaf",
			ConvertedAt: "2026-11-28T01:10:00Z", RunID: run1,
		}},
		{"hevc_ok1", types.Record{
			OriginalSize: 80000, ConvertedSize: 45000, Output: `D:\REFORGED\b.mkv`,
			SourceCodec: "h264", TargetCodec: "hevc", EffectiveCRF: 24,
			VMAFScore: 94.2, VMAFMin: 92.6, QualityMetric: "vmaf",
			ConvertedAt: "2026-11-28T01:20:00Z", RunID: run1,
		}},
		{"skip_av1", types.Record{
			OriginalSize: 50000, ConvertedSize: 50000, Note: "already_av1",
			SourceCodec: "av01", ConvertedAt: "2026-11-28T01:25:00Z", RunID: run1,
		}},
		{"skip_dv", types.Record{
			OriginalSize: 90000, ConvertedSize: 90000, Note: "dolby_vision",
			SourceCodec: "dvh1", ConvertedAt: "2026-11-28T01:26:00Z", RunID: run1,
		}},
		{"low_vmaf", types.Record{
			OriginalSize: 60000, ConvertedSize: 20000, Note: "low_quality",
			SourceCodec: "h264", EffectiveCRF: 35, VMAFScore: 86.5, QualityMetric: "vmaf",
			ConvertedAt: "2026-11-28T01:30:00Z", RunID: run1,
		}},
	}
	for _, e := range entries {
		if err := store.UpdateRecord(ctx, `D:\`, e.hash, e.rec); err != nil {
			t.Fatalf("UpdateRecord(%s): %v", e.hash, err)
		}
	}

	st, err := store.GetStats(ctx, `D:\`)
	if err != nil {
		t.Fatalf("GetStats: %v", err)
	}
	if st.TotalFiles != 5 {
		t.Errorf("TotalFiles = %d, want 5", st.TotalFiles)
	}
	if st.SuccessCount != 2 {
		t.Errorf("SuccessCount = %d, want 2 (skips/discards must not inflate success)", st.SuccessCount)
	}
	if st.KeptAV1 != 1 || st.KeptHEVC != 1 {
		t.Errorf("KeptAV1=%d KeptHEVC=%d, want 1/1", st.KeptAV1, st.KeptHEVC)
	}
	if st.AlreadyAV1 != 1 || st.SkippedDolbyVision != 1 || st.LowQuality != 1 {
		t.Errorf("AlreadyAV1=%d DV=%d LowQuality=%d, want 1/1/1", st.AlreadyAV1, st.SkippedDolbyVision, st.LowQuality)
	}
	if st.VMAFCount != 2 {
		t.Errorf("VMAFCount = %d, want 2 (only kept conversions)", st.VMAFCount)
	}
	if st.AvgVMAF < 94.9 || st.AvgVMAF > 95.1 {
		t.Errorf("AvgVMAF = %.2f, want ~95.0", st.AvgVMAF)
	}
	if st.MinVMAF < 92.5 || st.MinVMAF > 92.7 {
		t.Errorf("MinVMAF = %.2f, want ~92.6", st.MinVMAF)
	}

	// Verify a skip-only run with already_av1 + dolby_vision reports IsSkipOnly() == true.
	run2, err := store.CreateRun(ctx, RunInfo{StartedAt: "2026-11-28T02:00:00Z", Encoder: "libsvtav1"})
	if err != nil {
		t.Fatalf("CreateRun 2: %v", err)
	}
	_ = store.UpdateRecord(ctx, `E:\`, "only_av1", types.Record{OriginalSize: 1000, ConvertedSize: 1000, Note: "already_av1", RunID: run2})
	_ = store.UpdateRecord(ctx, `E:\`, "only_dv", types.Record{OriginalSize: 2000, ConvertedSize: 2000, Note: "dolby_vision", RunID: run2})

	runs, err := store.GetRuns(ctx, 0)
	if err != nil || len(runs) != 2 {
		t.Fatalf("GetRuns: runs=%+v err=%v", runs, err)
	}
	// runs[0] is run2 (newest first)
	if !runs[0].IsSkipOnly() {
		t.Errorf("run2 should be IsSkipOnly() == true, got %+v", runs[0])
	}
	if runs[1].FilmGrain != 6 {
		t.Errorf("run1 FilmGrain = %d, want 6", runs[1].FilmGrain)
	}
	if runs[1].VMAFCount != 2 {
		t.Errorf("run1 VMAFCount = %d, want 2", runs[1].VMAFCount)
	}
}
