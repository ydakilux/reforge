// Package converter handles the FFmpeg conversion of a single video Job,
// including output path construction, temp-file management, fallback to CPU,
// and stats updates.
package converter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/fallback"
	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/logging"
	"github.com/ydakilux/reforge/internal/outcome"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
)

const (
	// OutputDirName is the top-level output directory created on the target drive.
	OutputDirName = "REFORGED"
	// TempFilePrefix is prepended to temporary files during conversion.
	TempFilePrefix = "__tmp__"
)

// Converter executes video conversion jobs.
type Converter struct {
	Config              *types.Config
	ExecDir             string
	SelectedEncoder     encoder.Encoder
	EncoderRegistry     *encoder.Registry
	FallbackManager     *fallback.FallbackManager
	DB                  database.Store
	UI                  *tui.UI
	Stats               *types.Stats
	Ctrl                *pipeline.Controller
	OutputDriveOverride string
	Log                 *logrus.Logger
	// RunID, when non-zero, is stamped onto every conversion record this
	// converter writes so they can be grouped under a single run row.
	RunID int64
	// GPUSlots, when non-nil, caps concurrent encodes per GPU. Nil means no cap.
	GPUSlots *pipeline.GPUSlots
	// QualityCaps holds pre-probed libvmaf/ssim support. When QualityProbed is
	// false, Process probes FFmpeg lazily once on demand.
	QualityCaps   quality.Capabilities
	QualityProbed bool
	probeOnce     sync.Once
	// OnDriveFull, when non-nil, is called when files start to wait because a
	// drive is full: once, until all of them have continued.
	OnDriveFull func()
	space       spaceGuard
}

func (c *Converter) capabilities(ffmpegExe string) quality.Capabilities {
	if c.QualityProbed {
		return c.QualityCaps
	}
	c.probeOnce.Do(func() {
		c.QualityCaps = quality.ProbeCapabilities(ffmpegExe)
		c.QualityProbed = true
	})
	return c.QualityCaps
}

