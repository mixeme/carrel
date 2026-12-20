package conf

import "testing"

// Review 15.12.2026, finding 19: a photo is decoded whole, and four at once
// in a list of cards; at 100 Mpx that was more than a gigabyte of RGBA. The
// default is a quarter of it now: a photo of 30 Mpx is over the cap, one of
// 20 Mpx under it. A phone's photo is 12–50 Mpx, so a larger one is refused
// and the page says the number.
func TestThePhotoCapIsTwentyFiveMegapixels(t *testing.T) {
	c := defaults()
	if c.PhotoMaxPixels != 25_000_000 {
		t.Fatalf("PhotoMaxPixels = %d, want 25 000 000", c.PhotoMaxPixels)
	}
	for _, tc := range []struct {
		w, h int64
		over bool
	}{
		{5000, 4000, false}, // 20 Mpx, a phone's
		{6000, 4000, false}, // 24 Mpx
		{6000, 5000, true},  // 30 Mpx
		{10000, 10000, true},
	} {
		if got := tc.w*tc.h > c.PhotoMaxPixels; got != tc.over {
			t.Errorf("%d×%d over the cap = %v, want %v", tc.w, tc.h, got, tc.over)
		}
	}
}
