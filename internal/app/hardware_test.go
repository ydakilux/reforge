package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/gpu/hardware"
	"github.com/ydakilux/reforge/internal/webui"
)

// fakePC simulates a computer: its cards, and an FFmpeg script in which only
// the listed encoders work, and refuse the arguments they are told to refuse.
// Every encode is written to a log.
type fakePC struct {
	t       *testing.T
	dir     string
	ffmpeg  string
	cfgPath string
	info    hardware.Info
}

func newFakePC(t *testing.T) *fakePC {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the simulated FFmpeg is a shell script")
	}
	dir := t.TempDir()
	pc := &fakePC{t: t, dir: dir, ffmpeg: filepath.Join(dir, "ffmpeg"), cfgPath: filepath.Join(dir, "reforge.json")}
	script := fmt.Sprintf(`#!/bin/sh
cd %q
enc=
all=" $* "
while [ $# -gt 0 ]; do
  case "$1" in
    -encoders) printf ' V..... %%s\n' hevc_nvenc hevc_amf hevc_qsv libx265 av1_nvenc av1_amf av1_qsv libsvtav1; exit 0;;
    -filters) exit 0;;
    -c:v) enc=$2; shift;;
  esac
  shift
done
echo "$enc" >> encodes
case "$enc" in lib*) exit 0;; esac
grep -qx "$enc" works || exit 1
while read -r e arg; do
  [ "$e" = "$enc" ] || continue
  case "$all" in *"$arg"*) echo "$enc refuses $arg" >&2; exit 1;; esac
done < refuses
exit 0
`, dir)
	if err := os.WriteFile(pc.ffmpeg, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := queryHardware
	queryHardware = func(string) hardware.Info { return pc.info }
	t.Cleanup(func() { queryHardware = old })
	return pc
}

// become changes the cards ("vendor:device=driver"), FFmpeg and what works.
func (pc *fakePC) become(ffmpeg, cards, works string) {
	pc.t.Helper()
	pc.info = hardware.Info{Known: true, FFmpeg: ffmpeg}
	for _, c := range strings.Fields(cards) {
		id, driver, _ := strings.Cut(c, "=")
		vendor, _, _ := strings.Cut(id, ":")
		pc.info.Devices = append(pc.info.Devices, hardware.Device{Vendor: vendor, ID: id, Driver: driver})
	}
	lines := strings.Join(strings.Fields(works), "\n") + "\n"
	if err := os.WriteFile(filepath.Join(pc.dir, "works"), []byte(lines), 0o644); err != nil {
		pc.t.Fatal(err)
	}
	pc.refuse()
}

// refuse makes encoders fail when an argument contains a text. Each rule is
// "encoder text". It replaces the earlier rules.
func (pc *fakePC) refuse(rules ...string) {
	pc.t.Helper()
	text := strings.Join(rules, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(pc.dir, "refuses"), []byte(text), 0o644); err != nil {
		pc.t.Fatal(err)
	}
}

// encodes returns how many encodes ran since the last call.
func (pc *fakePC) encodes() int {
	path := filepath.Join(pc.dir, "encodes")
	data, _ := os.ReadFile(path)
	os.Remove(path)
	return strings.Count(string(data), "\n")
}

// start simulates one start of the terminal program without any question.
func (pc *fakePC) start(videoEncoder string, explicit bool) *App {
	pc.t.Helper()
	log := logrus.New()
	log.SetOutput(io.Discard)
	a := &App{log: log, configFilePath: pc.cfgPath}
	a.config.VideoEncoder = videoEncoder
	a.config.NonInteractive = true
	a.config.QualityPreset = "balanced"
	a.opts.EncoderExplicit = explicit
	if err := a.selectEncoder(pc.ffmpeg); err != nil {
		pc.t.Fatal(err)
	}
	ch := make(chan string, 64)
	if err := a.runBenchmarks(pc.ffmpeg, ch); err != nil {
		pc.t.Fatal(err)
	}
	return a
}

