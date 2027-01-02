package converter

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
)

const (
	// minMissingSeconds is the amount of missing footage always tolerated, so
	// that container rounding and a single damaged frame do not fail a file.
	minMissingSeconds = 1.0
	// MPEG transport/program streams only carry an estimated duration and
	// routinely contain small broadcast gaps, so they get a wider tolerance.
	mpegMinMissingSeconds = 5.0
)

// missingTolerance returns how many seconds of footage an output may lack
// before it is considered incomplete.
func missingTolerance(job types.Job) float64 {
	container := ""
	if job.VideoInfo != nil {
		container = strings.ToLower(job.VideoInfo.ContainerFormat)
	}
	if isMPEGTSInput(job.VideoInfo, job.FilePath) || container == "mpeg" {
		return math.Max(mpegMinMissingSeconds, job.DurationSeconds*0.05)
	}
	return math.Max(minMissingSeconds, job.DurationSeconds*0.01)
}

// checkComplete returns a description of the problem when the encoded file
// lacks footage the source should have, or "" when it looks complete. FFmpeg
// can exit successfully after skipping damaged parts, and quality scores only
// compare frames that exist, so neither detects missing footage.
func checkComplete(ctx context.Context, job types.Job, encodedPath, ffprobeExe, ffmpegStderr string) string {
	if job.DurationSeconds <= 0 || ffprobeExe == "" {
		return "" // nothing to compare with
	}
	tolerance := missingTolerance(job)

	got := ffmpeg.GetDuration(ctx, encodedPath, ffprobeExe, nil)
	if got <= 0 {
		return "output cannot be read"
	}
	if job.DurationSeconds-got > tolerance {
		return fmt.Sprintf("incomplete: %.1fs of %.1fs encoded, source is probably truncated", got, job.DurationSeconds)
	}

	// The end can be present while the middle is missing. Listing every packet
	// is only worth it when FFmpeg complained about the source.
	if !ffmpeg.ReportsDamagedInput(ffmpegStderr) {
		return ""
	}
	missing, err := ffmpeg.MissingVideoSeconds(ctx, encodedPath, ffprobeExe)
	if err == nil && missing > tolerance {
		return fmt.Sprintf("incomplete: %.1fs of video missing, source is damaged", missing)
	}
	return ""
}

// CheckCopy compares an original with its converted copy, just before the
// original is given up. It returns a problem, or "" when the copy can be read
// and is as long as the original. Without an original it only reads the copy.
func CheckCopy(ctx context.Context, originalPath, copyPath, ffprobeExe string) string {
	if ffprobeExe == "" {
		return i18n.T("ffprobe was not found")
	}
	info, err := ffmpeg.GetMediaInfo(ctx, copyPath, ffprobeExe)
	if err != nil || info == nil || info.Width <= 0 {
		return i18n.T("the new file cannot be read")
	}
	if originalPath == "" {
		return ""
	}
	job := types.Job{FilePath: originalPath, DurationSeconds: ffmpeg.GetDuration(ctx, originalPath, ffprobeExe, nil)}
	if job.DurationSeconds <= 0 {
		return i18n.T("the length of the original cannot be read")
	}
	job.VideoInfo, _ = ffmpeg.GetMediaInfo(ctx, originalPath, ffprobeExe)
	if checkComplete(ctx, job, copyPath, ffprobeExe, "") == "" {
		return ""
	}
	seconds := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	got := ffmpeg.GetDuration(ctx, copyPath, ffprobeExe, nil)
	return i18n.T("it lasts %s and the original %s", fileutil.FmtElapsed(seconds(got)), fileutil.FmtElapsed(seconds(job.DurationSeconds)))
}
