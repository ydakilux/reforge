package fileutil

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestInterruptible(t *testing.T) {
	if n, err := Interruptible(t.Context(), func() (int, error) { return 7, nil }); n != 7 || err != nil {
		t.Errorf("got %d, %v, want 7", n, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	block := make(chan struct{})
	defer close(block)
	_, err := Interruptible(ctx, func() (int, error) { <-block; return 7, nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a blocked read returned %v, want the error of the context", err)
	}
}
