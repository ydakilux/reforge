package webui

import "testing"

// Files that need no conversion leave the progress: a re-run starts near 0%.
func TestSkippedFilesLeaveProgress(t *testing.T) {
	h := NewHub("test", "serve")
	h.BeginRun(RunMeta{}, nil)
	h.OnConversionStats(100, 1000)
	for range 90 {
		h.OnFileSkipped(10)
	}
	h.OnFileFinished(10)
	s := h.Snapshot()
	if s.DoneFiles != 1 || s.TotalFiles != 10 || s.DoneBytes != 10 || s.TotalBytes != 100 {
		t.Errorf("progress = %d/%d files, %d/%d bytes, want 1/10 and 10/100",
			s.DoneFiles, s.TotalFiles, s.DoneBytes, s.TotalBytes)
	}
}
