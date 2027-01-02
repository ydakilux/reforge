package fileutil

import (
	"errors"
	"io/fs"
	"net"
	"strings"

	"github.com/ydakilux/reforge/internal/i18n"
)

// Reason turns an error into words for the user, without a final full stop. An
// error that it does not know stays as it is.
func Reason(err error) string {
	var (
		dns   *net.DNSError
		dial  *net.OpError
		lower = strings.ToLower(errText(err))
	)
	switch {
	case err == nil:
		return ""
	case IsInUse(err):
		return i18n.T("another program is using the file")
	case IsDiskFull(err):
		return i18n.T("the drive is full")
	case errors.Is(err, fs.ErrPermission):
		return i18n.T("access is refused")
	case errors.Is(err, fs.ErrNotExist):
		return i18n.T("it no longer exists, or its drive is not connected")
	case strings.Contains(lower, "database is locked"), strings.Contains(lower, "sqlite_busy"):
		return i18n.T("another Reforge is writing to the history")
	case strings.Contains(lower, "malformed"), strings.Contains(lower, "not a database"):
		return i18n.T("the history file is damaged")
	case errors.As(err, &dns), errors.As(err, &dial):
		return i18n.T("the PC could not connect to the server")
	}
	return strings.TrimRight(err.Error(), ".")
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
