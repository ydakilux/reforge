//go:build windows

package ffmpeg

import (
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	processAllAccess                  = 0x1F0FFF
	processSetInformation             = 0x0200
	processQueryInformation           = 0x0400
	idlePriorityClass                 = 0x00000040
	normalPriorityClass               = 0x00000020
	processPowerThrottlingInfoClass   = 4
	processPowerThrottlingVersion     = 1
	processPowerThrottlingExecSpeed   = 0x1
	processPowerThrottlingIgnoreTimer = 0x4
)

type processPowerThrottlingState struct {
	Version     uint32
	ControlMask uint32
	StateMask   uint32
}

var (
	ntdll                      = syscall.NewLazyDLL("ntdll.dll")
	procNtSuspendProc          = ntdll.NewProc("NtSuspendProcess")
	procNtResumeProc           = ntdll.NewProc("NtResumeProcess")
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	procSetProcessInfo         = kernel32.NewProc("SetProcessInformation")
	procGetCurrentProcess      = kernel32.NewProc("GetCurrentProcess")
	procSetPriorityClass       = kernel32.NewProc("SetPriorityClass")
	procGetProcessAffinityMask = kernel32.NewProc("GetProcessAffinityMask")
	procSetProcessAffinityMask = kernel32.NewProc("SetProcessAffinityMask")
)

func applyDisablePowerThrottling(handle syscall.Handle) bool {
	if err := procSetProcessInfo.Find(); err != nil {
		return false
	}
	state := processPowerThrottlingState{
		Version:     processPowerThrottlingVersion,
		ControlMask: processPowerThrottlingExecSpeed | processPowerThrottlingIgnoreTimer,
		StateMask:   0, // 0 = disable throttling (keep full P-core + E-core boost in background)
	}
	r1, _, _ := procSetProcessInfo.Call(
		uintptr(handle),
		uintptr(processPowerThrottlingInfoClass),
		uintptr(unsafe.Pointer(&state)),
		unsafe.Sizeof(state),
	)
	return r1 != 0
}

// DisablePowerThrottlingSelf disables Windows 10/11 EcoQoS / background power
// throttling on the current Reforge process so minimizing the terminal window
// does not relegate child workers onto E-cores only on hybrid Intel CPUs.
func DisablePowerThrottlingSelf() bool {
	h, _, _ := procGetCurrentProcess.Call()
	if h == 0 {
		return false
	}
	return applyDisablePowerThrottling(syscall.Handle(h))
}

// disablePowerThrottlingPID disables Windows EcoQoS / power throttling on a spawned child process.
func disablePowerThrottlingPID(pid int) {
	if pid <= 0 {
		return
	}
	handle, err := syscall.OpenProcess(processSetInformation, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(handle)
	applyDisablePowerThrottling(handle)
}

// setProcessEcoMode dynamically switches a running FFmpeg process between quiet
// background Eco mode (IDLE_PRIORITY_CLASS + Windows 11 EcoQoS + upper-half CPU
// affinity leaving primary P-cores completely free) and full-speed Normal mode.
func setProcessEcoMode(pid int, eco bool) {
	if pid <= 0 {
		return
	}
	handle, err := syscall.OpenProcess(processSetInformation|processQueryInformation, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(handle)

	var procMask, sysMask uintptr
	hasAffinity := false
	if procGetProcessAffinityMask.Find() == nil && procSetProcessAffinityMask.Find() == nil {
		r, _, _ := procGetProcessAffinityMask.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&procMask)),
			uintptr(unsafe.Pointer(&sysMask)),
		)
		hasAffinity = r != 0 && sysMask != 0
	}

	if eco {
		if procSetPriorityClass.Find() == nil {
			procSetPriorityClass.Call(uintptr(handle), uintptr(idlePriorityClass)) //nolint:errcheck
		}
		if procSetProcessInfo.Find() == nil {
			state := processPowerThrottlingState{
				Version:     processPowerThrottlingVersion,
				ControlMask: processPowerThrottlingExecSpeed,
				StateMask:   processPowerThrottlingExecSpeed, // enable EcoQoS
			}
			procSetProcessInfo.Call( //nolint:errcheck
				uintptr(handle),
				uintptr(processPowerThrottlingInfoClass),
				uintptr(unsafe.Pointer(&state)),
				unsafe.Sizeof(state),
			)
		}
		if hasAffinity {
			ecoMask := computeUpperHalfAffinity(sysMask)
			if ecoMask != 0 {
				procSetProcessAffinityMask.Call(uintptr(handle), ecoMask) //nolint:errcheck
			}
		}
	} else {
		if hasAffinity {
			procSetProcessAffinityMask.Call(uintptr(handle), sysMask) //nolint:errcheck
		}
		if procSetPriorityClass.Find() == nil {
			procSetPriorityClass.Call(uintptr(handle), uintptr(normalPriorityClass)) //nolint:errcheck
		}
		applyDisablePowerThrottling(handle)
	}
}

// computeUpperHalfAffinity keeps the upper half of logical CPUs in sysMask
// (on hybrid Intel 12th+ Gen CPUs, lower bits are P-cores and upper bits include
// E-cores), leaving at least half of logical processors untouched for the user.
func computeUpperHalfAffinity(sysMask uintptr) uintptr {
	var bits []uint
	for b := uint(0); b < uint(unsafe.Sizeof(sysMask)*8); b++ {
		if sysMask&(uintptr(1)<<b) != 0 {
			bits = append(bits, b)
		}
	}
	if len(bits) < 4 {
		return sysMask
	}
	start := len(bits) / 2
	var mask uintptr
	for _, b := range bits[start:] {
		mask |= uintptr(1) << b
	}
	return mask
}

// suspendProcess suspends all threads of a running process.
func suspendProcess(pid int) {
	handle, err := syscall.OpenProcess(processAllAccess, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(handle)
	procNtSuspendProc.Call(uintptr(handle)) //nolint:errcheck
}

// resumeProcess resumes a previously suspended process.
func resumeProcess(pid int) {
	handle, err := syscall.OpenProcess(processAllAccess, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(handle)
	procNtResumeProc.Call(uintptr(handle)) //nolint:errcheck
}

// killProcess force-kills a process and its children using taskkill.
func killProcess(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.Run() //nolint:errcheck
}
