package web_test

import (
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 37): letterPart read an attachment of
// any size into a bytes.Buffer whole — a 200 MB .ics gave 200 MB of heap on
// one import sheet. The size is checked before reading and the stream is
// capped: a part larger than the letter ceiling is refused, not read.
func TestAnAttachmentLargerThanTheLetterCeilingIsNotRead(t *testing.T) {
	srv := searchServer(t)
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT"}})
	f := connectFixture(t, srv, searchWork, nil)
	h, sess := f.h, f.sess
	h.cfg.MailMaxMessageBytes = 200
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", letterWithInvite(), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.calendar")
	if href == "" {
		t.Fatalf("the .ics has no «Add to calendar»: %+v", page.Attachments.Rows[0])
	}
	rec := h.do(get(href, sess))
	if rec.Code != 303 {
		t.Fatalf("too large: %d, want the letter again with why: %s", rec.Code, rec.Body)
	}
	warn := string(sess.Draft(session.DraftPageWarning))
	if warn == "" || !strings.Contains(strings.ToLower(warn), "larger") {
		t.Errorf("the warning = %q, want it to say the attachment is too large", warn)
	}
	// Nothing of it went to the calendar.
	if n := srv.CountRequests("PUT", searchWork); n != 0 {
		t.Errorf("%d PUTs to the calendar from a refused attachment", n)
	}
}
