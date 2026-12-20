package web_test

import (
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, finding 21; owner's decision of 20.12.2026 (B): a copy
// deleted through the Delete sheet forgets its linked group at once, and the
// page after it says so. Before, the row kept «linked ×2» until the card or
// the duplicates screen was first opened.
func TestDeletingACopyForgetsItsGroupAtOnce(t *testing.T) {
	f := newDupFixture(t)
	f.load(t)
	g := onlyGroup(t, f.page(t))
	pick := choiceValue(t, g.Choices[0], "LOVELACE Ada")
	f.h.do(decideRequest(t, f.sess, g, "duplicates.link", asItStands(g, url.Values{"choice.FN": {pick}})))
	if d := f.decisions(t); len(d.Linked) != 1 {
		t.Fatalf("not linked: %+v", d.Linked)
	}

	_, etag, _ := f.other.Object(workBook + "ada-there.vcf")
	rec := f.h.do(postForm(f.record(f.otherID, workBook, "ada-there")+"/delete", f.sess, url.Values{"etag": {etag}, "sheet": {"1"}, "copy": {f.otherID + "/" + url.PathEscape(workBook)}}))
	if rec.Code != 303 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	// Forgotten by the write itself, not by a later read.
	if d := f.decisions(t); len(d.Linked) != 0 {
		t.Errorf("the group stands after the copy was deleted: %+v", d.Linked)
	}

	// The next page says it once, as the card used to.
	page := decode[view.ContactsListPage](t, f.h.do(get(f.book(f.id, peopleBook), f.sess)))
	said := ""
	for _, n := range page.Shell.Notices {
		if strings.HasPrefix(string(n.Body), "Link removed.") {
			said = string(n.Body)
		}
	}
	if !strings.HasPrefix(said, "Link removed. The linked copy in ") ||
		!strings.HasSuffix(said, " is no longer at its address (deleted or moved). This record is unchanged.") {
		t.Errorf("the page after the delete says nothing of the group: %+v", page.Shell.Notices)
	}
	again := decode[view.ContactsListPage](t, f.h.do(get(f.book(f.id, peopleBook), f.sess)))
	for _, n := range again.Shell.Notices {
		if strings.HasPrefix(string(n.Body), "Link removed.") {
			t.Error("the notice stays on every page")
		}
	}
}

// The card no longer repeats it: the group is gone before the card opens,
// so the notice there is the delete's, once, and nothing is left to find.
func TestTheCardAfterTheDeleteHasNoSecondNotice(t *testing.T) {
	f := newDupFixture(t)
	f.load(t)
	g := onlyGroup(t, f.page(t))
	pick := choiceValue(t, g.Choices[0], "LOVELACE Ada")
	f.h.do(decideRequest(t, f.sess, g, "duplicates.link", asItStands(g, url.Values{"choice.FN": {pick}})))
	_, etag, _ := f.other.Object(workBook + "ada-there.vcf")
	f.h.do(postForm(f.record(f.otherID, workBook, "ada-there")+"/delete", f.sess, url.Values{"etag": {etag}, "sheet": {"1"}, "copy": {f.otherID + "/" + url.PathEscape(workBook)}}))

	card := decode[view.ContactPage](t, f.h.do(get(f.record(f.id, peopleBook, "ada-here"), f.sess)))
	if n := noticeTitled(card.Shell.Notices, "Link removed."); n != nil {
		t.Errorf("the card says the group came apart again: %+v", n)
	}
}
