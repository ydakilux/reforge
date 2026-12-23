// Package quality implements smart-sampled objective video quality verification
// (VMAF with SSIM fallback) and pre-encode Auto-CRF binary search.
package quality

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/ffmpeg"
)

// Metric identifies the objective quality filter used.
type Metric string

const (
	MetricNone Metric = ""
	MetricVMAF Metric = "vmaf"
	MetricSSIM Metric = "ssim"
)

// Capabilities records which quality filters are compiled into the active FFmpeg binary.
type Capabilities struct {
	HasVMAF bool
	HasSSIM bool
}

// PreferredMetric returns MetricVMAF when libvmaf is available, else MetricSSIM, else MetricNone.
func (c Capabilities) PreferredMetric() Metric {
	if c.HasVMAF {
		return MetricVMAF
	}
	if c.HasSSIM {
		return MetricSSIM
	}
	return MetricNone
}

// ProbeCapabilities inspects `ffmpeg -filters` to detect libvmaf and ssim support.
func ProbeCapabilities(ffmpegExe string) Capabilities {
	if ffmpegExe == "" {
		return Capabilities{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffmpegExe, "-filters", "-hide_banner")
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return Capabilities{}
	}
	return ParseFilterList(string(out))
}

// ParseFilterList extracts Capabilities from `ffmpeg -filters` stdout.
func ParseFilterList(output string) Capabilities {
	var caps Capabilities
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		for _, f := range fields {
			if f == "libvmaf" {
				caps.HasVMAF = true
			}
			if f == "ssim" {
				caps.HasSSIM = true
			}
		}
	}
	return caps
}

// Window defines one time slice [StartSec, StartSec+DurationSec] to sample.
// DurationSec == 0 means "measure the entire file from start to finish".
type Window struct {
	StartSec    float64
	DurationSec float64
}

// VerifyWindows returns representative sample windows for post-encode verification,
// skipping intro logos (first 8%) and end credits (last 10%) on long videos.
func VerifyWindows(totalDuration float64) []Window {
	if totalDuration <= 0 {
		return []Window{{StartSec: 0, DurationSec: 0}}
	}
	if totalDuration <= 90 {
		return []Window{{StartSec: 0, DurationSec: totalDuration}}
	}
	const clipLen = 15.0
	fracs := []float64{0.12, 0.26, 0.40, 0.54, 0.68, 0.82}
	return buildWindows(totalDuration, clipLen, fracs)
}

// CalibrateWindows returns 1–3 short sample windows (4s each) for pre-encode Auto-CRF search.
func CalibrateWindows(totalDuration float64) []Window {
	return CalibrateWindowsForWidth(totalDuration, 1920)
}

// CalibrateWindowsForWidth returns short sample windows (4s each) for Auto-CRF search.
// On UHD/4K sources (width > 1920), 2 windows (8s total, ~240–480 frames) are used
// instead of 3 to avoid multi-minute 4K VMAF calibration passes while still sampling
// distinct parts of the timeline.
func CalibrateWindowsForWidth(totalDuration float64, width int) []Window {
	const clipLen = 4.0
	if totalDuration <= 0 {
		return []Window{{StartSec: 0, DurationSec: clipLen}}
	}
	if totalDuration <= 15 {
		return []Window{{StartSec: 0, DurationSec: totalDuration}}
	}
	if totalDuration <= 60 || width > 1920 {
		return buildWindows(totalDuration, clipLen, []float64{0.30, 0.70})
	}
	return buildWindows(totalDuration, clipLen, []float64{0.20, 0.50, 0.75})
}

func buildWindows(totalDuration, clipLen float64, fracs []float64) []Window {
	maxEnd := totalDuration * 0.92
	if maxEnd < clipLen {
		maxEnd = totalDuration
	}
	windows := make([]Window, 0, len(fracs))
	for _, f := range fracs {
		start := totalDuration * f
		if totalDuration > 60 {
			start = math.Floor(start)
		}
		if start+clipLen > maxEnd {
			start = math.Floor(maxEnd - clipLen)
		}
		if start < 0 {
			start = 0
		}
		dur := clipLen
		if start+dur > totalDuration {
			dur = totalDuration - start
		}
		if dur <= 0.5 {
			continue
		}
		// Deduplicate overlapping windows on medium-short clips.
		if len(windows) > 0 && start < windows[len(windows)-1].StartSec+windows[len(windows)-1].DurationSec*0.5 {
			continue
		}
		windows = append(windows, Window{StartSec: start, DurationSec: dur})
	}
	if len(windows) == 0 {
		return []Window{{StartSec: 0, DurationSec: totalDuration}}
	}
	return windows
}

