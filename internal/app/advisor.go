package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

const (
	advisorDurationSecs = 4
	advisorFPS          = 30
	advisorFrames       = advisorDurationSecs * advisorFPS
	advisorSweepLoop    = 1 // -stream_loop 1 -> 2x clip = 8s (240 frames) for stable parallel timing
	advisorSweepFrames  = advisorFrames * (advisorSweepLoop + 1)
	advisorMaxParallel  = 4
)

// RunPCAdvisor runs a fast (~20-30s) real-world 1080p encode, VMAF comparison,
// and GPU parallel throughput sweep across the host PC's best available HEVC
// and AV1 encoders, persisting GPU parallel results to benchmark_cache.json
// and returning tailored config recommendations.
func RunPCAdvisor(
	ctx context.Context,
	ffmpegExe string,
	cfgPath string,
	bestHEVC string,
	bestAV1 string,
	qCaps quality.Capabilities,
	logger *logrus.Logger,
	onProgress func(step string),
) (*webui.AdvisorReport, error) {
	if ffmpegExe == "" {
		return nil, i18n.Errorf("ffmpeg executable not found")
	}
	reportStart := time.Now()
	if bestHEVC == "" || bestAV1 == "" {
		h, a := probeBestEncoders(ffmpegExe, cfgPath, false, logger)
		if bestHEVC == "" {
			bestHEVC = h
		}
		if bestAV1 == "" {
			bestAV1 = a
		}
	}
	if !qCaps.HasVMAF && !qCaps.HasSSIM {
		qCaps = quality.ProbeCapabilities(ffmpegExe)
	}

	tmpDir, err := os.MkdirTemp("", "reforge-advisor-*")
	if err != nil {
		return nil, i18n.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if onProgress != nil {
		onProgress(i18n.T("Generating 1080p reference clip (4s)..."))
	}
	refPath := filepath.Join(tmpDir, "ref.mp4")
	if err := generateAdvisorReference(ctx, ffmpegExe, refPath); err != nil {
		return nil, i18n.Errorf("generate reference clip: %w", err)
	}
	refInfo, err := os.Stat(refPath)
	if err != nil {
		return nil, err
	}
	refBytes := refInfo.Size()

	reg := encoder.NewRegistry()
	encoder.RegisterAll(reg, 0)
	cache, _ := benchmark.LoadCache(cfgPath)
	if cache == nil {
		cache = &benchmark.BenchmarkCache{
			Results:         make(map[string]benchmark.BenchmarkResult),
			ParallelResults: make(map[string]benchmark.ParallelBenchmarkResult),
			Version:         "1",
		}
	}
	cacheDirty := false

	candidates := []string{bestHEVC}
	if bestAV1 != "" && bestAV1 != bestHEVC {
		candidates = append(candidates, bestAV1)
	}

	results := make([]webui.AdvisorEncoderResult, 0, len(candidates))
	var hevcBytes int64

	for _, encName := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		enc, ok := reg.Get(encName)
		if !ok {
			continue
		}
		if onProgress != nil {
			onProgress(i18n.T("Benchmarking encoder %s...", encName))
		}
		kind := "GPU"
		if encoder.IsCPU(enc) {
			kind = "CPU"
		}
		par := recommendedParallelForEncoder(cache, encName, 1)
		outPath := filepath.Join(tmpDir, encName+".mp4")

		args := []string{
			"-hide_banner", "-y", "-nostats",
			"-i", refPath,
			"-c:v", enc.Name(),
		}
		args = append(args, enc.QualityArgs("balanced", 1920)...)
		args = append(args, "-an", "-sn", outPath)

		t0 := time.Now()
		cmdCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		cmd := exec.CommandContext(cmdCtx, ffmpegExe, args...)
		outLog, encErr := cmd.CombinedOutput()
		cancel()
		elapsed := time.Since(t0)

		res := webui.AdvisorEncoderResult{
			Encoder:      encName,
			Label:        encName + " (" + kind + ")",
			Kind:         kind,
			ParallelJobs: par,
		}
		if encErr != nil {
			res.Error = fmt.Sprintf("%v (%s)", encErr, truncateTail(string(outLog), 120))
			results = append(results, res)
			continue
		}
		if st, err := os.Stat(outPath); err == nil {
			res.OutputBytes = st.Size()
			if refBytes > 0 {
				res.SizeVsRefPct = (float64(res.OutputBytes) / float64(refBytes)) * 100.0
			}
			if encName == bestHEVC {
				hevcBytes = res.OutputBytes
			}
		}
		secs := elapsed.Seconds()
		if secs <= 0.01 {
			secs = 0.01
		}
		res.FPS = float64(advisorFrames) / secs
		res.SpeedX = res.FPS / float64(advisorFPS)

		if qCaps.HasVMAF {
			if onProgress != nil {
				onProgress(i18n.T("Measuring VMAF for %s...", encName))
			}
			vRes, vErr := quality.Verify(ctx, quality.VerifyOptions{
				FFmpegExe:     ffmpegExe,
				SourcePath:    refPath,
				EncodedPath:   outPath,
				TotalDuration: float64(advisorDurationSecs),
				Width:         1920,
				Caps:          qCaps,
			})
			if vErr == nil {
				res.VMAF = vRes.Mean
			}
		}

		if !encoder.IsCPU(enc) {
			if onProgress != nil {
				onProgress(i18n.T("Testing GPU parallelism (1-%d jobs) for %s...", advisorMaxParallel, encName))
			}
			sweepRes, sweepErr := benchmark.RunFileParallelSweep(ctx, benchmark.FileParallelSweepOptions{
				FFmpegPath:      ffmpegExe,
				InputPath:       refPath,
				FramesPerStream: advisorSweepFrames,
				StreamLoop:      advisorSweepLoop,
				Encoder:         enc.Name(),
				MaxParallel:     advisorMaxParallel,
				QualityArgs:     enc.QualityArgs("balanced", 1920),
				Logger:          logger,
			})
			if sweepErr == nil && sweepRes != nil && sweepRes.BestParallelism > 0 {
				res.ParallelJobs = clampParallelJobs(sweepRes.BestParallelism)
				res.ParallelFPS = sweepRes.BestFPS
				if base, ok := sweepRes.Runs[1]; ok && base.FPS > 0 && sweepRes.BestFPS > base.FPS {
					res.ParallelGainPct = ((sweepRes.BestFPS - base.FPS) / base.FPS) * 100.0
				}
				cache.ParallelResults[sweepRes.CacheKey] = *sweepRes
				cacheDirty = true
			} else if sweepErr != nil && logger != nil {
				logger.Warnf("Advisor parallel sweep failed for %s: %v", encName, sweepErr)
			}
		}
		results = append(results, res)
	}

	if cacheDirty && cfgPath != "" {
		if err := benchmark.SaveCache(cfgPath, cache); err != nil && logger != nil {
			logger.Warnf("Failed to save advisor benchmark cache: %v", err)
		}
	}

	if hevcBytes > 0 {
		for i := range results {
			if results[i].OutputBytes > 0 {
				results[i].SizeVsHevcPct = ((float64(results[i].OutputBytes) - float64(hevcBytes)) / float64(hevcBytes)) * 100.0
			}
		}
	}

	report := &webui.AdvisorReport{
		CPUCores:        runtime.NumCPU(),
		BestHEVC:        bestHEVC,
		BestAV1:         bestAV1,
		HasVMAF:         qCaps.HasVMAF,
		RefBytes:        refBytes,
		DurationMs:      time.Since(reportStart).Milliseconds(),
		Results:         results,
		Recommendations: BuildAdvisorRecommendations(bestHEVC, bestAV1, results, cache),
	}
	return report, nil
}

