package webui

import (
	"fmt"
	"testing"
)

func TestFilesNotConvertedByReason(t *testing.T) {
	h := NewHub("test", "serve")
	h.SetFileQueue(make([]QueueFileItem, 7))
	h.UpdateFileStatus(1, "skipped", "cached", 0)
	h.UpdateFileStatus(2, "skipped", "dolby_vision", 0)
	h.UpdateFileStatus(3, "skipped", "cached", 0)
	for num, result := range map[int][2]string{
		4: {"error", "code 1: no space left on device"},
		5: {"discard", "low_quality"},
		6: {"error", ""}, // stopped
		7: {"kept", ""},
	} {
		h.UpdateFileStatus(num, "ready", "AVC", 0)
		h.OnJobStart(uint64(num), "", num, 7, 0, 0)
		h.OnJobComplete(uint64(num), result[1], "", result[0])
	}
	got := ""
	for _, g := range h.NotConverted() {
		got += fmt.Sprintf("%s %s %d; ", g.Status, g.Label, len(g.Files))
	}
	if want := "error Drive full 1; discard Quality too low 1; skipped Already converted 2; skipped Dolby Vision 1; "; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if n := h.Snapshot().NotConverted; n["skipped"] != 3 || n["discard"] != 1 || n["error"] != 1 {
		t.Errorf("counts %v", n)
	}
}
