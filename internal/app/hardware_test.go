package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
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
// the listed encoders work. Every encode is written to a log.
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
grep -qx "$enc" works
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
	b.refreshParallel(nvenc)
	if n := pc.encodes(); n != 0 {
		t.Fatalf("nothing changed and nothing was measured, but %d encodes ran", n)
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
	b.refreshParallel(nvenc)
	want := pc.info.StampFor("hevc_nvenc")
	if got := loadBenchmarkCache(pc.cfgPath).ParallelResults[key]; !want.Matches(got.Hardware) {
		t.Errorf("parallel jobs were not measured again: %+v", got.Hardware)
	}
	pc.encodes()
	b.refreshHardware()
	b.refreshParallel(nvenc)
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
