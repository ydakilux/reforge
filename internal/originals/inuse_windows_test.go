package originals

import (
	"maps"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/ydakilux/reforge/internal/trash"
)

// A program can allow others to read its file (a player) or not.
func TestOpenVideoStaysInPlace(t *testing.T) {
	for _, ext := range []string{".avi", ".mp4"} {
		for _, share := range []uint32{0, windows.FILE_SHARE_READ} {
			f := newFixture(t)
			rec := f.video(ext)
			if _, _, err := trash.Room(rec.SourcePath); err != nil {
				t.Skip(err)
			}
			f.move = trash.Move // refuses the open file
			before := f.files()
			name, _ := windows.UTF16PtrFromString(rec.SourcePath)
			h, err := windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			res := f.replace()
			_ = windows.CloseHandle(h)
			if res.Reason != ReasonInUse || !maps.Equal(f.files(), before) {
				t.Errorf("%s, share %d: %+v, files %v", ext, share, res, f.files())
			}
		}
	}
}