// ScoreResult holds aggregated quality scores across sampled windows.
type ScoreResult struct {
	Metric  Metric
	Mean    float64
	Min     float64
	Samples int
}

// VerifyOptions configures a post-encode quality verification run.
type VerifyOptions struct {
	FFmpegExe       string
	SourcePath      string
	SourceContainer string // optional FFprobe format_name (e.g. "mpegts")
	EncodedPath     string
	TotalDuration   float64
	Width           int
	Threads         int
	Caps            Capabilities
	Logger          *logrus.Logger
	RegisterSuspend func(fn func(suspend bool)) (unregister func())
	OnProgress      func(sampleIdx, totalSamples int)
	OnPctProgress   func(pct int)
}

// IsIndexlessContainer reports whether the source container lacks a reliable
// frame-accurate seek index (such as MPEG-TS or raw MPEG-PS). Fast input
// seeking (-ss before -i) into these containers lands on arbitrary keyframes
// and misaligns frames against an encoded MP4/MKV during VMAF comparison.
func IsIndexlessContainer(containerFormat, sourcePath string) bool {
	cf := strings.ToLower(strings.TrimSpace(containerFormat))
	if strings.Contains(cf, "mpegts") || cf == "mpeg" {
		return true
	}
	switch strings.ToLower(filepath.Ext(sourcePath)) {
	case ".ts", ".m2ts", ".mts", ".m2t", ".mpg", ".mpeg":
		return true
	}
	return false
}

// VerifyWindowsForContainer chooses sampling windows appropriate for the source
// container. For indexless containers (MPEG-TS/MPEG-PS), a single unseeked
// window from frame 0 is used so both streams stay frame-exact.
func VerifyWindowsForContainer(totalDuration float64, containerFormat, sourcePath string) []Window {
	if IsIndexlessContainer(containerFormat, sourcePath) {
		if totalDuration <= 0 || totalDuration <= 15.0 {
			return []Window{{StartSec: 0, DurationSec: 0}}
		}
		return []Window{{StartSec: 0, DurationSec: 15.0}}
	}
	return VerifyWindows(totalDuration)
}

var (
	reVMAFScore = regexp.MustCompile(`VMAF score:\s*([0-9]+(?:\.[0-9]+)?)`)
	reSSIMScore = regexp.MustCompile(`All:\s*([0-9]+(?:\.[0-9]+)?)`)
)

// ParseScore extracts a VMAF or SSIM score from FFmpeg stderr output.
func ParseScore(stderr string, metric Metric) (float64, bool) {
	switch metric {
	case MetricVMAF:
		matches := reVMAFScore.FindAllStringSubmatch(stderr, -1)
		if len(matches) == 0 {
			return 0, false
		}
		val, err := strconv.ParseFloat(matches[len(matches)-1][1], 64)
		return val, err == nil
	case MetricSSIM:
		matches := reSSIMScore.FindAllStringSubmatch(stderr, -1)
		if len(matches) == 0 {
			return 0, false
		}
		val, err := strconv.ParseFloat(matches[len(matches)-1][1], 64)
		return val, err == nil
	default:
		return 0, false
	}
}

