//go:build windows

package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	bitBucketKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`
	policiesKey  = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`

	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofNoConnected     = 0x2000
	fofxRecycle        = 0x00080000 // FOFX_RECYCLEONDELETE
	fofxEarlyFailure   = 0x00100000
	tsfDeleteToRecycle = 0x80 // TSF_DELETE_RECYCLE_IF_POSSIBLE

	hrOK          = 0
	hrFalse       = 1
	hrNoInterface = 0x80004002
	hrAbort       = 0x80004004

	clsctxAll = 0x17
)

var (
	clsidFileOperation  = windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidFileOperation    = windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidShellItem        = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	iidFileOperationSnk = windows.GUID{Data1: 0x04b0f1a7, Data2: 0x9490, Data3: 0x44bc, Data4: [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}
	iidUnknown          = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

	ole32                 = windows.NewLazySystemDLL("ole32.dll")
	shell32               = windows.NewLazySystemDLL("shell32.dll")
	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procItemFromName      = shell32.NewProc("SHCreateItemFromParsingName")
	procQueryRecycleBin   = shell32.NewProc("SHQueryRecycleBinW")
	errPermanentlyDeleted = errors.New("Windows deleted the file without the Recycle Bin")
)

// room fails closed: anything unknown about the bin counts as "no bin".
func room(path string) (int64, error) {
	root, guid, err := volumeOf(path)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrNoBin, err)
	}
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, fmt.Errorf("path: %w", err)
	}
	if windows.GetDriveType(rootPtr) != windows.DRIVE_FIXED {
		return 0, ErrNoBin // network drives, USB sticks and memory cards have none
	}
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if off, ok := registryNumber(hive, policiesKey, "NoRecycleFiles"); ok && off != 0 {
			return 0, ErrNoBin
		}
	}
	if off, ok := registryNumber(registry.CURRENT_USER, bitBucketKey+guid, "NukeOnDelete"); ok && off != 0 {
		return 0, ErrNoBin
	}

	var total uint64
	if err := windows.GetDiskFreeSpaceEx(rootPtr, nil, &total, nil); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrNoBin, err)
	}
	// Without a setting, Windows reserves 10% of the first 40 GB and 5% of the rest.
	limit := int64(total / 20)
	if mb, ok := registryNumber(registry.CURRENT_USER, bitBucketKey+guid, "MaxCapacity"); ok {
		limit = int64(mb) << 20
	}
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if percent, ok := registryNumber(hive, policiesKey, "RecycleBinSize"); ok {
			limit = min(limit, int64(total/100*min(percent, 100)))
		}
	}

	used, err := binSize(root, rootPtr)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrNoBin, err)
	}
	return max(limit-used, 0), nil
}

// volumeOf returns the root folder of the volume that holds path, and its "{GUID}".
func volumeOf(path string) (root, guid string, err error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", "", err
	}
	rootBuf := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(pathPtr, &rootBuf[0], uint32(len(rootBuf))); err != nil {
		return "", "", fmt.Errorf("volume of %s: %w", path, err)
	}
	var nameBuf [64]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(&rootBuf[0], &nameBuf[0], uint32(len(nameBuf))); err != nil {
		return "", "", fmt.Errorf("volume name of %s: %w", path, err)
	}
	name := windows.UTF16ToString(nameBuf[:]) // \\?\Volume{GUID}\
	start, end := strings.IndexByte(name, '{'), strings.IndexByte(name, '}')
	if start < 0 || end < start {
		return "", "", fmt.Errorf("unexpected volume name %q", name)
	}
	return windows.UTF16ToString(rootBuf), name[start : end+1], nil
}

