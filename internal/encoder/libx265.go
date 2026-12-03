package encoder

import (
	"strconv"
	"strings"
)

var libx265CRFTable = qualityTable{
	{19, 20, 21, 23}, // high_quality
	{23, 25, 27, 30}, // balanced
	{26, 28, 30, 33}, // space_saver
}

// Libx265Encoder implements Encoder for the libx265 (CPU HEVC 10-bit) codec.
type Libx265Encoder struct{}

// NewLibx265Encoder creates a new libx265 encoder instance.
func NewLibx265Encoder() *Libx265Encoder {
	return &Libx265Encoder{}
}

// Name returns the FFmpeg codec name for the CPU-based libx265 encoder.
func (e *Libx265Encoder) Name() string {
	return "libx265"
}

// Codec returns CodecHEVC.
func (e *Libx265Encoder) Codec() CodecFamily {
	return CodecHEVC
}

// IsCPU returns true for software encoding.
func (e *Libx265Encoder) IsCPU() bool {
	return true
}

// DefaultQuality returns the preset CRF for the given width.
func (e *Libx265Encoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, libx265CRFTable)
}

// SearchBounds returns the Auto-CRF search interval [minCRF, maxCRF] for libx265.
func (e *Libx265Encoder) SearchBounds() (int, int) {
	return 16, 34
}

// QualityArgs returns 10-bit libx265 quality arguments (-pix_fmt, -crf, -preset, -x265-params).
func (e *Libx265Encoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns libx265 arguments using an explicit CRF value.
func (e *Libx265Encoder) QualityArgsWithCRF(preset string, width int, crf int) []string {
	return []string{
		"-pix_fmt", "yuv420p10le",
		"-crf", strconv.Itoa(crf),
		"-preset", libx265Preset(preset),
		"-x265-params", "aq-mode=3",
	}
}

// DeviceArgs returns an empty slice; CPU encoding has no device selection.
func (e *Libx265Encoder) DeviceArgs(gpuIndex int) []string {
	return []string{}
}

// IsAvailable always returns true because libx265 is the baseline software encoder.
func (e *Libx265Encoder) IsAvailable(ffmpegPath string) bool {
	return true
}

// ParseError always returns false; CPU encoding does not produce GPU-specific errors.
func (e *Libx265Encoder) ParseError(stderr string) (bool, string) {
	return false, ""
}

func libx265Preset(preset string) string {
	switch strings.ToLower(preset) {
	case "high_quality":
		return "slow"
	case "space_saver":
		return "faster"
	default:
		return "medium"
	}
}
