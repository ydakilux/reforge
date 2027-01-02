package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// SourceFile is an original video as it was when it was converted.
type SourceFile struct {
	Path string
	Size int64
}

// GetKeptHEVC implements Store.
func (s *SQLiteStore) GetKeptHEVC(ctx context.Context) ([]SourceFile, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source_path, original_size FROM conversions AS c
		WHERE (note = 'already_hevc' OR `+keptHEVCCond+` AND output_path IS NOT NULL) AND source_path IS NOT NULL
		  AND source_path NOT IN (SELECT output_path FROM conversions WHERE output_path IS NOT NULL)
		  AND NOT EXISTS (
			SELECT 1 FROM run_files AS r
			WHERE r.file_hash = c.file_hash AND r.drive_root = c.drive_root AND r.target_codec = 'av1' AND r.error IS NULL)`)
	if err != nil {
		return nil, fmt.Errorf("get HEVC conversions: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var out []SourceFile
	for rows.Next() {
		var path sql.NullString
		var f SourceFile
		if err := rows.Scan(&path, &f.Size); err != nil {
			return nil, fmt.Errorf("scan HEVC conversion: %w", err)
		}
		f.Path = path.String
		out = append(out, f)
	}
	return out, rows.Err()
}

// CountKeptHEVC counts the files of GetKeptHEVC that are in paths and still
// there, unchanged as far as their size tells.
func CountKeptHEVC(ctx context.Context, store Store, paths []string) (int, error) {
	files, err := store.GetKeptHEVC(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range files {
		if !inAny(f.Path, paths) {
			continue
		}
		if info, err := os.Stat(f.Path); err == nil && info.Size() == f.Size {
			n++
		}
	}
	return n, nil
}

// inAny reports whether path is one of dirs or is below one of them.
func inAny(path string, dirs []string) bool {
	fold := func(p string) string {
		p = filepath.Clean(p)
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		return p
	}
	path = fold(path)
	for _, d := range dirs {
		d = fold(d)
		if path == d || strings.HasPrefix(path, strings.TrimSuffix(d, string(filepath.Separator))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
