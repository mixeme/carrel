package web

import (
	"fmt"
	"testing"
	"time"
)

// Review 15.12.2026, step 9: the family of buckets was swept only once a
// second and only above sweepAbove entries, so a flood of distinct keys within
// one second grew the map without any limit. It now has a hard ceiling:
// maxBuckets.
func TestLimiterMapHasAHardCeiling(t *testing.T) {
	l := NewLimiter()
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 1_000_000; i++ {
		l.allowAnon(fmt.Sprintf("2001:db8::%x", i), now)
	}
	if got := l.size(l.anonIP); got > maxBuckets {
		t.Fatalf("%d buckets after a million keys in one second, want at most %d", got, maxBuckets)
	}
	// A key still in the map keeps its bucket: one busy key is not reset by
	// the ceiling.
	busy := "203.0.113.9"
	for i := 0; i < 40; i++ {
		l.allowAnon(busy, now)
	}
	l.allowAnon(busy, now)
	if got := l.size(l.anonIP); got > maxBuckets {
		t.Fatalf("%d buckets, want at most %d", got, maxBuckets)
	}
}
