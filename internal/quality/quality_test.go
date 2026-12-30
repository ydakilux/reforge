package quality

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/encoder"
)

func TestParseFilterList(t *testing.T) {
	sample := `
 Filters:
  ... libvmaf           VV->V      Calculate the VMAF between two video streams.
  ... ssim              VV->V      Calculate the SSIM between two video streams.
`
	caps := ParseFilterList(sample)
	if !caps.HasVMAF || !caps.HasSSIM {
		t.Fatalf("caps = %+v, want HasVMAF=true HasSSIM=true", caps)
	}
	if caps.PreferredMetric() != MetricVMAF {
		t.Errorf("PreferredMetric() = %q, want vmaf", caps.PreferredMetric())
	}

	ssimOnly := ParseFilterList("  ... ssim   VV->V  Calculate SSIM")
	if ssimOnly.PreferredMetric() != MetricSSIM {
		t.Errorf("PreferredMetric(ssimOnly) = %q, want ssim", ssimOnly.PreferredMetric())
	}
}

func TestParseScore(t *testing.T) {
	vmafOut := `[Parsed_libvmaf_2 @ 0x123] VMAF score: 95.642100`
	s, ok := ParseScore(vmafOut, MetricVMAF)
	if !ok || s < 95.64 || s > 95.65 {
		t.Errorf("ParseScore(VMAF) = %f, %v; want ~95.642, true", s, ok)
	}

	ssimOut := `[Parsed_ssim_2 @ 0x123] SSIM Y:0.985000 (18.23) U:0.991 V:0.992 All:0.987123 (18.90)`
	s2, ok := ParseScore(ssimOut, MetricSSIM)
	if !ok || s2 < 0.987 || s2 > 0.988 {
		t.Errorf("ParseScore(SSIM) = %f, %v; want ~0.987123, true", s2, ok)
	}
}

func TestVerifyAndCalibrateWindows(t *testing.T) {
	short := VerifyWindows(45)
	if len(short) != 1 || short[0].DurationSec != 45 {
		t.Errorf("VerifyWindows(45) = %+v, want 1 full window", short)
	}

	movie := VerifyWindows(7200) // 2h movie
	if len(movie) != 6 {
		t.Fatalf("VerifyWindows(7200) len = %d, want 6", len(movie))
	}
	// First sample must skip intro (<8% = 576s), last must end before 92% (6624s)
	if movie[0].StartSec < 800 {
		t.Errorf("first window StartSec = %.1f, expected >= 864s (12%%)", movie[0].StartSec)
	}
	last := movie[len(movie)-1]
	if last.StartSec+last.DurationSec > 6625 {
		t.Errorf("last window end = %.1f, expected <= 6624s (92%%)", last.StartSec+last.DurationSec)
	}

	cal := CalibrateWindowsForWidth(7200, 1920)
	if len(cal) != 3 {
		t.Fatalf("CalibrateWindowsForWidth(7200, 1920) len = %d, want 3", len(cal))
	}
	cal4K := CalibrateWindowsForWidth(7200, 3840)
	if len(cal4K) != 2 || cal4K[0].DurationSec != 4.0 {
		t.Fatalf("CalibrateWindowsForWidth(7200, 3840) = %+v, want 2x4s windows", cal4K)
	}
}

