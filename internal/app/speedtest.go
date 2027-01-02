package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/types"
)

const (
	speedClipSecs      = 10
	speedClipMinFrames = 200
	speedClipLoop      = 1  // -stream_loop 1 plays the clip twice
	speedClipSearch    = 10 // videos looked at to find a suitable one
	speedClipTimeout   = 20 * time.Second
)

// errNoSpeedClip means that there is nothing to measure with, which says
// nothing about the GPU.
var errNoSpeedClip = errors.New("no clip for the speed test")

// speedClip is a 1080p video file that the speed test converts.
type speedClip struct {
	path   string
	frames int // encoded by each stream, repeats included
	loop   int
	info   *types.VideoInfo
}

// generatedClip creates the clip that is used when no video of the user fits.
func generatedClip(ctx context.Context, ffmpegExe, dir string) (speedClip, error) {
	path := filepath.Join(dir, "ref.mp4")
	if err := generateAdvisorReference(ctx, ffmpegExe, path); err != nil {
		return speedClip{}, err
	}
	return newGeneratedClip(path), nil
}

func newGeneratedClip(path string) speedClip {
	return speedClip{path: path, frames: advisorSweepFrames, loop: advisorSweepLoop, info: &types.VideoInfo{
		Format: "h264", PixelFormat: "yuv420p", Width: 1920, Height: 1080, VideoStreams: 1,
	}}
}

// userClip copies a few seconds of one of the user's videos. Only common 1080p
// videos are taken, because the result is saved and has to suit other runs.
func userClip(ctx context.Context, ffmpegExe, ffprobeExe, dir string, videos []string, enc encoder.Encoder) (speedClip, bool) {
	if ffprobeExe == "" {
		return speedClip{}, false
	}
	path := filepath.Join(dir, "clip.mkv")
	for _, video := range videos[:min(len(videos), speedClipSearch)] {
		info, err := ffmpeg.GetMediaInfo(ctx, video, ffprobeExe)
		if err != nil || !suitsSpeedTest(info, enc) {
			continue
		}
		// The first minute is often a title or a black picture.
		for _, start := range []string{"60", "0"} {
			if copyClip(ctx, ffmpegExe, video, start, path) != nil {
				continue
			}
			if n := countFrames(ctx, ffprobeExe, path); n >= speedClipMinFrames {
				return speedClip{path: path, frames: n * (speedClipLoop + 1), loop: speedClipLoop, info: info}, true
			}
		}
	}
	return speedClip{}, false
}

func suitsSpeedTest(info *types.VideoInfo, enc encoder.Encoder) bool {
	format := strings.ToLower(info.Format)
	return (format == "h264" || format == "hevc") &&
		info.Width == 1920 && info.Height >= 800 && info.Height <= 1088 &&
		(info.PixelFormat == "yuv420p" || info.PixelFormat == "yuv420p10le") &&
		!info.HasRotation && !info.HasDolbyVision &&
		!encoder.LosesBitDepth(enc, info.PixelFormat)
}

func copyClip(ctx context.Context, ffmpegExe, video, start, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, speedClipTimeout)
	defer cancel()
	return exec.CommandContext(ctx, ffmpegExe, "-hide_banner", "-y", "-nostats",
		"-ss", start, "-t", strconv.Itoa(speedClipSecs), "-i", video,
		"-map", "0:v:0", "-c:v", "copy", "-avoid_negative_ts", "make_zero", dst).Run()
}

func countFrames(ctx context.Context, ffprobeExe, path string) int {
	ctx, cancel := context.WithTimeout(ctx, speedClipTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobeExe, "-v", "error", "-select_streams", "v:0", "-count_packets",
		"-show_entries", "stream=nb_read_packets", "-of", "default=nk=1:nw=1", path).Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// sweepClip converts clip with 1 to maxParallel jobs at once, decoding it like a
// real conversion does.
func sweepClip(ctx context.Context, ffmpegExe string, clip speedClip, enc encoder.Encoder, qualityArgs, deviceArgs []string, maxParallel int, hwDecode bool, logger *logrus.Logger) (*benchmark.ParallelBenchmarkResult, error) {
	run := func(input, quality []string) (*benchmark.ParallelBenchmarkResult, error) {
		return benchmark.RunFileParallelSweep(ctx, benchmark.FileParallelSweepOptions{
			FFmpegPath:      ffmpegExe,
			InputPath:       clip.path,
			InputArgs:       input,
			FramesPerStream: clip.frames,
			StreamLoop:      clip.loop,
			Encoder:         enc.Name(),
			MaxParallel:     maxParallel,
			DeviceArgs:      deviceArgs,
			QualityArgs:     quality,
			Logger:          logger,
		})
	}
	if !hwDecode {
		return run(nil, qualityArgs)
	}
	if input, quality, ok := converter.KeepOnGPUArgs(enc.Name(), clip.info, clip.path, deviceArgs, qualityArgs); ok {
		if res, err := run(input, quality); err == nil {
			return res, nil
		}
	}
	return run([]string{"-hwaccel", "auto"}, qualityArgs)
}

// speedTest measures the selected encoder with clips that it prepares once.
type speedTest struct {
	app       *App
	ffmpegExe string
	dir       string
	clips     []speedClip
}

func (a *App) newSpeedTest(ffmpegExe string) *speedTest {
	return &speedTest{app: a, ffmpegExe: ffmpegExe}
}

func (t *speedTest) close() {
	if t.dir != "" {
		os.RemoveAll(t.dir)
	}
}

// measure tests up to maxParallel jobs at once. A video of the user can be
// damaged, so the encoder fails only if the generated clip does not work either.
func (t *speedTest) measure(deviceArgs []string, maxParallel int) (*benchmark.ParallelBenchmarkResult, error) {
	a, ctx := t.app, context.Background()
	if t.dir == "" {
		dir, err := os.MkdirTemp("", "reforge-speed-*")
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errNoSpeedClip, err)
		}
		t.dir = dir
		ffprobeExe := cfgpkg.ResolveExecutable(a.config.FFprobePath, cfgpkg.ExeName("ffprobe"), a.execDir)
		if clip, ok := userClip(ctx, t.ffmpegExe, ffprobeExe, dir, a.speedTestVideos, a.selectedEncoder); ok {
			t.clips = append(t.clips, clip)
		}
	}
	quality := a.selectedEncoder.QualityArgs(a.config.QualityPreset, 1920)
	sweep := func(clip speedClip) (*benchmark.ParallelBenchmarkResult, error) {
		res, err := sweepClip(ctx, t.ffmpegExe, clip, a.selectedEncoder, quality, deviceArgs, maxParallel, !a.config.DisableHWDecode, a.log)
		if err == nil {
			a.log.Infof("Speed test done with a 1080p clip (%s, %d frames)", filepath.Base(clip.path), clip.frames)
		}
		return res, err
	}
	for _, clip := range t.clips {
		res, err := sweep(clip)
		if err == nil {
			return res, nil
		}
		a.log.Debugf("Speed test failed with %s: %v", filepath.Base(clip.path), err)
	}
	clip, err := generatedClip(ctx, t.ffmpegExe, t.dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNoSpeedClip, err)
	}
	t.clips = []speedClip{clip}
	return sweep(clip)
}
