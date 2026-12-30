package encoder

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestSvtAV1Encoder2DMatrix(t *testing.T) {
	enc := NewSvtAV1Encoder(0)
	if enc.Name() != "libsvtav1" {
		t.Fatalf("Name() = %q, want libsvtav1", enc.Name())
	}
	if CodecOf(enc) != CodecAV1 {
		t.Fatalf("CodecOf() = %q, want av1", CodecOf(enc))
	}
	if !IsCPU(enc) {
		t.Fatal("IsCPU() = false, want true")
	}
	if CPUFallbackName(enc) != "libsvtav1" {
		t.Fatalf("CPUFallbackName() = %q, want libsvtav1", CPUFallbackName(enc))
	}

	wantSlice := func(crf, preset, params string) []string {
		return []string{"-pix_fmt", "yuv420p10le", "-crf", crf, "-preset", preset, "-svtav1-params", params}
	}
	baseParams := "tune=0:enable-qm=1:qm-min=0"

	tests := []struct {
		name   string
		preset string
		width  int
		want   []string
	}{
		{"hq_sd", "high_quality", 720, wantSlice("20", "4", baseParams)},
		{"hq_720p", "high_quality", 1280, wantSlice("22", "4", baseParams)},
		{"hq_1080p", "high_quality", 1920, wantSlice("24", "5", baseParams)},
		{"hq_4k", "high_quality", 3840, wantSlice("26", "6", baseParams)},

		{"bal_sd", "balanced", 720, wantSlice("24", "5", baseParams)},
		{"bal_720p", "balanced", 1280, wantSlice("26", "6", baseParams)},
		{"bal_1080p", "balanced", 1920, wantSlice("28", "6", baseParams)},
		{"bal_4k", "balanced", 3840, wantSlice("30", "7", baseParams)},

		{"ss_sd", "space_saver", 720, wantSlice("28", "6", baseParams)},
		{"ss_720p", "space_saver", 1280, wantSlice("30", "7", baseParams)},
		{"ss_1080p", "space_saver", 1920, wantSlice("32", "8", baseParams)},
		{"ss_4k", "space_saver", 3840, wantSlice("35", "8", baseParams)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := enc.QualityArgs(tt.preset, tt.width)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("QualityArgs(%q, %d) = %v, want %v", tt.preset, tt.width, got, tt.want)
			}
		})
	}
}

func TestSvtAV1FilmGrainCapsPresetAt6(t *testing.T) {
	enc := NewSvtAV1Encoder(8)
	// space_saver 4K normally selects preset 8; with film-grain > 0 it must cap at preset 6.
	got := enc.QualityArgs("space_saver", 3840)
	want := []string{
		"-pix_fmt", "yuv420p10le",
		"-crf", "35",
		"-preset", "6",
		"-svtav1-params", "tune=0:enable-qm=1:qm-min=0:film-grain=8",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("QualityArgs with film-grain = %v, want %v", got, want)
	}
}

func TestAV1GPUEncodersMetadataAndFallback(t *testing.T) {
	nv := NewAV1NvencEncoder()
	amf := NewAV1AmfEncoder()
	qsv := NewAV1QsvEncoder()

	for _, enc := range []ExtendedEncoder{nv, amf, qsv} {
		if enc.Codec() != CodecAV1 {
			t.Errorf("%s Codec() = %q, want av1", enc.Name(), enc.Codec())
		}
		if enc.IsCPU() {
			t.Errorf("%s IsCPU() = true, want false", enc.Name())
		}
		if fb := CPUFallbackName(enc); fb != "libsvtav1" {
			t.Errorf("%s CPUFallbackName = %q, want libsvtav1", enc.Name(), fb)
		}
		if args := enc.QualityArgs("balanced", 1920); len(args) == 0 {
			t.Errorf("%s QualityArgs returned empty slice", enc.Name())
		}
	}

	if got := strings.Join(amf.QualityArgs("balanced", 1920), " "); !strings.Contains(got, "-qp_i 68 -qp_p 68") {
		t.Errorf("av1_amf balanced 1080p = %q, want QP index 68", got)
	}
	if got := strings.Join(amf.QualityArgsWithCRF("balanced", 1920, 64), " "); !strings.Contains(got, "-qp_i 255 ") {
		t.Errorf("av1_amf q=64 = %q, want the maximum index 255", got)
	}

	if got := nv.DeviceArgs(1); !reflect.DeepEqual(got, []string{"-gpu", "1"}) {
		t.Errorf("av1_nvenc DeviceArgs(1) = %v, want [-gpu 1]", got)
	}

	if got := nv.DefaultQuality("high_quality", 1920); got != 30 {
		t.Errorf("av1_nvenc high_quality 1080p CQ = %d, want 30", got)
	}
	if got := nv.DefaultQuality("balanced", 1920); got != 35 {
		t.Errorf("av1_nvenc balanced 1080p CQ = %d, want 35", got)
	}
	if got := nv.DefaultQuality("space_saver", 1920); got != 40 {
		t.Errorf("av1_nvenc space_saver 1080p CQ = %d, want 40", got)
	}
	lo, hi := nv.SearchBounds()
	if lo != 20 || hi != 48 {
		t.Errorf("av1_nvenc SearchBounds() = (%d, %d), want (20, 48)", lo, hi)
	}
}

func TestSvtAV1IsAvailableRealFFmpeg(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not in PATH")
	}
	enc := NewSvtAV1Encoder(0)
	_ = enc.IsAvailable(ff)
}
