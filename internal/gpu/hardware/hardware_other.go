//go:build !windows

package hardware

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// encoderLibraries are the parts of the AMD and Intel drivers that are updated
// apart from the Linux kernel.
var encoderLibraries = map[string][]string{
	vendorAMD:   {"libamfrt64.so*"},
	vendorIntel: {"dri/iHD_drv_video.so", "libmfx-gen.so*", "libmfxhw64.so*"},
}

var libraryDirs = []string{"usr/lib/x86_64-linux-gnu", "usr/lib64", "usr/lib"}

func listDevices() ([]Device, bool) { return listDevicesIn("/") }

// listDevicesIn reads the PCI devices of the Linux kernel below root, which
// tests replace. Systems without /sys report that the cards are unknown.
func listDevicesIn(root string) ([]Device, bool) {
	pci := filepath.Join(root, "sys/bus/pci/devices")
	entries, err := os.ReadDir(pci)
	if err != nil {
		return nil, false
	}
	var devices []Device
	for _, e := range entries {
		dir := filepath.Join(pci, e.Name())
		if !strings.HasPrefix(readTrimmed(filepath.Join(dir, "class")), "0x03") { // display controllers
			continue
		}
		vendor := strings.TrimPrefix(readTrimmed(filepath.Join(dir, "vendor")), "0x")
		device := strings.TrimPrefix(readTrimmed(filepath.Join(dir, "device")), "0x")
		if vendor == "" || device == "" {
			continue
		}
		devices = append(devices, Device{
			Vendor: vendor,
			ID:     vendor + ":" + device,
			Driver: driverVersion(root, dir, vendor),
		})
	}
	return devices, true
}

func driverVersion(root, deviceDir, vendor string) string {
	target, err := os.Readlink(filepath.Join(deviceDir, "driver"))
	if err != nil {
		return "none"
	}
	module := filepath.Base(target)
	if vendor == vendorMicrosoft {
		// WSL runs the Windows driver, in a folder named after its build.
		return module + " " + hashNames(filepath.Join(root, "usr/lib/wsl/drivers/*"))
	}
	if v := readTrimmed(filepath.Join(root, "sys/module", module, "version")); v != "" {
		return module + " " + v + libraryVersions(root, vendor)
	}
	// Drivers that are part of the kernel have no version of their own.
	return module + " " + readTrimmed(filepath.Join(root, "proc/sys/kernel/osrelease")) + libraryVersions(root, vendor)
}

func libraryVersions(root, vendor string) string {
	var found []string
	for _, dir := range libraryDirs {
		for _, pattern := range encoderLibraries[vendor] {
			paths, _ := filepath.Glob(filepath.Join(root, dir, pattern))
			for _, p := range paths {
				if info, err := os.Stat(p); err == nil {
					found = append(found, fmt.Sprintf("%s %d %d", p, info.Size(), info.ModTime().Unix()))
				}
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	return " " + shortHash(found)
}

func hashNames(pattern string) string {
	paths, _ := filepath.Glob(pattern)
	return shortHash(paths)
}

func shortHash(lines []string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines, "\n"))))[:8]
}

func readTrimmed(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
