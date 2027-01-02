package converter

import (
	"context"
	"slices"
	"strings"

	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/types"
)

// Decoding selects how FFmpeg decodes the input of a conversion.
type Decoding int

const (
	// DecodeCPU decodes in software.
	DecodeCPU Decoding = iota
	// DecodeAuto lets FFmpeg pick a hardware decoder and copies every decoded
	// frame to system memory, where all filters and encoders can use it.
	DecodeAuto
	// DecodeKeepOnGPU decodes with NVDEC and leaves the frames in the memory of
	// the NVIDIA GPU for NVENC. Faster, but only correct for inputs accepted by
	// canKeepFramesOnGPU, and the output needs gpuFramesProblem.
	DecodeKeepOnGPU
)

// canKeepFramesOnGPU reports whether DecodeKeepOnGPU gives the same output as
// DecodeAuto. FFmpeg does not rotate frames that are on the GPU, and converts
// other pixel formats and full-range colours differently, all without an error.
// MPEG-TS recordings are left out because their picture size can change midway.
func canKeepFramesOnGPU(encoderName string, videoInfo *types.VideoInfo, inputPath string) bool {
	if videoInfo == nil || !strings.HasSuffix(encoderName, "_nvenc") || isMPEGTSInput(videoInfo, inputPath) {
		return false
	}
	return slices.Contains([]string{"h264", "hevc", "vp9"}, strings.ToLower(videoInfo.Format)) &&
		slices.Contains([]string{"yuv420p", "yuv420p10le"}, videoInfo.PixelFormat) &&
		videoInfo.Color.ColorRange != "pc" &&
		videoInfo.VideoStreams == 1 &&
		!videoInfo.HasRotation &&
		videoInfo.Width > 0 && videoInfo.Height > 0
}

// KeepOnGPUArgs returns the decoding and quality arguments of a conversion that
// keeps the frames on the GPU, or false when this input does not allow it.
func KeepOnGPUArgs(encoderName string, videoInfo *types.VideoInfo, inputPath string, deviceArgs, qualityArgs []string) (decode, quality []string, ok bool) {
	if !canKeepFramesOnGPU(encoderName, videoInfo, inputPath) {
		return nil, nil, false
	}
	return inputDecodingArgs(DecodeKeepOnGPU, deviceArgs), convertOnGPU(qualityArgs), true
}

// gpuFramesProblem returns why the result of a DecodeKeepOnGPU conversion must
// not be used, or "" when it is good. Two cases only show up in the result: a
// picture cropped at the left or top, which comes out too large, and a picture
// size that changes midway, which corrupts the image.
func gpuFramesProblem(ctx context.Context, rc int, stderr, outputPath, ffprobeExe string, videoInfo *types.VideoInfo) string {
	if rc != 0 {
		return ffmpeg.SummarizeError(rc, stderr)
	}
	if strings.Contains(stderr, "Reconfiguring filter graph") {
		return "the video parameters change midway"
	}
	if ffmpeg.StderrTruncated(stderr) {
		return "too many FFmpeg messages to check the result"
	}
	out, err := ffmpeg.GetMediaInfo(ctx, outputPath, ffprobeExe)
	if err != nil {
		return "the output cannot be read"
	}
	if out.Width != videoInfo.Width || out.Height != videoInfo.Height {
		return "the picture size differs from the source"
	}
	return ""
}

// inputDecodingArgs returns the arguments that go before -i for decoding.
func inputDecodingArgs(decoding Decoding, deviceArgs []string) []string {
	switch decoding {
	case DecodeAuto:
		return []string{"-hwaccel", "auto"}
	case DecodeKeepOnGPU:
		args := []string{"-hwaccel", "cuda", "-hwaccel_output_format", "cuda"}
		// NVENC runs on the GPU that holds the frames, so decode on the chosen one.
		if i := slices.Index(deviceArgs, "-gpu"); i >= 0 && i+1 < len(deviceArgs) {
			args = append(args, "-hwaccel_device", deviceArgs[i+1])
		}
		return args
	default:
		return nil
	}
}

// convertOnGPU replaces the -pix_fmt option, which only works on frames in
// system memory, with the same conversion on the GPU.
func convertOnGPU(qualityArgs []string) []string {
	i := slices.Index(qualityArgs, "-pix_fmt")
	if i < 0 || i+1 >= len(qualityArgs) {
		return qualityArgs
	}
	args := slices.Clone(qualityArgs)
	args[i], args[i+1] = "-vf", "scale_cuda=format="+args[i+1]
	return args
}
