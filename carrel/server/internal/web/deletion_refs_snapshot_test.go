package web_test

import (
	"fmt"
	"testing"
)

// Review 15.12.2026, step 19 (finding 31): deletionRefs called
// s.users.PublishedLinks inside the loop over the items, and PublishedLinks
// takes a full Snapshot of the instance state — one per item. The sheet of a
// folder with a hundred children cloned the state a hundred times. The links
// are taken once before the loop.
func TestTheDeleteSheetTakesTheStateOnceForAllItems(t *testing.T) {
	f := filesFixture(t, true)
	names := make([]string, 0, 100)
	for i := 0; i < 100; i++ {
		name := fmt.Sprintf("f%03d.txt", i)
		f.srv.SeedFile(filesDocs+name, "x")
		names = append(names, name)
	}
	before := f.h.st.Snapshots()
	_ = opSheetOf(t, f, "delete", names)
	got := f.h.st.Snapshots() - before
	if got > 20 {
		t.Errorf("the delete sheet of 100 items took %d clones of the state, want a handful", got)
	}
}
