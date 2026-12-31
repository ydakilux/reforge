//go:build !windows

package power

func preventSleep() (allow func()) { return func() {} }
