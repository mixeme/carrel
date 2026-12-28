package web_test

import (
	"net/url"
	"testing"

	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// A mention in a text (mentions-4): the card it names is a link when the
// card is in an address book the session has ticked and loaded; a card that
// is not there — deleted, or in a book nobody looks in — stays the name of
// the text, not a link.
func TestTheTextLinksTheCardItNames(t *testing.T) {
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT", "VTODO", "VJOURNAL"}})
	srv.Seed(searchBook+"anna.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:anna\nFN:Anna Kovalyova\nEND:VCARD\n")
	srv.Seed(searchWork+"n1.ics", ics("BEGIN:VJOURNAL\nUID:n1\nDTSTAMP:20260101T000000Z\nSUMMARY:Plan\nDESCRIPTION:Writes @[Anna Kovalyova](urn:uuid:anna) and @[Petr Kovalyov](urn:uuid:petr).\nEND:VJOURNAL"))
	f := connectFixture(t, srv, searchWork, nil)
	note := "/app/notes/" + f.id + "/" + url.PathEscape(searchWork) + "/n1"
	book := "/app/contacts/" + f.id + "/" + url.PathEscape(searchBook)

	var body view.Text
	mentions := func() []view.Block {
		t.Helper()
		page := decode[view.NotePage](t, f.h.do(get(note, f.sess)))
		body = page.Doc.Body
		var out []view.Block
		var walk func([]view.Block)
		walk = func(bs []view.Block) {
			for _, b := range bs {
				if b.Mention {
					out = append(out, b)
				}
				walk(b.Children)
			}
		}
		walk(page.Doc.Rendered)
		return out
	}

	// The book is not ticked: nobody looks in it, and neither card is a link.
	got := mentions()
	if len(got) != 2 {
		t.Fatalf("mentions = %+v, body %q", got, body)
	}
	for _, m := range got {
		if m.Href != "" || m.Ref != "" {
			t.Errorf("a card in an unticked book is a link: %+v", m)
		}
	}

	// The book is ticked and its list opened: the card that is there leads
	// to its own address, the one that is not stays the name of the text.
	tick(t, f, sealed.Selection{Kind: view.KindContact, AccountID: f.id, Path: searchBook})
	decode[view.ContactsListPage](t, f.h.do(get(book, f.sess)))
	got = mentions()
	if len(got) != 2 {
		t.Fatalf("mentions = %+v, body %q", got, body)
	}
	if string(got[0].Text) != "@Anna Kovalyova" || got[0].Href != book+"/anna" {
		t.Errorf("the card that is there = %+v, want a link to %s", got[0], book+"/anna")
	}
	if string(got[1].Text) != "@Petr Kovalyov" || got[1].Href != "" {
		t.Errorf("the card that is not = %+v", got[1])
	}
}
