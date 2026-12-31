//go:build windows

package ffmpeg

import (
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func endWithParent(*exec.Cmd) {}

// killOnExit is a job whose processes Windows stops when its last handle closes,
// which also happens when Reforge crashes or is killed: a later start could
// otherwise write to the same temporary file.
var killOnExit = sync.OnceValues(func() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		windows.CloseHandle(job) //nolint:errcheck
		return 0, err
	}
	return job, nil
})

func afterStart(cmd *exec.Cmd) error {
	job, err := killOnExit()
	if err != nil {
		return err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process) //nolint:errcheck
	return windows.AssignProcessToJobObject(job, process)
}
