package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/gpu/benchmark"
	"github.com/ydakilux/reforge/internal/gpu/detect"
	"github.com/ydakilux/reforge/internal/gpu/hardware"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/quality"
	"github.com/ydakilux/reforge/internal/webui"
)

// queryHardware is replaced by tests to simulate other computers.
var queryHardware = hardware.Query

// loadBenchmarkCache returns the saved test results, or an empty cache when
// there are none or the file is unreadable.
func loadBenchmarkCache(cfgPath string) *benchmark.BenchmarkCache {
	cache, _ := benchmark.LoadCache(cfgPath)
	if cache == nil {
		cache = &benchmark.BenchmarkCache{
			Results:         make(map[string]benchmark.BenchmarkResult),
			ParallelResults: make(map[string]benchmark.ParallelBenchmarkResult),
			Version:         "1",
		}
	}
	return cache
}

// bestEncoder returns the best working encoder of a codec. It reuses the result
// in cache if it was obtained on the hardware hw; otherwise, or with force, it
// tests again, updates cache and returns tested = true.
func bestEncoder(ffmpegExe string, cache *benchmark.BenchmarkCache, hw hardware.Info, codec encoder.CodecFamily, force bool, logger *logrus.Logger) (best string, tested bool) {
	if cache.Detection == nil {
		cache.Detection = &benchmark.DetectionCache{}
	}
	saved := cache.Detection
	stamp := hw.Stamp()
	isAV1 := codec == encoder.CodecAV1

	valid, savedBest, savedOn := benchmark.IsDetectionCacheValid(cache, stamp), saved.BestEncoder, saved.Hardware
	probe, choose, cpu := detect.DetectEncoders, detect.SelectBest, "libx265"
	if isAV1 {
		valid, savedBest, savedOn = benchmark.IsAV1DetectionCacheValid(cache, stamp), saved.BestAV1Encoder, saved.AV1Hardware
		probe, choose, cpu = detect.DetectAV1Encoders, detect.SelectBestAV1, "libsvtav1"
	}
	// Without the test of the encoder itself (older caches, or a GPU that failed
	// its speed test), it is unknown which options the GPU supports.
	if valid && savedBest != cpu {
		_, valid = cache.WorkingEncoder(savedBest, hw.StampFor(savedBest))
	}
	if valid && !force {
		logger.Infof("Using cached %s encoder detection: %s", codec, savedBest)
		return savedBest, false
	}
	if savedOn != nil && !stamp.Matches(savedOn) {
		logger.Infof("The graphics card, driver or FFmpeg changed (was %+v, now %+v)", *savedOn, stamp)
	}

	logger.Infof("Auto-detecting %s encoders...", codec)
	best = cpu
	result, err := probe(ffmpegExe, logger)
	if err != nil {
		logger.Warnf("%s encoder detection failed: %v", codec, err)
	} else {
		best = choose(result).Encoder
		logger.Infof("Best %s encoder: %s", codec, best)
		for _, info := range result.Available {
			if info.Encoder == cpu {
				continue
			}
			if info.Available {
				cache.SetWorkingEncoder(info.Encoder, hw.StampFor(info.Encoder), info.Missing)
			} else {
				delete(cache.Encoders, info.Encoder)
			}
		}
	}

	if isAV1 {
		saved.BestAV1Encoder, saved.AV1Timestamp, saved.AV1Hardware = best, time.Now(), &stamp
	} else {
		saved.BestEncoder, saved.Timestamp, saved.Hardware = best, time.Now(), &stamp
	}
	return best, true
}

func joinOptions(options []encoder.Option) string {
	names := make([]string, len(options))
	for i, o := range options {
		names[i] = string(o)
	}
	return strings.Join(names, ", ")
}

