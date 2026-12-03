package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/gpu/benchmark"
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

	recs := BuildAdvisorRecommendations("hevc_nvenc", "libsvtav1", results, cache)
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
