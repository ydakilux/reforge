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
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
	EncodedPadded   bool // the encoder pads the picture, see encoder.PadsPicture
	Threads         int  // 0 = automatic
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
	windows := VerifyWindowsForContainer(opts.TotalDuration, opts.SourceContainer, opts.SourcePath)
	use4KModel := metric == MetricVMAF && opts.Width > 1920
	subsample := 3
	if opts.Width > 1920 {
		subsample = 5
	}

	nWin := len(windows)
	parallel := min(simultaneousWindows(ffmpeg.UsableCPUs(), int(running.Load()), opts.Width), nWin)
	// The first failed window stops the others.
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var (
		wg       sync.WaitGroup
		progress = windowProgress{pct: make([]int, nWin), report: opts.OnPctProgress}
		scores   = make([]float64, nWin)
		slots    = make(chan struct{}, parallel)
	)
	for i, w := range windows {
		slots <- struct{}{}
		if runCtx.Err() != nil {
			break
		}
		if opts.OnProgress != nil {
			opts.OnProgress(i+1, nWin)
		}
		wg.Go(func() {
			defer func() { <-slots }()
			score, err := verifyWindow(runCtx, opts, w, metric, opts.Threads, subsample, use4KModel, func(pct int) { progress.set(i, pct) })
			if err != nil {
				cancel(err)
				return
			}
			scores[i] = score
			progress.set(i, 100)
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ScoreResult{}, ctx.Err()
	}
	if err := context.Cause(runCtx); err != nil {
		return ScoreResult{}, err
	}
	if nWin == 0 {
		return ScoreResult{}, fmt.Errorf("no quality samples measured")
	}

	var sum float64
	for _, score := range scores {
		sum += score
	}
	return ScoreResult{
		Metric:  metric,
		Mean:    sum / float64(nWin),
		Min:     slices.Min(scores),
		Samples: nWin,
	}, nil
}

// simultaneousWindows returns how many windows of one video to measure at once.
// One FFmpeg cannot keep many cores busy, but below about 8 logical CPUs each
// more of them bring little. Above 1080p they need too much memory.
func simultaneousWindows(cpus, alreadyRunning, width int) int {
	if width > 1920 {
		return 1
	}
	return min(max(1, cpuShare(cpus, alreadyRunning+1)/measureThreads), 3)
}

// windowProgress combines the progress of windows measured at the same time.
type windowProgress struct {
	mu     sync.Mutex
	pct    []int
	report func(pct int)
}

func (p *windowProgress) set(window, pct int) {
	if p.report == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pct[window] = min(max(pct, p.pct[window]), 100)
	sum := 0
	for _, v := range p.pct {
		sum += v
	}
	p.report(sum / len(p.pct))
}

// verifyWindow measures one window of the encoded video.
func verifyWindow(ctx context.Context, opts VerifyOptions, w Window, metric Metric, threads, subsample int, use4KModel bool, onProgress func(int)) (float64, error) {
	winDur := w.DurationSec
	if winDur <= 0 {
		winDur = opts.TotalDuration
	}
	score, err := measureWindow(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, opts.EncodedPadded, w, winDur, metric, threads, subsample, use4KModel, opts.Logger, onProgress, opts.RegisterSuspend)
	if err != nil && use4KModel && ctx.Err() == nil {
		// Graceful fallback if FFmpeg lacks the built-in 4K VMAF model file.
		use4KModel = false
		score, err = measureWindow(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, opts.EncodedPadded, w, winDur, metric, threads, subsample, false, opts.Logger, onProgress, opts.RegisterSuspend)
	}
	if err != nil {
		return 0, err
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
			alt, altErr := measureWindowShifted(ctx, opts.FFmpegExe, opts.EncodedPath, opts.SourcePath, opts.EncodedPadded, w, winDur, metric, threads, subsample, use4KModel, sh[0], sh[1], opts.Logger, nil, opts.RegisterSuspend)
			if altErr == nil && alt > score {
				score = alt
				if score >= 92.0 {
					break
				}
			}
		}
		if score > origScore && opts.Logger != nil {
			opts.Logger.Debugf("VMAF window at %.0fs realigned: %.1f → %.1f", w.StartSec, origScore, score)
		}
	}
	return score, nil
}

