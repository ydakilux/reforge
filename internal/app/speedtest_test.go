package app

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/types"
)

func TestSuitsSpeedTest(t *testing.T) {
	good := types.VideoInfo{Format: "h264", Width: 1920, Height: 1080, PixelFormat: "yuv420p"}
	enc := encoder.NewNvencEncoder()
	for name, c := range map[string]struct {
		change func(*types.VideoInfo)
		want   bool
	}{
		"1080p H.264":  {func(*types.VideoInfo) {}, true},
		"cinema HEVC":  {func(v *types.VideoInfo) { v.Format, v.Height, v.PixelFormat = "hevc", 804, "yuv420p10le" }, true},
		"4K":           {func(v *types.VideoInfo) { v.Width, v.Height = 3840, 2160 }, false},
		"720p":         {func(v *types.VideoInfo) { v.Width, v.Height = 1280, 720 }, false},
		"other codec":  {func(v *types.VideoInfo) { v.Format = "mpeg4" }, false},
		"4:4:4":        {func(v *types.VideoInfo) { v.PixelFormat = "yuv444p" }, false},
		"rotated":      {func(v *types.VideoInfo) { v.HasRotation = true }, false},
		"Dolby Vision": {func(v *types.VideoInfo) { v.HasDolbyVision = true }, false},
	} {
		v := good
		c.change(&v)
		if got := suitsSpeedTest(&v, enc); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	enc.SetMissing([]encoder.Option{encoder.OptionTenBit})
	good.PixelFormat = "yuv420p10le"
	if suitsSpeedTest(&good, enc) {
		t.Error("an 8-bit GPU must not be tested with a 10-bit video")
	}
}

// The test takes a video of the run, and falls back to a generated clip when
// none fits or the video does not work.
func TestSpeedTestClip(t *testing.T) {
	if testing.Short() {
		t.Skip("runs FFmpeg")
	}
	ff, err1 := exec.LookPath("ffmpeg")
	probe, err2 := exec.LookPath("ffprobe")
	if err1 != nil || err2 != nil {
		t.Skip("ffmpeg or ffprobe not found in PATH")
	}
	dir := t.TempDir()
	video := func(name, size string) string {
		path := filepath.Join(dir, name)
		if out, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "color=s="+size+":r=30:d=8", "-pix_fmt", "yuv420p",
			"-c:v", "libx264", "-preset", "ultrafast", path).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return path
	}
	small, good := video("small.mp4", "640x360"), video("good.mp4", "1920x1080")
	broken := filepath.Join(dir, "broken.mp4")
	if err := os.WriteFile(broken, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}

	log := logrus.New()
	log.SetOutput(io.Discard)
	for _, tt := range []struct {
		name   string
		videos []string
		want   string
	}{
		{"a video that fits", []string{broken, small, good}, "clip.mkv"},
		{"no video that fits", []string{broken, small}, "ref.mp4"},
		{"no video known", nil, "ref.mp4"},
	} {
		a := &App{log: log, speedTestVideos: tt.videos, selectedEncoder: quickEncoder{encoder.NewLibx265Encoder()}}
		a.config.FFprobePath = probe
		test := a.newSpeedTest(ff)
		res, err := test.measure(nil, 1)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := filepath.Base(test.clips[0].path); got != tt.want {
			t.Errorf("%s: measured with %s, want %s", tt.name, got, tt.want)
		}
		if res.Runs[1].FPS <= 0 {
			t.Errorf("%s: no speed", tt.name)
		}
		test.close()
		if _, err := os.Stat(test.dir); !os.IsNotExist(err) {
			t.Errorf("%s: the clip was not deleted", tt.name)
		}
	}
}

// quickEncoder makes the CPU encoder fast enough for a test.
type quickEncoder struct{ *encoder.Libx265Encoder }

func (quickEncoder) QualityArgs(string, int) []string { return []string{"-preset", "ultrafast"} }
