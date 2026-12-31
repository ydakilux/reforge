//go:build !linux && !windows

package ffmpeg

import "os/exec"

func endWithParent(*exec.Cmd) {}

func afterStart(*exec.Cmd) error { return nil }
