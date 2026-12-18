package web

import (
	"math"
	"testing"
)

// Review 15.12.2026, step 19 (finding 30): formatSize indexed a five-element
// suffix slice by math.Log, so a size of 1 PiB or more from a foreign server
// panicked the file list. It must stay inside the list for every int64.
func TestFormatSizeOfHugeValuesDoesNotPanic(t *testing.T) {
	for _, n := range []int64{1 << 50, (1 << 50) + 1, 1 << 60, math.MaxInt64} {
		if got := formatSize(n); got == "" {
			t.Errorf("formatSize(%d) = empty", n)
		}
	}
}