// Process converts a single job. It is safe to call from multiple goroutines.
func (c *Converter) Process(ctx context.Context, job types.Job, dryRun bool) {
	fileName := filepath.Base(job.FilePath)

	// Debug-level: these appear in the log file but not in the TUI viewport,
	// keeping the viewport clean for completion lines only.
	c.Log.Debugf("Converting [%d/%d]: %s (%dp)", job.FileNumber, job.TotalFiles, fileName, job.Height)
	if strings.ToLower(filepath.Ext(job.FilePath)) == ".mkv" {
		c.Log.Debugf("  Format: MKV (preserving all audio/subtitle streams & metadata)")
	}

	if dryRun {
		c.Log.Info(i18n.T("[DRY RUN] Would convert: %s (%dp)", fileName, job.Height))
		return
	}

	jobID := c.UI.StartJob(fileName, job.FileNumber, job.TotalFiles, job.Height, job.DurationSeconds)
	onProgress := func(pct int) { c.UI.UpdateProgress(jobID, pct) }

	// Build output paths
	baseDirName := filepath.Base(job.BaseDir)
	fileDir := filepath.Dir(job.FilePath)
	relPath, err := filepath.Rel(job.BaseDir, fileDir)
	if err != nil || relPath == "." {
		relPath = ""
	}
	var fullRelPath string
	if relPath == "" {
		fullRelPath = baseDirName
	} else {
		fullRelPath = filepath.Join(baseDirName, relPath)
	}
	sanitized := fileutil.SanitizeFolderName(fullRelPath)

	outputRoot := job.DriveRoot
	if c.OutputDriveOverride != "" {
		outputRoot = c.OutputDriveOverride
	}

	finalDir := filepath.Join(outputRoot, OutputDirName, sanitized)

	// Determine temp directory
	var tempDir string
	if c.Config.TempDirectory != "" {
		if _, err := os.Stat(c.Config.TempDirectory); err == nil {
			tempDir = filepath.Join(c.Config.TempDirectory, sanitized)
		}
	}
	if tempDir == "" {
		tempDir = filepath.Join(outputRoot, OutputDirName, "_TEMP", sanitized)
	}

	// Wait for room before spending hours on a file that would not fit. The new
	// file usually has half the size; if it needs more, see encode below.
	writePaths := []string{outputRoot}
	if c.Config.TempDirectory != "" {
		writePaths = append(writePaths, c.Config.TempDirectory)
	}
	cancelled := func(tempPath string) {
		c.Log.Info(i18n.T("Conversion cancelled: %s", fileName))
		c.UI.CompleteError(jobID, "", i18n.T("■ Stopped [%d/%d] %s", job.FileNumber, job.TotalFiles, fileName))
		c.removeTemp(tempPath)
	}
	releaseSpace, ok := c.waitForSpace(ctx, jobID, fileName, writePaths, job.OriginalSize/2)
	defer func() { releaseSpace() }()
	if !ok {
		cancelled("")
		return
	}

	if err := os.MkdirAll(tempDir, 0755); err != nil {
		c.Log.Error(i18n.T("Reforge could not create its working folder %s: %s.", tempDir, fileutil.Reason(err)))
		c.failJob(ctx, jobID, job, fileName, "mkdir_temp_failed")
		return
	}

	hash8 := job.FileHash
	if len(hash8) > 8 {
		hash8 = hash8[:8]
	}

	// Determine output extension
	inputExt := strings.ToLower(filepath.Ext(job.FilePath))
	outputExt := ".mp4"
	if inputExt == ".mkv" {
		outputExt = ".mkv"
	}

	// FileNumber keeps the temp name unique even if two jobs share a hash and folder.
	tempPath := filepath.Join(tempDir, fmt.Sprintf("%s%s_%d%s", TempFilePrefix, hash8, job.FileNumber, outputExt))

	ffmpegExe := config.ResolveExecutable(c.Config.FFmpegPath, config.ExeName("ffmpeg"), c.ExecDir)

	// After a GPU failure, files go straight to the matching codec family's CPU
	// encoder (libsvtav1 for AV1, libx265 for HEVC) until the GPU works again.
	activeEnc := c.SelectedEncoder
	encoderName := c.Config.VideoEncoder
	if activeEnc != nil && encoderName == "" {
		encoderName = activeEnc.Name()
	}
	isCPU := encoder.IsCPU(activeEnc) || encoderName == "libx265" || encoderName == "libsvtav1"
	onCPU := !isCPU && c.FallbackManager != nil && !c.FallbackManager.BackToGPU(func() error {
		args := slices.Concat(activeEnc.DeviceArgs(job.GPUIndex), activeEnc.QualityArgs("balanced", job.Width))
		return encoder.Works(ctx, ffmpegExe, activeEnc, args)
	})
	if !isCPU && !onCPU && job.VideoInfo != nil && encoder.LosesBitDepth(activeEnc, job.VideoInfo.PixelFormat) {
		c.Log.Info(i18n.T("%s encodes only 8 bits per color on this GPU — using the CPU for %s, which has more", encoderName, fileName))
		onCPU = true
	}
	if onCPU {
		fbName := encoder.CPUFallbackName(activeEnc)
		cpuEncoder, ok := c.EncoderRegistry.Get(fbName)
		if !ok && fbName != "libx265" {
			fbName = "libx265"
			cpuEncoder, ok = c.EncoderRegistry.Get(fbName)
		}
		if !ok {
			c.Log.Error(i18n.T("The FFmpeg on this PC lacks %s, so %s cannot be converted. Install the full version of FFmpeg.", fbName, fileName))
			c.failJob(ctx, jobID, job, fileName, "cpu_encoder_missing")
			return
		}
		activeEnc = cpuEncoder
		encoderName = fbName
		isCPU = true
	}

	// Reserve a per-GPU slot so a GPU never runs more than MaxEncodesPerGPU
	// encodes at once; the granted GPU may differ from the pre-assigned one.
	releaseSlot := func() {}
	gpuIndex := job.GPUIndex
	if !isCPU {
		var slotErr error
		gpuIndex, releaseSlot, slotErr = c.GPUSlots.Acquire(ctx, job.GPUIndex)
		if slotErr != nil {
			c.Log.Warn(i18n.T("Stopped before its turn: %s", fileName))
			c.UI.CompleteError(jobID, "", i18n.T("✗ Stopped [%d/%d] %s", job.FileNumber, job.TotalFiles, fileName))
			c.removeTemp(tempPath)
			return
		}
	}
	defer func() { releaseSlot() }() // releaseSlot is idempotent per slot

	// Register suspend/resume callback with the pipeline controller so both
	// Auto-CRF calibration, main encoding, and post-encode VMAF honour Pause [p].
	var registerSuspend func(fn func(suspend bool)) (unregister func())
	if c.Ctrl != nil {
		registerSuspend = func(fn func(suspend bool)) func() {
			id := c.Ctrl.RegisterSuspendFn(fn)
			return func() { c.Ctrl.UnregisterSuspendFn(id) }
		}
	}

	convStart := time.Now()
	targetCodec := string(encoder.CodecOf(activeEnc))

	var deviceArgs []string
	if !isCPU && activeEnc != nil {
		deviceArgs = activeEnc.DeviceArgs(gpuIndex)
	}

	customQ := config.CustomQualityForWidth(c.Config, job.Width)
	var (
		qualityArgs  []string
		effectiveCRF int
	)

	if strings.EqualFold(c.Config.QualityPreset, "auto_vmaf") {
		caps := c.capabilities(ffmpegExe)
		extEnc, isExt := activeEnc.(encoder.ExtendedEncoder)
		if isExt && caps.HasVMAF && customQ <= 0 {
			c.UI.SetJobStage(jobID, i18n.T("Finding the best setting…"), true)
			var keepOnGPU func(qualityArgs []string) (decodeArgs, encodeArgs []string)
			if !c.Config.DisableHWDecode && canKeepFramesOnGPU(encoderName, job.VideoInfo, job.FilePath) {
				keepOnGPU = func(qualityArgs []string) ([]string, []string) {
					return inputDecodingArgs(DecodeKeepOnGPU, deviceArgs), convertOnGPU(qualityArgs)
				}
			}
			calRes, calErr := quality.FindOptimalCRF(ctx, quality.CalibrateOptions{
				FFmpegExe:       ffmpegExe,
				SourcePath:      job.FilePath,
				TempDir:         tempDir,
				JobTag:          fmt.Sprintf("%s_%d", hash8, job.FileNumber),
				Encoder:         extEnc,
				DeviceArgs:      deviceArgs,
				Preset:          "balanced",
				Width:           job.Width,
				TotalDuration:   job.DurationSeconds,
				TargetVMAF:      c.Config.TargetVMAF,
				Caps:            caps,
				Logger:          c.Log,
				RegisterSuspend: registerSuspend,
				KeepOnGPU:       keepOnGPU,
				OnStage: func(stage string) {
					c.UI.SetJobStage(jobID, stage, false)
				},
				OnPctProgress: onProgress,
				OnIterationResult: func(iter, maxIter, crf int, meanVMAF, minVMAF float64) {
					c.Log.Info(i18n.T("  [Auto-CRF %d/%d] %s: q=%d → VMAF %.1f (min %.1f)",
						iter, maxIter, fileutil.TruncateString(fileName, 28), crf, meanVMAF, minVMAF))
				},
			})
			if ctx.Err() != nil {
				c.Log.Info(i18n.T("Conversion cancelled during Auto-CRF: %s", fileName))
				c.UI.CompleteError(jobID, "", i18n.T("■ Stopped [%d/%d] %s", job.FileNumber, job.TotalFiles, fileName))
				c.removeTemp(tempPath)
				return
			}
			if calErr != nil {
				c.Log.Warn(i18n.T("Reforge could not find the best setting for %s (%s), and uses High quality instead.", fileName, calErr))
				qualityArgs, effectiveCRF = encoder.ResolveQualityArgs(activeEnc, "high_quality", job.Width, 0)
			} else if calRes.NotBeneficialAbort {
				origMB := float64(job.OriginalSize) / (1024 * 1024)
				summary := i18n.T("✗ No gain [%d/%d] %-32s  %.2f MB, a conversion would not make it smaller (q=%d)",
					job.FileNumber, job.TotalFiles, fileutil.TruncateString(fileName, 32), origMB, calRes.OptimalCRF)
				c.Log.Infof("%s%s", logging.FileOnlyPrefix, summary)
				c.UI.CompleteDiscard(jobID, "not_beneficial", summary)
				c.removeTemp(tempPath)
				if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
					OriginalSize:           job.OriginalSize,
					ConvertedSize:          job.OriginalSize,
					Note:                   "not_beneficial",
					SourceCodec:            ffmpeg.ReadableCodec(job.Format, job.CodecID),
					TargetCodec:            targetCodec,
					SourceContainer:        strings.ToLower(filepath.Ext(job.FilePath)),
					SourcePath:             job.FilePath,
					Width:                  job.Width,
					Height:                 job.Height,
					DurationSecs:           job.DurationSeconds,
					EffectiveCRF:           calRes.OptimalCRF,
					VMAFScore:              calRes.EstimatedVMAF,
					VMAFMin:                calRes.MinSampleVMAF,
					QualityMetric:          string(quality.MetricVMAF),
					ConvertedAt:            time.Now().UTC().Format(time.RFC3339),
					ConversionDurationSecs: time.Since(convStart).Seconds(),
					RunID:                  c.RunID,
				}); err != nil {
					c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
				}
				c.Stats.AddConverted(false, job.OriginalSize, job.OriginalSize)
				return
			} else {
				effectiveCRF = calRes.OptimalCRF
				qualityArgs = extEnc.QualityArgsWithCRF("balanced", job.Width, effectiveCRF)
				c.Log.Info(i18n.T("Auto-CRF selected q=%d (est. VMAF %.1f) for %s", effectiveCRF, calRes.EstimatedVMAF, fileName))
			}
		} else {
			qualityArgs, effectiveCRF = encoder.ResolveQualityArgs(activeEnc, "high_quality", job.Width, customQ)
		}
	} else {
		qualityArgs, effectiveCRF = encoder.ResolveQualityArgs(activeEnc, c.Config.QualityPreset, job.Width, customQ)
	}

	showEncoding := func() {
		if effectiveCRF > 0 {
			c.UI.SetJobStage(jobID, fmt.Sprintf("%s q=%d", strings.ToUpper(targetCodec), effectiveCRF), true)
		} else {
			c.UI.SetJobStage(jobID, strings.ToUpper(targetCodec), true)
		}
	}
	showEncoding()

	useCodecCrop := ffmpeg.SupportsApplyCropping(ffmpegExe)
	decoding := DecodeAuto
	if c.Config.DisableHWDecode {
		decoding = DecodeCPU
	}
	stopped := false // while waiting for free space
	runFFmpeg := func(encName string, qArgs, devArgs []string, dec Decoding) (int, string) {
		args := BuildConversionArgs(job.FilePath, tempPath, outputExt, encName, qArgs, devArgs, job.VideoInfo, dec, useCodecCrop)
		for retries := 0; ; retries++ {
			rc, stderrOut := ffmpeg.Run(ctx, ffmpegExe, args, job.FilePath, job.DurationSeconds, c.Log, onProgress, registerSuspend)
			if rc == 0 || ctx.Err() != nil || !diskFullMessage(stderrOut) || retries == maxDiskFullRetries {
				return rc, stderrOut
			}
			// The drive filled up. A file of the size of the source always fits next
			// time, and a larger one would be thrown away.
			c.removeTemp(tempPath)
			releaseSpace()
			var hasRoom bool
			if releaseSpace, hasRoom = c.waitForSpace(ctx, jobID, fileName, writePaths, job.OriginalSize); !hasRoom {
				stopped = true
				return rc, stderrOut
			}
			showEncoding()
		}
	}

	// Run FFmpeg, with the frames kept on the GPU when possible. If that does not
	// work, the usual way decides whether the file or the GPU has a problem.
	var (
		rc        int
		stderrOut string
	)
	ffprobeExe := config.ResolveExecutable(c.Config.FFprobePath, config.ExeName("ffprobe"), c.ExecDir)
	keepOnGPU := decoding == DecodeAuto && ffprobeExe != "" && canKeepFramesOnGPU(encoderName, job.VideoInfo, job.FilePath)
	if keepOnGPU {
		rc, stderrOut = runFFmpeg(encoderName, qualityArgs, deviceArgs, DecodeKeepOnGPU)
		if ctx.Err() == nil && !stopped {
			if problem := gpuFramesProblem(ctx, rc, stderrOut, tempPath, ffprobeExe, job.VideoInfo); problem != "" && ctx.Err() == nil {
				c.Log.Info(i18n.T("Encoding %s again without keeping the frames on the GPU: %s", fileName, problem))
				keepOnGPU = false
			}
		}
	}
	if !keepOnGPU {
		rc, stderrOut = runFFmpeg(encoderName, qualityArgs, deviceArgs, decoding)
	}

	// User-requested stop: FFmpeg was killed, which is not a conversion failure.
	// Clean up and leave no error record or error count behind.
	if rc != 0 && (stopped || ctx.Err() != nil) {
		cancelled(tempPath)
		return
	}

	// GPU fallback
	if rc != 0 && !isCPU {
		useCPU := false
		if isGPUError, _ := activeEnc.ParseError(stderrOut); isGPUError {
			trialArgs := slices.Concat(deviceArgs, qualityArgs)
			if gpuRejectsSize(ctx, ffmpegExe, activeEnc, job, trialArgs) {
				// The GPU is fine: only this file needs the CPU.
				c.Log.Warn(i18n.T("The graphics card (%s) cannot convert a picture of %dx%d. The processor converts %s instead, which is slower.", encoderName, job.Width, job.Height, fileName))
				useCPU = true
			} else if ctx.Err() == nil {
				useCPU = c.FallbackManager.HandleGPUError(stderrOut, activeEnc, &jobStringer{job})
			}
		}
		if useCPU {
			fbName := encoder.CPUFallbackName(activeEnc)
			cpuEncoder, ok := c.EncoderRegistry.Get(fbName)
			if !ok && fbName != "libx265" {
				fbName = "libx265"
				cpuEncoder, ok = c.EncoderRegistry.Get(fbName)
			}
			if !ok {
				c.Log.Error(i18n.T("The FFmpeg on this PC lacks %s, so the processor cannot convert %s. Install the full version of FFmpeg.", fbName, fileName))
			} else {
				releaseSlot() // CPU encode no longer occupies a GPU
				c.Log.Info(i18n.T("Falling back to CPU encoder (%s)...", fbName))
				activeEnc = cpuEncoder
				encoderName = fbName
				isCPU = true
				targetCodec = string(encoder.CodecOf(cpuEncoder))
				fbPreset := c.Config.QualityPreset
				if strings.EqualFold(fbPreset, "auto_vmaf") {
					fbPreset = "high_quality"
				}
				cpuQualityArgs, fbCRF := encoder.ResolveQualityArgs(cpuEncoder, fbPreset, job.Width, customQ)
				effectiveCRF = fbCRF
				if effectiveCRF > 0 {
					c.UI.SetJobStage(jobID, fmt.Sprintf("%s q=%d", strings.ToUpper(targetCodec), effectiveCRF), true)
				}
				rc, stderrOut = runFFmpeg(fbName, cpuQualityArgs, nil, decoding)
			}
		}
	}

	if rc != 0 && (stopped || ctx.Err() != nil) {
		cancelled(tempPath)
		return
	}
	if rc == 0 && !isCPU && c.FallbackManager != nil {
		c.FallbackManager.GPUWorked()
	}

	if rc != 0 {
		errSummary := ffmpeg.SummarizeError(rc, stderrOut)
		c.Log.Error(i18n.T("%sFFmpeg failed with exit code %d for %s: %s", logging.FileOnlyPrefix, rc, job.FilePath, errSummary))
		if stderrOut != "" {
			for _, line := range strings.Split(strings.TrimRight(stderrOut, "\r\n"), "\n") {
				c.Log.Error(i18n.T("%sFFmpeg stderr: %s", logging.FileOnlyPrefix, strings.TrimRight(line, "\r")))
			}
		}
		c.UI.CompleteError(jobID, errSummary, notConverted(job, fileName, errSummary))
		if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
			OriginalSize:    job.OriginalSize,
			Error:           errSummary,
			SourceCodec:     ffmpeg.ReadableCodec(job.Format, job.CodecID),
			TargetCodec:     targetCodec,
			SourceContainer: strings.ToLower(filepath.Ext(job.FilePath)),
			SourcePath:      job.FilePath,
			Width:           job.Width,
			Height:          job.Height,
			DurationSecs:    job.DurationSeconds,
			EffectiveCRF:    effectiveCRF,
			ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
			RunID:           c.RunID,
		}); err != nil {
			c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
		}
		c.removeTemp(tempPath)
		c.Stats.IncrFilesErrored()
		return
	}

	// Stat the temp output
	tempInfo, err := os.Stat(tempPath)
	if err != nil {
		c.Log.Error(i18n.T("The new file of %s disappeared: %s.", job.FilePath, fileutil.Reason(err)))
		c.UI.CompleteError(jobID, "stat_temp_failed", notConverted(job, fileName, "stat_temp_failed"))
		if dbErr := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
			OriginalSize:    job.OriginalSize,
			Error:           "stat_temp_failed",
			SourceCodec:     ffmpeg.ReadableCodec(job.Format, job.CodecID),
			TargetCodec:     targetCodec,
			SourceContainer: strings.ToLower(filepath.Ext(job.FilePath)),
			SourcePath:      job.FilePath,
			Width:           job.Width,
			Height:          job.Height,
			DurationSecs:    job.DurationSeconds,
			EffectiveCRF:    effectiveCRF,
			ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
			RunID:           c.RunID,
		}); dbErr != nil {
			c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(dbErr)))
		}
		c.removeTemp(tempPath)
		c.Stats.IncrFilesErrored()
		return
	}

	newSize := tempInfo.Size()
	if newSize == 0 {
		c.Log.Error(i18n.T("The conversion of %s gave an empty file.", job.FilePath))
		c.UI.CompleteError(jobID, "empty_output", notConverted(job, fileName, "empty_output"))
		if dbErr := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
			OriginalSize:    job.OriginalSize,
			Error:           "empty_output",
			SourceCodec:     ffmpeg.ReadableCodec(job.Format, job.CodecID),
			TargetCodec:     targetCodec,
			SourceContainer: strings.ToLower(filepath.Ext(job.FilePath)),
			SourcePath:      job.FilePath,
			Width:           job.Width,
			Height:          job.Height,
			DurationSecs:    job.DurationSeconds,
			EffectiveCRF:    effectiveCRF,
			ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
			RunID:           c.RunID,
		}); dbErr != nil {
			c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(dbErr)))
		}
		c.removeTemp(tempPath)
		c.Stats.IncrFilesErrored()
		return
	}

	origMB := float64(job.OriginalSize) / (1024 * 1024)
	newMB := float64(newSize) / (1024 * 1024)

	if newSize < job.OriginalSize {
		// Guard against unexpected container-level cropping (e.g. QuickTime clap):
		// verify output dimensions match source dimensions when ffprobe is available.
		// A padded picture differs on purpose; players cut the padding off.
		padded := useCodecCrop && encoder.PadsPicture(activeEnc)
		if job.Width > 0 && job.Height > 0 && !padded {
			if ffprobeExe != "" {
				if outVI, probeErr := ffmpeg.GetMediaInfo(ctx, tempPath, ffprobeExe); probeErr == nil && outVI != nil && outVI.Width > 0 && outVI.Height > 0 {
					if outVI.Width != job.Width || outVI.Height != job.Height {
						c.Log.Warn(i18n.T("The picture of %s changed size: %dx%d before, %dx%d now. Watch the new file before you replace the original.",
							fileName, job.Width, job.Height, outVI.Width, outVI.Height))
					}
				}
			}
		}

		if problem := checkComplete(ctx, job, tempPath, ffprobeExe, stderrOut); problem != "" && ctx.Err() == nil {
			c.Log.Error(i18n.T("%sRejected output for %s: %s", logging.FileOnlyPrefix, job.FilePath, problem))
			c.removeTemp(tempPath)
			c.failJob(ctx, jobID, job, fileName, problem)
			return
		}
		if ctx.Err() != nil { // the check did not finish
			cancelled(tempPath)
			return
		}

		// Optional post-encode VMAF / SSIM verification before moving to final location.
		var (
			vmafScore  float64
			vmafMin    float64
			qualMetric string
			qualSuffix string
		)
		if c.Config.VerifyQuality && !c.Config.NoVerifyQuality {
			caps := c.capabilities(ffmpegExe)
			if caps.PreferredMetric() != quality.MetricNone {
				c.UI.SetJobStage(jobID, i18n.T("Verifying quality…"), true)
				srcContainer := ""
				if job.VideoInfo != nil {
					srcContainer = job.VideoInfo.ContainerFormat
				}
				verRes, verErr := quality.Verify(ctx, quality.VerifyOptions{
					FFmpegExe:       ffmpegExe,
					SourcePath:      job.FilePath,
					SourceContainer: srcContainer,
					EncodedPath:     tempPath,
					TotalDuration:   job.DurationSeconds,
					Width:           job.Width,
					EncodedPadded:   encoder.PadsPicture(activeEnc),
					Caps:            caps,
					Logger:          c.Log,
					RegisterSuspend: registerSuspend,
					OnPctProgress:   onProgress,
					OnProgress: func(sampleIdx, totalSamples int) {
						if totalSamples > 1 {
							c.UI.SetJobStage(jobID, i18n.T("Verifying VMAF %d/%d…", sampleIdx, totalSamples), false)
						}
					},
				})
				if ctx.Err() != nil {
					c.Log.Info(i18n.T("Conversion cancelled during quality verification: %s", fileName))
					c.UI.CompleteError(jobID, "", i18n.T("■ Stopped [%d/%d] %s", job.FileNumber, job.TotalFiles, fileName))
					c.removeTemp(tempPath)
					return
				}
				if verErr != nil {
					c.Log.Warn(i18n.T("The quality of %s could not be measured: %s. The new file is kept: watch it before you replace the original.", fileName, fileutil.Reason(verErr)))
				} else {
					vmafScore = verRes.Mean
					vmafMin = verRes.Min
					qualMetric = string(verRes.Metric)
					if verRes.Metric == quality.MetricVMAF {
						if c.Config.MinVMAF > 0 && verRes.Mean < c.Config.MinVMAF {
							summary := i18n.T("✗ Quality too low [%d/%d] %-32s  VMAF %.1f, minimum %.1f, original kept (worst moment %.1f)",
								job.FileNumber, job.TotalFiles, fileutil.TruncateString(fileName, 32),
								verRes.Mean, c.Config.MinVMAF, verRes.Min)
							c.Log.Infof("%s%s", logging.FileOnlyPrefix, summary)
							c.UI.CompleteDiscard(jobID, "low_quality", summary)
							c.removeTemp(tempPath)
							if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
								OriginalSize:           job.OriginalSize,
								ConvertedSize:          newSize,
								Note:                   "low_quality",
								SourceCodec:            ffmpeg.ReadableCodec(job.Format, job.CodecID),
								TargetCodec:            targetCodec,
								SourceContainer:        strings.ToLower(filepath.Ext(job.FilePath)),
								SourcePath:             job.FilePath,
								Width:                  job.Width,
								Height:                 job.Height,
								DurationSecs:           job.DurationSeconds,
								EffectiveCRF:           effectiveCRF,
								VMAFScore:              vmafScore,
								VMAFMin:                vmafMin,
								QualityMetric:          qualMetric,
								ConvertedAt:            time.Now().UTC().Format(time.RFC3339),
								ConversionDurationSecs: time.Since(convStart).Seconds(),
								RunID:                  c.RunID,
							}); err != nil {
								c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
							}
							c.Stats.AddLowQuality(job.OriginalSize)
							return
						}
						c.Stats.AddQualityScore(verRes.Mean, verRes.Min)
						if effectiveCRF > 0 {
							qualSuffix = fmt.Sprintf("  q=%d · VMAF %.1f", effectiveCRF, verRes.Mean)
						} else {
							qualSuffix = fmt.Sprintf("  VMAF %.1f", verRes.Mean)
						}
					} else if verRes.Metric == quality.MetricSSIM {
						qualSuffix = fmt.Sprintf("  SSIM %.3f", verRes.Mean)
					}
				}
			}
		}

		// KEPT
		reduction := float64(job.OriginalSize-newSize) / float64(job.OriginalSize) * 100
		savedMB := origMB - newMB
		summary := i18n.T("✓ Converted [%d/%d] %-32s  %.2f MB → %.2f MB  (-%.2f MB, %.1f%%)%s",
			job.FileNumber, job.TotalFiles, fileutil.TruncateString(fileName, 32), origMB, newMB, savedMB, reduction, qualSuffix)
		if err := os.MkdirAll(finalDir, 0755); err != nil {
			c.Log.Error(i18n.T("Reforge could not create the folder %s: %s.", finalDir, fileutil.Reason(err)))
			c.removeTemp(tempPath)
			c.failJob(ctx, jobID, job, fileName, "mkdir_final_failed")
			return
		}

		baseName := strings.TrimSuffix(filepath.Base(job.FilePath), filepath.Ext(job.FilePath))
		// Name choice + move are serialised so two workers can neither pick the
		// same free name nor overwrite each other's output.
		var (
			finalPath string
			moveErr   error
		)
		for retries := 0; ; retries++ {
			finalMu.Lock()
			finalPath = uniqueFinalPath(finalDir, baseName, hash8, outputExt)
			moveErr = MoveFile(ctx, tempPath, finalPath)
			finalMu.Unlock()
			if !fileutil.IsDiskFull(moveErr) || retries == maxDiskFullRetries {
				break
			}
			// The temp folder is on another drive: keep the file there meanwhile.
			releaseSpace()
			var hasRoom bool
			if releaseSpace, hasRoom = c.waitForSpace(ctx, jobID, fileName, writePaths[:1], newSize); !hasRoom {
				cancelled(tempPath)
				return
			}
		}

		if ctx.Err() != nil && errors.Is(moveErr, ctx.Err()) {
			cancelled(tempPath)
			return
		}

		if errors.Is(moveErr, ErrSourceNotRemoved) {
			// Output is in place; just report the leftover temp file.
			c.Log.Warn(i18n.T("The new file is in %s, but the working copy %s could not be deleted: %s. You can delete it.", finalPath, tempPath, fileutil.Reason(moveErr)))
			moveErr = nil
		}

		if err := moveErr; err != nil {
			c.Log.Error(i18n.T("The new file of %s could not be put in its folder: %s.", job.FilePath, fileutil.Reason(err)))
			c.UI.CompleteError(jobID, "move_failed", notConverted(job, fileName, "move_failed"))
			if dbErr := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
				OriginalSize:    job.OriginalSize,
				Error:           "move_failed",
				SourceCodec:     ffmpeg.ReadableCodec(job.Format, job.CodecID),
				TargetCodec:     targetCodec,
				SourceContainer: strings.ToLower(filepath.Ext(job.FilePath)),
				SourcePath:      job.FilePath,
				Width:           job.Width,
				Height:          job.Height,
				DurationSecs:    job.DurationSeconds,
				EffectiveCRF:    effectiveCRF,
				ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
				RunID:           c.RunID,
			}); dbErr != nil {
				c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(dbErr)))
			}
			c.removeTemp(tempPath)
			c.Stats.IncrFilesErrored()
			return
		}

		// Report success only once the file is really in place, so a failed
		// move never shows "KEPT" followed by "ERROR". Log to file only (the
		// TUI gets it via CompleteKept; logging here would duplicate).
		c.Log.Infof("%s%s", logging.FileOnlyPrefix, summary)
		c.UI.CompleteKept(jobID, summary)

		if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
			OriginalSize:           job.OriginalSize,
			ConvertedSize:          newSize,
			Output:                 finalPath,
			SourceCodec:            ffmpeg.ReadableCodec(job.Format, job.CodecID),
			TargetCodec:            targetCodec,
			SourceContainer:        strings.ToLower(filepath.Ext(job.FilePath)),
			SourcePath:             job.FilePath,
			Width:                  job.Width,
			Height:                 job.Height,
			DurationSecs:           job.DurationSeconds,
			EffectiveCRF:           effectiveCRF,
			VMAFScore:              vmafScore,
			VMAFMin:                vmafMin,
			QualityMetric:          qualMetric,
			ConvertedAt:            time.Now().UTC().Format(time.RFC3339),
			ConversionDurationSecs: time.Since(convStart).Seconds(),
			RunID:                  c.RunID,
		}); err != nil {
			c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
		}

		c.Stats.AddConverted(true, job.OriginalSize, newSize)
	} else {
		// DISCARDED
		increase := float64(newSize-job.OriginalSize) / float64(job.OriginalSize) * 100
		increasedMB := newMB - origMB
		summary := i18n.T("✗ No gain [%d/%d] %-32s  %.2f MB → %.2f MB, original kept (+%.2f MB, +%.1f%%)",
			job.FileNumber, job.TotalFiles, fileutil.TruncateString(fileName, 32), origMB, newMB, increasedMB, increase)
		// Log to file only (TUI gets it via CompleteDiscard; logging here would duplicate).
		c.Log.Infof("%s%s", logging.FileOnlyPrefix, summary)
		c.UI.CompleteDiscard(jobID, "not_beneficial", summary)

		c.removeTemp(tempPath)

		if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
			OriginalSize:           job.OriginalSize,
			ConvertedSize:          newSize,
			Note:                   "not_beneficial",
			SourceCodec:            ffmpeg.ReadableCodec(job.Format, job.CodecID),
			TargetCodec:            targetCodec,
			SourceContainer:        strings.ToLower(filepath.Ext(job.FilePath)),
			SourcePath:             job.FilePath,
			Width:                  job.Width,
			Height:                 job.Height,
			DurationSecs:           job.DurationSeconds,
			EffectiveCRF:           effectiveCRF,
			ConvertedAt:            time.Now().UTC().Format(time.RFC3339),
			ConversionDurationSecs: time.Since(convStart).Seconds(),
			RunID:                  c.RunID,
		}); err != nil {
			c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
		}

		c.Stats.AddConverted(false, job.OriginalSize, job.OriginalSize)
	}
}

