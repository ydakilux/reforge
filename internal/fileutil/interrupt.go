package fileutil

import "context"

// Interruptible returns the result of fn, or the error of ctx as soon as ctx is
// done. A read from a network drive that does not answer cannot be stopped: fn
// then goes on alone, so it must not touch anything that its caller uses later.
func Interruptible[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	var none T
	if err := ctx.Err(); err != nil {
		return none, err
	}
	done := make(chan result, 1)
	go func() {
		value, err := fn()
		done <- result{value, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		return none, ctx.Err()
	}
}
