package converter

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/types"
)

func plainVideo() *types.VideoInfo {
	return &types.VideoInfo{Format: "h264", PixelFormat: "yuv420p", VideoStreams: 1, Width: 1920, Height: 1080}
}

func TestCanKeepFramesOnGPU(t *testing.T) {
	for _, tc := range []struct {
		name    string
		encoder string
		path    string
		change  func(*types.VideoInfo)
		want    bool
	}{
		{"8-bit H.264", "hevc_nvenc", "a.mp4", func(*types.VideoInfo) {}, true},
		{"10-bit HEVC to AV1", "av1_nvenc", "a.mkv", func(v *types.VideoInfo) { v.Format, v.PixelFormat = "hevc", "yuv420p10le" }, true},
		{"AMD encoder", "hevc_amf", "a.mp4", func(*types.VideoInfo) {}, false},
		{"CPU encoder", "libx265", "a.mp4", func(*types.VideoInfo) {}, false},
		{"rotated", "hevc_nvenc", "a.mp4", func(v *types.VideoInfo) { v.HasRotation = true }, false},
		{"4:2:2", "hevc_nvenc", "a.mp4", func(v *types.VideoInfo) { v.PixelFormat = "yuv422p" }, false},
		{"full range", "hevc_nvenc", "a.mp4", func(v *types.VideoInfo) { v.Color.ColorRange = "pc" }, false},
		{"cover art", "hevc_nvenc", "a.mkv", func(v *types.VideoInfo) { v.VideoStreams = 2 }, false},
		{"AV1 source", "av1_nvenc", "a.mkv", func(v *types.VideoInfo) { v.Format = "av1" }, false},
		{"MPEG-TS", "hevc_nvenc", "a.ts", func(*types.VideoInfo) {}, false},
		{"unknown size", "hevc_nvenc", "a.mp4", func(v *types.VideoInfo) { v.Width = 0 }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := plainVideo()
			tc.change(info)
			if got := canKeepFramesOnGPU(tc.encoder, info, tc.path); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
	if canKeepFramesOnGPU("hevc_nvenc", nil, "a.mp4") {
		t.Error("a file without media information must use the usual decoding")
	}
}

func TestBuildConversionArgs_KeepOnGPU(t *testing.T) {
	enc := encoder.NewNvencEncoder()
	quality := enc.QualityArgs("balanced", 1920)
	args := BuildConversionArgs("in.mp4", "out.mp4", ".mp4", "hevc_nvenc", quality, enc.DeviceArgs(1), plainVideo(), DecodeKeepOnGPU, true)

	assertContainsSequence(t, args, "-hwaccel", "cuda")
	assertContainsSequence(t, args, "-hwaccel_output_format", "cuda")
	assertContainsSequence(t, args, "-hwaccel_device", "1")
	assertContainsSequence(t, args, "-vf", "scale_cuda=format=p010le")
	assertNotContains(t, args, "-pix_fmt")
	if !slices.Contains(quality, "-pix_fmt") {
		t.Error("the arguments of the caller were changed: a retry needs them")
	}
	if slices.Index(args, "-hwaccel_device") > slices.Index(args, "-i") {
		t.Errorf("decoding options must come before -i: %v", args)
	}
}

func TestGPUFramesProblem_ParametersChange(t *testing.T) {
	msg := "[vf#0:0 @ 0x1] Reconfiguring filter graph because video parameters changed to cuda(unknown, unknown), 640x360\n"
	if gpuFramesProblem(t.Context(), 0, msg, "out.mp4", "ffprobe", plainVideo()) == "" {
		t.Error("a picture size that changes midway must be reported")
	}
}

// When the GPU cannot encode at all, the usual decoding is tried first and then
// the CPU.
func TestProcess_KeepOnGPUFailureStillReachesCPU(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeGPUFails)
	env.c.Config.FFprobePath = env.c.Config.FFmpegPath
	job := env.job("a.mkv", hashA)
	job.VideoInfo = plainVideo()

	env.c.Process(context.Background(), job, false)

	runs := encodes(env.invocations(t))
	if len(runs) != 3 || !strings.Contains(runs[0], "-hwaccel cuda") ||
		!strings.Contains(runs[1], "-hwaccel auto") || !strings.Contains(runs[1], "hevc_nvenc") ||
		!strings.Contains(runs[2], "libx265") {
		t.Fatalf("invocations = %v, want NVENC on the GPU, NVENC the usual way, then libx265", runs)
	}
	if rec := env.record(t, hashA); rec == nil || rec.Output == "" {
		t.Fatalf("file not converted: %+v", rec)
	}
}

// FFmpeg succeeds but the picture is wrong: encode again, stay on the GPU.
func TestProcess_KeepOnGPUWrongPictureIsEncodedAgain(t *testing.T) {
	env := newProcEnv(t, "hevc_nvenc", fakeCropped)
	env.c.Config.FFprobePath = env.c.Config.FFmpegPath
	job := env.job("a.mkv", hashA)
	job.VideoInfo = plainVideo()

	env.c.Process(context.Background(), job, false)

	runs := encodes(env.invocations(t))
	if len(runs) != 2 || !strings.Contains(runs[1], "-hwaccel auto") || !strings.Contains(runs[1], "hevc_nvenc") {
		t.Fatalf("invocations = %v, want a second NVENC encode the usual way", runs)
	}
	if env.c.FallbackManager.CPUOnly() {
		t.Error("the run must stay on the GPU")
	}
}

// encodes leaves out the calls as FFprobe and the trial encodes, which read a
// generated picture.
func encodes(invocations []string) []string {
	return slices.DeleteFunc(invocations, func(line string) bool { return !strings.Contains(line, "-c:v") || strings.Contains(line, "lavfi") })
}
