package converter

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/types"
)

func TestMissingColorTags(t *testing.T) {
	bt709 := types.ColorInfo{ColorPrimaries: "bt709", ColorTransfer: "bt709", ColorSpace: "bt709"}
	hdr := types.ColorInfo{ColorPrimaries: "bt2020", ColorTransfer: "smpte2084", ColorSpace: "bt2020nc"}
	tests := []struct {
		name          string
		width, height int
		color         types.ColorInfo
		want          string
	}{
		{"HD without tags", 1920, 1080, types.ColorInfo{}, "setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709"},
		{"NTSC", 720, 480, types.ColorInfo{}, "setparams=color_primaries=smpte170m:color_trc=smpte170m:colorspace=smpte170m"},
		{"PAL", 720, 576, types.ColorInfo{}, "setparams=color_primaries=bt470bg:color_trc=smpte170m:colorspace=bt470bg"},
		{"only the matrix is known", 1920, 1080, types.ColorInfo{ColorSpace: "bt709"}, "setparams=color_primaries=bt709:color_trc=bt709"},
		{"tagged HD", 1920, 1080, bt709, ""},
		{"HDR10", 3840, 2160, hdr, ""},
		{"HDR10 without primaries", 3840, 2160, types.ColorInfo{ColorTransfer: "smpte2084", ColorSpace: "bt2020nc"}, "setparams=color_primaries=bt2020"},
	}
	ff, _ := exec.LookPath("ffmpeg")
	for _, tt := range tests {
		info := &types.VideoInfo{Width: tt.width, Height: tt.height, Color: tt.color}
		args := BuildConversionArgs("in.mkv", "out.mkv", ".mkv", "hevc_amf", nil, nil, info, DecodeAuto, false)
		got := ""
		for i, a := range args {
			if a == "-vf" {
				got = args[i+1]
			}
		}
		if got != tt.want {
			t.Errorf("%s: filter %q, want %q", tt.name, got, tt.want)
		}
		if got != "" && ff != "" {
			if out, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "color=d=0.1", "-vf", got, "-f", "null", "-").CombinedOutput(); err != nil {
				t.Errorf("%s: FFmpeg refuses %q: %s", tt.name, got, out)
			}
		}
	}
	nvenc := BuildConversionArgs("in.mkv", "out.mkv", ".mkv", "hevc_nvenc", nil, nil, &types.VideoInfo{Width: 1920, Height: 1080}, DecodeAuto, false)
	if strings.Contains(strings.Join(nvenc, " "), "setparams") {
		t.Error("NVENC does not need the color tags")
	}
}
