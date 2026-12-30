package hardware

import (
	"strings"
	"testing"
)

var (
	rtx5070 = Device{Vendor: vendorNVIDIA, ID: "10de:2d18", Name: "RTX 5070 Laptop", Driver: "32.0.15.9186"}
	radeon  = Device{Vendor: vendorAMD, ID: "1002:7550", Name: "RX 9070", Driver: "32.0.21013.1000"}
	arc     = Device{Vendor: vendorIntel, ID: "8086:7d67", Name: "Intel Graphics", Driver: "32.0.101.6881"}
)

func computer(ffmpeg string, devices ...Device) Info {
	return Info{Devices: devices, Known: true, FFmpeg: ffmpeg}
}

func withDriver(d Device, version string) Device {
	d.Driver = version
	return d
}

func TestStampMatches(t *testing.T) {
	base := computer("8.0", arc, rtx5070)
	tests := []struct {
		name       string
		now        Info
		detection  bool // the saved encoder choice stays valid
		nvencSpeed bool // the saved NVENC measurement stays valid
	}{
		{"nothing changed", base, true, true},
		{"cards listed in another order", computer("8.0", rtx5070, arc), true, true},
		{"NVIDIA driver updated", computer("8.0", arc, withDriver(rtx5070, "33.0")), false, false},
		{"Intel driver updated", computer("8.0", withDriver(arc, "33.0"), rtx5070), false, true},
		{"FFmpeg updated", computer("9.0", arc, rtx5070), false, false},
		{"NVIDIA card replaced by AMD", computer("8.0", arc, radeon), false, false},
		{"AMD card added", computer("8.0", arc, rtx5070, radeon), false, true},
		{"second identical card added", computer("8.0", arc, rtx5070, rtx5070), false, false},
		{"all cards removed", computer("8.0"), false, false},
		{"cards cannot be read", Info{FFmpeg: "8.0"}, true, true},
		{"FFmpeg cannot be read", computer("", arc, rtx5070), true, true},
		{"nothing can be read", Info{}, true, true},
	}
	savedAll, savedNvenc := base.Stamp(), base.StampFor("hevc_nvenc")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.now.Stamp().Matches(&savedAll); got != tt.detection {
				t.Errorf("detection valid = %v, want %v", got, tt.detection)
			}
			if got := tt.now.StampFor("hevc_nvenc").Matches(&savedNvenc); got != tt.nvencSpeed {
				t.Errorf("NVENC measurement valid = %v, want %v", got, tt.nvencSpeed)
			}
		})
	}
}

func TestStampOlderCacheAndNoCard(t *testing.T) {
	if computer("8.0", rtx5070).Stamp().Matches(nil) {
		t.Error("a result without a stamp must be tested again")
	}
	saved := computer("8.0").Stamp()
	if !computer("8.0").Stamp().Matches(&saved) {
		t.Error("a computer without a card must keep its result")
	}
	if computer("8.0", rtx5070).Stamp().Matches(&saved) {
		t.Error("a first card must be noticed")
	}
}

func TestSameCards(t *testing.T) {
	saved := computer("8.0", rtx5070).Stamp()
	if !computer("9.0", withDriver(rtx5070, "33.0")).Stamp().SameCards(&saved) {
		t.Error("a new driver or FFmpeg does not change the card")
	}
	if computer("8.0", radeon).Stamp().SameCards(&saved) {
		t.Error("another card is not the same card")
	}
}

func TestParseFFmpegVersion(t *testing.T) {
	const out = "ffmpeg version 8.0-full_build Copyright (c) 2000\nconfiguration: --enable-nvenc\n"
	got := parseFFmpegVersion(out)
	if !strings.HasPrefix(got, "8.0-full_build#") {
		t.Errorf("got %q", got)
	}
	if parseFFmpegVersion(strings.ReplaceAll(out, "\n", "\r\n")) != got {
		t.Error("line endings must not matter")
	}
	if parseFFmpegVersion(strings.Replace(out, "nvenc", "amf", 1)) == got {
		t.Error("another build of the same version must differ")
	}
	if got := parseFFmpegVersion("command not found"); got != "" {
		t.Errorf("unexpected output gave %q", got)
	}
}

func TestParseHardwareID(t *testing.T) {
	vendor, device, ok := parseHardwareID(`PCI\VEN_10DE&DEV_2D18&SUBSYS_3E281043&REV_A1`)
	if !ok || vendor != "10de" || device != "2d18" {
		t.Errorf("got %q %q %v", vendor, device, ok)
	}
	for _, id := range []string{`ROOT\BasicDisplay`, `SWD\RemoteDisplayEnum`, `PCI\VEN_10DE`, ""} {
		if _, _, ok := parseHardwareID(id); ok {
			t.Errorf("%q is not a PCI card", id)
		}
	}
}

// TestQueryThisComputer runs the real system calls: the result must be stable.
func TestQueryThisComputer(t *testing.T) {
	first, second := Query("ffmpeg"), Query("ffmpeg")
	t.Logf("%s", first)
	saved := first.Stamp()
	if !second.Stamp().Matches(&saved) {
		t.Errorf("two reads differ: %+v and %+v", saved, second.Stamp())
	}
}
