package ffmpeg

import (
	"os/exec"
	"syscall"
)

// endWithParent makes the kernel stop cmd when Reforge crashes or is killed: a
// later start could otherwise write to the same temporary file.
func endWithParent(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

func afterStart(*exec.Cmd) error { return nil }
