package encoder

import "testing"

func TestIsHighBitDepth(t *testing.T) {
	for format, want := range map[string]bool{
		"yuv420p": false, "yuvj420p": false, "nv12": false, "yuv444p": false, "bgr24": false, "": false,
		"yuv420p10le": true, "yuv422p10le": true, "yuv444p12le": true, "p010le": true, "gbrp10le": true,
	} {
		if got := isHighBitDepth(format); got != want {
			t.Errorf("isHighBitDepth(%q) = %v, want %v", format, got, want)
		}
	}
}

func TestLosesBitDepth(t *testing.T) {
	enc := NewNvencEncoder()
	if LosesBitDepth(enc, "yuv420p10le") {
		t.Error("a GPU that encodes in 10 bits keeps them")
	}
	enc.SetMissing([]Option{OptionTenBit})
	if !LosesBitDepth(enc, "yuv420p10le") || LosesBitDepth(enc, "yuv420p") {
		t.Error("an 8-bit GPU loses only what a 10-bit source has")
	}
	if LosesBitDepth(NewLibx265Encoder(), "yuv420p10le") {
		t.Error("the CPU encodes in 10 bits")
	}
}