// gpuRejectsSize reports whether the picture size of job is the reason why the
// GPU encoder enc failed. FFmpeg turns rotated videos upright before encoding,
// so both orientations are tried for those.
func gpuRejectsSize(ctx context.Context, ffmpegExe string, enc encoder.Encoder, job types.Job, args []string) bool {
	if encoder.RejectsSize(ctx, ffmpegExe, enc, job.Width, job.Height, args) {
		return true
	}
	return job.VideoInfo != nil && job.VideoInfo.HasRotation &&
		encoder.RejectsSize(ctx, ffmpegExe, enc, job.Height, job.Width, args)
}

// removeTemp deletes a temporary output file, logging (not hiding) failures
// other than "already gone".
func (c *Converter) removeTemp(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		c.Log.Warn(i18n.T("The working file %s could not be deleted: %s. You can delete it.", path, fileutil.Reason(err)))
	}
}

// notConverted is the line for a video that failed: the reason in a few words,
// then the details for those who see the whole line.
func notConverted(job types.Job, fileName, result string) string {
	return i18n.T("✗ Not converted [%d/%d] %s: %s", job.FileNumber, job.TotalFiles, fileName, outcome.Label(result)) + ". " + outcome.Help(result)
}

// failJob records an error outcome for a job that could not even start or
// finish for a non-FFmpeg reason (e.g. cannot create a directory).
func (c *Converter) failJob(ctx context.Context, jobID uint64, job types.Job, fileName, code string) {
	c.UI.CompleteError(jobID, code, notConverted(job, fileName, code))
	if err := c.DB.UpdateRecord(context.WithoutCancel(ctx), job.DriveRoot, job.FileHash, types.Record{
		OriginalSize:    job.OriginalSize,
		Error:           code,
		SourceCodec:     ffmpeg.ReadableCodec(job.Format, job.CodecID),
		SourceContainer: strings.ToLower(filepath.Ext(job.FilePath)),
		SourcePath:      job.FilePath,
		Width:           job.Width,
		Height:          job.Height,
		DurationSecs:    job.DurationSeconds,
		ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
		RunID:           c.RunID,
	}); err != nil {
		c.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", job.FilePath, fileutil.Reason(err)))
	}
	c.Stats.IncrFilesErrored()
}