// prepareEncoder reports whether enc works on this computer, and makes it leave
// out the options that the GPU lacks. Like bestEncoder, it reuses the result in
// cache unless force is set, and returns tested = true when it changed cache.
func prepareEncoder(ffmpegExe string, cache *benchmark.BenchmarkCache, hw hardware.Info, enc encoder.Encoder, force bool, logger *logrus.Logger) (works, tested bool) {
	gpu, ok := enc.(encoder.GPUEncoder)
	if !ok {
		return true, false // CPU encoders have nothing to test
	}
	stamp := hw.StampFor(enc.Name())
	if saved, ok := cache.WorkingEncoder(enc.Name(), stamp); ok && !force {
		gpu.SetMissing(saved.Missing)
		return true, false
	}
	if err := encoder.Probe(ffmpegExe, gpu); err != nil {
		logger.Debugf("%s does not work: %v", enc.Name(), err)
		delete(cache.Encoders, enc.Name())
		return false, true
	}
	cache.SetWorkingEncoder(enc.Name(), stamp, gpu.Missing())
	return true, true
}

// probeBestEncoders returns the best HEVC and AV1 encoders for the hardware hw
// and saves them when they had to be tested.
func probeBestEncoders(ffmpegExe, cfgPath string, hw hardware.Info, logger *logrus.Logger) (bestHEVC, bestAV1 string) {
	cache := loadBenchmarkCache(cfgPath)
	bestHEVC, testedHEVC := bestEncoder(ffmpegExe, cache, hw, encoder.CodecHEVC, false, logger)
	bestAV1, testedAV1 := bestEncoder(ffmpegExe, cache, hw, encoder.CodecAV1, false, logger)
	if testedHEVC || testedAV1 {
		if err := benchmark.SaveCache(cfgPath, cache); err != nil {
			logger.Warnf("Failed to save detection cache: %v", err)
		}
	}
	return bestHEVC, bestAV1
}

// workingGPUEncoder returns the encoder called name, ready for use, if it is a
// GPU encoder that works on this computer, or nil.
func workingGPUEncoder(reg *encoder.Registry, name, ffmpegExe string, cache *benchmark.BenchmarkCache, hw hardware.Info, logger *logrus.Logger) encoder.Encoder {
	enc, ok := reg.Get(name)
	if !ok || encoder.IsCPU(enc) {
		return nil
	}
	if works, _ := prepareEncoder(ffmpegExe, cache, hw, enc, false, logger); !works {
		return nil
	}
	return enc
}

// measuredElsewhere reports whether the parallel measurement of an encoder is
// known to come from another graphics card, driver or FFmpeg.
func measuredElsewhere(cache *benchmark.BenchmarkCache, encName string, hw hardware.Stamp) bool {
	saved := cache.ParallelResults[benchmark.ParallelCacheKey(encName)].Hardware
	return saved != nil && !hw.Matches(saved)
}

// sweepParallel measures how many encodes of the clip at refPath to run at once.
func sweepParallel(ctx context.Context, ffmpegExe, refPath string, enc encoder.Encoder, hw hardware.Info, logger *logrus.Logger) (*benchmark.ParallelBenchmarkResult, error) {
	res, err := sweepClip(ctx, ffmpegExe, newGeneratedClip(refPath), enc, enc.QualityArgs("balanced", 1920), nil, advisorMaxParallel, true, logger)
	if err != nil {
		return nil, err
	}
	stamp := hw.StampFor(enc.Name())
	res.Hardware = &stamp
	return res, nil
}

// resolveEncoder returns the encoder that a setting stands for on this computer.
// "auto" also chooses the format: AV1 makes the smallest files, but only a
// graphics card converts to it fast enough, so without one it is HEVC.
func resolveEncoder(setting, bestHEVC, bestAV1 string) string {
	switch setting {
	case "", "auto":
		if bestAV1 != "" && bestAV1 != "libsvtav1" {
			return bestAV1
		}
		return bestHEVC
	case "auto_hevc":
		return bestHEVC
	case "auto_av1":
		return bestAV1
	}
	return setting
}

func webCapabilities(bestHEVC, bestAV1 string, caps quality.Capabilities) webui.CapabilitiesInfo {
	return webui.CapabilitiesInfo{
		BestHEVC: bestHEVC,
		BestAV1:  bestAV1,
		HasVMAF:  caps.HasVMAF,
		HasSSIM:  caps.HasSSIM,
		Encoders: cfgpkg.ValidEncoders(),
	}
}

// machineInfo is what Reforge found out about this computer.
type machineInfo struct {
	hardware hardware.Info // what the encoders were detected on
	bestHEVC string
	bestAV1  string
	qCaps    quality.Capabilities
}

