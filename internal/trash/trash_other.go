//go:build !windows && !linux

package trash

func room(string) (free, limit int64, err error) { return 0, 0, ErrNoBin }

func move(string) error { return ErrNoBin }
