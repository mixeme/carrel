package web_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 24): readDuplicates counted apart and
// lost before EditDuplicates wrote them; when the write failed the page
// still said «N linked groups removed» while the store kept them. A failed
// write is not reported as removed.
func TestAGoneMemberIsNotSaidRemovedWhenTheWriteFailed(t *testing.T) {
	f := newDupFixture(t)
	f.load(t)
	f.decide(t, onlyGroup(t, f.page(t)), "duplicates.link")

	f.srv.RemoveCollection(peopleBook)
	f.srv.AddAddressBook(carddav.AddressBook{Path: peopleBook, Name: "People"})
	f.srv.Seed(peopleBook+"bob.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:bob\nFN:Bob Builder\nEND:VCARD\n")
	f.h.do(get(f.book(f.id, peopleBook), f.sess))

	f.h.st.FailWrites(errors.New("disk full"))
	p := f.page(t)
	f.h.st.FailWrites(nil)
	for _, n := range p.Notices {
		if strings.Contains(string(n.Title), "removed") || n.Role == view.NoticeInfo && strings.Contains(string(n.Title), "linked groups") {
			t.Errorf("a write that failed still says removed: %+v", n)
		}
	}
}