// Verify measures the objective quality of EncodedPath against SourcePath using smart sampling.
func Verify(ctx context.Context, opts VerifyOptions) (ScoreResult, error) {
	metric := opts.Caps.PreferredMetric()
	if metric == MetricNone {
		return ScoreResult{}, fmt.Errorf("neither libvmaf nor ssim filter is available in ffmpeg")
	}
	threads := opts.Threads
	if threads <= 0 {
		threads = runtime.NumCPU()
		if threads < 1 {
			threads = 1
		}
	}

	windows := VerifyWindowsForContainer(opts.TotalDuration, opts.SourceContainer, opts.SourcePath)
	use4KModel := metric == MetricVMAF && opts.Width > 1920
	subsample := 3
	if opts.Width > 1920 {
		subsample = 5
	}

	var sum, minScore float64
	var count int
	nWin := len(windows)

	for i, w := range windows {
		if ctx.Err() != nil {
			return ScoreResult{}, ctx.Err()
		}
		if opts.OnProgress != nil {
			opts.OnProgress(i+1, nWin)
		}
		winDur := w.DurationSec
		if winDur <= 0 {
			winDur = opts.TotalDuration
		}
		var subProgress func(int)
		if opts.OnPctProgress != nil && nWin > 0 {
			idx := i
			subProgress = func(subPct int) {
				if subPct < 0 {
					subPct = 0
				}
				if subPct > 100 {
					subPct = 100
				}
				overall := (idx*100 + subPct) / nWin
				if overall < 1 && subPct > 0 {
					overall = 1
				}
				opts.OnPctProgress(overall)
			}
			opts.OnPctProgress((idx * 100) / nWin)
		}

		score, err := measureWindow(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, w, winDur, metric, threads, subsample, use4KModel, opts.Logger, subProgress, opts.RegisterSuspend)
		if err != nil && use4KModel {
			// Graceful fallback if FFmpeg lacks the built-in 4K VMAF model file.
			use4KModel = false
			score, err = measureWindow(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, w, winDur, metric, threads, subsample, false, opts.Logger, subProgress, opts.RegisterSuspend)
		}
		if err != nil {
			return ScoreResult{}, err
		}

		// When a sought window scores suspiciously low on VMAF, test small ±1/±2
		// frame shifts to recover from sub-frame seek-boundary mismatches (e.g.
		// edit-list start_time offsets or VFR gaps where encoded and source land
		// 1 frame apart). Shifting a genuinely low-quality encode only lowers
		// VMAF further, so taking the maximum cannot mask true degradation.
		if metric == MetricVMAF && w.StartSec > 0 && score < 88.0 {
			origScore := score
			for _, sh := range [][2]int{{1, 0}, {0, 1}, {2, 0}, {0, 2}} {
				if ctx.Err() != nil {
					break
				}
				alt, altErr := measureWindowShifted(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, w, winDur, metric, threads, subsample, use4KModel, sh[0], sh[1], opts.Logger, nil, opts.RegisterSuspend)
				if altErr == nil && alt > score {
					score = alt
					if score >= 92.0 {
						break
					}
				}
			}
			if score > origScore && opts.Logger != nil {
				opts.Logger.Debugf("VMAF window %d/%d realigned: %.1f → %.1f", i+1, nWin, origScore, score)
			}
		}

		sum += score
		if count == 0 || score < minScore {
			minScore = score
		}
		count++
	}
	if opts.OnPctProgress != nil {
		opts.OnPctProgress(100)
	}

	if count == 0 {
		return ScoreResult{}, fmt.Errorf("no quality samples measured")
	}

	return ScoreResult{
		Metric:  metric,
		Mean:    sum / float64(count),
		Min:     minScore,
		Samples: count,
	}, nil
}

func buildQualityFilter(metric Metric, threads, subsample int, use4KModel bool, encShift, srcShift int) string {
	encChain := "[0:v]setpts=PTS-STARTPTS[d]"
	if encShift > 0 {
		encChain = fmt.Sprintf("[0:v]trim=start_frame=%d,setpts=PTS-STARTPTS[d]", encShift)
	}
	srcChain := "[1:v]setpts=PTS-STARTPTS[r]"
	if srcShift > 0 {
		srcChain = fmt.Sprintf("[1:v]trim=start_frame=%d,setpts=PTS-STARTPTS[r]", srcShift)
	}
	if metric == MetricVMAF {
		vmaf := fmt.Sprintf("[d][r]libvmaf=n_threads=%d:n_subsample=%d", threads, subsample)
		if use4KModel {
			vmaf += ":model=version=vmaf_4k_v0.6.1"
		}
		return encChain + ";" + srcChain + ";" + vmaf
	}
	return encChain + ";" + srcChain + ";[d][r]ssim"
}

func measureWindow(
	ctx context.Context,
	ffmpegExe, encodedPath, sourcePath string,
	w Window,
	expectedDur float64,
	metric Metric,
	threads int,
	subsample int,
	use4KModel bool,
	logger *logrus.Logger,
	onProgress func(int),
	registerSuspend func(fn func(bool)) func(),
) (float64, error) {
	return measureWindowShifted(ctx, ffmpegExe, encodedPath, sourcePath, w, expectedDur, metric, threads, subsample, use4KModel, 0, 0, logger, onProgress, registerSuspend)
}