// BuildAdvisorRecommendations creates tailored 1-click profiles from benchmark measurements.
func BuildAdvisorRecommendations(
	bestHEVC string,
	bestAV1 string,
	results []webui.AdvisorEncoderResult,
	cache *benchmark.BenchmarkCache,
) []webui.AdvisorRecommendation {
	byName := make(map[string]webui.AdvisorEncoderResult, len(results))
	for _, r := range results {
		byName[r.Encoder] = r
	}

	hevcRes := byName[bestHEVC]
	hevcPar := hevcRes.ParallelJobs
	if hevcPar <= 0 {
		hevcPar = recommendedParallelForEncoder(cache, bestHEVC, 1)
	}
	fastSummary := formatAdvisorThroughput(bestHEVC, hevcRes, hevcPar)
	if hevcRes.VMAF > 0 {
		fastSummary += i18n.T(" · VMAF %.1f", hevcRes.VMAF)
	}

	recs := []webui.AdvisorRecommendation{
		{
			ID:            "fast_gpu",
			Title:         i18n.T("⚡ Fast (Best speed / size balance)"),
			Subtitle:      i18n.T("%s + Auto-VMAF (target 95 / min 92)", bestHEVC),
			Encoder:       bestHEVC,
			QualityPreset: "auto_vmaf",
			TargetVMAF:    95.0,
			MinVMAF:       92.0,
			FilmGrain:     0,
			ParallelJobs:  hevcPar,
			Summary:       fastSummary,
		},
	}

	if bestAV1 != "" && bestAV1 != bestHEVC {
		av1Res := byName[bestAV1]
		av1Par := av1Res.ParallelJobs
		if av1Par <= 0 {
			av1Par = recommendedParallelForEncoder(cache, bestAV1, 1)
		}
		av1Summary := formatAdvisorThroughput(bestAV1, av1Res, av1Par)
		if av1Res.FPS > 0 {
			if av1Res.SizeVsHevcPct < -1 {
				av1Summary += i18n.T(" · %.0f%% smaller than HEVC", -av1Res.SizeVsHevcPct)
			} else if av1Res.SizeVsHevcPct > 1 {
				av1Summary += i18n.T(" · +%.0f%% larger than HEVC at fixed CQ", av1Res.SizeVsHevcPct)
			}
			if av1Res.VMAF > 0 {
				av1Summary += i18n.T(" · VMAF %.1f", av1Res.VMAF)
			}
		}
		recs = append(recs, webui.AdvisorRecommendation{
			ID:            "archive_av1",
			Title:         i18n.T("🏆 Archive AV1 (Maximum space savings)"),
			Subtitle:      i18n.T("%s + Auto-VMAF (target 95 / min 92)", bestAV1),
			Encoder:       bestAV1,
			QualityPreset: "auto_vmaf",
			TargetVMAF:    95.0,
			MinVMAF:       92.0,
			FilmGrain:     0,
			ParallelJobs:  av1Par,
			Summary:       av1Summary,
		})
	}
	return recs
}