func registryNumber(hive registry.Key, path, name string) (uint64, bool) {
	k, err := registry.OpenKey(hive, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err == nil
}

// binSize returns the size of the files that the user has in the bin of a volume.
func binSize(root string, rootPtr *uint16) (int64, error) {
	info := struct {
		size         uint32
		bytes, items int64
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	hr, _, _ := procQueryRecycleBin.Call(uintptr(unsafe.Pointer(rootPtr)), uintptr(unsafe.Pointer(&info)))
	if uint32(hr) == hrOK {
		return info.bytes, nil
	}
	// The call also fails for a bin that was never used.
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return 0, fmt.Errorf("current user: %w", err)
	}
	if _, err := os.Stat(filepath.Join(root, "$Recycle.Bin", user.User.Sid.String())); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	return 0, hresult("read the Recycle Bin", hr)
}

func hresult(what string, hr uintptr) error {
	return fmt.Errorf("%s: %w", what, syscall.Errno(uint32(hr)))
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// comObject is any COM interface: a pointer to a table of functions.
type comObject struct{ vtable *[32]uintptr }

// call must not get pointers to Go variables, unless they are pinned.
func (o *comObject) call(method int, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(o.vtable[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hr
}

func (o *comObject) release() { o.call(2) }

// Methods of IFileOperation.
const (
	opSetFlags   = 5
	opDeleteItem = 18
	opPerform    = 21
)

// move deletes path through the shell, which is what Explorer does. The sink
// stops the operation if Windows is about to delete the file for good.
func move(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if err != nil && !errors.Is(err, syscall.Errno(hrFalse)) {
		return fmt.Errorf("start COM: %w", err)
	}
	defer windows.CoUninitialize()

	var op, item *comObject
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&op)))
	if failed(hr) || op == nil {
		return hresult("create file operation", hr)
	}
	defer op.release()

	flags := uintptr(fofSilent | fofNoConfirmation | fofAllowUndo | fofNoErrorUI | fofNoConnected | fofxRecycle | fofxEarlyFailure)
	if hr := op.call(opSetFlags, flags); failed(hr) {
		return hresult("set file operation flags", hr)
	}
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("path: %w", err)
	}
	hr, _, _ = procItemFromName.Call(uintptr(unsafe.Pointer(pathPtr)), 0,
		uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item)))
	if failed(hr) || item == nil {
		return hresult("find file", hr)
	}
	defer item.release()

	snk := &sink{vtable: sinkVtable()}
	var pin runtime.Pinner
	pin.Pin(snk)
	defer pin.Unpin()

	if hr := op.call(opDeleteItem, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(snk))); failed(hr) {
		return hresult("prepare move to the Recycle Bin", hr)
	}
	performed := op.call(opPerform)

	_, statErr := os.Lstat(path)
	switch {
	case errors.Is(statErr, os.ErrNotExist) && snk.recycled:
		return nil
	case errors.Is(statErr, os.ErrNotExist):
		return errPermanentlyDeleted
	case snk.refused:
		return ErrNoBin
	case failed(snk.result):
		return hresult("move to the Recycle Bin", snk.result)
	case failed(performed):
		return hresult("move to the Recycle Bin", performed)
	}
	return errors.New("Windows did not move the file")
}

// sink implements IFileOperationProgressSink. It lives on the Go side for the
// duration of one call, so it does not count references.
type sink struct {
	vtable   *[19]uintptr
	refused  bool // Windows wanted to delete the file for good
	recycled bool
	result   uintptr
}

var sinkVtable = sync.OnceValue(func() *[19]uintptr {
	ok1 := syscall.NewCallback(func(_ *sink) uintptr { return hrOK })
	ok2 := syscall.NewCallback(func(_ *sink, _ uintptr) uintptr { return hrOK })
	ok3 := syscall.NewCallback(func(_ *sink, _, _ uintptr) uintptr { return hrOK })
	ok4 := syscall.NewCallback(func(_ *sink, _, _, _ uintptr) uintptr { return hrOK })
	ok5 := syscall.NewCallback(func(_ *sink, _, _, _, _ uintptr) uintptr { return hrOK })
	ok6 := syscall.NewCallback(func(_ *sink, _, _, _, _, _ uintptr) uintptr { return hrOK })
	ok7 := syscall.NewCallback(func(_ *sink, _, _, _, _, _, _ uintptr) uintptr { return hrOK })
	ok8 := syscall.NewCallback(func(_ *sink, _, _, _, _, _, _, _ uintptr) uintptr { return hrOK })
	query := syscall.NewCallback(func(s *sink, iid *windows.GUID, out *uintptr) uintptr {
		if *iid == iidUnknown || *iid == iidFileOperationSnk {
			*out = uintptr(unsafe.Pointer(s))
			return hrOK
		}
		*out = 0
		return hrNoInterface
	})
	preDelete := syscall.NewCallback(func(s *sink, flags, _ uintptr) uintptr {
		if flags&tsfDeleteToRecycle == 0 {
			s.refused = true
			return hrAbort
		}
		return hrOK
	})
	postDelete := syscall.NewCallback(func(s *sink, _, _, hr, inBin uintptr) uintptr {
		s.result = hr
		s.recycled = !failed(hr) && inBin != 0
		return hrOK
	})
	return &[19]uintptr{
		query, ok1, ok1, // IUnknown
		ok1, ok2, // StartOperations, FinishOperations
		ok4, ok6, // Pre/PostRenameItem
		ok5, ok7, // Pre/PostMoveItem
		ok5, ok7, // Pre/PostCopyItem
		preDelete, postDelete,
		ok4, ok8, // Pre/PostNewItem
		ok3, ok1, ok1, ok1, // UpdateProgress, Reset/Pause/ResumeTimer
	}
})
