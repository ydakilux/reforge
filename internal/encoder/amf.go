package encoder

import (
	"strconv"
	"strings"
	"sync/atomic"
)

var amfQPTable = qualityTable{
	{16, 18, 20, 22}, // high_quality
	{20, 22, 24, 27}, // balanced
	{24, 26, 28, 31}, // space_saver
}

// AmfEncoder implements Encoder for the AMD AMF (hevc_amf) codec.
type AmfEncoder struct {
	disable10Bit atomic.Bool
}

// NewAmfEncoder creates a new AMD AMF encoder instance.
func NewAmfEncoder() *AmfEncoder {
	return &AmfEncoder{}
}

// Name returns the FFmpeg codec name for AMD AMF.
func (e *AmfEncoder) Name() string {
	return "hevc_amf"
}

// Codec returns CodecHEVC.
func (e *AmfEncoder) Codec() CodecFamily {
	return CodecHEVC
}

// IsCPU returns false for GPU encoding.
func (e *AmfEncoder) IsCPU() bool {
	return false
}

// DefaultQuality returns the preset QP value for the given width.
func (e *AmfEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, amfQPTable)
}

// SearchBounds returns the Auto-CRF search interval [minQP, maxQP] for AMF HEVC.
func (e *AmfEncoder) SearchBounds() (int, int) {
	return 15, 33
}

// QualityArgs returns AMF quality arguments (-pix_fmt, -rc cqp, -qp_i/-qp_p, -quality).
func (e *AmfEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns AMF quality arguments with an explicit QP value.
func (e *AmfEncoder) QualityArgsWithCRF(preset string, width int, qpVal int) []string {
	qp := strconv.Itoa(qpVal)
	var args []string
	if !e.disable10Bit.Load() {
		args = append(args, "-pix_fmt", "p010le")
	}
	args = append(args, "-rc", "cqp", "-qp_i", qp, "-qp_p", qp, "-quality", amfQuality(preset))
	return args
}

// DeviceArgs returns an empty slice; AMD AMF does not support device selection via FFmpeg.
func (e *AmfEncoder) DeviceArgs(gpuIndex int) []string {
	return []string{}
}

// IsAvailable trial-encodes a short clip to verify AMF works with the given FFmpeg binary.
func (e *AmfEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "hevc_amf", "-pix_fmt", "p010le") {
		e.disable10Bit.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "hevc_amf") {
		e.disable10Bit.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for AMF-specific GPU errors and returns a human-readable message.
func (e *AmfEncoder) ParseError(stderr string) (bool, string) {
	return parseAmfStderr(stderr)
}

func parseAmfStderr(stderr string) (bool, string) {
	lower := strings.ToLower(stderr)
	if strings.Contains(lower, "encoder creation error") {
		return true, "AMF: encoder creation failed"
	}
	if strings.Contains(lower, "amf_dx11") ||
		strings.Contains(lower, "memory mapping") && strings.Contains(lower, "amf") {
		return true, "AMF: hardware memory mapping error (FFmpeg 9 feature — update AMD drivers)"
	}
	if strings.Contains(lower, "amf") && strings.Contains(lower, "error") {
		return true, "AMF: encoding error"
	}
	return false, ""
}

func amfQuality(preset string) string {
	switch strings.ToLower(preset) {
	case "high_quality":
		return "quality"
	case "space_saver":
		return "speed"
	default:
		return "balanced"
	}
}
