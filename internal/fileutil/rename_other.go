//go:build !windows && !linux

package fileutil

func renameNew(from, to string) error { return renameChecked(from, to) }
