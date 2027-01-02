package originals

import (
	"errors"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/trash"
)

const gb = 1 << 30

func TestBinWarning(t *testing.T) {
	for name, tc := range map[string]struct {
		bin  Bin
		need int64
		want []string
	}{
		"fits":       {Bin{"C:\\", true, 10 * gb, 20 * gb}, 7 * gb, nil},
		"unlimited":  {Bin{"/", true, trash.Unlimited, trash.Unlimited}, 7 * gb, nil},
		"to empty":   {Bin{"C:\\", true, 1 * gb, 20 * gb}, 7 * gb, []string{"7.0 GB", "1.0 GB left", "Empty the Recycle Bin"}},
		"to enlarge": {Bin{"C:\\", true, 1 * gb, 5 * gb}, 7 * gb, []string{"holds only 5.0 GB", "at least 12000 MB"}},
		"none":       {Bin{"E:\\", false, 0, 0}, 7 * gb, []string{"no Recycle Bin"}},
	} {
		got := BinWarning(tc.bin, tc.need)
		if (got == "") != (tc.want == nil) {
			t.Errorf("%s: %q", name, got)
		}
		for _, part := range tc.want {
			if !strings.Contains(got, part) {
				t.Errorf("%s: %q lacks %q", name, got, part)
			}
		}
	}
}

func TestRefusalGivesSizes(t *testing.T) {
	f := newFixture(t)
	rec := f.video(".mp4")
	f.room = func(string) (int64, int64, error) { return rec.OriginalSize - 1, rec.OriginalSize * 2, nil }
	res := f.replace()
	if res.Reason != ReasonBinFull || !strings.Contains(res.Text, "nothing was moved") || !strings.Contains(res.Text, "Empty the Recycle Bin") {
		t.Errorf("%s: %q", res.Reason, res.Text)
	}
}

// "Everything was put back" must not be said when it is not true.
func TestTextWhenPuttingBackFails(t *testing.T) {
	for want, moveErr := range map[string]error{ReasonStuck: errors.New("refused"), ReasonDeleted: trash.ErrDeleted} {
		f := newFixture(t)
		f.video(".mp4")
		rename, calls := f.rename, 0
		f.rename = func(from, to string) error {
			if calls++; calls > 1 && moveErr != nil && strings.Contains(to, outputDirName) {
				return errors.New("still refused")
			}
			return rename(from, to)
		}
		f.move = func(string) error { return moveErr }
		if res := f.replace(); res.Reason != want || strings.Contains(res.Text, "Everything was put back") {
			t.Errorf("%v: %s, %q", moveErr, res.Reason, res.Text)
		}
	}
}
