package web_test

import (
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// One page opens the catalog once, however many items it draws (review
// 15.12.2026, finding 5; owner's decision of 19.12.2026: the cache for a
// request now, a session's with an explicit reset later).
func TestAPageOpensTheCatalogOnce(t *testing.T) {
	f := contactsFixture(t, false,
		"BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:bob\nFN:Bob\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:cy\nFN:Cy\nEND:VCARD\n")
	before := f.h.users.CatalogOpens()
	page := decode[view.ContactsListPage](t, f.h.do(get(f.path("contacts"), f.sess)))
	if n := f.h.users.CatalogOpens() - before; n != 1 {
		t.Errorf("the page opened the catalog %d times, want 1", n)
	}
	if page.Groups == nil {
		t.Error("the page lost its list")
	}
}

// A write between two requests is seen by the next: the cache is the
// request's, not the session's.
func TestTheNextRequestSeesAWrite(t *testing.T) {
	f := contactsFixture(t, false, "BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada\nEND:VCARD\n")
	f.h.do(get(f.path("contacts"), f.sess))
	editBlob(t, f.h, f.sess, func(b *sealed.Blob) {
		for i := range b.Collections {
			b.Collections[i].Name = "Renamed"
		}
	})
	page := decode[view.ContactsListPage](t, f.h.do(get(f.path("contacts"), f.sess)))
	found := false
	for _, sec := range page.Rail.Sections {
		for _, row := range sec.Rows {
			found = found || row.Label == "Renamed"
		}
	}
	if !found {
		t.Error("the page after a write still shows the old name")
	}
}