func TestRealFFmpegVerifyAndAutoCRF(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real FFmpeg VMAF/Auto-CRF test in short mode")
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found in PATH")
	}
	caps := ProbeCapabilities(ff)
	if !caps.HasVMAF {
		t.Skip("ffmpeg built without libvmaf")
	}
	svt := encoder.NewSvtAV1Encoder(0)
	if !svt.IsAvailable(ff) {
		t.Skip("ffmpeg built without libsvtav1")
	}

	tmp := t.TempDir()
	src := filepath.Join(tmp, "src.mkv")
	// Generate a rich 2.5s synthetic clip encoded at near-lossless H.264 CRF 14
	genCmd := exec.Command(ff, "-y", "-hide_banner", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=s=640x360:r=24:d=2.5",
		"-c:v", "libx264", "-crf", "14", src)
	if out, err := genCmd.CombinedOutput(); err != nil {
		t.Fatalf("generate source clip: %v — %s", err, string(out))
	}

	log := logrus.New()
	log.SetLevel(logrus.WarnLevel)

	var pctUpdates, iterUpdates int
	calRes, err := FindOptimalCRF(context.Background(), CalibrateOptions{
		FFmpegExe:     ff,
		SourcePath:    src,
		TempDir:       tmp,
		JobTag:        "t1",
		Encoder:       svt,
		Preset:        "auto_vmaf",
		Width:         640,
		TotalDuration: 2.5,
		TargetVMAF:    94.0,
		Caps:          caps,
		Logger:        log,
		OnPctProgress: func(pct int) { pctUpdates++ },
		OnIterationResult: func(iter, maxIter, crf int, meanVMAF, minVMAF float64) {
			iterUpdates++
		},
	})
	if err != nil {
		t.Fatalf("FindOptimalCRF: %v", err)
	}
	if pctUpdates == 0 || iterUpdates == 0 {
		t.Errorf("expected progress & iteration callbacks, got pctUpdates=%d iterUpdates=%d", pctUpdates, iterUpdates)
	}
	if calRes.OptimalCRF < 16 || calRes.OptimalCRF > 38 {
		t.Errorf("OptimalCRF = %d out of bounds [16..38]", calRes.OptimalCRF)
	}
	if calRes.EstimatedVMAF < 85 {
		t.Errorf("EstimatedVMAF = %.2f unexpectedly low", calRes.EstimatedVMAF)
	}

	// Verify Level 1 on an encoded clip
	encOut := filepath.Join(tmp, "out.mkv")
	qArgs := svt.QualityArgsWithCRF("balanced", 640, calRes.OptimalCRF)
	args := append([]string{"-y", "-hide_banner", "-v", "error", "-i", src, "-c:v", "libsvtav1"}, qArgs...)
	args = append(args, encOut)
	if out, err := exec.Command(ff, args...).CombinedOutput(); err != nil {
		t.Fatalf("encode out.mkv: %v — %s", err, string(out))
	}

	verRes, err := Verify(context.Background(), VerifyOptions{
		FFmpegExe:     ff,
		SourcePath:    src,
		EncodedPath:   encOut,
		TotalDuration: 2.5,
		Width:         640,
		Caps:          caps,
		Logger:        log,
	})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if verRes.Metric != MetricVMAF || verRes.Mean < 85 {
		t.Errorf("Verify result = %+v, want VMAF >= 85", verRes)
	}
}

func TestVerifyWindowsForContainer(t *testing.T) {
	// MPEG-TS (even with a .mp4 filename) must use a single unseeked StartSec=0
	// window to avoid frame misalignment on indexless containers.
	tsWins := VerifyWindowsForContainer(4037.0, "mpegts", "stream.mp4")
	if len(tsWins) != 1 || tsWins[0].StartSec != 0 || tsWins[0].DurationSec != 15.0 {
		t.Fatalf("mpegts windows = %+v, want single [0..15s] window", tsWins)
	}

	// Short MPEG-TS clip uses full duration (DurationSec=0).
	shortTS := VerifyWindowsForContainer(10.0, "", "clip.ts")
	if len(shortTS) != 1 || shortTS[0].StartSec != 0 || shortTS[0].DurationSec != 0 {
		t.Fatalf("short .ts windows = %+v, want single full window", shortTS)
	}

	// Normal indexed MP4 keeps multi-window sampling.
	mp4Wins := VerifyWindowsForContainer(4037.0, "mov,mp4,m4a,3gp,3g2,mj2", "movie.mp4")
	if len(mp4Wins) < 3 {
		t.Fatalf("indexed mp4 windows count = %d, want >= 3", len(mp4Wins))
	}
	for _, w := range mp4Wins {
		if w.StartSec != float64(int64(w.StartSec)) {
			t.Errorf("expected whole-second StartSec on long video, got %.3f", w.StartSec)
		}
	}
}

func TestBuildQualityFilter(t *testing.T) {
	got0 := buildQualityFilter(MetricVMAF, 8, 3, false, 0, 0)
	want0 := "[0:v]setpts=PTS-STARTPTS[d];[1:v]setpts=PTS-STARTPTS[r];[d][r]libvmaf=n_threads=8:n_subsample=3"
	if got0 != want0 {
		t.Errorf("unshifted filter = %q, want %q", got0, want0)
	}

	gotEnc := buildQualityFilter(MetricVMAF, 8, 3, true, 1, 0)
	wantEnc := "[0:v]trim=start_frame=1,setpts=PTS-STARTPTS[d];[1:v]setpts=PTS-STARTPTS[r];[d][r]libvmaf=n_threads=8:n_subsample=3:model=version=vmaf_4k_v0.6.1"
	if gotEnc != wantEnc {
		t.Errorf("enc-shifted filter = %q, want %q", gotEnc, wantEnc)
	}

	gotSrc := buildQualityFilter(MetricSSIM, 4, 3, false, 0, 2)
	wantSrc := "[0:v]setpts=PTS-STARTPTS[d];[1:v]trim=start_frame=2,setpts=PTS-STARTPTS[r];[d][r]ssim"
	if gotSrc != wantSrc {
		t.Errorf("src-shifted filter = %q, want %q", gotSrc, wantSrc)
	}
}
