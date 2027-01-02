package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ydakilux/reforge/internal/fileutil"
)

// KnownHash implements Store.
func (s *SQLiteStore) KnownHash(ctx context.Context, path string, partial bool, stamp fileutil.Stamp) (string, error) {
	var hash string
	err := s.db.QueryRowContext(ctx, `
		SELECT file_hash FROM file_hashes
		WHERE path = ? AND partial = ? AND size = ? AND mod_time = ? AND change_time = ?`,
		path, partial, stamp.Size, stamp.ModTime, stamp.ChangeTime,
	).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query file hash: %w", err)
	}
	return hash, nil
}

// RecordedHash implements Store.
func (s *SQLiteStore) RecordedHash(ctx context.Context, path string, size int64) (string, error) {
	var hash string
	err := s.db.QueryRowContext(ctx, `
		SELECT file_hash FROM conversions
		WHERE source_path = ? AND original_size = ?
		ORDER BY output_path IS NULL LIMIT 1`, path, size).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query recorded file: %w", err)
	}
	return hash, nil
}

// SaveHash implements Store.
func (s *SQLiteStore) SaveHash(ctx context.Context, path string, partial bool, stamp fileutil.Stamp, fileHash string) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO file_hashes (path, partial, size, mod_time, change_time, file_hash)
		VALUES (?, ?, ?, ?, ?, ?)`,
		path, partial, stamp.Size, stamp.ModTime, stamp.ChangeTime, fileHash,
	); err != nil {
		return fmt.Errorf("save file hash: %w", err)
	}
	return nil
}
