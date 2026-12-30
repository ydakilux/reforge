// Package detect probes FFmpeg for available GPU encoders via trial encodes
// and selects the best one based on a fixed priority order.
package detect

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/encoder"
)

// GPUInfo describes a single encoder (GPU or CPU) and whether it passed the trial encode.
type GPUInfo struct {
	Name          string
	Encoder       string
	DeviceIndex   int
	Available     bool
	TrialEncodeMs int64
	Missing       []encoder.Option // options of a normal encode that the GPU lacks
}

// DetectionResult aggregates all probed encoders, the auto-selected preferred encoder, and the CPU fallback.
type DetectionResult struct {
	Available   []GPUInfo
	Preferred   GPUInfo
	CPUFallback GPUInfo
}

var knownEncoders = []struct {
	encoder     string
	name        string
	deviceIndex int
}{
	{"hevc_nvenc", "NVIDIA NVENC", 0},
	{"hevc_amf", "AMD AMF", 0},
	{"hevc_qsv", "Intel QSV", 0},
}

var knownAV1Encoders = []struct {
	encoder     string
	name        string
	deviceIndex int
}{
	{"av1_nvenc", "NVIDIA NVENC AV1", 0},
	{"av1_amf", "AMD AMF AV1", 0},
	{"av1_qsv", "Intel QSV AV1", 0},
}

// PriorityOrder returns the HEVC encoder preference order: NVENC > AMF > QSV > libx265.
func PriorityOrder() []string {
	return []string{"hevc_nvenc", "hevc_amf", "hevc_qsv", "libx265"}
}

// AV1PriorityOrder returns the AV1 encoder preference order: NVENC > AMF > QSV > libsvtav1.
func AV1PriorityOrder() []string {
	return []string{"av1_nvenc", "av1_amf", "av1_qsv", "libsvtav1"}
}

// SelectBest picks the highest-priority available HEVC encoder from result, falling back to CPU.
func SelectBest(result *DetectionResult) GPUInfo {
	return selectByPriority(result, PriorityOrder())
}

// SelectBestAV1 picks the highest-priority available AV1 encoder from result, falling back to CPU.
func SelectBestAV1(result *DetectionResult) GPUInfo {
	return selectByPriority(result, AV1PriorityOrder())
}

func selectByPriority(result *DetectionResult, priority []string) GPUInfo {
	lookup := make(map[string]GPUInfo, len(result.Available))
	for _, info := range result.Available {
		lookup[info.Encoder] = info
	}

	for _, enc := range priority {
		if info, ok := lookup[enc]; ok && info.Available {
			return info
		}
	}

	return result.CPUFallback
}

// DetectEncoders probes all known GPU encoders via FFmpeg trial encodes and returns a DetectionResult with availability status for each.
func DetectEncoders(ffmpegPath string, logger *logrus.Logger) (*DetectionResult, error) {
	cpuFallback := GPUInfo{
		Name:        "CPU x265",
		Encoder:     "libx265",
		DeviceIndex: -1,
		Available:   true,
	}

	logger.Infof("Querying FFmpeg for registered encoders (%s)…", ffmpegPath)
	candidates := listEncoders(ffmpegPath, logger)

	var available []GPUInfo
	for _, known := range knownEncoders {
		info := GPUInfo{
			Name:        known.name,
			Encoder:     known.encoder,
			DeviceIndex: known.deviceIndex,
			Available:   false,
		}

		if candidates[known.encoder] {
			logger.Infof("  %-14s  listed by FFmpeg — running trial encode…", known.encoder)
			probed := trialEncode(ffmpegPath, known.encoder, logger)
			info.Available = probed.Available
			info.TrialEncodeMs = probed.TrialEncodeMs
			info.Missing = probed.Missing
		} else {
			logger.Infof("  %-14s  not listed by FFmpeg — skipped", known.encoder)
		}

		available = append(available, info)
	}
	available = append(available, cpuFallback)

	result := &DetectionResult{
		Available:   available,
		CPUFallback: cpuFallback,
	}
	result.Preferred = SelectBest(result)

	return result, nil
}

