package power

import "testing"

func TestKeepAwakeOverlaps(t *testing.T) {
	first, second := KeepAwake(), KeepAwake()
	first()
	first() // a second call must not count
	if users != 1 {
		t.Fatalf("users = %d after the first release, want 1", users)
	}
	second()
	if users != 0 {
		t.Fatalf("users = %d at the end, want 0", users)
	}
}
