package fileutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// SameContent compares every byte of two files. onRead, which may be nil, gets
// how much of each was read.
func SameContent(ctx context.Context, pathA, pathB string, onRead func(n int64)) (bool, error) {
	a, err := os.Open(pathA)
	if err != nil {
		return false, fmt.Errorf("compare: %w", err)
	}
	defer a.Close()
	b, err := os.Open(pathB)
	if err != nil {
		return false, fmt.Errorf("compare: %w", err)
	}
	defer b.Close()

	const chunk = 4 << 20 // large, for two files on one hard disk
	bufA, bufB := make([]byte, chunk), make([]byte, chunk)
	for read := int64(0); ; {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, errA := io.ReadFull(a, bufA)
		m, errB := io.ReadFull(b, bufB)
		endA, endB := isEnd(errA), isEnd(errB)
		if err := errors.Join(unlessEnd(errA), unlessEnd(errB)); err != nil {
			return false, fmt.Errorf("compare: %w", err)
		}
		if endA != endB || !bytes.Equal(bufA[:n], bufB[:m]) {
			return false, nil
		}
		read += int64(n)
		if onRead != nil {
			onRead(read)
		}
		if endA {
			return true, nil
		}
	}
}

func isEnd(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func unlessEnd(err error) error {
	if isEnd(err) {
		return nil
	}
	return err
}
