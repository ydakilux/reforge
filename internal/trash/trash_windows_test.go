package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/ydakilux/reforge/internal/fileutil"
)

// inBin returns the files in the bin of the volume of path that hold content.
func inBin(t *testing.T, path, content string) []string {
	t.Helper()
	root, _, err := volumeOf(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "$Recycle.Bin", user.User.Sid.String()))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		p := filepath.Join(root, "$Recycle.Bin", user.User.Sid.String(), e.Name())
		if info, err := e.Info(); err != nil || info.Size() != int64(len(content)) {
			continue
		}
		if got, err := os.ReadFile(p); err == nil && string(got) == content {
			found = append(found, p)
		}
	}
	return found
}

func TestMoveToRecycleBin(t *testing.T) {
	src := filepath.Join(t.TempDir(), "reforge test é.mp4")
	content := fmt.Sprintf("made-up file of the Reforge tests, %d", time.Now().UnixNano())
	if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	free, _, err := Room(src)
	if errors.Is(err, ErrNoBin) {
		t.Skipf("no Recycle Bin here: %v", err)
	}
	t.Logf("room in the bin: %d bytes, %v", free, err)
	if err := Move(src); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file is still there: %v", err)
	}
	found := inBin(t, src, content)
	if len(found) != 1 {
		t.Fatalf("found %d copies in the bin, want 1", len(found))
	}
	// Take this test file out of the bin again: $R holds the data, $I the information.
	_ = os.Remove(found[0])
	_ = os.Remove(filepath.Join(filepath.Dir(found[0]), "$I"+filepath.Base(found[0])[2:]))
}

func TestFileInUseStays(t *testing.T) {
	src := filepath.Join(t.TempDir(), "busy.mp4")
	if err := os.WriteFile(src, []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	name, _ := windows.UTF16PtrFromString(src)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := Move(src); err == nil {
		t.Error("a file in use was moved")
	} else if !fileutil.IsInUse(err) {
		t.Errorf("not recognized as a file in use: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("the file is gone: %v", err)
	}
}

func TestNetworkPathHasNoBin(t *testing.T) {
	if _, _, err := Room(`\\localhost\C$\Windows\notepad.exe`); !errors.Is(err, ErrNoBin) {
		t.Errorf("network path: %v, want ErrNoBin", err)
	}
}

// Network folders have no bin, so Windows would delete the file for good. Even
// without the check in room, the sink must stop that.
func TestSinkStopsPermanentDeletion(t *testing.T) {
	src := filepath.Join(t.TempDir(), "network.mp4")
	if err := os.WriteFile(src, []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	vol := filepath.VolumeName(src)
	if len(vol) != 2 {
		t.Skip("the temporary folder is not on a drive letter")
	}
	unc := `\\localhost\` + vol[:1] + `$` + src[2:]
	if _, err := os.Stat(unc); err != nil {
		t.Skipf("no administrative share: %v", err)
	}
	if err := move(unc); !errors.Is(err, ErrNoBin) {
		t.Errorf("move = %v, want ErrNoBin", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("the file was deleted for good: %v", err)
	}
}