func TestStartTestsAgainOnlyWhenHardwareChanges(t *testing.T) {
	const nvidia, amd, intel = "10de:2d18", "1002:7550", "8086:7d67"
	t.Setenv("PATH", "/usr/bin:/bin") // no real nvidia-smi
	pc := newFakePC(t)

	steps := []struct {
		name, ffmpeg, cards, works, want string
		tests                            bool
	}{
		{"no card, first start", "8", "", "", "libx265", true},
		{"no card, again", "8", "", "", "libx265", false},
		{"NVIDIA card added", "8", nvidia + "=1", "hevc_nvenc", "hevc_nvenc", true},
		{"again", "8", nvidia + "=1", "hevc_nvenc", "hevc_nvenc", false},
		{"driver updated", "8", nvidia + "=2", "hevc_nvenc", "hevc_nvenc", true},
		{"again", "8", nvidia + "=2", "hevc_nvenc", "hevc_nvenc", false},
		{"FFmpeg too new for the driver", "9", nvidia + "=2", "", "libx265", true},
		{"driver updated for it", "9", nvidia + "=3", "hevc_nvenc", "hevc_nvenc", true},
		{"replaced by AMD", "9", amd + "=1", "hevc_amf", "hevc_amf", true},
		{"again", "9", amd + "=1", "hevc_amf", "hevc_amf", false},
		{"Intel and AMD", "9", intel + "=1 " + amd + "=1", "hevc_amf hevc_qsv", "hevc_amf", true},
		{"listed in another order", "9", amd + "=1 " + intel + "=1", "hevc_amf hevc_qsv", "hevc_amf", false},
		{"AMD card removed", "9", intel + "=1", "hevc_qsv", "hevc_qsv", true},
		{"again", "9", intel + "=1", "hevc_qsv", "hevc_qsv", false},
	}
	for i, s := range steps {
		pc.become(s.ffmpeg, s.cards, s.works)
		pc.encodes()
		a := pc.start("auto", false)
		if a.config.VideoEncoder != s.want {
			t.Errorf("step %d (%s): encoder %s, want %s", i, s.name, a.config.VideoEncoder, s.want)
		}
		if n := pc.encodes(); (n > 0) != s.tests {
			t.Errorf("step %d (%s): %d test encodes, want tests = %v", i, s.name, n, s.tests)
		}
	}
}

// speedTestArg is part of the arguments of the startup speed test only.
const speedTestArg = "-stream_loop"

func TestCardsThatSupportOnlySomeOptions(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	const nvidia, amd, intel = "10de:1b80=1", "1002:67df=1", "8086:1912=1"
	tests := []struct {
		name, cards, works string
		refuses            []string
		want               string
		lacks              []encoder.Option
	}{
		{"recent NVIDIA", nvidia, "hevc_nvenc", nil, "hevc_nvenc", nil},
		{"NVIDIA without temporal AQ and B references", nvidia, "hevc_nvenc",
			[]string{"hevc_nvenc temporal-aq", "hevc_nvenc b_ref_mode"}, "hevc_nvenc",
			[]encoder.Option{encoder.OptionTemporalAQ, encoder.OptionBRef}},
		{"NVIDIA with none of the options", nvidia, "hevc_nvenc",
			[]string{"hevc_nvenc p010le", "hevc_nvenc temporal-aq", "hevc_nvenc rc-lookahead", "hevc_nvenc b_ref_mode"}, "hevc_nvenc",
			[]encoder.Option{encoder.OptionTenBit, encoder.OptionTemporalAQ, encoder.OptionLookahead, encoder.OptionBRef}},
		{"AMD in 8 bits only", amd, "hevc_amf", []string{"hevc_amf p010le"}, "hevc_amf", []encoder.Option{encoder.OptionTenBit}},
		{"Intel in 8 bits only", intel, "hevc_qsv", []string{"hevc_qsv p010le"}, "hevc_qsv", []encoder.Option{encoder.OptionTenBit}},
		{"works only without the real arguments", intel, "hevc_qsv", []string{"hevc_qsv global_quality"}, "libx265", nil},
		{"first card unusable, second one good", nvidia + " " + amd, "hevc_nvenc hevc_amf", []string{"hevc_nvenc -cq"}, "hevc_amf", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pc := newFakePC(t)
			pc.become("8", tt.cards, tt.works)
			pc.refuse(tt.refuses...)
			// The first start tests; the others must reach the same result from
			// the saved tests, whether the encoder is automatic, saved or given.
			for i, s := range []struct {
				enc      string
				explicit bool
			}{{"auto", false}, {"auto", false}, {tt.want, false}, {tt.want, true}} {
				pc.encodes()
				a := pc.start(s.enc, s.explicit)
				if got := a.config.VideoEncoder; got != tt.want {
					t.Fatalf("start %d: encoder %s, want %s", i, got, tt.want)
				}
				if n := pc.encodes(); i > 0 && n != 0 {
					t.Errorf("start %d: %d test encodes, want the saved result", i, n)
				}
				gpu, ok := a.selectedEncoder.(encoder.GPUEncoder)
				if !ok {
					continue
				}
				if got := gpu.Missing(); !slices.Equal(got, tt.lacks) {
					t.Errorf("start %d: options left out: %v, want %v", i, got, tt.lacks)
				}
				for _, rule := range tt.refuses {
					_, arg, _ := strings.Cut(rule, " ")
					if strings.HasPrefix(rule, tt.want) && strings.Contains(strings.Join(gpu.QualityArgs("high_quality", 3840), " "), arg) {
						t.Errorf("start %d: a conversion would still use %s", i, arg)
					}
				}
			}
		})
	}
}

