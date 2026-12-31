//go:build linux || windows

package ffmpeg

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	orphanRole = "REFORGE_ORPHAN_ROLE"
	orphanBeat = "REFORGE_ORPHAN_BEAT"
)

// TestMain lets the test binary act as Reforge and as its FFmpeg.
func TestMain(m *testing.M) {
	switch os.Getenv(orphanRole) {
	case "reforge":
		os.Setenv(orphanRole, "ffmpeg")
		log := logrus.New()
		log.SetOutput(io.Discard)
		self, _ := os.Executable()
		Run(context.Background(), self, nil, "", 0, log, nil, nil)
		os.Exit(0)
	case "ffmpeg":
		for range 400 { // 20 seconds
			if f, err := os.OpenFile(os.Getenv(orphanBeat), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				f.WriteString(".") //nolint:errcheck
				f.Close()
			}
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestFFmpegEndsWhenReforgeIsKilled(t *testing.T) {
	beat := filepath.Join(t.TempDir(), "beat")
	size := func() int64 {
		info, err := os.Stat(beat)
		if err != nil {
			return 0
		}
		return info.Size()
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	reforge := exec.Command(self)
	reforge.Env = append(os.Environ(), orphanRole+"=reforge", orphanBeat+"="+beat)
	if err := reforge.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); size() < 5; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			reforge.Process.Kill() //nolint:errcheck
			t.Fatal("the fake FFmpeg did not start")
		}
	}
	reforge.Process.Kill() //nolint:errcheck
	reforge.Wait()         //nolint:errcheck
	time.Sleep(300 * time.Millisecond)
	before := size()
	time.Sleep(500 * time.Millisecond)
	if after := size(); after != before {
		t.Errorf("FFmpeg is still running: %d then %d beats", before, after)
	}
}