func measureWindowShifted(
	ctx context.Context,
	ffmpegExe, encodedPath, sourcePath string,
	w Window,
	expectedDur float64,
	metric Metric,
	threads int,
	subsample int,
	use4KModel bool,
	encShift int,
	srcShift int,
	logger *logrus.Logger,
	onProgress func(int),
	registerSuspend func(fn func(bool)) func(),
) (float64, error) {
	if subsample <= 0 {
		subsample = 3
	}
	useCodecCrop := ffmpeg.SupportsApplyCropping(ffmpegExe)
	args := []string{
		"-hide_banner", "-nostats",
		"-progress", "pipe:1",
		"-export_side_data", "film_grain",
	}
	if useCodecCrop {
		args = append(args, "-apply_cropping", "codec")
	}
	if w.DurationSec > 0 {
		if w.StartSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", w.StartSec))
		}
		args = append(args, "-t", fmt.Sprintf("%.3f", w.DurationSec))
	}
	args = append(args, "-i", encodedPath)
	args = append(args, "-hwaccel", "auto")
	if useCodecCrop {
		args = append(args, "-apply_cropping", "codec")
	}
	if w.DurationSec > 0 {
		if w.StartSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", w.StartSec))
		}
		args = append(args, "-t", fmt.Sprintf("%.3f", w.DurationSec))
	}
	args = append(args, "-i", sourcePath)

	filter := buildQualityFilter(metric, threads, subsample, use4KModel, encShift, srcShift)

	args = append(args, "-lavfi", filter, "-f", "null", "-")

	rc, stderr := ffmpeg.Run(ctx, ffmpegExe, args, encodedPath, expectedDur, logger, onProgress, registerSuspend)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if rc != 0 {
		return 0, fmt.Errorf("ffmpeg %s exited with %d: %s", metric, rc, stderr)
	}
	score, ok := ParseScore(stderr, metric)
	if !ok {
		return 0, fmt.Errorf("could not parse %s score from ffmpeg output", metric)
	}
	return score, nil
}

// CalibrateOptions configures pre-encode Auto-CRF binary search.
type CalibrateOptions struct {
	FFmpegExe         string
	SourcePath        string
	TempDir           string
	JobTag            string
	Encoder           encoder.ExtendedEncoder
	DeviceArgs        []string
	Preset            string
	Width             int
	TotalDuration     float64
	TargetVMAF        float64
	MaxIterations     int
	Caps              Capabilities
	Logger            *logrus.Logger
	RegisterSuspend   func(fn func(suspend bool)) (unregister func())
	OnAttempt         func(iter, maxIter, crf int)
	OnStage           func(stage string)
	OnPctProgress     func(pct int)
	OnIterationResult func(iter, maxIter, crf int, meanVMAF, minVMAF float64)
}

// CalibrateResult holds the outcome of Auto-CRF binary search.
type CalibrateResult struct {
	OptimalCRF         int
	EstimatedVMAF      float64
	MinSampleVMAF      float64
	NotBeneficialAbort bool
	Iterations         int
}

