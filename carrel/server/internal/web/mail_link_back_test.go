package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 41): postMailSend ignored the error of
// url.Parse(s.mailLinkBack(r)); the fallback of sheetBack accepts any
// /app/… without //, .. or \, including /app/%zz, on which url.Parse returns
// nil — and back.Query() panicked after the letter had already gone. The
// send answers 303, not 500.
func TestALinkSendWithBrokenBackStillRedirects(t *testing.T) {
	f, relay := letterFixture(t)
	made := decode[view.PublishSheet](t, f.h.do(postForm("/app/publish?"+url.Values{"k": {"contacts"}, "a": {f.id}, "c": {searchBook}, "uid": {"ada"}}.Encode(), f.sess, url.Values{})))
	mail := actionByID(made.Actions, "publish.mail")
	if mail == nil {
		t.Fatalf("no publish.mail in %+v", made.Actions)
	}
	sheet := decode[view.MailLinkSheet](t, f.h.do(get(mail.Href+"&back="+url.QueryEscape("/app/%zz"), f.sess)))
	rec := f.h.do(postForm(sheet.Form.Action, f.sess, url.Values{"to": {"bob@example.org"}, "line": {"Here"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("send with back=/app/%%zz: %d %s", rec.Code, rec.Body.String())
	}
	if len(relay.Letters()) != 1 {
		t.Errorf("letters = %d, want one", len(relay.Letters()))
	}
	if loc := rec.Header().Get("Location"); loc != "/app/files/published?sent=1" {
		t.Errorf("Location = %q, want the fallback page", loc)
	}
	// Cancel of the sheet leads nowhere unsafe either.
	for _, a := range sheet.Actions {
		if a.ID == "mail.cancel" && a.Href != "/app/files/published" {
			t.Errorf("Cancel = %q", a.Href)
		}
	}
}
