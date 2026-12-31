package fileutil

import "errors"

// ErrCrossDevice means that a file cannot be renamed to a path on another drive.
var ErrCrossDevice = errors.New("the target is on another drive")

// RenameNew renames a file and never replaces one that is already there: the
// error is then fs.ErrExist. For another drive it wraps ErrCrossDevice.
func RenameNew(from, to string) error { return renameNew(from, to) }
