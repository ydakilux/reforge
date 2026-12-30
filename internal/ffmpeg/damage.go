package ffmpeg

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// packetScanTimeout bounds MissingVideoSeconds, which reads a whole file.
const packetScanTimeout = 10 * time.Minute

// damagedInputPatterns are lower-case fragments of FFmpeg messages printed
// when parts of the input could not be read or decoded.
var damagedInputPatterns = []string{
	"error submitting packet to decoder",
	"error while decoding",
	"invalid data found",
	"exceeds containing master element",
	"file ended prematurely",
	"partial file",
	"corrupt",
	"concealing",
}

// ReportsDamagedInput reports whether FFmpeg's stderr mentions input that it
// could not read or decode.
func ReportsDamagedInput(stderr string) bool {
	lower := strings.ToLower(stderr)
	for _, p := range damagedInputPatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// MissingVideoSeconds estimates how many seconds of footage are missing inside
// the first video stream of filePath by adding up the holes between frames.
func MissingVideoSeconds(ctx context.Context, filePath, ffprobeExe string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, packetScanTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobeExe,
		"-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time", "-of", "csv=p=0", filePath,
	).Output()
	if err != nil {
		return 0, fmt.Errorf("list packets: %w", err)
	}
	var times []float64
	for _, line := range strings.Split(string(out), "\n") {
		if t, err := strconv.ParseFloat(strings.Trim(line, " ,\r"), 64); err == nil {
			times = append(times, t)
		}
	}
	return sumHoles(times), nil
}

// sumHoles returns the total time not covered by frames shown at times. A hole
// is an interval longer than three typical (median) frame intervals.
func sumHoles(times []float64) float64 {
	if len(times) < 3 {
		return 0
	}
	sorted := append([]float64(nil), times...)
	sort.Float64s(sorted)
	gaps := make([]float64, len(sorted)-1)
	for i := range gaps {
		gaps[i] = sorted[i+1] - sorted[i]
	}
	byLength := append([]float64(nil), gaps...)
	sort.Float64s(byLength)
	typical := byLength[len(byLength)/2]

	missing := 0.0
	for _, g := range gaps {
		if g > 3*typical {
			missing += g - typical
		}
	}
	return missing
}
