package web_test

import (
	"context"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// frame6Letter is the letter of s-mailbox-6 as it comes to home's inbox: a
// plain part and an HTML twin, a link, a quotation and a signature, three
// parts attached (a .ics and a .pdf that count as attachments).
const frame6Letter = "From: =?utf-8?B?0JDQvdC90LAg0JrQvtCy0LDQu9GR0LLQsA==?= <a.kovaleva@example.org>\r\n" +
	"To: =?utf-8?B?0JzQuNGF0LDQuLgg0JXRgNGD0YfQtdC90LrQvg==?= <mix@home.example>\r\n" +
	"Cc: =?utf-8?B?0J/RkdGC0YAg0KHQvNC40YDQvdC+0LI=?= <p.smirnov@example.org>\r\n" +
	"Subject: =?utf-8?Q?=D0=92=D1=91=D1=80=D1=81=D1=82=D0=BA=D0=B0_=D1=81=D0=B1=D0=BE=D1=80=D0=BD=D0=B8=D0=BA=D0=B0?=\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=part\r\n\r\n" +
	"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
	"Михаил, добрый день!\r\nПрислала правки — они в PDF.\r\nСхема проезда — на сайте: https://slovo.example/contacts.\r\n" +
	"> Анна, третья вёрстка у вас.\r\n--\r\nАнна Ковалёва\r\n" +
	"--part\r\nContent-Type: text/html; charset=utf-8\r\nContent-Disposition: inline\r\n\r\n" +
	"<html><body><p>HTML twin</p></body></html>\r\n" +
	"--part\r\nContent-Type: text/calendar; name=meeting.ics\r\nContent-Disposition: attachment; filename=meeting.ics\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\nQkVHSU46VkNBTEVOREFSDQpFTkQ6VkNBTEVOREFSDQo=\r\n" +
	"--part\r\nContent-Type: application/pdf; name=\"pravki.pdf\"\r\nContent-Disposition: attachment; filename=\"pravki.pdf\"\r\n\r\n" +
	"%PDF-1.4\r\n--part--\r\n"

// homeConnected connects home's mailbox over the server ms, which holds
// the letters — the servers found by SRV, the two roles chosen — and
// answers alice's session. mailboxHarness's own server only answers LIST,
// so the letters live on one of the memory IMAP servers.
func homeConnected(t *testing.T, ms *mailboxtest.Servers) (*harness, *session.Session) {
	t.Helper()
	h, alice, _ := mailboxHarness(t)
	p := h.srv.MailProber()
	dial := p.Dial
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		if port == 993 || port == 143 {
			// The letters live on the memory server: its address is taken as
			// the host the guard checked, TLS being what this dial is.
			return (&net.Dialer{}).DialContext(ctx, "tcp", ms.IMAP)
		}
		return dial(ctx, host, port, implicitTLS, pin)
	}
	mf := url.Values{"address": {"mix@home.example"}, "password": {"secret"}}
	rec := h.do(postForm("/app/settings/mailboxes/new", alice, mf))
	if rec.Code != 303 {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	if rec := h.do(postForm(rec.Header().Get("Location"), alice, url.Values{"archive": {"Архив"}, "spam": {"Junk"}})); rec.Code != 303 {
		t.Fatalf("folders: %d %s", rec.Code, rec.Body)
	}
	return h, alice
}

// homeMailboxConnected is homeConnected over an empty mailbox.
func homeMailboxConnected(t *testing.T) (*harness, *session.Session) {
	t.Helper()
	ms := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Sent": nil, "Drafts": nil, "Trash": nil, "Архив": nil, "Junk": nil}, false)
	return homeConnected(t, ms)
}

// connectWithLetter is homeConnected with the frame's letter in its inbox.
func connectWithLetter(t *testing.T) (*harness, *session.Session, view.MailLetterPage, string) {
	t.Helper()
	ms := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Sent": nil, "Drafts": nil, "Trash": nil, "Архив": nil, "Junk": nil}, false)
	ms.Append(t, "INBOX", frame6Letter, time.Date(2026, 9, 24, 10, 12, 0, 0, time.UTC))
	h, alice := homeConnected(t, ms)
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	if len(rows.Rows) == 0 || rows.Rows[0].Href == "" {
		t.Fatalf("the inbox has no letter to open: %+v", rows.Rows)
	}
	return h, alice, decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, alice))), rows.Rows[0].Href
}

