package converter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/types"
)

func TestMissingTolerance(t *testing.T) {
	for _, tc := range []struct {
		name string
		job  types.Job
		want float64
	}{
		{"short file", types.Job{FilePath: "a.mkv", DurationSeconds: 60}, 1},
		{"movie", types.Job{FilePath: "a.mkv", DurationSeconds: 6000}, 60},
		{"short recording", types.Job{FilePath: "a.ts", DurationSeconds: 60}, 5},
		{"long recording", types.Job{FilePath: "a.ts", DurationSeconds: 6000}, 300},
	} {
		if got := missingTolerance(tc.job); got != tc.want {
			t.Errorf("%s: tolerance = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Encodes intact, truncated and damaged copies of a real file with FFmpeg and
// checks that only the intact one is accepted.
func TestCheckComplete(t *testing.T) {
	ffmpegExe, err1 := exec.LookPath("ffmpeg")
	ffprobeExe, err2 := exec.LookPath("ffprobe")
	if err1 != nil || err2 != nil {
		t.Skip("ffmpeg and ffprobe are required")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mkv")
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(ffmpegExe, append([]string{"-y", "-hide_banner"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("-f", "lavfi", "-i", "testsrc2=size=320x240:rate=25:duration=8",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "12", source)
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	duration := ffmpeg.GetDuration(t.Context(), source, ffprobeExe, nil)

	damaged := append([]byte(nil), data...)
	clear(damaged[len(data)*3/10 : len(data)*7/10])

	for _, tc := range []struct {
		name    string
		content []byte
		wantOK  bool
	}{
		{"intact", data, true},
		{"truncated", data[:len(data)/2], false},
		{"damaged", damaged, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := filepath.Join(dir, tc.name+".mkv")
			out := filepath.Join(dir, tc.name+"_out.mkv")
			if err := os.WriteFile(in, tc.content, 0600); err != nil {
				t.Fatal(err)
			}
			stderr := run("-i", in, "-c:v", "libx264", "-preset", "ultrafast", out)
			problem := checkComplete(context.Background(),
				types.Job{FilePath: in, DurationSeconds: duration}, out, ffprobeExe, stderr)
			if (problem == "") != tc.wantOK {
				t.Errorf("problem = %q, want accepted = %v\nstderr: %s", problem, tc.wantOK, stderr)
			}
		})
	}
	t.Run("unreadable", func(t *testing.T) {
		out := filepath.Join(dir, "empty.mkv")
		if err := os.WriteFile(out, nil, 0600); err != nil {
			t.Fatal(err)
		}
		problem := checkComplete(context.Background(),
			types.Job{FilePath: source, DurationSeconds: duration}, out, ffprobeExe, "")
		if !strings.Contains(problem, "cannot be read") {
			t.Errorf("problem = %q", problem)
		}
	})
}
