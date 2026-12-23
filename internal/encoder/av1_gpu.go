package encoder

import (
	"strconv"
	"sync/atomic"
)

var (
	// av1_nvenc uses a 0-63 -cq scale (vs 0-51 for hevc_nvenc, ~1.24x wider),
	// so CQ values are scaled accordingly to match HEVC perceptual quality.
	av1NvencCQTable = qualityTable{
		{25, 27, 30, 32}, // high_quality
		{30, 32, 35, 37}, // balanced
		{35, 37, 40, 43}, // space_saver
	}
	av1AmfQPTable = qualityTable{
		{18, 20, 22, 25}, // high_quality
		{22, 24, 27, 30}, // balanced
		{26, 29, 32, 36}, // space_saver
	}
	av1QsvGQTable = qualityTable{
		{19, 21, 23, 25}, // high_quality
		{23, 25, 27, 30}, // balanced
		{27, 30, 33, 36}, // space_saver
	}
)

// AV1NvencEncoder implements Encoder for NVIDIA Ada/Blackwell AV1 hardware encoding (av1_nvenc).
type AV1NvencEncoder struct {
	disableBRef atomic.Bool
}

// NewAV1NvencEncoder creates a new av1_nvenc encoder instance.
func NewAV1NvencEncoder() *AV1NvencEncoder {
	return &AV1NvencEncoder{}
}

// Name returns "av1_nvenc".
func (e *AV1NvencEncoder) Name() string { return "av1_nvenc" }

// Codec returns CodecAV1.
func (e *AV1NvencEncoder) Codec() CodecFamily { return CodecAV1 }

// IsCPU returns false.
func (e *AV1NvencEncoder) IsCPU() bool { return false }

// DefaultQuality returns the preset CQ value for the given width.
func (e *AV1NvencEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, av1NvencCQTable)
}

// SearchBounds returns the Auto-CRF search interval [minCQ, maxCQ] for NVENC AV1
// (0-63 CQ scale, wider than hevc_nvenc's 0-51 range).
func (e *AV1NvencEncoder) SearchBounds() (int, int) { return 20, 48 }

// QualityArgs returns 10-bit NVENC AV1 high-quality arguments.
func (e *AV1NvencEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns NVENC AV1 arguments with an explicit CQ value.
func (e *AV1NvencEncoder) QualityArgsWithCRF(preset string, width int, cq int) []string {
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
func (e *AV1NvencEncoder) DeviceArgs(gpuIndex int) []string {
	return []string{"-gpu", strconv.Itoa(gpuIndex)}
}

// IsAvailable trial-encodes a short clip to verify av1_nvenc works on this GPU.
func (e *AV1NvencEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "av1_nvenc", "-pix_fmt", "p010le", "-b_ref_mode", "middle") {
		e.disableBRef.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "av1_nvenc") {
		e.disableBRef.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for NVENC GPU errors.
func (e *AV1NvencEncoder) ParseError(stderr string) (bool, string) {
	return parseNvencStderr(stderr)
}

// AV1AmfEncoder implements Encoder for AMD RDNA3+ AV1 hardware encoding (av1_amf).
type AV1AmfEncoder struct {
	disable10Bit atomic.Bool
}

// NewAV1AmfEncoder creates a new av1_amf encoder instance.
func NewAV1AmfEncoder() *AV1AmfEncoder {
	return &AV1AmfEncoder{}
}

// Name returns "av1_amf".
func (e *AV1AmfEncoder) Name() string { return "av1_amf" }

// Codec returns CodecAV1.
func (e *AV1AmfEncoder) Codec() CodecFamily { return CodecAV1 }

// IsCPU returns false.
func (e *AV1AmfEncoder) IsCPU() bool { return false }

// DefaultQuality returns the preset QP value for the given width.
func (e *AV1AmfEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, av1AmfQPTable)
}

// SearchBounds returns the Auto-CRF search interval [minQP, maxQP] for AMF AV1.
func (e *AV1AmfEncoder) SearchBounds() (int, int) { return 16, 36 }

// QualityArgs returns 10-bit AMF AV1 quality arguments.
func (e *AV1AmfEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns AMF AV1 quality arguments with an explicit QP value.
func (e *AV1AmfEncoder) QualityArgsWithCRF(preset string, width int, qpVal int) []string {
	qp := strconv.Itoa(qpVal)
	var args []string
	if !e.disable10Bit.Load() {
		args = append(args, "-pix_fmt", "p010le")
	}
	args = append(args, "-rc", "cqp", "-qp_i", qp, "-qp_p", qp, "-quality", amfQuality(preset))
	return args
}

// DeviceArgs returns an empty slice.
func (e *AV1AmfEncoder) DeviceArgs(gpuIndex int) []string { return []string{} }

// IsAvailable trial-encodes a short clip to verify av1_amf works on this GPU.
func (e *AV1AmfEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "av1_amf", "-pix_fmt", "p010le") {
		e.disable10Bit.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "av1_amf") {
		e.disable10Bit.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for AMF GPU errors.
func (e *AV1AmfEncoder) ParseError(stderr string) (bool, string) {
	return parseAmfStderr(stderr)
}

// AV1QsvEncoder implements Encoder for Intel Arc / Core Ultra AV1 hardware encoding (av1_qsv).
type AV1QsvEncoder struct {
	disable10Bit atomic.Bool
}

// NewAV1QsvEncoder creates a new av1_qsv encoder instance.
func NewAV1QsvEncoder() *AV1QsvEncoder {
	return &AV1QsvEncoder{}
}

// Name returns "av1_qsv".
func (e *AV1QsvEncoder) Name() string { return "av1_qsv" }

// Codec returns CodecAV1.
func (e *AV1QsvEncoder) Codec() CodecFamily { return CodecAV1 }

// IsCPU returns false.
func (e *AV1QsvEncoder) IsCPU() bool { return false }

// DefaultQuality returns the preset ICQ value for the given width.
func (e *AV1QsvEncoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, av1QsvGQTable)
}

// SearchBounds returns the Auto-CRF search interval [minICQ, maxICQ] for QSV AV1.
func (e *AV1QsvEncoder) SearchBounds() (int, int) { return 17, 36 }

// QualityArgs returns 10-bit QSV AV1 quality arguments.
func (e *AV1QsvEncoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns QSV AV1 quality arguments with an explicit ICQ value.
func (e *AV1QsvEncoder) QualityArgsWithCRF(preset string, width int, gqVal int) []string {
	var args []string
	if !e.disable10Bit.Load() {
		args = append(args, "-pix_fmt", "p010le")
	}
	args = append(args, "-global_quality", strconv.Itoa(gqVal), "-preset", qsvPreset(preset))
	return args
}

// DeviceArgs returns an empty slice.
func (e *AV1QsvEncoder) DeviceArgs(gpuIndex int) []string { return []string{} }

// IsAvailable trial-encodes a short clip to verify av1_qsv works on this GPU.
func (e *AV1QsvEncoder) IsAvailable(ffmpegPath string) bool {
	if trialEncode(ffmpegPath, "av1_qsv", "-pix_fmt", "p010le") {
		e.disable10Bit.Store(false)
		return true
	}
	if trialEncode(ffmpegPath, "av1_qsv") {
		e.disable10Bit.Store(true)
		return true
	}
	return false
}

// ParseError inspects FFmpeg stderr for QSV GPU errors.
func (e *AV1QsvEncoder) ParseError(stderr string) (bool, string) {
	return parseQsvStderr(stderr)
}