// finalMu serialises final-name selection and the move into place.
var finalMu sync.Mutex

// uniqueFinalPath returns a path in dir that does not exist yet: baseName+ext,
// else baseName__hash8+ext, else baseName__hash8_N+ext.
func uniqueFinalPath(dir, baseName, hash8, ext string) string {
	candidate := filepath.Join(dir, baseName+ext)
	if _, err := os.Stat(candidate); err != nil {
		return candidate
	}
	candidate = filepath.Join(dir, fmt.Sprintf("%s__%s%s", baseName, hash8, ext))
	for n := 2; ; n++ {
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s__%s_%d%s", baseName, hash8, n, ext))
	}
}

// mpegTSInputExts is the set of input container extensions that produce
// ADTS-framed AAC packets. When muxing such streams into MP4 with -c:a copy,
// ffmpeg implicitly inserts the aac_adtstoasc bitstream filter, which aborts
// the whole job on the first corrupt ADTS header — and .ts/.m2ts captures
// are routinely slightly corrupt (PES mismatch, dropped audio packets).
// For these inputs we always re-encode AAC instead of copying, which
// bypasses the bitstream filter and lets ffmpeg conceal audio glitches.
var mpegTSInputExts = map[string]bool{
	".ts": true, ".m2ts": true, ".mts": true, ".m2t": true,
}

