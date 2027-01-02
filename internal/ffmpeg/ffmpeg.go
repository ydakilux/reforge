// Package ffmpeg wraps FFmpeg and FFprobe execution, progress parsing, and
// process suspend/resume on Windows.
package ffmpeg

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/types"
)

const (
	// ExitCodeInternal is the synthetic exit code returned when FFmpeg cannot be started or its process state is unknown.
	ExitCodeInternal = 999
	// FFprobeTimeout is the maximum time allowed for an FFprobe duration query.
	FFprobeTimeout = 30 * time.Second

	// maxScanLine is the longest single stdout/stderr line the scanners accept.
	maxScanLine = 1024 * 1024
)

var (
	ecoMu      sync.Mutex
	globalEco  bool
	activePIDs = make(map[int]struct{})
)

// SetGlobalEcoMode dynamically enables or disables quiet background Eco mode
// (low CPU/GPU priority, EcoQoS, reduced CPU affinity) across all running and
// future FFmpeg child processes.
func SetGlobalEcoMode(eco bool) {
	ecoMu.Lock()
	globalEco = eco
	pids := make([]int, 0, len(activePIDs))
	for pid := range activePIDs {
		pids = append(pids, pid)
	}
	ecoMu.Unlock()

	for _, pid := range pids {
		setProcessEcoMode(pid, eco)
	}
}

// UsableCPUs returns the number of logical CPUs that FFmpeg may use now. Eco
// mode leaves half of them to other programs on Windows (see setProcessEcoMode).
func UsableCPUs() int {
	ecoMu.Lock()
	defer ecoMu.Unlock()
	cpus := runtime.NumCPU()
	if globalEco && cpus >= 4 && runtime.GOOS == "windows" {
		cpus -= cpus / 2
	}
	return cpus
}

var applyCroppingCache sync.Map // ffmpegExe -> bool

// SupportsApplyCropping reports whether ffmpegExe supports the FFmpeg 7+
// input option `-apply_cropping codec` (which preserves codec macroblock
// cropping while ignoring QuickTime container `clap` Frame Cropping).
// Results are cached per executable path.
func SupportsApplyCropping(ffmpegExe string) bool {
	if ffmpegExe == "" {
		return false
	}
	if cached, ok := applyCroppingCache.Load(ffmpegExe); ok {
		return cached.(bool)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffmpegExe, "-hide_banner", "-h", "full").CombinedOutput()
	supported := err == nil && hasSourceCroppingOption(string(out))
	applyCroppingCache.Store(ffmpegExe, supported)
	return supported
}

// hasSourceCroppingOption looks for the ffmpeg tool option that accepts
// "codec" (FFmpeg 7.1+) in `ffmpeg -h full` output. Older versions only list a
// decoder option of the same name that takes a boolean and rejects "codec".
func hasSourceCroppingOption(help string) bool {
	for _, line := range strings.Split(help, "\n") {
		if strings.Contains(line, "-apply_cropping") && !strings.Contains(line, "<boolean>") {
			return true
		}
	}
	return false
}

func registerActivePID(pid int) func() {
	ecoMu.Lock()
	activePIDs[pid] = struct{}{}
	eco := globalEco
	ecoMu.Unlock()

	if eco {
		setProcessEcoMode(pid, true)
	} else {
		disablePowerThrottlingPID(pid)
	}
	return func() {
		ecoMu.Lock()
		delete(activePIDs, pid)
		ecoMu.Unlock()
	}
}

// MakeSuspendFn returns a suspend/resume callback for the given *exec.Cmd.
// Pass true to suspend, false to resume. Safe to call before the process starts
// (it checks cmd.Process for nil).
func MakeSuspendFn(cmd *exec.Cmd) func(suspend bool) {
	return func(suspend bool) {
		if cmd.Process == nil {
			return
		}
		if suspend {
			suspendProcess(cmd.Process.Pid)
		} else {
			resumeProcess(cmd.Process.Pid)
		}
	}
}