// A cache of an earlier version says which encoder is best, but not what the
// GPU supports.
func TestOldCacheIsTestedOnce(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	pc := newFakePC(t)
	pc.become("8", "10de:1b80=1", "hevc_nvenc")
	pc.refuse("hevc_nvenc temporal-aq")
	stamp := pc.info.Stamp()
	cache := loadBenchmarkCache(pc.cfgPath)
	cache.Detection = &benchmark.DetectionCache{BestEncoder: "hevc_nvenc", Timestamp: time.Now(), Hardware: &stamp}
	if err := benchmark.SaveCache(pc.cfgPath, cache); err != nil {
		t.Fatal(err)
	}
	gpu := pc.start("auto", false).selectedEncoder.(encoder.GPUEncoder)
	if got := gpu.Missing(); !slices.Equal(got, []encoder.Option{encoder.OptionTemporalAQ}) {
		t.Errorf("options left out: %v, want temporal-aq", got)
	}
}

func TestAutoChoosesTheFormatOfTheCard(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	tests := []struct{ setting, works, want string }{
		{"auto", "hevc_nvenc av1_nvenc", "av1_nvenc"},
		{"auto", "hevc_nvenc", "hevc_nvenc"},
		{"auto", "", "libx265"},
		{"auto_hevc", "hevc_nvenc av1_nvenc", "hevc_nvenc"},
		{"auto_av1", "hevc_nvenc", "libsvtav1"},
		{"hevc_nvenc", "hevc_nvenc av1_nvenc", "hevc_nvenc"}, // a saved choice stays
	}
	for _, tt := range tests {
		pc := newFakePC(t)
		pc.become("8", "10de:2d18=1", tt.works)
		if got := pc.start(tt.setting, false).config.VideoEncoder; got != tt.want {
			t.Errorf("%s with %q: %s, want %s", tt.setting, tt.works, got, tt.want)
		}
		hevc, av1 := probeBestEncoders(pc.ffmpeg, pc.cfgPath, pc.info, logrus.New())
		if got := resolveEncoder(tt.setting, hevc, av1); got != tt.want {
			t.Errorf("web run, %s with %q: %s, want %s", tt.setting, tt.works, got, tt.want)
		}
	}
}

