package encoder

import (
	"strconv"
	"strings"
	"sync/atomic"
)

var nvencCQTable = qualityTable{
	{20, 22, 24, 26}, // high_quality
	{24, 26, 28, 30}, // balanced
	{28, 30, 32, 35}, // space_saver
}

// NvencEncoder implements Encoder for the hevc_nvenc (NVIDIA NVENC 10-bit) codec.
type NvencEncoder struct {
	disableBRef atomic.Bool
}

// NewNvencEncoder creates a new NVENC encoder instance.
func NewNvencEncoder() *NvencEncoder {
	return &NvencEncoder{}
}

// Name returns the FFmpeg codec name for NVIDIA NVENC.
func (e *NvencEncoder) Name() string {
	return "hevc_nvenc"
}

// Codec returns CodecHEVC.
func (e *NvencEncoder) Codec() CodecFamily {
	return CodecHEVC
}

// IsCPU returns false for GPU encoding.
func (e *NvencEncoder) IsCPU() bool {
	return false
}

// DefaultQuality returns the preset CQ value for the given width.
func (e *NvencEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, nvencCQTable)
}

// SearchBounds returns the Auto-CRF search interval [minCQ, maxCQ] for NVENC HEVC.
func (e *NvencEncoder) SearchBounds() (int, int) {
	return 18, 36
}

// QualityArgs returns 10-bit NVENC high-quality arguments for the given preset and resolution.
func (e *NvencEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns NVENC arguments with an explicit CQ value.
func (e *NvencEncoder) QualityArgsWithCRF(preset string, width int, cq int) []string {
	args := []string{
		"-pix_fmt", "p010le",
		"-cq", strconv.Itoa(cq),
		"-preset", nvencPreset(preset),
		"-tune", "hq",
		"-rc", "vbr",
		"-spatial-aq", "1",
		"-temporal-aq", "1",
		"-rc-lookahead", "32",
	}
	if !e.disableBRef.Load() {
		args = append(args, "-b_ref_mode", "middle")
	}
	return args
}

// DeviceArgs returns the -gpu flag to select a specific NVIDIA GPU by index.
func (e *NvencEncoder) DeviceArgs(gpuIndex int) []string {
	return []string{"-gpu", strconv.Itoa(gpuIndex)}
}

// IsAvailable trial-encodes a short clip to verify NVENC works with the given FFmpeg binary.
// If the GPU supports hevc_nvenc but rejects -b_ref_mode middle (e.g. older Pascal GP107),
// disableBRef is set automatically so encoding and benchmarking still succeed.
func (e *NvencEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "hevc_nvenc", "-pix_fmt", "p010le", "-b_ref_mode", "middle") {
		e.disableBRef.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "hevc_nvenc") {
		e.disableBRef.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for NVENC-specific GPU errors and returns a human-readable message.
func (e *NvencEncoder) ParseError(stderr string) (bool, string) {
	return parseNvencStderr(stderr)
}

func parseNvencStderr(stderr string) (bool, string) {
	lower := strings.ToLower(stderr)
	if strings.Contains(lower, "no capable devices found") {
		return true, "NVENC: no capable GPU devices"
	}
	if strings.Contains(lower, "openencodesessionex failed") {
		return true, "NVENC: session limit or memory error"
	}
	if strings.Contains(lower, "initializeencoder failed") {
		return true, "NVENC: encoder initialization failed"
	}
	if strings.Contains(lower, "does not support the required nvenc api version") ||
		strings.Contains(lower, "nvenc sdk version") ||
		strings.Contains(lower, "minimum required nvidia driver") ||
		strings.Contains(lower, "error while opening encoder") {
		return true, "NVENC: driver too old — update NVIDIA driver to ≥ 610 to use GPU encoding with FFmpeg 9"
	}
	return false, ""
}

func nvencPreset(preset string) string {
	switch strings.ToLower(preset) {
	case "high_quality":
		return "p7"
	case "space_saver":
		return "p4"
	default:
		return "p5"
	}
}
