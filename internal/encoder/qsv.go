package encoder

import (
	"strconv"
	"strings"
	"sync/atomic"
)

var qsvGQTable = qualityTable{
	{17, 19, 21, 23}, // high_quality
	{21, 23, 25, 28}, // balanced
	{25, 27, 30, 33}, // space_saver
}

// QsvEncoder implements Encoder for the hevc_qsv (Intel Quick Sync Video) codec.
type QsvEncoder struct {
	disable10Bit atomic.Bool
}

// NewQsvEncoder creates a new QSV encoder instance.
func NewQsvEncoder() *QsvEncoder {
	return &QsvEncoder{}
}

// Name returns the FFmpeg codec name for Intel Quick Sync Video.
func (e *QsvEncoder) Name() string {
	return "hevc_qsv"
}

// Codec returns CodecHEVC.
func (e *QsvEncoder) Codec() CodecFamily {
	return CodecHEVC
}

// IsCPU returns false for GPU encoding.
func (e *QsvEncoder) IsCPU() bool {
	return false
}

// DefaultQuality returns the preset ICQ value for the given width.
func (e *QsvEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, qsvGQTable)
}

// SearchBounds returns the Auto-CRF search interval [minICQ, maxICQ] for QSV HEVC.
func (e *QsvEncoder) SearchBounds() (int, int) {
	return 16, 35
}

// QualityArgs returns QSV quality arguments (-pix_fmt, -global_quality, -preset).
func (e *QsvEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns QSV quality arguments with an explicit ICQ value.
func (e *QsvEncoder) QualityArgsWithCRF(preset string, width int, gqVal int) []string {
	var args []string
	if !e.disable10Bit.Load() {
		args = append(args, "-pix_fmt", "p010le")
	}
	args = append(args, "-global_quality", strconv.Itoa(gqVal), "-preset", qsvPreset(preset))
	return args
}

// DeviceArgs returns an empty slice; QSV does not support device selection via FFmpeg.
func (e *QsvEncoder) DeviceArgs(gpuIndex int) []string {
	return []string{}
}

// IsAvailable trial-encodes a short clip to verify QSV works with the given FFmpeg binary.
func (e *QsvEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "hevc_qsv", "-pix_fmt", "p010le") {
		e.disable10Bit.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "hevc_qsv") {
		e.disable10Bit.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for QSV-specific errors and returns a human-readable message.
func (e *QsvEncoder) ParseError(stderr string) (bool, string) {
	return parseQsvStderr(stderr)
}

func parseQsvStderr(stderr string) (bool, string) {
	if strings.Contains(stderr, "Error initializing an MFX session") ||
		strings.Contains(stderr, "Error creating a MFX session") {
		return true, "QSV: MFX session initialization failed"
	}
	if strings.Contains(stderr, "Error during encoding") && strings.Contains(strings.ToLower(stderr), "qsv") {
		return true, "QSV: encoding error"
	}
	return false, ""
}

func qsvPreset(preset string) string {
	switch strings.ToLower(preset) {
	case "high_quality":
		return "veryslow"
	case "space_saver":
		return "faster"
	default:
		return "medium"
	}
}
