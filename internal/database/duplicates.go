package database

import (
	"context"
	"fmt"
	"time"
)

// Duplicate is a file with the same content, as far as its hash tells, as
// another one on the same drive.
type Duplicate struct {
	Path      string
	SameAs    string
	FileHash  string
	DriveRoot string
	Size      int64
	RunID     int64
	FoundAt   string
}

// SaveDuplicate implements Store.
func (s *SQLiteStore) SaveDuplicate(ctx context.Context, d Duplicate) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO duplicates (path, same_as, file_hash, drive_root, size, run_id, found_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.Path, d.SameAs, d.FileHash, d.DriveRoot, d.Size, d.RunID, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		return fmt.Errorf("save duplicate: %w", err)
	}
	return nil
}

// GetDuplicates implements Store.
func (s *SQLiteStore) GetDuplicates(ctx context.Context) ([]Duplicate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT path, same_as, file_hash, drive_root, size, run_id, found_at
		FROM duplicates ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("query duplicates: %w", err)
	}
	defer rows.Close()
	var out []Duplicate
	for rows.Next() {
		var d Duplicate
		if err := rows.Scan(&d.Path, &d.SameAs, &d.FileHash, &d.DriveRoot, &d.Size, &d.RunID, &d.FoundAt); err != nil {
			return nil, fmt.Errorf("read duplicate: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read duplicates: %w", err)
	}
	return out, nil
}