func parallelJobsLabel(n int) string {
	if n == 1 {
		return i18n.T("1 parallel job")
	}
	return i18n.T("%d parallel jobs", n)
}

func formatAdvisorThroughput(encName string, res webui.AdvisorEncoderResult, par int) string {
	if res.FPS <= 0 {
		return fmt.Sprintf("%s · %s", encName, parallelJobsLabel(par))
	}
	if par > 1 && res.ParallelFPS > 0 {
		if res.ParallelGainPct >= 1 {
			return i18n.T("%.0f fps total across %s (+%.0f%% vs 1 job)", res.ParallelFPS, parallelJobsLabel(par), res.ParallelGainPct)
		}
		return i18n.T("%.0f fps total across %s", res.ParallelFPS, parallelJobsLabel(par))
	}
	return i18n.T("%.0f fps (%.1fx realtime) · %s", res.FPS, res.SpeedX, parallelJobsLabel(par))
}

func generateAdvisorReference(ctx context.Context, ffmpegExe, outPath string) error {
	// testsrc2 + light temporal noise creates realistic spatial+temporal complexity
	// so encoder bitrate & VMAF differences are representative of real video.
	vf := "noise=alls=8:allf=t"
	cmdCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	args := []string{
		"-hide_banner", "-y", "-nostats",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc2=duration=%d:size=1920x1080:rate=%d", advisorDurationSecs, advisorFPS),
		"-vf", vf,
		"-c:v", "libx264", "-crf", "18", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		outPath,
	}
	if out, err := exec.CommandContext(cmdCtx, ffmpegExe, args...).CombinedOutput(); err != nil {
		// Fallback to mpeg4 if libx264 is unavailable in a minimal FFmpeg build.
		fallbackArgs := []string{
			"-hide_banner", "-y", "-nostats",
			"-f", "lavfi",
			"-i", fmt.Sprintf("testsrc2=duration=%d:size=1920x1080:rate=%d", advisorDurationSecs, advisorFPS),
			"-c:v", "mpeg4", "-q:v", "3", "-pix_fmt", "yuv420p",
			outPath,
		}
		if out2, err2 := exec.CommandContext(cmdCtx, ffmpegExe, fallbackArgs...).CombinedOutput(); err2 != nil {
			return fmt.Errorf("%v (%s / %s)", err2, truncateTail(string(out), 80), truncateTail(string(out2), 80))
		}
	}
	return nil
}

func truncateTail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

// applyAdvisorRecommendationToDisk persists a chosen AdvisorRecommendation into cfgPath.
func applyAdvisorRecommendationToDisk(cfgPath string, rec webui.AdvisorRecommendation) (types.Config, error) {
	cfg, err := cfgpkg.LoadConfig(cfgPath)
	if err != nil {
		return types.Config{}, err
	}
	cfg.VideoEncoder = rec.Encoder
	cfg.QualityPreset = rec.QualityPreset
	cfg.TargetVMAF = rec.TargetVMAF
	cfg.MinVMAF = rec.MinVMAF
	cfg.AV1FilmGrain = rec.FilmGrain
	cfg.VerifyQuality = true
	if rec.ParallelJobs > 0 {
		cfg.MaxParallelJobs = clampParallelJobs(rec.ParallelJobs)
	}
	cfgpkg.ApplyGPUDefaults(&cfg)
	cfgpkg.ApplyQualityDefaults(&cfg)
	cfgpkg.ApplyWebDefaults(&cfg)
	cfgpkg.ApplyActivityDefaults(&cfg)
	if err := cfgpkg.SaveConfig(cfgPath, cfg); err != nil {
		return types.Config{}, err
	}
	return cfg, nil
}