// DetectAV1Encoders probes all known AV1 GPU encoders plus libsvtav1 via FFmpeg
// trial encodes and returns a DetectionResult with availability status for each.
func DetectAV1Encoders(ffmpegPath string, logger *logrus.Logger) (*DetectionResult, error) {
	candidates := listAV1Encoders(ffmpegPath, logger)

	svtAvail := false
	var svtMs int64
	if candidates["libsvtav1"] {
		probed := trialEncode(ffmpegPath, "libsvtav1", logger)
		svtAvail = probed.Available
		svtMs = probed.TrialEncodeMs
	}
	cpuFallback := GPUInfo{
		Name:          "CPU SVT-AV1",
		Encoder:       "libsvtav1",
		DeviceIndex:   -1,
		Available:     svtAvail,
		TrialEncodeMs: svtMs,
	}

	var available []GPUInfo
	for _, known := range knownAV1Encoders {
		info := GPUInfo{
			Name:        known.name,
			Encoder:     known.encoder,
			DeviceIndex: known.deviceIndex,
			Available:   false,
		}
		if candidates[known.encoder] {
			logger.Infof("  %-14s  listed by FFmpeg — running trial encode…", known.encoder)
			probed := trialEncode(ffmpegPath, known.encoder, logger)
			info.Available = probed.Available
			info.TrialEncodeMs = probed.TrialEncodeMs
			info.Missing = probed.Missing
		} else {
			logger.Infof("  %-14s  not listed by FFmpeg — skipped", known.encoder)
		}
		available = append(available, info)
	}
	available = append(available, cpuFallback)

	result := &DetectionResult{
		Available:   available,
		CPUFallback: cpuFallback,
	}
	result.Preferred = SelectBestAV1(result)
	return result, nil
}

func listAV1Encoders(ffmpegPath string, logger *logrus.Logger) map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffmpegPath, "-encoders", "-hide_banner")
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.Warnf("Failed to list AV1 encoders: %v", err)
		return make(map[string]bool)
	}
	return parseAV1EncoderList(string(output))
}

func parseAV1EncoderList(output string) map[string]bool {
	targets := []string{"av1_nvenc", "av1_amf", "av1_qsv", "libsvtav1"}
	found := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, target := range targets {
			if strings.Contains(trimmed, target) {
				found[target] = true
			}
		}
	}
	return found
}

func listEncoders(ffmpegPath string, logger *logrus.Logger) map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffmpegPath, "-encoders", "-hide_banner")
	output, err := cmd.CombinedOutput()
	if err != nil {
		logger.Warnf("Failed to list encoders: %v", err)
		return make(map[string]bool)
	}

	return parseEncoderList(string(output))
}

func parseEncoderList(output string) map[string]bool {
	targets := map[string]bool{
		"hevc_nvenc": false,
		"hevc_amf":   false,
		"hevc_qsv":   false,
		"libx265":    false,
	}

	found := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		for target := range targets {
			if strings.Contains(trimmed, target) {
				found[target] = true
			}
		}
	}

	return found
}

// trialEncode tests an encoder. GPU encoders are tested with the arguments of a
// real conversion, because a simpler test accepts cards that then fail.
func trialEncode(ffmpegPath string, encoderName string, logger *logrus.Logger) GPUInfo {
	info := GPUInfo{Encoder: encoderName}

	reg := encoder.NewRegistry()
	encoder.RegisterAll(reg, 0)
	enc, ok := reg.Get(encoderName)
	if !ok {
		return info
	}

	start := time.Now()
	gpu, isGPU := enc.(encoder.GPUEncoder)
	if isGPU {
		if err := encoder.Probe(ffmpegPath, gpu); err != nil {
			logger.Infof("  %-14s  trial encode FAILED (%dms)", encoderName, time.Since(start).Milliseconds())
			logger.Debugf("  %v", err)
			return info
		}
		info.Missing = gpu.Missing()
	} else if !enc.IsAvailable(ffmpegPath) {
		logger.Infof("  %-14s  trial encode FAILED (%dms)", encoderName, time.Since(start).Milliseconds())
		return info
	}

	info.Available = true
	info.TrialEncodeMs = time.Since(start).Milliseconds()
	logger.Infof("  %-14s  trial encode OK (%dms)", encoderName, info.TrialEncodeMs)
	if len(info.Missing) > 0 {
		logger.Infof("  %-14s  this GPU lacks %v — encoding without", encoderName, info.Missing)
	}
	return info
}