// Run executes FFmpeg with the given args. onProgress is called with the
// percentage (0-100) each time it changes; pass nil to disable callbacks.
// registerSuspend, if non-nil, is called with a suspend/resume function once
// the process starts — the caller should unregister it when Run returns.
func Run(ctx context.Context, ffmpegExe string, args []string, filePath string, totalDuration float64, logger *logrus.Logger, onProgress func(pct int), registerSuspend func(fn func(suspend bool)) (unregister func())) (int, string) {
	cmd := exec.CommandContext(ctx, ffmpegExe, args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		logger.Errorf("Failed to create stdout pipe: %v", err)
		return ExitCodeInternal, ""
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		logger.Errorf("Failed to create stderr pipe: %v", err)
		return ExitCodeInternal, ""
	}

	endWithParent(cmd)
	if err := cmd.Start(); err != nil {
		logger.Errorf("Failed to start FFmpeg: %v", err)
		return ExitCodeInternal, ""
	}
	if err := afterStart(cmd); err != nil {
		logger.Debugf("FFmpeg would keep running if Reforge crashed: %v", err)
	}
	unregisterPID := registerActivePID(cmd.Process.Pid)
	defer unregisterPID()

	// Register suspend/resume callback now that the process is running.
	if registerSuspend != nil {
		unregister := registerSuspend(MakeSuspendFn(cmd))
		defer unregister()
	}

	var stderrBuf boundedBuf
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		// Always drain stderr to EOF: if the scanner stops early (e.g. a line
		// longer than its buffer) and the pipe fills up, FFmpeg blocks forever.
		defer io.Copy(io.Discard, stderr) //nolint:errcheck
		errScanner := bufio.NewScanner(stderr)
		errScanner.Buffer(make([]byte, 0, 64*1024), maxScanLine)
		corruptErrorCount := 0
		killed := false
		for errScanner.Scan() {
			line := errScanner.Text()
			stderrBuf.WriteString(line)
			stderrBuf.WriteByte('\n')

			if !killed {
				lower := strings.ToLower(line)
				if isFatalDecoderCorruptLine(lower) {
					corruptErrorCount++
					if corruptErrorCount >= 2 {
						if logger != nil {
							logger.Errorf("Corrupt stream detected in %s — stopping conversion immediately to skip file", filePath)
						}
						killed = true
						killProcess(cmd)
					}
				}
			}
		}
	}()

	lastPct := -1
	var lastSent time.Time
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxScanLine)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "out_time_ms=") || strings.HasPrefix(line, "out_time_us=") || strings.HasPrefix(line, "out_time=") {
			parts := strings.Split(line, "=")
			if len(parts) == 2 {
				var outTime float64
				if strings.HasPrefix(line, "out_time_ms=") {
					if val, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
						outTime = float64(val) / 1000000.0
					}
				} else if strings.HasPrefix(line, "out_time_us=") {
					if val, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
						outTime = float64(val) / 1000000.0
					}
				} else if strings.HasPrefix(line, "out_time=") {
					timeParts := strings.Split(parts[1], ":")
					if len(timeParts) == 3 {
						h, _ := strconv.Atoi(timeParts[0])
						m, _ := strconv.Atoi(timeParts[1])
						s, _ := strconv.ParseFloat(timeParts[2], 64)
						outTime = float64(h*3600+m*60) + s
					}
				}

				if totalDuration > 0 && outTime > 0 {
					pct := int(100 * outTime / totalDuration)
					if pct > lastPct {
						lastPct = pct
						if onProgress != nil {
							now := time.Now()
							if pct >= 100 || lastSent.IsZero() || now.Sub(lastSent) >= 500*time.Millisecond {
								lastSent = now
								onProgress(pct)
							}
						}
					}
				}
			}
		}
	}

	// Drain whatever the progress scanner left (e.g. after an over-long line) so
	// FFmpeg can never block on a full stdout pipe.
	io.Copy(io.Discard, stdout) //nolint:errcheck
	<-stderrDone

	if err := cmd.Wait(); err != nil {
		stderrStr := stderrBuf.String()
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), stderrStr
		}
		killProcess(cmd)
		return ExitCodeInternal, stderrStr
	}

	return 0, stderrBuf.String()
}

// GetDuration runs FFprobe to extract the total duration (in seconds) of filePath. Returns 0 if FFprobe is unavailable or the query fails.
func GetDuration(ctx context.Context, filePath, ffprobeExe string, logger *logrus.Logger) float64 {
	if ffprobeExe == "" {
		return 0.0
	}

	ctx, cancel := context.WithTimeout(ctx, FFprobeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffprobeExe, "-v", "error", "-show_entries", "format=duration", "-of", "json", filePath)
	output, err := cmd.Output()
	if err != nil {
		return 0.0
	}

	var result struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}

	if err := json.Unmarshal(output, &result); err != nil {
		return 0.0
	}

	duration, _ := strconv.ParseFloat(result.Format.Duration, 64)
	return duration
}