func TestFailedSpeedTest(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	const both = "10de:2d18=1 1002:150e=1"
	tests := []struct {
		name, enc string
		explicit  bool
		works     string
		fails     []string
		want      string
	}{
		{"next card", "auto", false, "hevc_nvenc hevc_amf", []string{"hevc_nvenc"}, "hevc_amf"},
		{"next card, AV1", "auto_av1", false, "av1_nvenc av1_amf", []string{"av1_nvenc"}, "av1_amf"},
		{"next card, saved encoder", "hevc_nvenc", false, "hevc_nvenc hevc_amf", []string{"hevc_nvenc"}, "hevc_amf"},
		{"both cards fail", "auto", false, "hevc_nvenc hevc_amf", []string{"hevc_nvenc", "hevc_amf"}, "libx265"},
		{"best format", "auto", false, "av1_nvenc hevc_nvenc", []string{"av1_nvenc"}, "hevc_nvenc"},
		{"only card", "auto_av1", false, "av1_nvenc", []string{"av1_nvenc"}, "libsvtav1"},
		{"--encoder", "hevc_nvenc", true, "hevc_nvenc hevc_amf", []string{"hevc_nvenc"}, "libx265"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pc := newFakePC(t)
			pc.become("8", both, tt.works)
			var rules []string
			for _, enc := range tt.fails {
				rules = append(rules, enc+" "+speedTestArg)
			}
			pc.refuse(rules...)
			for i := 0; i < 2; i++ {
				a := pc.start(tt.enc, tt.explicit)
				if a.config.VideoEncoder != tt.want || a.selectedEncoder.Name() != tt.want {
					t.Fatalf("start %d: encoder %s, want %s", i, a.config.VideoEncoder, tt.want)
				}
				if a.config.MaxParallelJobs < 1 {
					t.Errorf("start %d: %d parallel jobs", i, a.config.MaxParallelJobs)
				}
			}
			// The failure is not final: a card that works again is used again.
			pc.refuse()
			want := tt.enc
			switch tt.enc {
			case "auto":
				want = "hevc_nvenc"
				if strings.Contains(tt.works, "av1") {
					want = "av1_nvenc"
				}
			case "auto_av1":
				want = "av1_nvenc"
			}
			if got := pc.start(tt.enc, tt.explicit).config.VideoEncoder; got != want {
				t.Errorf("after the repair: %s, want %s", got, want)
			}
		})
	}
}

func TestSavedEncoderOfReplacedCard(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	pc := newFakePC(t)
	pc.become("8", "1002:7550=1", "hevc_amf")
	if got := pc.start("hevc_nvenc", false).config.VideoEncoder; got != "hevc_amf" {
		t.Errorf("saved NVENC on an AMD computer gave %s, want hevc_amf", got)
	}
	if got := pc.start("hevc_nvenc", true).config.VideoEncoder; got != "libx265" {
		t.Errorf("--encoder hevc_nvenc gave %s, want libx265 as before", got)
	}
}

func TestRecommendedParallelAfterChange(t *testing.T) {
	pc := newFakePC(t)
	pc.become("8", "10de:2d18=1", "")
	stamp := pc.info.StampFor("hevc_nvenc")
	key := benchmark.ParallelCacheKey("hevc_nvenc")
	cache := loadBenchmarkCache(pc.cfgPath)
	cache.ParallelResults[key] = benchmark.ParallelBenchmarkResult{
		BestParallelism: 3, BestFPS: 300, Timestamp: time.Now(), Hardware: &stamp,
	}
	pc.become("8", "10de:2d18=2", "")
	if got := recommendedParallelForEncoder(cache, pc.info, "hevc_nvenc", 1); got != 3 {
		t.Errorf("same card with a new driver: %d, want 3 until measured again", got)
	}
	pc.become("8", "10de:1f82=2", "")
	if got := recommendedParallelForEncoder(cache, pc.info, "hevc_nvenc", 1); got != 1 {
		t.Errorf("another card: %d, want the default 1", got)
	}
}