// isMPEGTSInput returns true when the source is an MPEG-TS container — either
// by file extension (.ts/.m2ts/.mts/.m2t) or by FFprobe's detected container
// format ("mpegts", common for HLS/debrid downloads saved with a .mp4 suffix).
func isMPEGTSInput(videoInfo *types.VideoInfo, inputPath string) bool {
	if mpegTSInputExts[strings.ToLower(filepath.Ext(inputPath))] {
		return true
	}
	if videoInfo != nil && strings.Contains(strings.ToLower(videoInfo.ContainerFormat), "mpegts") {
		return true
	}
	return false
}

// mp4CompatibleAudioCodecs is the set of audio codecs that can be stored in an
// MP4 container without re-encoding. All other codecs (e.g. dts, truehd, mlp)
// must be transcoded to AAC.
var mp4CompatibleAudioCodecs = map[string]bool{
	"aac": true, "mp3": true, "ac3": true, "eac3": true, "opus": true, "flac": true,
}

// mp4CompatibleSubtitleCodecs is the set of subtitle codecs that can be
// carried in an MP4 container. Image-based formats (pgssub, dvd_subtitle,
// dvb_subtitle) are not supported and must be dropped.
var mp4CompatibleSubtitleCodecs = map[string]bool{
	"mov_text": true, "subrip": true, "srt": true, "webvtt": true, "tx3g": true,
}

