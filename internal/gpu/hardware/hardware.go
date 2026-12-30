// Package hardware identifies the graphics cards, their drivers and the FFmpeg
// build of this computer, so that saved test results can be tied to them.
//
// It reads what the operating system already knows instead of starting vendor
// tools, which keeps it fast and makes it work for every vendor.
package hardware

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// PCI vendor identifiers, in lower-case hexadecimal.
const (
	vendorNVIDIA    = "10de"
	vendorAMD       = "1002"
	vendorIntel     = "8086"
	vendorMicrosoft = "1414" // the virtual card that WSL shows for the Windows ones
)

const (
	noGPU         = "none"
	ffmpegTimeout = 10 * time.Second
)

// Device is one graphics card that is present and in use by the system.
type Device struct {
	Vendor string // PCI vendor, e.g. "10de"
	ID     string // PCI vendor and device, e.g. "10de:2d18"
	Name   string // for display only; empty when unknown
	Driver string // driver version, or what stands in for it
}

// Info describes the parts of this computer that decide which encoder works
// and how fast it is.
type Info struct {
	Devices []Device
	Known   bool   // false when the system could not list its graphics cards
	FFmpeg  string // FFmpeg build; empty when it could not be read
}

// Stamp is the comparable form of Info that is saved next to a test result.
// An empty field means "could not be read".
type Stamp struct {
	GPUs    string `json:"gpus,omitempty"`
	Drivers string `json:"drivers,omitempty"`
	FFmpeg  string `json:"ffmpeg,omitempty"`
}

// Query identifies the hardware and FFmpeg of this computer. It never fails:
// what cannot be read stays empty.
func Query(ffmpegPath string) Info {
	devices, known := listDevices()
	return Info{Devices: devices, Known: known, FFmpeg: ffmpegBuild(ffmpegPath)}
}

// Stamp covers every graphics card. It suits results that compare vendors.
func (i Info) Stamp() Stamp {
	return i.stamp(func(Device) bool { return true })
}

// StampFor covers only the cards that the given encoder can run on, so that a
// new driver for one card does not discard measurements made on another.
func (i Info) StampFor(encoderName string) Stamp {
	vendor := encoderVendor(encoderName)
	return i.stamp(func(d Device) bool {
		return vendor != "" && (d.Vendor == vendor || d.Vendor == vendorMicrosoft)
	})
}

func (i Info) stamp(include func(Device) bool) Stamp {
	s := Stamp{FFmpeg: i.FFmpeg}
	if !i.Known {
		return s
	}
	var ids, drivers []string
	for _, d := range i.Devices {
		if include(d) {
			ids = append(ids, d.ID)
			drivers = append(drivers, d.ID+"="+d.Driver)
		}
	}
	if len(ids) == 0 {
		s.GPUs, s.Drivers = noGPU, noGPU
		return s
	}
	// The order in which the system lists cards can change between starts.
	sort.Strings(ids)
	sort.Strings(drivers)
	s.GPUs, s.Drivers = strings.Join(ids, ","), strings.Join(drivers, ",")
	return s
}

// String describes the hardware for the log.
func (i Info) String() string {
	var parts []string
	for _, d := range i.Devices {
		name := d.Name
		if name == "" {
			name = d.ID
		}
		parts = append(parts, fmt.Sprintf("%s (driver %s)", name, d.Driver))
	}
	switch {
	case !i.Known:
		parts = append(parts, "graphics cards unknown")
	case len(parts) == 0:
		parts = append(parts, "no graphics card")
	}
	ff := i.FFmpeg
	if ff == "" {
		ff = "unknown"
	}
	return strings.Join(parts, ", ") + ", FFmpeg " + ff
}

// Matches reports whether a result saved with the given stamp was measured on
// s. A result without a stamp does not match. Whatever cannot be read now is
// not compared, so a failed read never discards a result.
func (s Stamp) Matches(saved *Stamp) bool {
	if s == (Stamp{}) {
		return true
	}
	return saved != nil &&
		same(s.GPUs, saved.GPUs) && same(s.Drivers, saved.Drivers) && same(s.FFmpeg, saved.FFmpeg)
}

// SameCards reports whether a result saved with the given stamp was measured on
// the cards of s, whatever the driver and FFmpeg. A result without a stamp is
// given the benefit of the doubt.
func (s Stamp) SameCards(saved *Stamp) bool {
	return saved == nil || same(s.GPUs, saved.GPUs)
}

func same(now, saved string) bool { return now == "" || now == saved }

func encoderVendor(encoderName string) string {
	switch {
	case strings.HasSuffix(encoderName, "_nvenc"):
		return vendorNVIDIA
	case strings.HasSuffix(encoderName, "_amf"):
		return vendorAMD
	case strings.HasSuffix(encoderName, "_qsv"):
		return vendorIntel
	}
	return ""
}

// ffmpegBuild runs "ffmpeg -version". The file itself is not enough: package
// managers put a launcher in PATH that stays the same when FFmpeg is updated.
func ffmpegBuild(ffmpegPath string) string {
	if ffmpegPath == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), ffmpegTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffmpegPath, "-version").Output()
	if err != nil {
		return ""
	}
	return parseFFmpegVersion(string(out))
}

// parseFFmpegVersion returns the version and a short hash of the whole text,
// which also lists the build options and library versions.
func parseFFmpegVersion(out string) string {
	fields := strings.Fields(out)
	if len(fields) < 3 || fields[0] != "ffmpeg" || fields[1] != "version" {
		return ""
	}
	text := strings.ReplaceAll(strings.TrimSpace(out), "\r\n", "\n")
	sum := sha256.Sum256([]byte(text))
	return fmt.Sprintf("%s#%x", fields[2], sum[:4])
}

// parseHardwareID extracts vendor and device from a Windows hardware ID such as
// `PCI\VEN_10DE&DEV_2D18&SUBSYS_...`. Virtual screens (remote desktop, screen
// sharing) are not on the PCI bus and are refused.
func parseHardwareID(id string) (vendor, device string, ok bool) {
	rest, found := strings.CutPrefix(strings.ToLower(id), `pci\ven_`)
	if !found {
		return "", "", false
	}
	vendor, rest, found = strings.Cut(rest, "&dev_")
	if !found {
		return "", "", false
	}
	device, _, _ = strings.Cut(rest, "&")
	return vendor, device, vendor != "" && device != ""
}
