// Package power keeps the computer awake during a conversion.
package power

import "sync"

var (
	mu    sync.Mutex
	users int
	allow func() // lets the computer sleep again
)

// KeepAwake stops the computer from going to sleep by itself until the returned
// function is called. The screen may still turn off, and closing the lid or
// choosing Sleep works as usual. Calls can overlap. Only Windows is supported;
// elsewhere it does nothing.
func KeepAwake() (release func()) {
	mu.Lock()
	defer mu.Unlock()
	if users == 0 {
		allow = preventSleep()
	}
	users++
	return sync.OnceFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		if users--; users == 0 {
			allow()
		}
	})
}