// FindOptimalCRF performs bounded binary search (up to 4 iterations by default)
// over short extracted video clips to find the highest CRF/CQ value (smallest file)
// that achieves TargetVMAF. It compares video-only encoded clip bytes against
// video-only stream-copied source clip bytes to detect already-optimal files early.
func FindOptimalCRF(ctx context.Context, opts CalibrateOptions) (CalibrateResult, error) {
	if !opts.Caps.HasVMAF {
		return CalibrateResult{
			OptimalCRF: opts.Encoder.DefaultQuality("high_quality", opts.Width),
		}, fmt.Errorf("libvmaf not available for Auto-CRF")
	}

	maxIter := opts.MaxIterations
	if maxIter <= 0 {
		maxIter = 4
	}
	target := opts.TargetVMAF
	if target <= 0 {
		target = 95.0
	}
	threads := runtime.NumCPU()
	if threads < 1 {
		threads = 1
	}

	windows := CalibrateWindowsForWidth(opts.TotalDuration, opts.Width)
	nWin := len(windows)
	refClips := make([]string, 0, nWin)
	clipDurs := make([]float64, 0, nWin)
	var cleanupPaths []string
	defer func() {
		for _, p := range cleanupPaths {
			_ = os.Remove(p)
		}
	}()

	emitStage := func(s string) {
		if opts.OnStage != nil {
			opts.OnStage(s)
		}
	}
	emitPct := func(pct int) {
		if opts.OnPctProgress != nil {
			if pct < 0 {
				pct = 0
			}
			if pct > 99 {
				pct = 99
			}
			opts.OnPctProgress(pct)
		}
	}

	// Step 1: Extract video-only reference clips once via stream copy (-c:v copy).
	// Extraction accounts for 0% -> 10% of the calibration progress bar.
	var refVideoBytes int64
	for i, w := range windows {
		if ctx.Err() != nil {
			return CalibrateResult{}, ctx.Err()
		}
		emitStage(fmt.Sprintf("Auto-CRF · clip %d/%d", i+1, nWin))
		emitPct((i*10)/nWin + 1)

		refPath := filepath.Join(opts.TempDir, fmt.Sprintf("__vmaf_ref_%s_%d.mkv", opts.JobTag, i))
		cleanupPaths = append(cleanupPaths, refPath)

		copyArgs := []string{"-hide_banner", "-y", "-nostats", "-progress", "pipe:1"}
		if ffmpeg.SupportsApplyCropping(opts.FFmpegExe) {
			copyArgs = append(copyArgs, "-apply_cropping", "codec")
		}
		if w.DurationSec > 0 && w.StartSec > 0 {
			copyArgs = append(copyArgs, "-noaccurate_seek", "-ss", fmt.Sprintf("%.3f", w.StartSec))
		}
		copyArgs = append(copyArgs, "-i", opts.SourcePath)
		if w.DurationSec > 0 {
			copyArgs = append(copyArgs, "-t", fmt.Sprintf("%.3f", w.DurationSec))
		}
		copyArgs = append(copyArgs, "-map", "0:v:0", "-c:v", "copy", "-avoid_negative_ts", "make_zero", "-an", "-sn", refPath)

		clipIdx := i
		rc, stderr := ffmpeg.Run(ctx, opts.FFmpegExe, copyArgs, opts.SourcePath, w.DurationSec, opts.Logger, func(subPct int) {
			emitPct((clipIdx*100+subPct)*10/(nWin*100) + 1)
		}, opts.RegisterSuspend)
		if ctx.Err() != nil {
			return CalibrateResult{}, ctx.Err()
		}
		if rc != 0 {
			return CalibrateResult{}, fmt.Errorf("extract calibration clip %d failed (rc=%d): %s", i, rc, stderr)
		}
		st, err := os.Stat(refPath)
		if err != nil || st.Size() == 0 {
			return CalibrateResult{}, fmt.Errorf("calibration clip %d empty or missing", i)
		}
		refVideoBytes += st.Size()
		refClips = append(refClips, refPath)
		dur := w.DurationSec
		if dur <= 0 {
			dur = 4.0
		}
		clipDurs = append(clipDurs, dur)
	}

	low, high := opts.Encoder.SearchBounds()
	use4KModel := opts.Width > 1920
	calSubsample := 5
	if opts.Width > 1920 {
		calSubsample = 8
	}

	speedPreset := opts.Preset
	if strings.EqualFold(speedPreset, "auto_vmaf") || speedPreset == "" {
		speedPreset = "balanced"
	}

	type probeOutcome struct {
		crf      int
		meanVMAF float64
		minVMAF  float64
		encBytes int64
	}
	var (
		bestValid    *probeOutcome // highest CRF meeting target
		bestFallback *probeOutcome // highest VMAF seen (lowest CRF) if noisy source caps VMAF < target
	)

	// Binary search iterations account for 10% -> 99% of the calibration progress bar.
	nClips := len(refClips)
	totalUnits := maxIter * nClips * 2 // per clip: 1 encode unit + 1 VMAF unit
	if totalUnits < 1 {
		totalUnits = 1
	}

	for iter := 1; iter <= maxIter && low <= high; iter++ {
		if ctx.Err() != nil {
			return CalibrateResult{}, ctx.Err()
		}
		mid := (low + high) / 2
		if opts.OnAttempt != nil {
			opts.OnAttempt(iter, maxIter, mid)
		}

		qArgs := opts.Encoder.QualityArgsWithCRF(speedPreset, opts.Width, mid)
		var vmafSum, minVMAF float64
		var encBytes int64

		for i, refPath := range refClips {
			if ctx.Err() != nil {
				return CalibrateResult{}, ctx.Err()
			}
			unitBase := (iter-1)*nClips*2 + i*2
			emitStage(fmt.Sprintf("Auto-CRF %d/%d (q=%d) · enc %d/%d", iter, maxIter, mid, i+1, nClips))
			emitPct(10 + (unitBase*89)/totalUnits)

			encPath := filepath.Join(opts.TempDir, fmt.Sprintf("__vmaf_enc_%s_%d_%d.mkv", opts.JobTag, iter, i))
			cleanupPaths = append(cleanupPaths, encPath)

			encArgs := []string{"-hide_banner", "-y", "-nostats", "-progress", "pipe:1", "-hwaccel", "auto"}
			if ffmpeg.SupportsApplyCropping(opts.FFmpegExe) {
				encArgs = append(encArgs, "-apply_cropping", "codec")
			}
			encArgs = append(encArgs, "-i", refPath)
			if len(opts.DeviceArgs) > 0 {
				encArgs = append(encArgs, opts.DeviceArgs...)
			}
			encArgs = append(encArgs, "-c:v", opts.Encoder.Name())
			encArgs = append(encArgs, qArgs...)
			encArgs = append(encArgs, "-an", "-sn", encPath)

			uEnc := unitBase
			rc, stderr := ffmpeg.Run(ctx, opts.FFmpegExe, encArgs, refPath, clipDurs[i], opts.Logger, func(subPct int) {
				emitPct(10 + ((uEnc*100+subPct)*89)/(totalUnits*100))
			}, opts.RegisterSuspend)
			if ctx.Err() != nil {
				return CalibrateResult{}, ctx.Err()
			}
			if rc != 0 {
				_ = os.Remove(encPath)
				return CalibrateResult{}, fmt.Errorf("auto-crf probe encode failed at q=%d (rc=%d): %s", mid, rc, stderr)
			}

			if st, err := os.Stat(encPath); err == nil {
				encBytes += st.Size()
			}

			uVmaf := unitBase + 1
			emitStage(fmt.Sprintf("Auto-CRF %d/%d (q=%d) · VMAF %d/%d", iter, maxIter, mid, i+1, nClips))
			emitPct(10 + (uVmaf*89)/totalUnits)
			vmafProgress := func(subPct int) {
				emitPct(10 + ((uVmaf*100+subPct)*89)/(totalUnits*100))
			}

			score, err := measureWindow(ctx, opts.FFmpegExe, encPath, refPath, Window{}, clipDurs[i], MetricVMAF, threads, calSubsample, use4KModel, opts.Logger, vmafProgress, opts.RegisterSuspend)
			if err != nil && use4KModel {
				use4KModel = false
				score, err = measureWindow(ctx, opts.FFmpegExe, encPath, refPath, Window{}, clipDurs[i], MetricVMAF, threads, calSubsample, false, opts.Logger, vmafProgress, opts.RegisterSuspend)
			}
			_ = os.Remove(encPath)
			if err != nil {
				return CalibrateResult{}, err
			}

			vmafSum += score
			if i == 0 || score < minVMAF {
				minVMAF = score
			}
		}

		mean := vmafSum / float64(nClips)
		if opts.OnIterationResult != nil {
			opts.OnIterationResult(iter, maxIter, mid, mean, minVMAF)
		}
		cur := &probeOutcome{crf: mid, meanVMAF: mean, minVMAF: minVMAF, encBytes: encBytes}

		if bestFallback == nil || cur.meanVMAF > bestFallback.meanVMAF {
			bestFallback = cur
		}

		meetsTarget := mean >= target-0.5 && minVMAF >= target-3.0
		if meetsTarget {
			if bestValid == nil || cur.crf > bestValid.crf {
				bestValid = cur
			}
			// Sweet spot hit — stop searching early!
			if mean <= target+1.2 {
				return finalizeCalibration(cur.crf, cur.meanVMAF, cur.minVMAF, cur.encBytes, refVideoBytes, iter), nil
			}
			// Quality is higher than needed -> try higher CRF (more compression).
			low = mid + 1
		} else {
			// Quality below target -> need lower CRF (better quality).
			high = mid - 1
		}
	}

	chosen := bestValid
	if chosen == nil {
		chosen = bestFallback
	}
	if chosen == nil {
		return CalibrateResult{OptimalCRF: opts.Encoder.DefaultQuality("high_quality", opts.Width)}, nil
	}

	return finalizeCalibration(chosen.crf, chosen.meanVMAF, chosen.minVMAF, chosen.encBytes, refVideoBytes, maxIter), nil
}

func finalizeCalibration(crf int, meanVMAF, minVMAF float64, encBytes, refBytes int64, iterations int) CalibrateResult {
	notBenef := refBytes > 0 && encBytes > 0 && float64(encBytes) > float64(refBytes)*1.05
	return CalibrateResult{
		OptimalCRF:         crf,
		EstimatedVMAF:      meanVMAF,
		MinSampleVMAF:      minVMAF,
		NotBeneficialAbort: notBenef,
		Iterations:         iterations,
	}
}
