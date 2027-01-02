package database

import (
	"context"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/types"
)

// Stats holds aggregate conversion statistics.
type Stats struct {
	TotalFiles         int
	TotalOriginal      int64
	TotalConverted     int64
	KeptOriginal       int64
	KeptConverted      int64
	ErrorCount         int
	NotBeneficial      int
	LowQuality         int
	AlreadyHEVC        int
	AlreadyAV1         int
	SkippedDolbyVision int
	SuccessCount       int
	KeptHEVC           int
	KeptAV1            int
	KeptHEVCOriginal   int64
	KeptHEVCConverted  int64
	KeptAV1Original    int64
	KeptAV1Converted   int64
	AvgVMAF            float64
	MinVMAF            float64
	VMAFCount          int
}

// ErrorRecord represents a failed conversion.
type ErrorRecord struct {
	FileHash     string
	DriveRoot    string
	SourcePath   string
	OriginalSize int64
	Error        string
	ConvertedAt  string
}

// NotBeneficialRecord represents a conversion where the output was larger.
type NotBeneficialRecord struct {
	FileHash      string
	DriveRoot     string
	SourcePath    string
	OriginalSize  int64
	ConvertedSize int64
}

// RecentRecord represents a recent conversion with full details.
type RecentRecord struct {
	FileHash      string
	DriveRoot     string
	SourcePath    string
	OriginalSize  int64
	ConvertedSize int64
	OutputPath    string
	Note          string
	Error         string
	SourceCodec   string
	TargetCodec   string
	EffectiveCRF  int
	VMAFScore     float64
	VMAFMin       float64
	QualityMetric string
	ConvertedAt   string
	RunID         int64 // 0 when the run is not known
}

// FormatStat represents conversion stats for a source format.
type FormatStat struct {
	SourceCodec     string
	SourceContainer string
	Count           int
	TotalOriginal   int64
	TotalConverted  int64
}

// SpaceSavedResult holds space saved aggregation.
type SpaceSavedResult struct {
	Period     string
	FileCount  int
	BytesSaved int64
}

// TimelinePoint represents a single day's conversion statistics.
type TimelinePoint struct {
	Date           string
	Count          int
	TotalOriginal  int64
	TotalConverted int64
	BytesSaved     int64
	DriveRoot      string
}

// RunInfo is the parameters used to create a new run row.
type RunInfo struct {
	StartedAt     string   // RFC3339 UTC
	SourcePaths   []string // user-supplied input paths
	OutputDrive   string   // "" means same-drive
	Encoder       string
	QualityPreset string
	FilmGrain     int
	ParallelJobs  int
	Note          string // optional tag (e.g. "legacy")
}

// RunStats is the running counters updated when a run completes.
type RunStats struct {
	EndedAt        string // RFC3339 UTC
	FileCount      int
	OriginalBytes  int64
	ConvertedBytes int64
	ErrorCount     int
	NotBeneficial  int
}

// RunSummary is a row in the runs list shown to the user.
type RunSummary struct {
	ID             int64
	StartedAt      string
	EndedAt        string
	SourcePaths    []string
	OutputDrive    string
	Encoder        string
	QualityPreset  string
	FilmGrain      int
	ParallelJobs   int
	FileCount      int
	OriginalBytes  int64
	ConvertedBytes int64
	ErrorCount     int
	NotBeneficial  int
	Note           string

	// Per-run breakdown computed from run_files.
	SkippedAlreadyHEVC int
	SkippedAlreadyAV1  int
	SkippedDolbyVision int
	LowQualityFiles    int
	ConvertedKept      int
	NotBeneficialFiles int
	ErroredFiles       int
	AttachedTotal      int
	AvgVMAF            float64
	VMAFCount          int
}

// TotalPrescanSkipped returns the sum of files skipped before encoding
// (already HEVC, already AV1, or Dolby Vision protected).
func (r RunSummary) TotalPrescanSkipped() int {
	return r.SkippedAlreadyHEVC + r.SkippedAlreadyAV1 + r.SkippedDolbyVision
}

// IsSkipOnly reports whether the run did no real conversion work — every
// attached row was a prescan skip (already HEVC, already AV1, or Dolby Vision).
func (r RunSummary) IsSkipOnly() bool {
	if r.AttachedTotal == 0 {
		return false
	}
	return r.TotalPrescanSkipped() == r.AttachedTotal
}

