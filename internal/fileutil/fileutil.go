// Package fileutil provides shared file path helpers, string formatting
// utilities, and the BLAKE3-based file hashing used across the converter pipeline.
package fileutil

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/zeebo/blake3"

	"github.com/ydakilux/reforge/internal/i18n"
)

const HashChunkSize = 16 * 1024 * 1024 // 16 MB

// GetDriveRoot returns the volume root for filePath.
// On Windows this is the drive letter root (e.g. "D:\").
// On Linux/WSL it detects common mount-point patterns so that output
// directories land next to the source files rather than at "/":
//
//   - /mnt/d/Videos/...  -> /mnt/d/
//   - /media/user/USB/.. -> /media/user/USB/
//   - /home/user/...     -> /home/user/
//
// Falls back to "/" only when no deeper mount-style prefix is found.
func GetDriveRoot(filePath string) string {
	vol := filepath.VolumeName(filePath)
	if vol != "" {
		return NormalizeDriveRoot(vol + string(filepath.Separator))
	}

	if runtime.GOOS == "windows" {
		return "/"
	}

	clean := filepath.Clean(filePath)
	if !filepath.IsAbs(clean) {
		return "/"
	}
	parts := strings.Split(clean, "/")
	// parts[0] is "" for absolute paths (leading /)

	// WSL drive mounts: /mnt/c, /mnt/d, etc. (single-letter)
	if len(parts) >= 3 && parts[1] == "mnt" && len(parts[2]) == 1 {
		return "/" + parts[1] + "/" + parts[2] + "/"
	}

	// /media/<user>/<device> — removable media on Linux
	if len(parts) >= 4 && parts[1] == "media" {
		return "/" + parts[1] + "/" + parts[2] + "/" + parts[3] + "/"
	}

	// /home/<user>, /root, /tmp, /opt — use first two levels
	if len(parts) >= 3 {
		return "/" + parts[1] + "/" + parts[2] + "/"
	}

	return "/"
}

// NormalizeDriveRoot writes a Windows drive letter in upper case, because "d:\"
// and "D:\" are the same drive. Other roots stay as they are.
func NormalizeDriveRoot(root string) string {
	if len(root) >= 2 && root[1] == ':' {
		return strings.ToUpper(root[:1]) + root[1:]
	}
	return root
}

// GetParentFolderName returns the immediate parent folder name of filePath
// relative to driveRoot. Returns "ROOT" when the file sits directly on the drive.
func GetParentFolderName(filePath, driveRoot string) string {
	dir := NormalizeDriveRoot(filepath.Dir(filePath))
	cleanRoot := filepath.Clean(NormalizeDriveRoot(driveRoot))
	if filepath.Clean(dir) == cleanRoot {
		return "ROOT"
	}
	return filepath.Base(dir)
}

// SanitizeFolderName replaces Windows-invalid characters in each path segment
// with underscores while preserving path separators.
func SanitizeFolderName(name string) string {
	parts := strings.Split(name, string(filepath.Separator))
	invalid := []string{":", "*", "?", "\"", "<", ">", "|"}
	for i, part := range parts {
		result := part
		for _, char := range invalid {
			result = strings.ReplaceAll(result, char, "_")
		}
		parts[i] = result
	}
	return filepath.Join(parts...)
}

// GetFileHash returns a hex-encoded BLAKE3 hash for filePath.
// When partial is true, only the first 16 MB, middle 16 MB, last 16 MB, and
// the file size are hashed — fast and sufficient for large media files.
func GetFileHash(filePath string, partial bool) (string, error) {
	return GetFileHashProgress(filePath, partial, nil)
}

// GetFileHashProgress is GetFileHash for a caller that shows how much was read,
// out of what the hash needs, and that can stop it with an error.
func GetFileHashProgress(filePath string, partial bool, onRead func(read, total int64) error) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat: %w", err)
	}
	fileSize := info.Size()

	hasher := blake3.New()

	total := fileSize
	if partial {
		switch {
		case fileSize > HashChunkSize*2:
			total = HashChunkSize * 3
		case fileSize > HashChunkSize:
			total = HashChunkSize * 2
		}
	}
	counter := &readCounter{r: f, total: total, onRead: onRead}
	buf := make([]byte, 128*1024)
	if partial {
		// readChunk hashes up to HashChunkSize bytes starting at off. A short
		// read at EOF is expected (small files); any other error must abort,
		// otherwise a transient I/O failure would silently yield a different
		// hash for the same file and defeat the "already converted" cache.
		readChunk := func(off int64) error {
			counter.r = io.NewSectionReader(f, off, HashChunkSize)
			_, err := io.CopyBuffer(hasher, counter, buf)
			return err
		}

		if err := readChunk(0); err != nil {
			return "", fmt.Errorf("read start: %w", err)
		}
		if fileSize > HashChunkSize*2 {
			if err := readChunk(fileSize / 2); err != nil {
				return "", fmt.Errorf("read middle: %w", err)
			}
		}
		if fileSize > HashChunkSize {
			if err := readChunk(fileSize - HashChunkSize); err != nil {
				return "", fmt.Errorf("read end: %w", err)
			}
		}

		sizeBuf := make([]byte, 8)
		binary.LittleEndian.PutUint64(sizeBuf, uint64(fileSize))
		hasher.Write(sizeBuf)
	} else {
		if _, err := io.CopyBuffer(hasher, counter, buf); err != nil {
			return "", fmt.Errorf("copy: %w", err)
		}
	}

	return fmt.Sprintf("%x", hasher.Sum(nil)), nil
}

// readCounter reports how much was read from r.
type readCounter struct {
	r      io.Reader
	n      int64
	total  int64
	onRead func(read, total int64) error // may be nil
}

func (c *readCounter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.onRead != nil && err == nil {
		err = c.onRead(c.n, c.total)
	}
	return n, err
}

// PathKey stands for a file whose content is not read: it changes with the
// path, the size and the date.
func PathKey(filePath string, info os.FileInfo) string {
	sum := blake3.Sum256(fmt.Appendf(nil, "%s|%d|%d", filePath, info.Size(), info.ModTime().UnixNano()))
	return fmt.Sprintf("%x", sum)
}

// FormatBytes returns a human-readable size string (e.g. "1.5 MB").
func FormatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d %s", bytes, i18n.T("B"))
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{i18n.T("KB"), i18n.T("MB"), i18n.T("GB"), i18n.T("TB"), i18n.T("PB"), i18n.T("EB")}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), units[exp])
}

// FmtElapsed formats a duration as "Xh MMm SSs", "Mm SSs", or "Xs".
func FmtElapsed(d time.Duration) string {
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm %02ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// TruncateString shortens s to maxLen characters, appending "..." if truncated.
func TruncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
