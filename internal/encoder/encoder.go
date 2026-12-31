// Package encoder defines the Encoder interface and provides implementations
// for various video encoders (CPU and GPU, HEVC and AV1). Each encoder knows
// how to produce the correct FFmpeg quality/device arguments for its codec.
package encoder

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// TrialEncodeTimeout is the maximum time allowed for a trial encode when probing encoder availability.
const TrialEncodeTimeout = 10 * time.Second

// CodecFamily identifies the output video codec family produced by an encoder.
type CodecFamily string

const (
	// CodecHEVC represents H.265 / HEVC encoders.
	CodecHEVC CodecFamily = "hevc"
	// CodecAV1 represents AV1 encoders.
	CodecAV1 CodecFamily = "av1"
)

// trialEncode runs a minimal FFmpeg encode (one frame, 256×256 black) with the
// given codec and reports whether it worked.
func trialEncode(ffmpegPath, codec string) bool {
	return trialEncodeSize(context.Background(), ffmpegPath, codec, 256, 256)
}

// trialEncodeSize is trialEncode for a given picture size and extra arguments.
func trialEncodeSize(ctx context.Context, ffmpegPath, codec string, width, height int, extraArgs ...string) bool {
	source := fmt.Sprintf("color=c=black:s=%dx%d:d=0.1", width, height)
	return runTrial(ctx, ffmpegPath, codec, source, 1, extraArgs) == nil
}

// RejectsSize reports whether enc works but refuses the given picture size, as
// GPU encoders do below a minimum and above a maximum that depend on the GPU.
// It runs two trial encodes with args, so call it only after an encode failed.
func RejectsSize(ctx context.Context, ffmpegPath string, enc Encoder, width, height int, args []string) bool {
	if width <= 0 || height <= 0 {
		return false
	}
	return !trialEncodeSize(ctx, ffmpegPath, enc.Name(), width, height, args...) &&
		trialEncodeSize(ctx, ffmpegPath, enc.Name(), 256, 256, args...)
}

// Works makes a short trial encode with args, and returns why it failed.
func Works(ctx context.Context, ffmpegPath string, enc Encoder, args []string) error {
	return runTrial(ctx, ffmpegPath, enc.Name(), "testsrc2=s=1920x1080:r=30", probeFrames, args)
}

// Encoder abstracts a video encoder's FFmpeg argument generation and availability probing.
type Encoder interface {
	// Name returns the FFmpeg codec name, e.g. "libx265", "hevc_nvenc", "libsvtav1".
	Name() string

	// QualityArgs returns the full quality-related FFmpeg arg slice for the
	// given quality preset ("balanced", "high_quality", "space_saver") and
	// video width in pixels.
	QualityArgs(preset string, width int) []string

	// DeviceArgs returns device-selection FFmpeg args for multi-GPU setups.
	// CPU encoders return an empty slice.
	DeviceArgs(gpuIndex int) []string

	// IsAvailable performs a lightweight check (e.g. trial encode) to
	// determine whether the encoder can be used with the given FFmpeg binary.
	IsAvailable(ffmpegPath string) bool

	// ParseError inspects FFmpeg stderr output and reports whether the
	// error is GPU-specific. CPU encoders always return (false, "").
	ParseError(stderr string) (isGPUError bool, msg string)
}

// ExtendedEncoder exposes codec metadata and explicit quality-value overrides
// (used for custom_quality_* config overrides and VMAF Auto-CRF binary search)
// while keeping the core Encoder interface backward-compatible with existing mocks.
type ExtendedEncoder interface {
	Encoder
	Codec() CodecFamily
	IsCPU() bool
	DefaultQuality(preset string, width int) int
	QualityArgsWithCRF(preset string, width int, qVal int) []string
	SearchBounds() (minQ, maxQ int)
}

// CodecOf returns the CodecFamily of enc, falling back to name inspection for test mocks.
func CodecOf(enc Encoder) CodecFamily {
	if enc == nil {
		return CodecHEVC
	}
	if ext, ok := enc.(ExtendedEncoder); ok {
		return ext.Codec()
	}
	if strings.Contains(strings.ToLower(enc.Name()), "av1") {
		return CodecAV1
	}
	return CodecHEVC
}

// IsCPU reports whether enc is a software (CPU) encoder.
func IsCPU(enc Encoder) bool {
	if enc == nil {
		return false
	}
	if ext, ok := enc.(ExtendedEncoder); ok {
		return ext.IsCPU()
	}
	name := strings.ToLower(enc.Name())
	return name == "libx265" || name == "libsvtav1"
}

// PadsPicture reports whether enc can store a larger picture than the source,
// with the part to cut off written in the container. AMD cards do this in AV1:
// 1920x1080 is stored as 1920x1082.
func PadsPicture(enc Encoder) bool {
	return enc != nil && enc.Name() == "av1_amf"
}

// CPUFallbackName returns the software encoder name matching enc's codec family
// ("libsvtav1" for AV1 GPU encoders, "libx265" for HEVC GPU encoders).
func CPUFallbackName(enc Encoder) string {
	if CodecOf(enc) == CodecAV1 {
		return "libsvtav1"
	}
	return "libx265"
}

// ResolveQualityArgs produces the FFmpeg quality argument slice and the effective
// numeric quality parameter (CRF/CQ/QP/ICQ). When customOverride > 0 and enc
// supports ExtendedEncoder, customOverride replaces the preset table's value.
func ResolveQualityArgs(enc Encoder, preset string, width int, customOverride int) ([]string, int) {
	if enc == nil {
		return nil, 0
	}
	if ext, ok := enc.(ExtendedEncoder); ok {
		if customOverride > 0 {
			return ext.QualityArgsWithCRF(preset, width, customOverride), customOverride
		}
		q := ext.DefaultQuality(preset, width)
		return ext.QualityArgsWithCRF(preset, width, q), q
	}
	return enc.QualityArgs(preset, width), 0
}
