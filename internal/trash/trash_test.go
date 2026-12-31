package trash

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMoveRefusesWhatIsNotAFile(t *testing.T) {
	dir := t.TempDir()
	if err := Move(dir); err == nil {
		t.Error("a folder was accepted")
	}
	if err := Move(filepath.Join(dir, "missing.mp4")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("the folder is gone: %v", err)
	}
}
