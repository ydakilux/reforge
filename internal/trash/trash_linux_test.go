package trash

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMoveToHomeTrash(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "share"))
	files := filepath.Join(dir, "share", "Trash", "files")

	// Two files with the same name must both survive.
	for i, folder := range []string{"a", "b"} {
		src := filepath.Join(dir, folder, "été 100%.mp4")
		write(t, src, folder)
		if err := Move(src); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Errorf("%s is still there", src)
		}
		name := []string{"été 100%.mp4", "été 100%.2.mp4"}[i]
		if got, err := os.ReadFile(filepath.Join(files, name)); err != nil || string(got) != folder {
			t.Errorf("%s = %q, %v", name, got, err)
		}
		info, err := os.ReadFile(filepath.Join(files, "..", "info", name+".trashinfo"))
		if err != nil || !strings.Contains(string(info), "/"+folder+"/%C3%A9t%C3%A9%20100%25.mp4\n") {
			t.Errorf("information file = %q, %v", info, err)
		}
	}
}

func TestMoveOnAnotherDrive(t *testing.T) {
	other, err := os.MkdirTemp("/dev/shm", "reforge")
	if err != nil {
		t.Skip("no second file system")
	}
	defer os.RemoveAll(other)
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	src := filepath.Join(other, "movie.mp4")
	write(t, src, "x")
	d1, _ := deviceOf(home)
	d2, _ := deviceOf(src)
	if d1 == d2 {
		t.Skip("no second file system")
	}
	if err := Move(src); err != nil {
		t.Fatal(err)
	}
	trash := filepath.Join("/dev/shm", ".Trash-"+strconv.Itoa(os.Getuid()))
	moved := filepath.Join(trash, "files", "movie.mp4")
	defer func() {
		os.Remove(moved)
		os.Remove(filepath.Join(trash, "info", "movie.mp4.trashinfo"))
		for _, d := range []string{"files", "info", ""} {
			os.Remove(filepath.Join(trash, d)) // only when empty
		}
	}()
	if _, err := os.Stat(moved); err != nil {
		t.Errorf("the file is not in the trash of its drive: %v", err)
	}
}
