//go:build !windows

package ffmpeg

import (
	"os"
	"os/exec"
	"syscall"
)

// DisablePowerThrottlingSelf is a no-op on non-Windows platforms.
func DisablePowerThrottlingSelf() bool { return false }

// disablePowerThrottlingPID is a no-op on non-Windows platforms.
func disablePowerThrottlingPID(_ int) {}

// setProcessEcoMode adjusts nice priority on Unix when eco is enabled (best effort).
func setProcessEcoMode(pid int, eco bool) {
	if pid <= 0 {
		return
	}
	if eco {
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, pid, 15)
	} else {
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, pid, 0)
	}
}

// suspendProcess suspends a process using SIGSTOP (Unix).
func suspendProcess(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	p.Signal(syscall.SIGSTOP) //nolint:errcheck
}

// resumeProcess resumes a suspended process using SIGCONT (Unix).
func resumeProcess(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	p.Signal(syscall.SIGCONT) //nolint:errcheck
}

// killProcess force-kills a process and its children.
func killProcess(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	// Kill the entire process group so child processes are also terminated.
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) //nolint:errcheck
}
