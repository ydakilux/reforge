package encoder

import (
	"fmt"
	"strconv"
	"sync/atomic"
)

// svtAV1CRFTable maps [quality_preset][resolution_band] to SVT-AV1 CRF values.
// Bands: SD (≤1024), 720p (≤1280), 1080p (≤1920), 4K (>1920).
var svtAV1CRFTable = qualityTable{
	{20, 22, 24, 26}, // high_quality (cinema visual transparency)
	{24, 26, 28, 30}, // balanced
	{28, 30, 32, 35}, // space_saver
}

// svtAV1PresetTable maps [quality_preset][resolution_band] to SVT-AV1 speed presets (0-13).
// Scaling speed preset with resolution prevents 4K CPU encodes from dropping to
// impractical speeds while sacrificing <3-4% compression efficiency.
var svtAV1PresetTable = qualityTable{
	{4, 4, 5, 6}, // high_quality
	{5, 6, 6, 7}, // balanced
	{6, 7, 8, 8}, // space_saver
}

// maxFilmGrainPreset is the highest SVT-AV1 preset allowed when film-grain synthesis
// is enabled; SVT-AV1 v4.2+ warns of excessive compute overhead above preset 6.
const maxFilmGrainPreset = 6

// SvtAV1Encoder implements Encoder for the libsvtav1 (CPU AV1 10-bit) codec.
type SvtAV1Encoder struct {
	filmGrain atomic.Int32
}

// NewSvtAV1Encoder creates a new SVT-AV1 encoder with an optional film-grain level (0-50).
func NewSvtAV1Encoder(filmGrain ...int) *SvtAV1Encoder {
	enc := &SvtAV1Encoder{}
	if len(filmGrain) > 0 {
		enc.SetFilmGrain(filmGrain[0])
	}
	return enc
}

// SetFilmGrain updates the AV1 film-grain synthesis level (clamped to 0..50).
func (e *SvtAV1Encoder) SetFilmGrain(level int) {
	if level < 0 {
		level = 0
	}
	if level > 50 {
		level = 50
	}
	e.filmGrain.Store(int32(level))
}

// FilmGrain returns the currently configured film-grain synthesis level.
func (e *SvtAV1Encoder) FilmGrain() int {
	return int(e.filmGrain.Load())
}

// Name returns the FFmpeg codec name for SVT-AV1.
func (e *SvtAV1Encoder) Name() string {
	return "libsvtav1"
}

// Codec returns CodecAV1.
func (e *SvtAV1Encoder) Codec() CodecFamily {
	return CodecAV1
}

// IsCPU returns true for software encoding.
func (e *SvtAV1Encoder) IsCPU() bool {
	return true
}

// DefaultQuality returns the preset CRF value for the given resolution width.
func (e *SvtAV1Encoder) DefaultQuality(preset string, width int) int {
	return qualityValue(preset, width, svtAV1CRFTable)
}

// SearchBounds returns the Auto-CRF search interval [minCRF, maxCRF] for SVT-AV1.
func (e *SvtAV1Encoder) SearchBounds() (int, int) {
	return 16, 38
}

// SpeedPreset returns the SVT-AV1 speed preset for the given quality preset and width,
// automatically capped at 6 when film-grain synthesis is active.
func (e *SvtAV1Encoder) SpeedPreset(preset string, width int) int {
	p := qualityValue(preset, width, svtAV1PresetTable)
	if e.FilmGrain() > 0 && p > maxFilmGrainPreset {
		p = maxFilmGrainPreset
	}
	return p
}

// QualityArgs returns 10-bit SVT-AV1 arguments with psycho-visual tuning and 2D (CRF, preset) scaling.
func (e *SvtAV1Encoder) QualityArgs(preset string, width int) []string {
	return e.QualityArgsWithCRF(preset, width, e.DefaultQuality(preset, width))
}

// QualityArgsWithCRF returns 10-bit SVT-AV1 arguments using an explicit CRF value.
func (e *SvtAV1Encoder) QualityArgsWithCRF(preset string, width int, crf int) []string {
	svtPreset := e.SpeedPreset(preset, width)
	svtParams := "tune=0:enable-qm=1:qm-min=0"
	if fg := e.FilmGrain(); fg > 0 {
		svtParams = fmt.Sprintf("%s:film-grain=%d", svtParams, fg)
	}
	return []string{
		"-pix_fmt", "yuv420p10le",
		"-crf", strconv.Itoa(crf),
		"-preset", strconv.Itoa(svtPreset),
		"-svtav1-params", svtParams,
	}
}

// DeviceArgs returns an empty slice; CPU encoding has no device selection.
func (e *SvtAV1Encoder) DeviceArgs(gpuIndex int) []string {
	return []string{}
}

// IsAvailable trial-encodes a 1-frame clip to verify FFmpeg was built with libsvtav1.
func (e *SvtAV1Encoder) IsAvailable(ffmpegPath string) bool {
	return trialEncode(ffmpegPath, "libsvtav1")
}

// ParseError always returns false; CPU encoding does not produce GPU-specific errors.
func (e *SvtAV1Encoder) ParseError(stderr string) (bool, string) {
	return false, ""
}
