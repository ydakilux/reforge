package encoder

import (
	"reflect"
	"testing"
)

func TestLibx265Name(t *testing.T) {
	enc := NewLibx265Encoder()
	if got := enc.Name(); got != "libx265" {
		t.Errorf("Name() = %q, want %q", got, "libx265")
	}
	if CodecOf(enc) != CodecHEVC {
		t.Errorf("CodecOf() = %q, want %q", CodecOf(enc), CodecHEVC)
	}
	if !IsCPU(enc) {
		t.Error("IsCPU() = false, want true")
	}
}

func TestLibx265QualityArgs(t *testing.T) {
	enc := NewLibx265Encoder()

	wantSlice := func(crf, preset string) []string {
		return []string{"-pix_fmt", "yuv420p10le", "-crf", crf, "-preset", preset, "-x265-params", "aq-mode=3"}
	}

	tests := []struct {
		name   string
		preset string
		width  int
		want   []string
	}{
		// balanced preset (default)
		{"balanced_sd", "balanced", 800, wantSlice("23", "medium")},
		{"balanced_720p", "balanced", 1280, wantSlice("25", "medium")},
		{"balanced_1080p", "balanced", 1920, wantSlice("27", "medium")},
		{"balanced_4k", "balanced", 3840, wantSlice("30", "medium")},

		// high_quality preset
		{"hq_sd", "high_quality", 1024, wantSlice("19", "slow")},
		{"hq_720p", "high_quality", 1280, wantSlice("20", "slow")},
		{"hq_1080p", "high_quality", 1920, wantSlice("21", "slow")},
		{"hq_4k", "high_quality", 3840, wantSlice("23", "slow")},

		// space_saver preset
		{"ss_sd", "space_saver", 640, wantSlice("26", "faster")},
		{"ss_720p", "space_saver", 1280, wantSlice("28", "faster")},
		{"ss_1080p", "space_saver", 1920, wantSlice("30", "faster")},
		{"ss_4k", "space_saver", 2560, wantSlice("33", "faster")},

		// unknown preset falls back to balanced
		{"unknown_1080p", "custom", 1920, wantSlice("27", "medium")},
		{"empty_1080p", "", 1920, wantSlice("27", "medium")},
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

func TestResolveQualityArgsCustomOverride(t *testing.T) {
	enc := NewLibx265Encoder()
	args, q := ResolveQualityArgs(enc, "balanced", 1920, 22)
	if q != 22 {
		t.Errorf("effective q = %d, want 22", q)
	}
	want := []string{"-pix_fmt", "yuv420p10le", "-crf", "22", "-preset", "medium", "-x265-params", "aq-mode=3"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %v, want %v", args, want)
	}
}

func TestLibx265DeviceArgs(t *testing.T) {
	enc := NewLibx265Encoder()
	got := enc.DeviceArgs(0)
	if len(got) != 0 {
		t.Errorf("DeviceArgs(0) = %v, want empty slice", got)
	}
}

func TestLibx265IsAvailable(t *testing.T) {
	enc := NewLibx265Encoder()
	if !enc.IsAvailable("") {
		t.Error("IsAvailable() = false, want true")
	}
	if !enc.IsAvailable("/nonexistent/ffmpeg") {
		t.Error("IsAvailable(/nonexistent/ffmpeg) = false, want true")
	}
}

func TestLibx265ParseError(t *testing.T) {
	enc := NewLibx265Encoder()
	isGPU, msg := enc.ParseError("some random stderr output")
	if isGPU {
		t.Error("ParseError() isGPUError = true, want false")
	}
	if msg != "" {
		t.Errorf("ParseError() msg = %q, want empty string", msg)
	}
}

func TestRegistryRegisterAndGet(t *testing.T) {
	reg := NewRegistry()
	enc := NewLibx265Encoder()

	reg.Register(enc)

	got, ok := reg.Get("libx265")
	if !ok {
		t.Fatal("Get(libx265) returned false, want true")
	}
	if got.Name() != "libx265" {
		t.Errorf("Get(libx265).Name() = %q, want %q", got.Name(), "libx265")
	}
}

func TestRegistryGetNonExistent(t *testing.T) {
	reg := NewRegistry()

	_, ok := reg.Get("hevc_nvenc")
	if ok {
		t.Error("Get(hevc_nvenc) returned true for empty registry, want false")
	}
}

func TestRegistryAll(t *testing.T) {
	reg := NewRegistry()
	enc := NewLibx265Encoder()
	reg.Register(enc)

	all := reg.All()
	if len(all) != 1 {
		t.Fatalf("All() returned %d encoders, want 1", len(all))
	}
	if all[0].Name() != "libx265" {
		t.Errorf("All()[0].Name() = %q, want %q", all[0].Name(), "libx265")
	}
}

func TestRegisterAllBuiltins(t *testing.T) {
	reg := NewRegistry()
	svt := RegisterAll(reg, 6)
	if svt.FilmGrain() != 6 {
		t.Errorf("svt.FilmGrain() = %d, want 6", svt.FilmGrain())
	}
	if got := len(reg.All()); got != 8 {
		t.Fatalf("RegisterAll registered %d encoders, want 8", got)
	}
}

func TestLibx265ImplementsEncoder(t *testing.T) {
	var _ Encoder = (*Libx265Encoder)(nil)
	var _ ExtendedEncoder = (*Libx265Encoder)(nil)
}
