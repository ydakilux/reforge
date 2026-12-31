package database

import (
	"context"
	"fmt"
)

// MoveOutput implements Store.
func (s *SQLiteStore) MoveOutput(ctx context.Context, driveRoot, fileHash, from, to string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck
	for _, table := range []string{"conversions", "run_files"} {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET output_path = ?
			WHERE file_hash = ? AND drive_root = ? AND output_path = ?`, to, fileHash, driveRoot, from); err != nil {
			return fmt.Errorf("move output in %s: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// AddOwnOutput implements Store.
func (s *SQLiteStore) AddOwnOutput(ctx context.Context, fileHash string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO own_outputs (file_hash) VALUES (?)`, fileHash); err != nil {
		return fmt.Errorf("save own output: %w", err)
	}
	return nil
}

// IsOwnOutput implements Store.
func (s *SQLiteStore) IsOwnOutput(ctx context.Context, fileHash string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM own_outputs WHERE file_hash = ?)`, fileHash).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("query own outputs: %w", err)
	}
	return found, nil
}