// The page of one letter (s-mailbox-6): its headers, its text as blocks of a
// note with a link whose address stands beside it and a quotation a block of
// its own, its attachments listed, «Shown as» with the way to the original.
// Opening it marks it read, and the inbox's row follows.
func TestALetterPage(t *testing.T) {
	h, alice, page, _ := connectWithLetter(t)
	if page.Title != "Вёрстка сборника" {
		t.Errorf("title = %q", page.Title)
	}
	if page.Back == nil || !strings.HasPrefix(string(page.Back.Label), "←") {
		t.Errorf("back = %+v", page.Back)
	}
	labels := map[string]view.MailLetterField{}
	for _, f := range page.Fields {
		labels[string(f.Label)] = f
	}
	if f := labels["From"]; f.Name != "Анна Ковалёва <a.kovaleva@example.org>" || !strings.Contains(string(f.Href), "mailto:a.kovaleva@example.org") {
		t.Errorf("From = %+v", f)
	}
	if _, ok := labels["Cc"]; !ok {
		t.Errorf("Cc is missing: %+v", page.Fields)
	}
	if f := labels["Date"]; f.Address == "" {
		t.Errorf("Date = %+v", f)
	}
	var sawLink, sawQuote bool
	for _, b := range page.Doc.Rendered {
		if b.Kind == view.BlockQuote {
			sawQuote = true
		}
		for _, c := range b.Children {
			if c.Kind == view.BlockLink && c.Href == "https://slovo.example/contacts" && c.Address == "slovo.example/contacts" {
				sawLink = true
			}
		}
	}
	if !sawLink || !sawQuote {
		t.Errorf("text: link=%v quote=%v (%+v)", sawLink, sawQuote, page.Doc.Rendered)
	}
	if page.Attachments == nil || page.Attachments.Count != 2 {
		t.Fatalf("attachments = %+v", page.Attachments)
	}
	kinds := map[string]view.MailAttachmentRow{}
	for _, r := range page.Attachments.Rows {
		kinds[string(r.Name)] = r
	}
	if r, ok := kinds["meeting.ics"]; !ok || !strings.HasPrefix(string(r.Kind), ".ics") || r.Icon != "i-cal" {
		t.Errorf("the .ics row: %+v", page.Attachments.Rows)
	}
	if r, ok := kinds["pravki.pdf"]; !ok || r.Icon != "i-doc" {
		t.Errorf("the .pdf row: %+v", page.Attachments.Rows)
	}
	if page.Original == nil || !strings.Contains(string(page.Original.Href), "/original") || len(page.ShownAs) == 0 {
		t.Errorf("shownAs = %+v, original = %+v", page.ShownAs, page.Original)
	}
	// The opening marked it read: the inbox's row is not unread any more,
	// and the page names how long ago it was read.
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	if rows.Rows[0].Unread {
		t.Error("the letter is still unread after its page was opened")
	}
	if page.Source.Read == "" {
		t.Errorf("source = %+v", page.Source)
	}
}

// The streams a letter carries: an attachment as an attachment, the letter
// whole as .eml, the HTML original in a sandbox of its own, the pictures
// only after ?pictures=1.
func TestTheStreamsOfALetter(t *testing.T) {
	h, alice, page, href := connectWithLetter(t)
	ics := ""
	for _, r := range page.Attachments.Rows {
		if r.Name == "meeting.ics" {
			ics = r.Href
		}
	}
	rec := h.do(get(ics, alice))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("the .ics: %d %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}
	if !strings.Contains(rec.Body.String(), "BEGIN:VCALENDAR") {
		t.Errorf("the .ics body = %q", rec.Body.String())
	}
	rec = h.do(get(href+"/eml", alice))
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "From:") {
		t.Fatalf("the .eml: %d", rec.Code)
	}
	rec = h.do(get(href+"/original", alice))
	csp := rec.Header().Get("Content-Security-Policy")
	if rec.Code != 200 || !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "img-src data:") || strings.Contains(csp, "https:") {
		t.Fatalf("the original: %d %q", rec.Code, csp)
	}
	if !strings.Contains(rec.Body.String(), "HTML twin") {
		t.Errorf("the original body = %q", rec.Body.String())
	}
	rec = h.do(get(href+"/original?pictures=1", alice))
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src data: https:") {
		t.Errorf("with pictures: %q", csp)
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("referrer = %q", rec.Header().Get("Referrer-Policy"))
	}
}

// A letter the mailbox does not have, a part it does not carry, and a UID
// that is no number are missing addresses (C-8: not a crash).
func TestMissingLettersAndParts(t *testing.T) {
	h, alice := homeMailboxConnected(t)
	for _, path := range []string{
		"/app/mail/home/inbox/999999",
		"/app/mail/home/inbox/999999/part/1",
		"/app/mail/home/inbox/abc",
	} {
		rec := h.do(get(path, alice))
		if rec.Code != 404 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}
