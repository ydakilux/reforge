package ffmpeg

import (
	"math"
	"testing"
)

func TestReportsDamagedInput(t *testing.T) {
	for stderr, want := range map[string]bool{
		"frame= 100 fps= 25 q=28.0 Lsize= 200kB":                                               false,
		"[matroska,webm @ 0x1] Element at 0x2 ending at 0x3 exceeds containing master element": true,
		"Error while decoding stream #0:0: Invalid data found when processing input":           true,
	} {
		if got := ReportsDamagedInput(stderr); got != want {
			t.Errorf("ReportsDamagedInput(%q) = %v, want %v", stderr, got, want)
		}
	}
}

func TestSumHoles(t *testing.T) {
	frames := func(from, to float64) (times []float64) {
		for i := int(from * 25); i < int(to*25); i++ {
			times = append(times, float64(i)/25)
		}
		return times
	}
	for _, tc := range []struct {
		name  string
		times []float64
		want  float64
	}{
		{"empty", nil, 0},
		{"continuous", frames(0, 10), 0},
		{"two seconds missing", append(frames(0, 4), frames(6, 10)...), 2},
		{"decoding order", []float64{0, 0.12, 0.04, 0.08, 0.24, 0.16, 0.2}, 0},
	} {
		if got := sumHoles(tc.times); math.Abs(got-tc.want) > 0.001 {
			t.Errorf("%s: missing = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestHasSourceCroppingOption(t *testing.T) {
	for name, tc := range map[string]struct {
		help string
		want bool
	}{
		"FFmpeg 7.1 and later":    {"-apply_cropping[:<stream_spec>] <mode>  select the cropping to apply\n", true},
		"FFmpeg 6 decoder option": {"  -apply_cropping    <boolean>    .D.V....... (default true)\n", false},
		"no option":               {"-autorotate  automatically insert correct rotate filters\n", false},
	} {
		if got := hasSourceCroppingOption(tc.help); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
