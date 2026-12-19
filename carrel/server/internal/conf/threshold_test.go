package conf

import (
	"strings"
	"testing"
)

// Review 15.12.2026, step 9: the instance's threshold was read with a bare
// Atoi, so a negative or absurd CARREL_DUPLICATES_THRESHOLD was taken as it
// came while a weight of the same range was refused (MaxDuplicatesPoints).
// The threshold is bounded the same way.
func TestDuplicatesThresholdIsBounded(t *testing.T) {
	for _, val := range []string{"-1", "1001"} {
		t.Run(val, func(t *testing.T) {
			t.Setenv("CARREL_DATA_DIR", t.TempDir())
			t.Setenv("CARREL_DUPLICATES_THRESHOLD", val)
			if _, err := Load(); err == nil {
				t.Fatalf("CARREL_DUPLICATES_THRESHOLD=%s: expected an error", val)
			} else if !strings.Contains(err.Error(), "CARREL_DUPLICATES_THRESHOLD") {
				t.Fatalf("the error should name the variable: %v", err)
			}
		})
	}
	// 0 is the instance's default and the whole range's ends are taken.
	for _, val := range []string{"0", "1000"} {
		t.Run(val, func(t *testing.T) {
			t.Setenv("CARREL_DATA_DIR", t.TempDir())
			t.Setenv("CARREL_DUPLICATES_THRESHOLD", val)
			if _, err := Load(); err != nil {
				t.Fatalf("CARREL_DUPLICATES_THRESHOLD=%s: %v", val, err)
			}
		})
	}
}