// GetMediaInfo probes all streams (video, audio, subtitle) in a file and
// returns a VideoInfo struct populated with codec, geometry, HDR colour
// metadata, and per-stream audio/subtitle details.
func GetMediaInfo(ctx context.Context, filePath, ffprobeExe string) (*types.VideoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, FFprobeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobeExe,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var result struct {
		Format struct {
			FormatName string `json:"format_name"`
		} `json:"format"`
		Streams []struct {
			CodecType      string `json:"codec_type"`
			CodecName      string `json:"codec_name"`
			CodecTag       string `json:"codec_tag_string"`
			Width          int    `json:"width"`
			Height         int    `json:"height"`
			ColorPrimaries string `json:"color_primaries"`
			ColorTransfer  string `json:"color_transfer"`
			ColorSpace     string `json:"color_space"`
			ColorRange     string `json:"color_range"`
			PixFmt         string `json:"pix_fmt"`
			Channels       int    `json:"channels"`
			SideDataList   []struct {
				SideDataType string `json:"side_data_type"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	info := &types.VideoInfo{
		ContainerFormat: result.Format.FormatName,
	}
	videoFound := false

	for _, s := range result.Streams {
		switch s.CodecType {
		case "video":
			info.VideoStreams++
			if !videoFound {
				var sideTypes []string
				for _, sd := range s.SideDataList {
					sideTypes = append(sideTypes, sd.SideDataType)
					if strings.EqualFold(sd.SideDataType, "Display Matrix") {
						info.HasRotation = true
					}
				}
				info.PixelFormat = s.PixFmt
				info.Format = s.CodecName
				info.CodecID = s.CodecTag
				info.Width = s.Width
				info.Height = s.Height
				info.HasDolbyVision = IsDolbyVision(s.CodecTag, sideTypes)
				info.Color = types.ColorInfo{
					ColorPrimaries: s.ColorPrimaries,
					ColorTransfer:  s.ColorTransfer,
					ColorSpace:     s.ColorSpace,
					ColorRange:     s.ColorRange,
				}
				videoFound = true
			}
		case "audio":
			info.AudioStreams = append(info.AudioStreams, types.AudioStream{
				CodecName: s.CodecName,
				Channels:  s.Channels,
			})
		case "subtitle":
			info.SubtitleStreams = append(info.SubtitleStreams, types.SubtitleStream{
				CodecName: s.CodecName,
			})
		}
	}

	if !videoFound {
		return nil, fmt.Errorf("no video stream found")
	}
	return info, nil
}

// IsHEVC reports whether the given codec name or tag identifies an HEVC/H.265
// stream. Recognises codec_name "hevc", the common MP4 tag "hvc1", and any
// string that contains "HEVC" or "HVC1" (case-insensitive).
func IsHEVC(format, codecID string) bool {
	fUpper := strings.ToUpper(format)
	cUpper := strings.ToUpper(codecID)
	return fUpper == "HEVC" ||
		strings.Contains(fUpper, "HEVC") ||
		cUpper == "HVC1" ||
		strings.Contains(cUpper, "HVC1")
}

// IsAV1 reports whether the given codec name or tag identifies an AV1 stream
// (codec_name "av1", MP4 fourcc "av01", or Matroska "V_AV1").
func IsAV1(format, codecID string) bool {
	fUpper := strings.ToUpper(format)
	cUpper := strings.ToUpper(codecID)
	return fUpper == "AV1" ||
		fUpper == "V_AV1" ||
		strings.Contains(fUpper, "AV1") && !strings.Contains(fUpper, "WMAV1") ||
		cUpper == "AV01" ||
		strings.Contains(cUpper, "AV01")
}

// IsDolbyVision reports whether a video stream carries Dolby Vision metadata
// via its codec tag (dvhe, dvh1, dav1) or FFprobe side_data_list ("DOVI configuration record").
func IsDolbyVision(codecID string, sideDataTypes []string) bool {
	cUpper := strings.ToUpper(strings.TrimSpace(codecID))
	if cUpper == "DVHE" || cUpper == "DVH1" || cUpper == "DAV1" {
		return true
	}
	for _, sd := range sideDataTypes {
		if strings.Contains(strings.ToUpper(sd), "DOVI") || strings.Contains(strings.ToUpper(sd), "DOLBY VISION") {
			return true
		}
	}
	return false
}

// ReadableCodec returns a human-readable codec name for database storage and UI
// display. Printable FourCC tags (e.g. "avc1", "hvc1", "vp09") are preserved;
// empty tags or raw bracketed byte tags such as MPEG-TS "[27][0][0][0]" or
// Matroska "[0][0][0][0]" fall back to FFprobe's codec_name (e.g. "h264").
func ReadableCodec(format, codecID string) string {
	tag := strings.TrimSpace(codecID)
	if tag != "" && !strings.HasPrefix(tag, "[") && !strings.EqualFold(tag, "0x0000") && !strings.EqualFold(tag, "unknown") {
		return tag
	}
	if f := strings.TrimSpace(format); f != "" {
		return strings.ToLower(f)
	}
	return tag
}

var ffmpegBracketPrefixRe = regexp.MustCompile(`^\[[^\]]+@\s*[0-9a-fA-Fx]+\]\s*`)

// isFatalDecoderCorruptLine matches genuine video decoder corruption errors
// that indicate an unplayable/broken bitstream. Demuxer-only warnings such as
// "[in#0/mpegts] corrupt input packet" at HLS segment boundaries are excluded
// because FFmpeg recovers cleanly without dropping frames.
func isFatalDecoderCorruptLine(lower string) bool {
	return strings.Contains(lower, "invalid nal unit size") ||
		strings.Contains(lower, "error splitting the input into nal units") ||
		strings.Contains(lower, "error submitting packet to decoder") ||
		strings.Contains(lower, "failed to parse obu")
}

func isCorruptStreamLine(lower string) bool {
	return isFatalDecoderCorruptLine(lower) ||
		strings.Contains(lower, "corrupt input packet")
}

func isGPUErrorLine(lower string) bool {
	return strings.Contains(lower, "openencodesessionex failed") ||
		strings.Contains(lower, "no capable devices found") ||
		strings.Contains(lower, "initializeencoder failed") ||
		strings.Contains(lower, "nvenc api version") ||
		strings.Contains(lower, "nvenc sdk version") ||
		strings.Contains(lower, "cannot load nvcuda") ||
		strings.Contains(lower, "amf_dx11") ||
		strings.Contains(lower, "failed to initialize encoder")
}

func isFFmpegInfoNoise(trimmed, lower string) bool {
	if trimmed == "" {
		return true
	}
	for _, prefix := range []string{
		"input #", "output #", "duration:", "stream #", "program ",
		"metadata:", "side data:", "cpb properties:", "stream mapping:",
		"press [q]", "using auto hwaccel", "last message repeated",
		"frame=", "size=", "video:", "audio:", "subtitle:", "global headers:",
		"encoder         :", "service_name", "service_provider",
		"conversion failed",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func cleanFFmpegLine(line string, maxRunes int) string {
	s := strings.TrimSpace(line)
	for {
		next := ffmpegBracketPrefixRe.ReplaceAllString(s, "")
		if next == s {
			break
		}
		s = strings.TrimSpace(next)
	}
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimRight(s, ".:;")
	if maxRunes > 0 {
		runes := []rune(s)
		if len(runes) > maxRunes {
			s = strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
		}
	}
	return s
}

// SummarizeError extracts a concise, human-readable error summary from FFmpeg's
// exit code and stderr output so failures shown in the TUI, Web UI, and SQLite
// records explain why encoding failed rather than showing only "rc_1".
// When stderr contains no actionable error line, it falls back to "rc_<N>".
func SummarizeError(rc int, stderr string) string {
	fallback := fmt.Sprintf("rc_%d", rc)
	if strings.TrimSpace(stderr) == "" {
		return fallback
	}

	lines := strings.Split(stderr, "\n")

	// First pass (bottom-up): detect high-signal known failure categories.
	var knownLine string
	for i := len(lines) - 1; i >= 0; i-- {
		raw := strings.TrimSpace(lines[i])
		if raw == "" {
			continue
		}
		lower := strings.ToLower(raw)
		if isCorruptStreamLine(lower) || strings.Contains(lower, "packet corrupt") {
			return fmt.Sprintf("corrupt_stream: %s (%s)", cleanFFmpegLine(raw, 80), fallback)
		}
		if isGPUErrorLine(lower) {
			return fmt.Sprintf("gpu_error: %s (%s)", cleanFFmpegLine(raw, 80), fallback)
		}
		if knownLine == "" && (strings.Contains(lower, "no space left on device") ||
			strings.Contains(lower, "permission denied") ||
			strings.Contains(lower, "no such file or directory") ||
			strings.Contains(lower, "aac_adtstoasc") ||
			strings.Contains(lower, "could not write header") ||
			strings.Contains(lower, "moov atom not found") ||
			strings.Contains(lower, "invalid data found when processing input") ||
			strings.Contains(lower, "error while opening encoder") ||
			strings.Contains(lower, "error initializing output stream") ||
			strings.Contains(lower, "error while decoding stream") ||
			strings.Contains(lower, "unknown encoder") ||
			strings.Contains(lower, "unrecognized option") ||
			strings.Contains(lower, "cannot allocate memory") ||
			strings.Contains(lower, "out of memory")) {
			knownLine = cleanFFmpegLine(raw, 88)
		}
	}
	if knownLine != "" {
		return fmt.Sprintf("%s (%s)", knownLine, fallback)
	}

	// Second pass (bottom-up): pick the last non-informational stderr line.
	for i := len(lines) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		lower := strings.ToLower(trimmed)
		if isFFmpegInfoNoise(trimmed, lower) {
			continue
		}
		cleaned := cleanFFmpegLine(trimmed, 88)
		if cleaned != "" && !isFFmpegInfoNoise(cleaned, strings.ToLower(cleaned)) {
			return fmt.Sprintf("%s (%s)", cleaned, fallback)
		}
	}

	return fallback
}
