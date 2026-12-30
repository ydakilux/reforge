package encoder

import (
	"slices"
	"strconv"
	"strings"
)

var nvencCQTable = qualityTable{
	{20, 22, 24, 26}, // high_quality
	{24, 26, 28, 30}, // balanced
	{28, 30, 32, 35}, // space_saver
}

// NvencEncoder implements Encoder for the hevc_nvenc (NVIDIA NVENC 10-bit) codec.
type NvencEncoder struct {
	missingOptions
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
	return e.nvencArgs(preset, cq)
}

// DeviceArgs returns the -gpu flag to select a specific NVIDIA GPU by index.
func (e *NvencEncoder) DeviceArgs(gpuIndex int) []string {
	return []string{"-gpu", strconv.Itoa(gpuIndex)}
}

// IsAvailable tests NVENC with the arguments of a real conversion and leaves out
// the options that this GPU lacks.
func (e *NvencEncoder) IsAvailable(ffmpegPath string) bool {
	return Probe(ffmpegPath, e) == nil
}

// Options implements GPUEncoder.
func (e *NvencEncoder) Options() []Option { return nvencOptions() }

// ParseError inspects FFmpeg stderr for NVENC-specific GPU errors and returns a human-readable message.
func (e *NvencEncoder) ParseError(stderr string) (bool, string) {
	return parseNvencStderr(stderr)
}

func parseNvencStderr(stderr string) (bool, string) {
	lower := strings.ToLower(stderr)
	if containsAny(lower, "no capable devices found", "no cuda capable devices found",
		"cuda_error_no_device", "no cuda-capable device") {
		return true, "NVENC: no capable GPU devices"
	}
	if strings.Contains(lower, "openencodesessionex failed") {
		return true, "NVENC: session limit or memory error"
	}
	if strings.Contains(lower, "initializeencoder failed") {
		return true, "NVENC: encoder initialization failed"
	}
	if containsAny(lower, "encodepicture failed", "failed locking bitstream buffer", "failed locking nvenc input buffer") {
		return true, "NVENC: the GPU stopped during the encode"
	}
	if containsAny(lower, "does not support the required nvenc api version", "nvenc sdk version", "minimum required nvidia driver") {
		return true, "NVENC: driver too old — update NVIDIA driver to ≥ 610 to use GPU encoding with FFmpeg 9"
	}
	if containsAny(lower, "cannot load nvcuda", "cannot load libcuda", "cannot load nvencodeapi", "cannot load libnvidia-encode") {
		return true, "NVENC: NVIDIA driver not found"
	}
	if strings.Contains(lower, "error while opening encoder") {
		return true, "NVENC: the encoder could not start"
	}
	return false, ""
}

func containsAny(s string, parts ...string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(s, part) })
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