// hdrColorTransfers identifies HDR transfer characteristics that warrant
// explicit colour-metadata passthrough flags.
var hdrColorTransfers = map[string]bool{
	"smpte2084": true, "arib-std-b67": true, "bt2020-10": true, "bt2020-12": true,
}

// BuildConversionArgs constructs FFmpeg arguments for a single conversion job.
//
// For MKV output all streams are copied verbatim with full metadata.
// For MP4 output:
//   - Audio streams are copied when their codec is MP4-compatible; otherwise
//     they are transcoded to AAC.
//   - Subtitle streams are copied when MP4-compatible; image-based subtitles
//     (PGS, DVDSUB) are silently dropped because the MP4 container cannot
//     carry them.
//   - HDR colour-space metadata from the source video stream is forwarded via
//     explicit FFmpeg colour flags so that HDR10 content is not tone-mapped.
//
// videoInfo may be nil (e.g. when called from the GPU-fallback path where info
// is already available on the Job); the function degrades gracefully.
//
// decoding selects how the input is decoded. applyCroppingCodec
// adds `-apply_cropping codec`, which prevents QuickTime clap container
// cropping on FFmpeg 7.1 and later.
func BuildConversionArgs(inputPath, outputPath, outputExt, encoderName string, qualityArgs, deviceArgs []string, videoInfo *types.VideoInfo, decoding Decoding, applyCroppingCodec bool) []string {
	args := []string{
		"-hide_banner", "-y", "-nostats",
		"-progress", "pipe:1",
	}
	args = append(args, inputDecodingArgs(decoding, deviceArgs)...)
	if decoding == DecodeKeepOnGPU {
		qualityArgs = convertOnGPU(qualityArgs)
	}
	if applyCroppingCodec {
		args = append(args, "-apply_cropping", "codec")
	}
	// MPEG-TS / concatenated HLS streams routinely contain benign PES/continuity
	// discontinuities at segment boundaries that decode cleanly; -err_detect
	// explode would fail unnecessarily on those containers.
	if !isMPEGTSInput(videoInfo, inputPath) {
		args = append(args, "-err_detect", "explode")
	}
	args = append(args, "-i", inputPath)

	if len(deviceArgs) > 0 {
		args = append(args, deviceArgs...)
	}

	args = append(args, "-c:v", encoderName)
	args = append(args, qualityArgs...)
	if strings.HasSuffix(encoderName, "_amf") {
		args = append(args, missingColorTags(videoInfo)...)
	}

	if outputExt == ".mkv" {
		// MKV: copy everything, keep all metadata and chapters.
		args = append(args,
			"-map", "0",
			"-c:a", "copy",
			"-c:s", "copy",
			"-map_metadata", "0",
			"-map_chapters", "0",
		)
	} else {
		args = append(args, buildMP4Args(videoInfo, inputPath)...)
	}

	args = append(args, outputPath)
	return args
}