func TestWebRunNoticesChange(t *testing.T) {
	pc := newFakePC(t)
	log := logrus.New()
	log.SetOutput(io.Discard)
	pc.become("8", "10de:2d18=1", "hevc_nvenc")
	hevc, av1 := probeBestEncoders(pc.ffmpeg, pc.cfgPath, pc.info, log)
	b := &batchRunner{ctx: context.Background(), cfgPath: pc.cfgPath, ffmpegExe: pc.ffmpeg,
		machine: newMachine(machineInfo{hardware: pc.info, bestHEVC: hevc, bestAV1: av1}), logDest: io.Discard}
	reg := encoder.NewRegistry()
	encoder.RegisterAll(reg, 0)
	nvenc, _ := reg.Get("hevc_nvenc")
	key := benchmark.ParallelCacheKey("hevc_nvenc")

	pc.encodes()
	b.refreshHardware()
	b.refreshParallel(t.Context(), nvenc, 3)
	if n := pc.encodes(); n != 0 {
		t.Fatalf("the settings say how many files at once, but %d encodes ran", n)
	}
	b.hub = webui.NewHub("test", "serve")
	b.refreshParallel(t.Context(), nvenc, 1)
	first := pc.info.StampFor("hevc_nvenc")
	if got := loadBenchmarkCache(pc.cfgPath).ParallelResults[key]; !first.Matches(got.Hardware) {
		t.Errorf("the card was not measured before the first conversion: %+v", got.Hardware)
	}
	if !b.hub.Snapshot().Measuring {
		t.Error("the page does not say that the card is measured")
	}
	b.hub.BeginRun(webui.RunMeta{}, nil)
	if snap := b.hub.Snapshot(); snap.Measuring || snap.State != webui.StateRunning {
		t.Errorf("after the measurement: measuring %v, state %s", snap.Measuring, snap.State)
	}

	stamp := pc.info.StampFor("hevc_nvenc")
	cache := loadBenchmarkCache(pc.cfgPath)
	cache.ParallelResults[key] = benchmark.ParallelBenchmarkResult{BestParallelism: 3, BestFPS: 1, Timestamp: time.Now(), Hardware: &stamp}
	if err := benchmark.SaveCache(pc.cfgPath, cache); err != nil {
		t.Fatal(err)
	}
	pc.become("8", "10de:2d18=2", "hevc_nvenc av1_nvenc")
	b.refreshHardware()
	if b.bestAV1 != "av1_nvenc" {
		t.Errorf("best AV1 encoder after the driver update: %s, want av1_nvenc", b.bestAV1)
	}
	b.refreshParallel(t.Context(), nvenc, 1)
	want := pc.info.StampFor("hevc_nvenc")
	if got := loadBenchmarkCache(pc.cfgPath).ParallelResults[key]; !want.Matches(got.Hardware) {
		t.Errorf("parallel jobs were not measured again: %+v", got.Hardware)
	}
	pc.encodes()
	b.refreshHardware()
	b.refreshParallel(t.Context(), nvenc, 1)
	if n := pc.encodes(); n != 0 {
		t.Errorf("%d encodes ran again without a change", n)
	}
}

// Every batch has its own runner: only the first one after a change may say so.
func TestChangeIsNoticedByOneBatchOnly(t *testing.T) {
	pc := newFakePC(t)
	pc.become("8", "10de:2d18=1", "hevc_nvenc")
	hub := webui.NewHub("test", "serve")
	shared := newMachine(machineInfo{hardware: pc.info, bestHEVC: "hevc_nvenc", bestAV1: "libsvtav1"})
	pc.become("8", "10de:2d18=2", "hevc_nvenc av1_nvenc")
	for i := 0; i < 3; i++ {
		b := &batchRunner{ctx: context.Background(), cfgPath: pc.cfgPath, ffmpegExe: pc.ffmpeg,
			machine: shared, hub: hub, logDest: io.Discard}
		b.refreshHardware()
		if b.bestAV1 != "av1_nvenc" {
			t.Errorf("batch %d uses %s, want av1_nvenc", i, b.bestAV1)
		}
	}
	n := 0
	for _, l := range hub.Snapshot().Logs {
		if strings.Contains(l.Text, "testing again") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("change announced %d times, want once", n)
	}
}