// RunFileRecord is one conversion record listed under a run.
type RunFileRecord struct {
	FileHash      string
	DriveRoot     string
	SourcePath    string
	OutputPath    string
	OriginalSize  int64
	ConvertedSize int64
	Note          string
	Error         string
	SourceCodec   string
	TargetCodec   string
	EffectiveCRF  int
	VMAFScore     float64
	VMAFMin       float64
	QualityMetric string
	ConvertedAt   string
}

// ConcurrencySample records active vs configured parallel workers at a point in time.
type ConcurrencySample struct {
	Timestamp     string `json:"ts"`
	ActiveWorkers int    `json:"activeWorkers"`
	MaxWorkers    int    `json:"maxWorkers"`
	ActivityState string `json:"activityState"` // "full", "eco_throttled", "auto_paused", "manual_paused"
}

// IsSkipNote reports whether note identifies a prescan skip rather than a conversion.
func IsSkipNote(note string) bool {
	return note == "already_hevc" || note == "already_av1" || note == "dolby_vision"
}

// IsDiscardNote reports whether note identifies a discarded conversion attempt.
func IsDiscardNote(note string) bool {
	return note == "not_beneficial" || note == "low_quality"
}

// Store defines the interface for conversion record storage.
type Store interface {
	GetRecord(ctx context.Context, driveRoot, fileHash string) (*types.Record, error)
	UpdateRecord(ctx context.Context, driveRoot, fileHash string, rec types.Record) error
	WasTriedWithCodec(ctx context.Context, driveRoot, fileHash, targetCodec string) (bool, error)
	// WasRejectedWithCodec reports whether the latest attempt with targetCodec
	// that did not fail was discarded.
	WasRejectedWithCodec(ctx context.Context, driveRoot, fileHash, targetCodec string) (bool, error)
	// KnownHash returns the hash saved for path, or "" when the file is new or
	// its stamp differs. partial tells partial hashes from full ones.
	KnownHash(ctx context.Context, path string, partial bool, stamp fileutil.Stamp) (string, error)
	// RecordedHash returns the hash under which the history has the file at path
	// with this size, or "". It finds the record without reading the file.
	RecordedHash(ctx context.Context, path string, size int64) (string, error)
	SaveHash(ctx context.Context, path string, partial bool, stamp fileutil.Stamp, fileHash string) error
	// MoveOutput records that the converted copy of a file was moved.
	MoveOutput(ctx context.Context, driveRoot, fileHash, from, to string) error

	// AddOwnOutput records the hash of a converted file that is now among the
	// videos of the user, and IsOwnOutput looks for it.
	AddOwnOutput(ctx context.Context, fileHash string) error
	IsOwnOutput(ctx context.Context, fileHash string) (bool, error)

	// SaveDuplicate remembers that two files have the same content. FoundAt is
	// set to now.
	SaveDuplicate(ctx context.Context, d Duplicate) error
	GetDuplicates(ctx context.Context) ([]Duplicate, error)

	// GetKeptHEVC lists the originals that are HEVC or whose kept copy is, and
	// that were never tried with AV1: a run to AV1 converts them. It leaves out
	// copies that took the place of their original.
	GetKeptHEVC(ctx context.Context) ([]SourceFile, error)

	Close() error
	GetStats(ctx context.Context, driveRoot string) (*Stats, error)
	GetErrors(ctx context.Context, driveRoot, pathFilter string) ([]ErrorRecord, error)
	GetNotBeneficial(ctx context.Context, driveRoot string) ([]NotBeneficialRecord, error)
	GetRecent(ctx context.Context, driveRoot string, limit int) ([]RecentRecord, error)
	GetFormatBreakdown(ctx context.Context, driveRoot string) ([]FormatStat, error)
	GetSpaceSaved(ctx context.Context, driveRoot, period string) (*SpaceSavedResult, error)
	GetConversionTimeline(ctx context.Context) ([]TimelinePoint, error)
	GetDriveRoots(ctx context.Context) ([]string, error)
	CreateRun(ctx context.Context, info RunInfo) (int64, error)
	FinalizeRun(ctx context.Context, runID int64, stats RunStats) error
	GetRuns(ctx context.Context, limit int) ([]RunSummary, error)
	GetRunFiles(ctx context.Context, runID int64) ([]RunFileRecord, error)
	RecordConcurrencySample(ctx context.Context, runID int64, sample ConcurrencySample) error
	GetRunConcurrency(ctx context.Context, runID int64) ([]ConcurrencySample, error)
}
