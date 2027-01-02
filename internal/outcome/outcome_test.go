package outcome

import (
	"strings"
	"testing"
)

func TestEveryFailureIsExplained(t *testing.T) {
	for result, label := range map[string]string{
		"move_failed": "New file could not be saved",
		"corrupt_stream: error while decoding MB 3 (rc_1)":   "Damaged video",
		"incomplete: 3.0s of 9.0s encoded":                   "Part of the video is missing",
		"D:\\a.mkv: No space left on device (rc_1)":          "Drive full",
		"[hevc @ 0x1] Something that nobody has seen (rc_1)": "Conversion failed",
		"rc_1": "Conversion failed",
	} {
		if got := Label(result); got != label {
			t.Errorf("Label(%q) = %q, want %q", result, got, label)
		}
		help := Help(result)
		if !strings.Contains(help, "original has not changed") {
			t.Errorf("Help(%q) does not say that the original is safe: %q", result, help)
		}
		if result != "move_failed" && !strings.Contains(help, "Technical detail") {
			t.Errorf("Help(%q) lost the detail: %q", result, help)
		}
	}
	if Label("") != "" || Help("") != "" || Help("legacy") != "" {
		t.Error("a converted video needs no explanation")
	}
}
