package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/gpu/hardware"
	"github.com/ydakilux/reforge/internal/webui"
)

func TestBuildAdvisorRecommendationsAndApply(t *testing.T) {
	cache := &benchmark.BenchmarkCache{
		ParallelResults: map[string]benchmark.ParallelBenchmarkResult{
			benchmark.ParallelCacheKey("hevc_nvenc"): {
				Encoder:         "hevc_nvenc",
				BestParallelism: 3,
				BestFPS:         259.5,
				Timestamp:       time.Now(),
			},
		},
	}
	results := []webui.AdvisorEncoderResult{
		{Encoder: "hevc_nvenc", FPS: 240, SpeedX: 8.0, OutputBytes: 1_000_000, VMAF: 95.4},
		{Encoder: "libsvtav1", FPS: 28, SpeedX: 0.93, OutputBytes: 680_000, SizeVsHevcPct: -32.0, VMAF: 95.9},
	}

	recs := BuildAdvisorRecommendations("hevc_nvenc", "libsvtav1", results, cache, hardware.Info{})
	if len(recs) != 2 {
		t.Fatalf("len(recs) = %d, want 2", len(recs))
	}
	if recs[0].Encoder != "hevc_nvenc" || recs[0].ParallelJobs != 3 {
		t.Fatalf("unexpected fast_gpu rec: %+v", recs[0])
	}
	if recs[1].Encoder != "libsvtav1" || recs[1].ParallelJobs != 1 || !strings.Contains(recs[1].Summary, "32%") {
		t.Fatalf("unexpected archive_av1 rec: %+v", recs[1])
	}

	cfgPath := filepath.Join(t.TempDir(), "reforge.json")
	saved, err := applyAdvisorRecommendationToDisk(cfgPath, recs[1])
	if err != nil {
		t.Fatalf("applyAdvisorRecommendationToDisk: %v", err)
	}
	if saved.VideoEncoder != "libsvtav1" || saved.QualityPreset != "auto_vmaf" || saved.MaxParallelJobs != 1 {
		t.Fatalf("unexpected saved config: %+v", saved)
	}
}

func TestBuildAdvisorRecommendations_UsesMeasuredParallelism(t *testing.T) {
	results := []webui.AdvisorEncoderResult{
		{
			Encoder:         "hevc_nvenc",
			FPS:             233,
			SpeedX:          7.8,
			OutputBytes:     1_000_000,
			VMAF:            95.5,
			ParallelJobs:    3,
			ParallelFPS:     320,
			ParallelGainPct: 37,
		},
		{
			Encoder:         "av1_nvenc",
			FPS:             247,
			SpeedX:          8.2,
			OutputBytes:     820_000,
			SizeVsHevcPct:   -18.0,
			VMAF:            95.2,
			ParallelJobs:    2,
			ParallelFPS:     296,
			ParallelGainPct: 20,
		},
	}

	recs := BuildAdvisorRecommendations("hevc_nvenc", "av1_nvenc", results, nil, hardware.Info{})
	if len(recs) != 2 {
		t.Fatalf("len(recs) = %d, want 2", len(recs))
	}
	if recs[0].ParallelJobs != 3 || !strings.Contains(recs[0].Summary, "3 parallel jobs") || !strings.Contains(recs[0].Summary, "+37% vs 1 job") {
		t.Fatalf("unexpected hevc_nvenc rec: %+v", recs[0])
	}
	if recs[1].ParallelJobs != 2 || !strings.Contains(recs[1].Summary, "2 parallel jobs") || !strings.Contains(recs[1].Summary, "18% smaller than HEVC") {
		t.Fatalf("unexpected av1_nvenc rec: %+v", recs[1])
	}
}

func TestRenderAdvisorText_ConsistentEnglishAndExplicitUnits(t *testing.T) {
	rep := &webui.AdvisorReport{
		CPUCores:   24,
		BestHEVC:   "hevc_nvenc",
		BestAV1:    "av1_nvenc",
		HasVMAF:    true,
		DurationMs: 20200,
		Results: []webui.AdvisorEncoderResult{
			{
				Encoder:         "hevc_nvenc",
				Kind:            "GPU",
				FPS:             163.6,
				SpeedX:          5.5,
				OutputBytes:     4561305,
				VMAF:            96.0,
				ParallelJobs:    4,
				ParallelFPS:     322,
				ParallelGainPct: 33,
			},
			{
				Encoder:         "av1_nvenc",
				Kind:            "GPU",
				FPS:             163.3,
				SpeedX:          5.4,
				OutputBytes:     6511656,
				SizeVsHevcPct:   43,
				VMAF:            97.3,
				ParallelJobs:    3,
				ParallelFPS:     309,
				ParallelGainPct: 31,
			},
		},
	}
	rep.Recommendations = BuildAdvisorRecommendations(rep.BestHEVC, rep.BestAV1, rep.Results, nil, hardware.Info{})

	out := renderAdvisorText(rep, "")
	for _, want := range []string{
		"1-Job Speed",
		"Parallel Throughput",
		"(HEVC baseline)",
		"(+43% vs HEVC)",
		"4 jobs (322 fps total, +33% vs 1 job)",
		"3 jobs (309 fps total, +31% vs 1 job)",
		"Fast (Best speed / size balance)",
		"Archive AV1 (Maximum space savings)",
		"target 95 / min 92",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("renderAdvisorText missing %q\nfull output:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"Rapide", "parallèles", "cible", "plus léger", "job(s)"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("renderAdvisorText contains unexpected text %q\nfull output:\n%s", forbidden, out)
		}
	}

	outSaved := renderAdvisorText(rep, `✓ Saved "Archive AV1" to reforge.json`)
	if !strings.Contains(outSaved, "Press [Enter], [Esc], or [q] to return to the main menu.") {
		t.Errorf("expected return-to-menu prompt after saving, got:\n%s", outSaved)
	}
}