// missingColorTags returns a filter that names the colors that the source does
// not. The AMD encoders mark a 10-bit video without color tags as HDR, which
// shows wrong colors. The filter changes no picture, and players assume the same
// colors for such a source: BT.601 for SD and BT.709 for HD.
func missingColorTags(videoInfo *types.VideoInfo) []string {
	if videoInfo == nil {
		return nil
	}
	c := videoInfo.Color
	primaries, transfer, space := "bt709", "bt709", "bt709"
	switch {
	case hdrColorTransfers[strings.ToLower(c.ColorTransfer)] || c.ColorPrimaries == "bt2020":
		primaries, transfer, space = "bt2020", "bt2020-10", "bt2020nc"
	case videoInfo.Width >= 1280 || videoInfo.Height > 576:
	case videoInfo.Height == 576:
		primaries, transfer, space = "bt470bg", "smpte170m", "bt470bg"
	default:
		primaries, transfer, space = "smpte170m", "smpte170m", "smpte170m"
	}
	var tags []string
	for _, t := range []struct{ name, source, value string }{
		{"color_primaries", c.ColorPrimaries, primaries},
		{"color_trc", c.ColorTransfer, transfer},
		{"colorspace", c.ColorSpace, space},
	} {
		if t.source == "" || t.source == "unknown" {
			tags = append(tags, t.name+"="+t.value)
		}
	}
	if len(tags) == 0 {
		return nil
	}
	return []string{"-vf", "setparams=" + strings.Join(tags, ":")}
}

