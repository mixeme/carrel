package web_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// ownHome connects home's mailbox on a server that keeps letters and has a
// Sent folder with its role chosen.
func ownHome(t *testing.T) (*harness, *session.Session, *mailboxtest.Servers, string) {
	t.Helper()
	ms := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Sent": {imap.MailboxAttrSent}, "Drafts": nil, "Trash": nil,
	}, true)
	h, alice := homeConnected(t, ms)
	h.relayed()
	// homeConnected redirects only IMAP to ms; the test's SMTP letters must
	// land on the same server too.
	h.srv.MailProber().Dial = ms.Dial
	key, _ := alice.DataKey()
	blob, _ := h.users.Catalog(alice.AccountID(), key)
	id := ""
	for _, m := range blob.Mailboxes {
		if m.Label == "home" {
			id = m.ID
		}
	}
	if id == "" {
		t.Fatal("no home mailbox")
	}
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Folders.Sent = "Sent"
			}
		}
	})
	return h, alice, ms, id
}

// M-7: the letter sheet offers the connected mailbox as From; sending from
// it uses its SMTP, puts its address in From, and leaves a \Seen copy in
// Sent. The journal names no recipient.
func TestLetterFromOwnMailbox(t *testing.T) {
	h, alice, ms, id := ownHome(t)
	h.relayed()
	sheet := decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	from := formRow(sheet.Form, "from")
	if from == nil || from.Kind != view.InputSelect || len(from.Options) == 0 {
		t.Fatalf("from = %+v", from)
	}
	var own *view.Option
	for i := range from.Options {
		if from.Options[i].Value == id {
			own = &from.Options[i]
		}
	}
	if own == nil || own.Disabled || string(own.Label) != "mix@home.example" || !own.Selected {
		t.Fatalf("own option = %+v (all %+v)", own, from.Options)
	}
	rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Секретная тема"}, "text": {"Текст письма"},
	}))
	if rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	got := ms.Sent()
	if len(got) != 1 || got[0].From != "mix@home.example" || len(got[0].To) != 1 || got[0].To[0] != "ann@example.org" {
		t.Fatalf("SMTP letters = %+v", got)
	}
	if !strings.Contains(got[0].Data, `"alice" <mix@home.example>`) {
		t.Errorf("From header is not the mailbox's own:\n%s", got[0].Data)
	}
	page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/Sent", alice)))
	if page.Rows == nil || len(page.Rows) != 1 || page.Rows[0].Unread {
		t.Errorf("Sent page = %+v", page.Rows)
	}
	snap := h.st.Snapshot()
	if len(snap.Audit) == 0 {
		t.Fatal("no audit")
	}
	last := snap.Audit[len(snap.Audit)-1]
	if last.What != "mail.send" || strings.Contains(last.Detail, "ann@example.org") || strings.Contains(last.Detail, "Секретная") {
		t.Errorf("audit = %+v", last)
	}
}

// M-7: Reply opens the sheet with the source mailbox chosen, and a mailbox
// whose sending failed is offered disabled with the server's reason.
func TestReplyStartsFromTheSourceMailbox(t *testing.T) {
	h, alice, ms, id := ownHome(t)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Тема\r\n\r\nТекст.\r\n", time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	if len(rows.Rows) == 0 {
		t.Fatal("no letter")
	}
	letter := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, alice)))
	if letter.Reply == nil || !strings.Contains(letter.Reply.Href, "from="+id) {
		t.Fatalf("reply = %+v", letter.Reply)
	}
	sheet := decode[view.MailSheet](t, h.do(get(letter.Reply.Href, alice)))
	if f := formRow(sheet.Form, "from"); f == nil || string(f.Value) != id {
		t.Errorf("from = %+v", f)
	}
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].SendRefused = "535 5.7.8 Error: authentication failed"
			}
		}
	})
	sheet = decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	var broken *view.Option
	for i := range formRow(sheet.Form, "from").Options {
		if formRow(sheet.Form, "from").Options[i].Value == id {
			broken = &formRow(sheet.Form, "from").Options[i]
		}
	}
	if broken == nil || !broken.Disabled || !strings.Contains(string(broken.Reason), "535") {
		t.Errorf("broken option = %+v", broken)
	}
}

// M-7: no connected mailbox means no From row — the head's tag names the
// relay, and the sheet keeps the frame's shape. One mailbox adds the row.
func TestFromRowOnlyWithAMailbox(t *testing.T) {
	f, _ := letterFixture(t)
	sheet := decode[view.MailSheet](t, f.h.do(get("/app/mail/compose", f.sess)))
	if r := formRow(sheet.Form, "from"); r != nil {
		t.Errorf("relay alone drew the From row: %+v", r)
	}
}

// M-7: a copy that cannot be kept is said beside the send, not as its
// failure: the letter still went.
func TestOwnMailboxSentCopyFailureIsSeparate(t *testing.T) {
	h, alice, ms, id := ownHome(t)
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Folders.Sent = "No such folder"
			}
		}
	})
	if rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"x"}, "text": {"x"},
	})); rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	if got := ms.Sent(); len(got) != 1 {
		t.Fatalf("letter did not go: %+v", got)
	}
	if warn := alice.Draft(session.DraftPageWarning); warn == nil || !strings.Contains(string(warn), "Sent copy was not saved") {
		t.Errorf("warning = %q", warn)
	}
}
