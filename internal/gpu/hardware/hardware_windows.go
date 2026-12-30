package hardware

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// displayClass is GUID_DEVCLASS_DISPLAY, the "Display adapters" of Device Manager.
var displayClass = windows.GUID{
	Data1: 0x4d36e968, Data2: 0xe325, Data3: 0x11ce,
	Data4: [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18},
}

// listDevices reads the display adapters that are present and started. The
// registry alone would also list cards that were removed.
func listDevices() ([]Device, bool) {
	set, err := windows.SetupDiGetClassDevsEx(&displayClass, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, false
	}
	defer set.Close()

	var devices []Device
	for i := 0; ; i++ {
		data, err := set.EnumDeviceInfo(i)
		if err == windows.ERROR_NO_MORE_ITEMS {
			return devices, true
		}
		if err != nil {
			return nil, false
		}
		if d, ok := readDevice(set, data); ok {
			devices = append(devices, d)
		}
	}
}

func readDevice(set windows.DevInfo, data *windows.DevInfoData) (Device, bool) {
	// A card that is disabled, or has no working driver, cannot encode.
	var status, problem uint32
	if err := windows.CM_Get_DevNode_Status(&status, &problem, data.DevInst, 0); err == nil && status&windows.DN_STARTED == 0 {
		return Device{}, false
	}
	prop, err := set.DeviceRegistryProperty(data, windows.SPDRP_HARDWAREID)
	if err != nil {
		return Device{}, false
	}
	ids, _ := prop.([]string)
	if len(ids) == 0 {
		return Device{}, false
	}
	vendor, device, ok := parseHardwareID(ids[0])
	if !ok {
		return Device{}, false
	}
	d := Device{Vendor: vendor, ID: vendor + ":" + device, Driver: "unknown"}

	handle, err := set.OpenDevRegKey(data, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DRV, windows.KEY_READ)
	if err != nil {
		return d, true
	}
	key := registry.Key(handle)
	defer key.Close()
	if v, _, err := key.GetStringValue("DriverVersion"); err == nil {
		d.Driver = v
	}
	if v, _, err := key.GetStringValue("DriverDesc"); err == nil {
		d.Name = v
	}
	return d, true
}