// buildMP4Args returns the stream-mapping, audio/subtitle codec, HDR
// passthrough, and movflags arguments specific to the MP4 container.
//
// inputPath is consulted to detect MPEG-TS sources (.ts/.m2ts/...), which
// force AAC re-encoding instead of stream copy — see mpegTSInputExts for the
// rationale (corrupt ADTS frames break the aac_adtstoasc bitstream filter
// otherwise, failing the whole job at mux time).
func buildMP4Args(videoInfo *types.VideoInfo, inputPath string) []string {
	var args []string

	args = append(args, "-map", "0:v:0") // primary video

	forceAACReencode := isMPEGTSInput(videoInfo, inputPath)

	if videoInfo != nil && len(videoInfo.AudioStreams) > 0 {
		if forceAACReencode {
			// MPEG-TS input: re-encode every audio stream to AAC to bypass
			// the aac_adtstoasc bitstream filter, which fails fatally on
			// corrupt ADTS headers commonly found in .ts captures.
			for i := range videoInfo.AudioStreams {
				args = append(args, "-map", fmt.Sprintf("0:a:%d", i))
			}
			args = append(args, "-c:a", "aac")
		} else {
			// Copy compatible tracks and transcode the others, keeping the
			// source track order. Codec options use the output track index,
			// which equals i because every track is mapped in order.
			for i, a := range videoInfo.AudioStreams {
				codec := "aac"
				if mp4CompatibleAudioCodecs[strings.ToLower(a.CodecName)] {
					codec = "copy"
				}
				args = append(args, "-map", fmt.Sprintf("0:a:%d", i), fmt.Sprintf("-c:a:%d", i), codec)
			}
		}
	} else {
		// No probed audio info: copy everything (or AAC re-encode for TS,
		// since we can't know whether the audio is ADTS-AAC and copying
		// would risk the same failure mode).
		if forceAACReencode {
			args = append(args, "-map", "0:a?", "-c:a", "aac")
		} else {
			args = append(args, "-map", "0:a?", "-c:a", "copy")
		}
	}

	// Subtitles: copy only MP4-compatible text-based formats.
	if videoInfo != nil && len(videoInfo.SubtitleStreams) > 0 {
		for i, s := range videoInfo.SubtitleStreams {
			if mp4CompatibleSubtitleCodecs[strings.ToLower(s.CodecName)] {
				args = append(args, "-map", fmt.Sprintf("0:s:%d", i))
			}
		}
		args = append(args, "-c:s", "mov_text")
	}

	// HDR colour-space passthrough.
	if videoInfo != nil && hdrColorTransfers[strings.ToLower(videoInfo.Color.ColorTransfer)] {
		if videoInfo.Color.ColorPrimaries != "" {
			args = append(args, "-color_primaries", videoInfo.Color.ColorPrimaries)
		}
		if videoInfo.Color.ColorTransfer != "" {
			args = append(args, "-color_trc", videoInfo.Color.ColorTransfer)
		}
		if videoInfo.Color.ColorSpace != "" {
			args = append(args, "-colorspace", videoInfo.Color.ColorSpace)
		}
	}

	args = append(args, "-map_metadata", "0", "-map_chapters", "0")
	args = append(args, "-movflags", "+faststart")
	return args
}

// MoveFile moves src to dst. Tries os.Rename first (atomic, same-drive),
// then falls back to copy+delete for cross-volume moves. If only the final
// delete of src fails, the returned error wraps ErrSourceNotRemoved. A copy stops
// when ctx ends, and leaves only src.
func MoveFile(ctx context.Context, src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}

	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("moveFile open src: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		in.Close()
		return fmt.Errorf("moveFile mkdir dst: %w", err)
	}

	dstTmp := dst + ".tmp"
	out, err := os.Create(dstTmp)
	if err != nil {
		in.Close()
		return fmt.Errorf("moveFile create dst tmp: %w", err)
	}

	if _, err := io.Copy(out, readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return in.Read(p)
	})); err != nil {
		out.Close()
		in.Close()
		os.Remove(dstTmp) //nolint:errcheck
		return fmt.Errorf("moveFile copy: %w", err)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		in.Close()
		os.Remove(dstTmp) //nolint:errcheck
		return fmt.Errorf("moveFile sync: %w", err)
	}
	out.Close()
	in.Close()

	if err := os.Rename(dstTmp, dst); err != nil {
		os.Remove(dstTmp) //nolint:errcheck
		return fmt.Errorf("moveFile rename dst tmp: %w", err)
	}
	if err := os.Remove(src); err != nil && !os.IsNotExist(err) {
		// The destination is complete and valid; only the source could not be
		// deleted. Callers can detect this with errors.Is and treat it as a
		// warning rather than a failed move.
		return fmt.Errorf("%w: %v", ErrSourceNotRemoved, err)
	}
	return nil
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// ErrSourceNotRemoved is returned (wrapped) by MoveFile when the file was
// copied to its destination successfully but the source could not be deleted
// (cross-volume move only). The destination is valid.
var ErrSourceNotRemoved = errors.New("moved file but could not remove source")

// jobStringer wraps a types.Job to implement fmt.Stringer for FallbackManager.
type jobStringer struct {
	job types.Job
}

func (js *jobStringer) String() string {
	return filepath.Base(js.job.FilePath)
}
