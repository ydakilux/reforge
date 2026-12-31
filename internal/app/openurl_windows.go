//go:build windows

package app

import (
	"os/exec"

	"golang.org/x/sys/windows"
)

// openURL opens a URL in the default browser using the Windows shell.
func openURL(url string) error {
	return exec.Command("cmd", "/c", "start", "", url).Start()
}

// openFolder opens a folder in Windows Explorer.
func openFolder(path string) error {
	return exec.Command("cmd", "/c", "start", "", path).Start()
}

// openFile opens a video in the default player. It does not use cmd, which
// would run a part of a file name such as "a&b.mp4" as a command.
func openFile(path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}