// machine holds the latest machineInfo. Every batch started through the Web UI
// shares it, so that a change is noticed once and not again by each batch.
type machine struct {
	mu       sync.Mutex
	info     machineInfo
	measured map[string]bool // encoders measured by refreshParallel
}

func newMachine(info machineInfo) *machine { return &machine{info: info} }

func (m *machine) get() machineInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.info
}

func (m *machine) set(info machineInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.info = info
	m.measured = nil
}

// firstMeasurement reports whether the encoder was not yet measured since the
// start or the last hardware change, and records that it is now.
func (m *machine) firstMeasurement(encName string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.measured[encName] {
		return false
	}
	if m.measured == nil {
		m.measured = make(map[string]bool)
	}
	m.measured[encName] = true
	return true
}

// refreshHardware detects the encoders again if the hardware changed since the
// last batch: the server can stay up for weeks.
func (b *batchRunner) refreshHardware() {
	b.machineInfo = b.machine.get()
	now := queryHardware(b.ffmpegExe)
	before := b.hardware.Stamp()
	if now.Stamp().Matches(&before) {
		return
	}
	b.notify(i18n.T("Graphics card, driver or FFmpeg changed: testing again…"))
	b.hardware = now
	b.bestHEVC, b.bestAV1 = probeBestEncoders(b.ffmpegExe, b.cfgPath, now, b.logger())
	b.qCaps = quality.ProbeCapabilities(b.ffmpegExe)
	b.machine.set(b.machineInfo)
	if b.hub != nil {
		b.hub.SetCapabilities(webCapabilities(b.bestHEVC, b.bestAV1, b.qCaps))
	}
}

// prepare is prepareEncoder for a batch. It saves a new test result.
func (b *batchRunner) prepare(cache *benchmark.BenchmarkCache, enc encoder.Encoder) bool {
	works, tested := prepareEncoder(b.ffmpegExe, cache, b.hardware, enc, false, b.logger())
	if tested {
		if err := benchmark.SaveCache(b.cfgPath, cache); err != nil {
			b.logger().Warnf("Failed to save detection cache: %v", err)
		}
	}
	return works
}

// refreshParallel measures how many files the graphics card converts at once if
// there is no saved result for this encoder and hardware. A number of files in
// the settings (jobs) is used instead of a first measurement.
func (b *batchRunner) refreshParallel(ctx context.Context, enc encoder.Encoder, jobs int) {
	cache := loadBenchmarkCache(b.cfgPath)
	key := benchmark.ParallelCacheKey(enc.Name())
	if encoder.IsCPU(enc) || benchmark.IsParallelCacheValid(cache, key, b.hardware.StampFor(enc.Name())) {
		return
	}
	if _, measured := cache.ParallelResults[key]; !measured && jobs > 1 {
		return
	}
	// A card that cannot be measured must not delay every batch.
	if !b.machine.firstMeasurement(enc.Name()) {
		return
	}
	if b.hub != nil {
		b.hub.BeginMeasuring()
	}
	b.notify(i18n.T("Measuring how many files %s converts at once (about 20 seconds)…", enc.Name()))
	log := b.logger()

	tmpDir, err := os.MkdirTemp("", "reforge-sweep-*")
	if err != nil {
		log.Warnf("Parallel sweep skipped: %v", err)
		return
	}
	defer os.RemoveAll(tmpDir)
	refPath := filepath.Join(tmpDir, "ref.mp4")
	if err := generateAdvisorReference(ctx, b.ffmpegExe, refPath); err != nil {
		log.Warnf("Parallel sweep skipped: %v", err)
		return
	}
	res, err := sweepParallel(ctx, b.ffmpegExe, refPath, enc, b.hardware, log)
	if err != nil {
		log.Warnf("Parallel sweep failed: %v", err)
		return
	}
	cache.ParallelResults[res.CacheKey] = *res
	if err := benchmark.SaveCache(b.cfgPath, cache); err != nil {
		log.Warnf("Failed to save benchmark cache: %v", err)
	}
}

func (b *batchRunner) notify(msg string) {
	if b.hub != nil {
		b.hub.OnLog(msg)
	}
}

func (b *batchRunner) logger() *logrus.Logger {
	log := logrus.New()
	if b.logDest != nil {
		log.SetOutput(b.logDest)
	}
	return log
}
