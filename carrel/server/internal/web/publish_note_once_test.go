package web_test

import (
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 45): postPublish read the note once for
// its title (publishTitle) and again for the attachments the sheet ticked
// (attachmentChildren); when the second read failed, the link was made
// without its files and nothing was said. The note is now read once: ticking
// the attachments asks the server no more than leaving them unticked.
func TestAPublishedNoteIsReadOnce(t *testing.T) {
	f := publishFixture(t)
	f.srv.Seed(searchWork+"n2.ics", ics(attachedNote))
	make := func(form url.Values) int {
		t.Helper()
		sheet := decode[view.PublishSheet](t, f.h.do(get(f.publishHref("notes", searchWork, "n2"), f.sess)))
		before := f.srv.CountRequests("REPORT", searchWork)
		form.Set("lives", "30")
		rec := f.h.do(postForm(actionHref(t, sheet.Actions, "publish.create"), f.sess, form))
		if rec.Code != 200 {
			t.Fatalf("publish: %d %s", rec.Code, rec.Body)
		}
		if made := decode[view.PublishSheet](t, rec); len(made.Link) == 0 {
			t.Fatalf("no link: %+v", made)
		}
		return f.srv.CountRequests("REPORT", searchWork) - before
	}
	plain := make(url.Values{"download": {"on"}})
	withFiles := make(url.Values{"download": {"on"}, "attachments": {"on"}})
	if withFiles != plain {
		t.Errorf("attachments ticked asked %d REPORTs, unticked %d: the note was read again", withFiles, plain)
	}
}