// frameMatching returns the filter option that compares each encoded frame with
// the source frame nearest in time, or "" when FFmpeg does not offer it (before
// 5.0). The default takes the last source frame that is not later. MKV rounds
// times to the millisecond, so that is often the previous picture, and the
// score comes out far too low.
func frameMatching(ffmpegExe string) string {
	if cached, ok := frameMatchingCache.Load(ffmpegExe); ok {
		return cached.(string)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	option := ""
	// libvmaf and ssim share this option, and ssim is part of every build.
	out, err := exec.CommandContext(ctx, ffmpegExe, "-hide_banner", "-h", "filter=ssim").CombinedOutput()
	if err == nil && strings.Contains(string(out), "ts_sync_mode") {
		option = "ts_sync_mode=nearest"
	}
	frameMatchingCache.Store(ffmpegExe, option)
	return option
}

var frameMatchingCache sync.Map // ffmpegExe -> string

// measureThreads is the most VMAF threads of one measurement. More are not
// faster, and each one keeps frames in memory: a 4K measurement needs 5 GB with
// 8 threads and 11 GB with 24.
//
// It is also the number of logical CPUs from which a measurement decodes the
// source in software. Frames decoded on the GPU have to be copied back, which
// costs more than decoding on many cores; with few cores the GPU is faster.
// Both give the same pictures. Timed with 4, 8 and 24 CPUs.
const measureThreads = 8

// running counts the measurements in progress, which share the CPU.
var running atomic.Int32

// cpuShare returns the logical CPUs that one of n simultaneous measurements gets.
func cpuShare(cpus, n int) int {
	return max(1, cpus/max(1, n))
}

// ignoreColorTags removes the color tags before a comparison. An encoder can name
// colors that the source leaves out. FFmpeg would then convert one of the two
// videos, which costs several VMAF points although the pictures are the same.
const ignoreColorTags = "setparams=color_primaries=unknown:color_trc=unknown:colorspace=unknown"

func buildQualityFilter(metric Metric, threads, subsample int, use4KModel bool, matching string, encShift, srcShift int) string {
	chain := func(input, output string, shift int) string {
		trim := ""
		if shift > 0 {
			trim = fmt.Sprintf("trim=start_frame=%d,", shift)
		}
		return input + ignoreColorTags + "," + trim + "setpts=PTS-STARTPTS" + output
	}
	encChain := chain("[0:v]", "[d]", encShift)
	srcChain := chain("[1:v]", "[r]", srcShift)
	if metric == MetricVMAF {
		vmaf := fmt.Sprintf("[d][r]libvmaf=n_threads=%d:n_subsample=%d", threads, subsample)
		if use4KModel {
			vmaf += ":model=version=vmaf_4k_v0.6.1"
		}
		if matching != "" {
			vmaf += ":" + matching
		}
		return encChain + ";" + srcChain + ";" + vmaf
	}
	ssim := "[d][r]ssim"
	if matching != "" {
		ssim += "=" + matching
	}
	return encChain + ";" + srcChain + ";" + ssim
}

func measureWindow(
	ctx context.Context,
	ffmpegExe, encodedPath, sourcePath string,
	encodedPadded bool,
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
	return measureWindowShifted(ctx, ffmpegExe, encodedPath, sourcePath, encodedPadded, w, expectedDur, metric, threads, subsample, use4KModel, 0, 0, logger, onProgress, registerSuspend)
}

func measureWindowShifted(
	ctx context.Context,
	ffmpegExe, encodedPath, sourcePath string,
	encodedPadded bool,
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
	share := cpuShare(ffmpeg.UsableCPUs(), int(running.Add(1)))
	defer running.Add(-1)
	if threads <= 0 {
		threads = measureThreads
	}
	threads = min(threads, share)
	useCodecCrop := ffmpeg.SupportsApplyCropping(ffmpegExe)
	args := []string{
		"-hide_banner", "-nostats",
		"-progress", "pipe:1",
		"-export_side_data", "film_grain",
	}
	// Without the option, FFmpeg cuts off the padding named in the container.
	if useCodecCrop && !encodedPadded {
		args = append(args, "-apply_cropping", "codec")
	}
	if w.DurationSec > 0 {
		if w.StartSec > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.3f", w.StartSec))
		}
		args = append(args, "-t", fmt.Sprintf("%.3f", w.DurationSec))
	}
	args = append(args, "-i", encodedPath)
	if threads < measureThreads {
		args = append(args, "-hwaccel", "auto")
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
	args = append(args, "-i", sourcePath)

	filter := buildQualityFilter(metric, threads, subsample, use4KModel, frameMatching(ffmpegExe), encShift, srcShift)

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
	FFmpegExe     string
	SourcePath    string
	TempDir       string
	JobTag        string
	Encoder       encoder.ExtendedEncoder
	DeviceArgs    []string
	Preset        string
	Width         int
	TotalDuration float64
	TargetVMAF    float64
	MaxIterations int
	Caps          Capabilities
	Logger        *logrus.Logger
	// KeepOnGPU, when set, returns the decoding options and the quality options
	// for test encodes that keep the frames on the GPU. When such an encode does
	// not work, the usual way is used instead.
	KeepOnGPU         func(qualityArgs []string) (decodeArgs, encodeArgs []string)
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
		if w.StartSec > 0 && w.DurationSec > 0 {
			cutPath := filepath.Join(opts.TempDir, fmt.Sprintf("__vmaf_cut_%s_%d.mkv", opts.JobTag, i))
			cleanupPaths = append(cleanupPaths, cutPath)
			if cutClip(ctx, opts, refPath, cutPath, w.DurationSec) {
				refPath = cutPath
			}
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

	// The balanced preset suits most videos, so it is the best first guess.
	mid := min(max(opts.Encoder.DefaultQuality("balanced", opts.Width), low), high)
	var tried []qualityPoint
	keepOnGPU := opts.KeepOnGPU != nil
	for iter := 1; iter <= maxIter && low <= high; iter++ {
		if ctx.Err() != nil {
			return CalibrateResult{}, ctx.Err()
		}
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

			uEnc := unitBase
			encode := func(onGPU bool) (int, string) {
				return ffmpeg.Run(ctx, opts.FFmpegExe, probeArgs(opts, qArgs, refPath, encPath, onGPU), refPath, clipDurs[i], opts.Logger, func(subPct int) {
					emitPct(10 + ((uEnc*100+subPct)*89)/(totalUnits*100))
				}, opts.RegisterSuspend)
			}
			rc, stderr := encode(keepOnGPU)
			if keepOnGPU && ctx.Err() == nil && (rc != 0 || strings.Contains(stderr, "Reconfiguring filter graph")) {
				keepOnGPU = false
				rc, stderr = encode(false)
			}
			if ctx.Err() != nil {
				return CalibrateResult{}, ctx.Err()
			}
			if rc != 0 {
				_ = os.Remove(encPath)
				return CalibrateResult{}, fmt.Errorf("auto-crf probe encode failed at q=%d (rc=%d): %s", mid, rc, stderr)
			}

			uVmaf := unitBase + 1
			emitStage(fmt.Sprintf("Auto-CRF %d/%d (q=%d) · VMAF %d/%d", iter, maxIter, mid, i+1, nClips))
			emitPct(10 + (uVmaf*89)/totalUnits)
			vmafProgress := func(subPct int) {
				emitPct(10 + ((uVmaf*100+subPct)*89)/(totalUnits*100))
			}

			measure := func() (float64, error) {
				return measureWindow(ctx, opts.FFmpegExe, encPath, refPath, encoder.PadsPicture(opts.Encoder), Window{}, clipDurs[i], MetricVMAF, 0, calSubsample, use4KModel, opts.Logger, vmafProgress, opts.RegisterSuspend)
			}
			score, err := measure()
			if err != nil && keepOnGPU && ctx.Err() == nil {
				// A cropped picture comes out of the GPU in the wrong size.
				keepOnGPU = false
				if rc, _ = encode(false); rc == 0 {
					score, err = measure()
				}
			}
			if err != nil && use4KModel {
				use4KModel = false
				score, err = measure()
			}
			if st, err := os.Stat(encPath); err == nil {
				encBytes += st.Size()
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
		// Both conditions of meetsTarget, as one distance to the target.
		tried = append(tried, qualityPoint{crf: mid, margin: min(mean-target, minVMAF-(target-2.5))})
		if atQualityLimit(tried) {
			break
		}
		if low <= high {
			mid = nextCRF(tried, low, high)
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

// probeArgs returns the FFmpeg arguments that encode the clip refPath to encPath.
func probeArgs(opts CalibrateOptions, qArgs []string, refPath, encPath string, onGPU bool) []string {
	args := []string{"-hide_banner", "-y", "-nostats", "-progress", "pipe:1"}
	if onGPU {
		var decodeArgs []string
		decodeArgs, qArgs = opts.KeepOnGPU(qArgs)
		args = append(args, decodeArgs...)
	} else {
		args = append(args, "-hwaccel", "auto")
	}
	if ffmpeg.SupportsApplyCropping(opts.FFmpegExe) {
		args = append(args, "-apply_cropping", "codec")
	}
	args = append(args, "-i", refPath)
	args = append(args, opts.DeviceArgs...)
	args = append(args, "-c:v", opts.Encoder.Name())
	args = append(args, qArgs...)
	// By default the frame times are rounded to the average frame rate, which
	// moves the frames of variable frame rate videos away from their source.
	args = append(args, "-enc_time_base", "1:90000")
	return append(args, "-an", "-sn", encPath)
}

// cutClip copies the first durationSec seconds of clip to dst. A clip copied
// from the middle of a video starts at the keyframe before the wanted position,
// up to 10 seconds early, and every search round would encode and measure that
// too. It reports false when the clip has to be used as it is.
func cutClip(ctx context.Context, opts CalibrateOptions, clip, dst string, durationSec float64) bool {
	args := []string{"-hide_banner", "-y", "-nostats",
		"-t", fmt.Sprintf("%.3f", durationSec), "-i", clip, "-map", "0:v:0", "-c:v", "copy", dst}
	rc, _ := ffmpeg.Run(ctx, opts.FFmpegExe, args, clip, durationSec, opts.Logger, nil, opts.RegisterSuspend)
	st, err := os.Stat(dst)
	return rc == 0 && err == nil && st.Size() > 0
}

// qualityPoint is a tested CRF and how far its VMAF is above the target.
type qualityPoint struct {
	crf    int
	margin float64
}

// typicalVMAFStep is the usual VMAF loss per CRF step, used until two tested
// values give the real one.
const typicalVMAFStep = 0.6

// atQualityLimit reports whether the last step to a lower CRF brought next to
// nothing while the target is still missed. Very grainy videos do this: the
// encoder is at its limit and more search rounds would not reach the target.
func atQualityLimit(tried []qualityPoint) bool {
	if len(tried) < 2 {
		return false
	}
	prev, last := tried[len(tried)-2], tried[len(tried)-1]
	return last.margin < -1 && prev.crf-last.crf >= 2 && last.margin-prev.margin < 0.2
}

// nextCRF returns the CRF from low to high that should come closest to the
// target, on a straight line through the last two tested points.
func nextCRF(tried []qualityPoint, low, high int) int {
	last := tried[len(tried)-1]
	step := typicalVMAFStep
	if len(tried) > 1 {
		prev := tried[len(tried)-2]
		// Two close values can give a slope that is mostly noise.
		step = min(max((prev.margin-last.margin)/float64(last.crf-prev.crf), 0.3), 1.5)
	}
	next := last.crf + int(math.Round(last.margin/step))
	return min(max(next, low), high)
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
