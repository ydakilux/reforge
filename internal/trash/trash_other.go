//go:build !windows && !linux

package trash

func room(string) (int64, error) { return 0, ErrNoBin }

func move(string) error { return ErrNoBin }
