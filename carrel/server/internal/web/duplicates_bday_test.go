package web

import (
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/provider/card"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 23): duplicates found a birthday by
// dupes.NormBirthday, but the question's key was the raw text, so copies
// with BDAY:19900102 and BDAY:1990-01-02 — one person — asked which
// birthday to keep, both options worded 1990-01-02.
func TestABirthdayInTwoFormsAskNothing(t *testing.T) {
	a, err := card.Parse("/a.vcf", "e1", strings.NewReader("BEGIN:VCARD\nVERSION:4.0\nUID:a\nFN:Ada\nBDAY:19900102\nEND:VCARD\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := card.Parse("/b.vcf", "e2", strings.NewReader("BEGIN:VCARD\nVERSION:4.0\nUID:b\nFN:Ada\nBDAY:1990-01-02\nEND:VCARD\n"))
	if err != nil {
		t.Fatal(err)
	}
	tf := timeFmt{tz: time.UTC}
	va := valuesOf(tf, view.KindContact, a)["BDAY"]
	vb := valuesOf(tf, view.KindContact, b)["BDAY"]
	if len(va) != 1 || len(vb) != 1 {
		t.Fatalf("values = %+v / %+v", va, vb)
	}
	if va[0].Key != vb[0].Key {
		t.Errorf("birthdays compared as %q and %q, want one key", va[0].Key, vb[0].Key)
	}
}
