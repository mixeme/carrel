package dupes

import (
	"fmt"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 7 (finding 17): Find built every pair inside a
// bucket, so a bucket of 5000 cards sharing one address took seconds — and
// the pairs were scored before the threshold was checked. The limit: a
// bucket of 5000 sharing one address is left out, and the key is named to
// the caller, who tells the person (dupes.MaxBucket).
func TestFindBoundsABucket(t *testing.T) {
	const n = 5000
	recs := make([]Record, 0, n)
	for i := 0; i < n; i++ {
		recs = append(recs, Record{
			Ref:  sealed.RecordRef{AccountID: "s", Col: "/b/", UID: fmt.Sprintf("c%d", i)},
			Kind: view.KindContact,
			Keys: Keys{Emails: []string{"info@example.org"}, Name: "office"},
		})
	}
	// A threshold the shared address alone does not pass: no group is found
	// either way, and only the cost of building the pairs differs.
	w := Weights{UID: 80, Email: 300, Phone: 60, Name: 20, Birthday: 10, TitleDate: 70}
	started := time.Now()
	groups, skipped := Find(recs, w, 400, nil)
	d := time.Since(started)
	t.Logf("Find of %d records in one bucket: %s, %d groups, %d skipped", n, d.Round(time.Millisecond), len(groups), len(skipped))
	if len(groups) != 0 {
		t.Errorf("groups = %d, want none: the address alone does not pass 400", len(groups))
	}
	if len(skipped) == 0 {
		t.Errorf("Find left nothing out of a bucket of %d, want the bucket reported", n)
	}
	if d > time.Second {
		t.Errorf("Find took %s, want under 1 s: a bucket over the limit must not be paired", d)
	}
}

// A bucket at the limit is compared as before: a shared address among a
// handful of cards still finds its group, and nothing is reported.
func TestFindComparesASmallBucket(t *testing.T) {
	var recs []Record
	for i := 0; i < 3; i++ {
		recs = append(recs, Record{
			Ref:  sealed.RecordRef{AccountID: "s", Col: "/b/", UID: fmt.Sprintf("c%d", i)},
			Kind: view.KindContact,
			Keys: Keys{Emails: []string{"family@example.org"}, Name: "family"},
		})
	}
	groups, skipped := Find(recs, std, 60, nil)
	if len(skipped) != 0 {
		t.Errorf("a bucket of 3 was left out: %+v", skipped)
	}
	if len(groups) != 1 || len(groups[0].Members) != 3 {
		t.Fatalf("groups = %+v", groups)
	}
}
