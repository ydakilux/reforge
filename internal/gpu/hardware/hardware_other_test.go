//go:build !windows

package hardware

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeSystem writes files below a temporary root.
func fakeSystem(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func addCard(t *testing.T, root, slot, class, vendor, device, driver string) {
	t.Helper()
	dir := filepath.Join(root, "sys/bus/pci/devices", slot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"class": class, "vendor": vendor, "device": device} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if driver != "" {
		if err := os.Symlink("../../drivers/"+driver, filepath.Join(dir, "driver")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListDevicesLinux(t *testing.T) {
	root := fakeSystem(t, map[string]string{
		"sys/module/nvidia/version":                      "570.86",
		"proc/sys/kernel/osrelease":                      "6.8.0",
		"usr/lib/x86_64-linux-gnu/dri/iHD_drv_video.so":  "v1",
		"usr/lib/wsl/drivers/nv_dispi.inf_amd64_1/a.txt": "",
	})
	addCard(t, root, "0000:01:00.0", "0x030000", "0x10de", "0x2d18", "nvidia")
	addCard(t, root, "0000:00:02.0", "0x030000", "0x8086", "0x7d67", "i915")
	addCard(t, root, "0000:03:00.0", "0x030000", "0x1002", "0x7550", "amdgpu")
	addCard(t, root, "0000:04:00.0", "0x030200", "0x1414", "0x008e", "dxgkrnl")
	addCard(t, root, "0000:05:00.0", "0x020000", "0x8086", "0x1533", "igb") // network card

	read := func() map[string]string {
		devices, known := listDevicesIn(root)
		if !known {
			t.Fatal("cards should be known")
		}
		drivers := map[string]string{}
		for _, d := range devices {
			drivers[d.ID] = d.Driver
		}
		return drivers
	}
	before := read()
	if len(before) != 4 || before["10de:2d18"] != "nvidia 570.86" || before["1002:7550"] != "amdgpu 6.8.0" {
		t.Fatalf("unexpected cards: %v", before)
	}

	for name, content := range map[string]string{
		"sys/module/nvidia/version":                     "610.10\n",
		"usr/lib/x86_64-linux-gnu/dri/iHD_drv_video.so": "version 2\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wsl := filepath.Join(root, "usr/lib/wsl/drivers")
	if err := os.Rename(filepath.Join(wsl, "nv_dispi.inf_amd64_1"), filepath.Join(wsl, "nv_dispi.inf_amd64_2")); err != nil {
		t.Fatal(err)
	}
	after := read()
	for _, id := range []string{"10de:2d18", "8086:7d67", "1414:008e"} {
		if before[id] == after[id] {
			t.Errorf("driver update of %s not noticed: %q", id, after[id])
		}
	}
	if before["1002:7550"] != after["1002:7550"] {
		t.Error("the AMD driver did not change")
	}
}

func TestListDevicesLinuxWithoutCards(t *testing.T) {
	if _, known := listDevicesIn(t.TempDir()); known {
		t.Error("without /sys the cards are unknown, not absent")
	}
	root := t.TempDir()
	addCard(t, root, "0000:05:00.0", "0x020000", "0x8086", "0x1533", "igb")
	if devices, known := listDevicesIn(root); !known || len(devices) != 0 {
		t.Errorf("want no card, got %v %v", devices, known)
	}
}
