package encoder

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Option is a setting that improves quality but that some GPUs do not support.
// The value is shown to the user and saved with the test results.
type Option string

const (
	OptionTenBit     Option = "10-bit"
	OptionTemporalAQ Option = "temporal-aq"
	OptionLookahead  Option = "rc-lookahead"
	OptionBRef       Option = "b_ref_mode"
)

// GPUEncoder is an encoder that can leave out the options its GPU lacks.
type GPUEncoder interface {
	ExtendedEncoder

	// Options lists the options that can be left out, the most useful first.
	Options() []Option
	// Missing lists the options that are left out.
	Missing() []Option
	// SetMissing chooses the options to leave out.
	SetMissing(missing []Option)
}

// missingOptions holds the options that an encoder leaves out.
type missingOptions struct {
	list atomic.Pointer[[]Option]
}

// Missing implements GPUEncoder.
func (m *missingOptions) Missing() []Option {
	if p := m.list.Load(); p != nil {
		return slices.Clone(*p)
	}
	return nil
}

// SetMissing implements GPUEncoder.
func (m *missingOptions) SetMissing(missing []Option) {
	missing = slices.Clone(missing)
	m.list.Store(&missing)
}

func (m *missingOptions) lacks(o Option) bool {
	p := m.list.Load()
	return p != nil && slices.Contains(*p, o)
}

// pixelFormatArgs always names a format: without one, FFmpeg gives a 10-bit
// source to the encoder in 10 bits, also when the GPU cannot encode that.
func (m *missingOptions) pixelFormatArgs() []string {
	if m.lacks(OptionTenBit) {
		return []string{"-pix_fmt", "nv12"}
	}
	return []string{"-pix_fmt", "p010le"}
}

func nvencOptions() []Option {
	return []Option{OptionTenBit, OptionTemporalAQ, OptionLookahead, OptionBRef}
}

// nvencArgs returns the arguments that HEVC and AV1 have in common on NVENC.
func (m *missingOptions) nvencArgs(preset string, cq int) []string {
	args := append(m.pixelFormatArgs(),
		"-cq", strconv.Itoa(cq),
		"-preset", nvencPreset(preset),
		"-tune", "hq",
		"-rc", "vbr",
		"-spatial-aq", "1",
	)
	if !m.lacks(OptionTemporalAQ) {
		args = append(args, "-temporal-aq", "1")
	}
	if !m.lacks(OptionLookahead) {
		args = append(args, "-rc-lookahead", "32")
	}
	if !m.lacks(OptionBRef) {
		args = append(args, "-b_ref_mode", "middle")
	}
	return args
}

// LosesBitDepth reports whether enc can only encode 8 bits per colour while the
// source has more, which would show as banding.
func LosesBitDepth(enc Encoder, sourcePixelFormat string) bool {
	gpu, ok := enc.(GPUEncoder)
	return ok && slices.Contains(gpu.Missing(), OptionTenBit) && isHighBitDepth(sourcePixelFormat)
}

func isHighBitDepth(pixelFormat string) bool {
	f := strings.TrimSuffix(strings.TrimSuffix(pixelFormat, "le"), "be")
	if strings.HasPrefix(f, "p0") || strings.HasPrefix(f, "p2") || strings.HasPrefix(f, "p4") {
		return true // p010, p210, p416…
	}
	// yuv420p10, yuv444p12, gbrp16…
	i := strings.LastIndex(f, "p")
	if i < 0 {
		return false
	}
	bits, err := strconv.Atoi(f[i+1:])
	return err == nil && bits > 8
}

// Probe encodes a short 1080p clip with the arguments of a real conversion. If
// the GPU refuses them, it finds out which options the GPU lacks and makes enc
// leave those out. It returns an error when the GPU cannot be used at all.
//
// A GPU that supports everything, or that is absent, costs one or two encodes.
func Probe(ffmpegPath string, enc GPUEncoder) error {
	try := func(missing []Option) error {
		enc.SetMissing(missing)
		return probeEncode(ffmpegPath, enc.Name(), enc.QualityArgs("balanced", probeWidth))
	}

	fullErr := try(nil)
	if fullErr == nil {
		return nil
	}
	// A hung driver would only hang again.
	if errors.Is(fullErr, context.DeadlineExceeded) {
		return fullErr
	}
	missing := enc.Options()
	if err := try(missing); err != nil {
		enc.SetMissing(nil)
		return err
	}
	// Put the options back one by one, so that what is kept worked together.
	for _, o := range enc.Options() {
		fewer := slices.DeleteFunc(slices.Clone(missing), func(m Option) bool { return m == o })
		if len(fewer) > 0 && try(fewer) == nil {
			missing = fewer
		}
	}
	enc.SetMissing(missing)
	return nil
}

const (
	probeWidth  = 1920
	probeHeight = 1080
	probeFrames = 40 // more than the 32 frames of look-ahead
)

func probeEncode(ffmpegPath, codec string, args []string) error {
	source := fmt.Sprintf("testsrc2=s=%dx%d:r=30", probeWidth, probeHeight)
	return runTrial(context.Background(), ffmpegPath, codec, source, probeFrames, args)
}

// runTrial encodes frames of a generated source and discards the result.
func runTrial(ctx context.Context, ffmpegPath, codec, source string, frames int, args []string) error {
	if ffmpegPath == "" {
		return errors.New("ffmpeg not found")
	}
	ctx, cancel := context.WithTimeout(ctx, TrialEncodeTimeout)
	defer cancel()

	cmdArgs := []string{
		"-hide_banner", "-nostats",
		"-f", "lavfi", "-i", source,
		"-frames:v", strconv.Itoa(frames),
		"-c:v", codec,
	}
	cmdArgs = append(cmdArgs, args...)
	cmdArgs = append(cmdArgs, "-f", "null", "-")

	cmd := exec.CommandContext(ctx, ffmpegPath, cmdArgs...)
	cmd.WaitDelay = 2 * time.Second // a launcher's FFmpeg can outlive it and keep the pipe open
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("trial encode with %s: %w", codec, ctx.Err())
	}
	// Launchers such as WSL batch scripts can swallow the exit code.
	if err == nil && containsAny(strings.ToLower(string(out)),
		"unknown encoder",
		"encoder not found",
		"error selecting an encoder",
		"no such encoder",
		"does not support the required nvenc api version",
		"minimum required nvidia driver",
		"error while opening encoder") {
		err = errors.New("FFmpeg reported an encoder error")
	}
	if err != nil {
		return fmt.Errorf("trial encode with %s: %w: %s", codec, err, strings.TrimSpace(string(out)))
	}
	return nil
}
