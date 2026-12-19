package web_test

import (
	"net/http"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 9: takeBack deleted the half-made collection after
// a failure and dropped the error. When the server refuses the DELETE too,
// the new collection stays, and the notice said only that it "was taken
// back" — a person looked nowhere. The notice names what stayed, and where.
func TestATakeBackThatCouldNotDeleteSaysWhatStayed(t *testing.T) {
	f := newColMoveFixture(t)
	// The copy is refused halfway, and so is the delete of what was made.
	f.other.Refuse(http.MethodPut, http.StatusInsufficientStorage, "full")
	f.other.Refuse(http.MethodDelete, http.StatusForbidden, "no delete")
	page := decode[view.ConnectionsPage](t, f.h.do(confirmCollection(t, f, false)))
	n := noticeTitled(page.Notices, "Nothing was moved")
	if n == nil {
		t.Fatalf("notices = %+v", page.Notices)
	}
	said := strings.ToLower(string(n.Title) + " " + string(n.Body))
	if n.Details != nil {
		for _, l := range n.Details.Lines {
			said += " " + strings.ToLower(string(l))
		}
	}
	if !strings.Contains(said, "work") || !strings.Contains(said, "stay") && !strings.Contains(said, "stays") && !strings.Contains(said, "остал") {
		t.Errorf("the notice does not say the new collection stayed: %+v", n)
	}
}
