package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/sirupsen/logrus"
	_ "modernc.org/sqlite"

	"github.com/ydakilux/reforge/internal/types"
)

var _ Store = (*SQLiteStore)(nil)

type SQLiteStore struct {
	db     *sql.DB
	logger *logrus.Logger
}

func NewSQLiteStore(dbPath string, logger *logrus.Logger) (*SQLiteStore, error) {
	dsn := dbPath + "?_pragma=journal_mode(wal)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	db.SetMaxOpenConns(1)

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, createTableSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := migrateSchema(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	return &SQLiteStore{db: db, logger: logger}, nil
}

func (s *SQLiteStore) GetRecord(ctx context.Context, driveRoot, fileHash string) (*types.Record, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT source_path, original_size, converted_size, output_path, note, error,
		       source_codec, target_codec, source_container, width, height, duration_secs,
		       converted_at, conversion_duration_secs,
		       effective_crf, vmaf_score, vmaf_min, quality_metric
		FROM conversions
		WHERE file_hash = ? AND drive_root = ?`,
		fileHash, driveRoot,
	)

	var (
		sourcePath      sql.NullString
		originalSize    int64
		convertedSize   sql.NullInt64
		outputPath      sql.NullString
		note            sql.NullString
		errField        sql.NullString
		sourceCodec     sql.NullString
		targetCodec     sql.NullString
		sourceContainer sql.NullString
		width           sql.NullInt64
		height          sql.NullInt64
		durationSecs    sql.NullFloat64
		convertedAt     sql.NullString
		convDurSecs     sql.NullFloat64
		effectiveCRF    sql.NullInt64
		vmafScore       sql.NullFloat64
		vmafMin         sql.NullFloat64
		qualityMetric   sql.NullString
	)

	if err := row.Scan(
		&sourcePath, &originalSize, &convertedSize, &outputPath, &note, &errField,
		&sourceCodec, &targetCodec, &sourceContainer, &width, &height, &durationSecs,
		&convertedAt, &convDurSecs,
		&effectiveCRF, &vmafScore, &vmafMin, &qualityMetric,
	); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("scan record: %w", err)
	}

	rec := &types.Record{
		OriginalSize:           originalSize,
		ConvertedSize:          convertedSize.Int64,
		Output:                 outputPath.String,
		Note:                   note.String,
		Error:                  errField.String,
		SourceCodec:            sourceCodec.String,
		TargetCodec:            targetCodec.String,
		SourceContainer:        sourceContainer.String,
		SourcePath:             sourcePath.String,
		Width:                  int(width.Int64),
		Height:                 int(height.Int64),
		DurationSecs:           durationSecs.Float64,
		ConvertedAt:            convertedAt.String,
		ConversionDurationSecs: convDurSecs.Float64,
		EffectiveCRF:           int(effectiveCRF.Int64),
		VMAFScore:              vmafScore.Float64,
		VMAFMin:                vmafMin.Float64,
		QualityMetric:          qualityMetric.String,
	}
	return rec, nil
}

func (s *SQLiteStore) UpdateRecord(ctx context.Context, driveRoot, fileHash string, rec types.Record) error {
	// An attempt that kept no output must not erase the record of an earlier
	// success: that would lose the link to the existing output file. The attempt
	// is still recorded in the run's own history (run_files) below.
	keepConversion := false
	if rec.Output == "" {
		if prev, err := s.GetRecord(ctx, driveRoot, fileHash); err == nil && prev != nil && prev.Output != "" {
			keepConversion = true
			if s.logger != nil && rec.Error != "" {
				s.logger.Warnf("Keeping existing successful record for %s (new attempt failed: %s)", prev.SourcePath, rec.Error)
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if !keepConversion {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR REPLACE INTO conversions
				(file_hash, drive_root, source_path, original_size, converted_size,
				 output_path, note, error, source_codec, target_codec, source_container,
				 width, height, duration_secs, converted_at, conversion_duration_secs,
				 effective_crf, vmaf_score, vmaf_min, quality_metric, run_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			fileHash, driveRoot, nullString(rec.SourcePath), rec.OriginalSize, nullInt64(rec.ConvertedSize),
			nullString(rec.Output), nullString(rec.Note), nullString(rec.Error),
			nullString(rec.SourceCodec), nullString(rec.TargetCodec), nullString(rec.SourceContainer),
			nullInt64(int64(rec.Width)), nullInt64(int64(rec.Height)), nullFloat64(rec.DurationSecs),
			nullString(rec.ConvertedAt), nullFloat64(rec.ConversionDurationSecs),
			nullInt64(int64(rec.EffectiveCRF)), nullFloat64(rec.VMAFScore), nullFloat64(rec.VMAFMin),
			nullString(rec.QualityMetric), nullInt64(rec.RunID),
		); err != nil {
			return fmt.Errorf("upsert record: %w", err)
		}
	}

	// A skipped file was recorded without a hash of its content. Now that it has
	// one, the old row would count it twice.
	if rec.SourcePath != "" && !IsSkipNote(rec.Note) {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM conversions
			WHERE source_path = ? AND drive_root = ? AND file_hash <> ?
			  AND note IN ('already_hevc', 'already_av1', 'dolby_vision')`, rec.SourcePath, driveRoot, fileHash); err != nil {
			return fmt.Errorf("replace skip record: %w", err)
		}
	}

	if rec.RunID != 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR REPLACE INTO run_files
				(run_id, file_hash, drive_root, source_path, output_path, original_size,
				 converted_size, note, error, source_codec, target_codec,
				 effective_crf, vmaf_score, vmaf_min, quality_metric, converted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.RunID, fileHash, driveRoot, nullString(rec.SourcePath), nullString(rec.Output),
			rec.OriginalSize, nullInt64(rec.ConvertedSize), nullString(rec.Note), nullString(rec.Error),
			nullString(rec.SourceCodec), nullString(rec.TargetCodec),
			nullInt64(int64(rec.EffectiveCRF)), nullFloat64(rec.VMAFScore), nullFloat64(rec.VMAFMin),
			nullString(rec.QualityMetric), nullString(rec.ConvertedAt),
		); err != nil {
			return fmt.Errorf("upsert run file: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit record: %w", err)
	}
	return nil
}

// WasTriedWithCodec reports whether an earlier run finished converting the file
// to targetCodec, whether the output was kept or discarded. Failed attempts do
// not count.
func (s *SQLiteStore) WasTriedWithCodec(ctx context.Context, driveRoot, fileHash, targetCodec string) (bool, error) {
	var tried bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM run_files
			WHERE file_hash = ? AND drive_root = ? AND target_codec = ? AND error IS NULL)`,
		fileHash, driveRoot, targetCodec,
	).Scan(&tried)
	if err != nil {
		return false, fmt.Errorf("query run files: %w", err)
	}
	return tried, nil
}

// WasRejectedWithCodec implements Store.
func (s *SQLiteStore) WasRejectedWithCodec(ctx context.Context, driveRoot, fileHash, targetCodec string) (bool, error) {
	var note sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT note FROM run_files
		WHERE file_hash = ? AND drive_root = ? AND target_codec = ? AND error IS NULL
		ORDER BY run_id DESC LIMIT 1`,
		fileHash, driveRoot, targetCodec,
	).Scan(&note)
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Errorf("query run files: %w", err)
	}
	return IsDiscardNote(note.String), nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullInt64(n int64) sql.NullInt64 {
	if n == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: n, Valid: true}
}

func nullFloat64(f float64) sql.NullFloat64 {
	if f == 0 {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: f, Valid: true}
}
