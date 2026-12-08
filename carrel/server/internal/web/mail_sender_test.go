package web_test

import (
	"context"
	"errors"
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

// connectHome connects home's mailbox to a harness that already has
// collections of its own: the letters live on a memory IMAP server, which
// the prober's dial points at for the mail ports.
func connectHome(t *testing.T, h *harness, sess *session.Session) *mailboxtest.Servers {
	t.Helper()
	return connectHomeFolders(t, h, sess, nil)
}

// connectHomeFolders is connectHome on a server that holds folders too.
func connectHomeFolders(t *testing.T, h *harness, sess *session.Session, folders map[string][]imap.MailboxAttr) *mailboxtest.Servers {
	t.Helper()
	h.cfg.MailboxEnabled = true
	ms := mailboxtest.Start(t, "mix@home.example", "secret", folders, false)
	p := h.srv.MailProber()
	dial := p.Dial
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		if port == 993 || port == 143 {
			return (&net.Dialer{}).DialContext(ctx, "tcp", ms.IMAP)
		}
		return dial(ctx, host, port, implicitTLS, pin)
	}
	p.SRV = func(_ context.Context, service, domain string) ([]*net.SRV, error) {
		if domain != "home.example" {
			return nil, errors.New("no such host")
		}
		switch service {
		case "imaps":
			return []*net.SRV{{Target: "mail.home.example.", Port: 993}}, nil
		case "submissions":
			return []*net.SRV{{Target: "mail.home.example.", Port: 465}}, nil
		}
		return nil, errors.New("no such service")
	}
	p.Fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("404 Not Found") }
	if rec := h.do(postForm("/app/settings/mailboxes/new", sess, url.Values{"address": {"mix@home.example"}, "password": {"secret"}})); rec.Code != 303 && rec.Code != 200 {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	return ms
}

// M-8: the sender of a letter is a person of the desk. An address the ticked
// books know opens the card, with the book's mark and name and the person's
// timeline; an address no book knows stands as the header writes it, and
// «Add to address book» opens a new card with that name and address.
func TestTheSenderIsAPersonOfTheBooks(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	day := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	ms.Append(t, "INBOX", "From: Ada Lovelace <ada@example.com>\r\nSubject: От Ады\r\n\r\nТекст.\r\n", day)
	ms.Append(t, "INBOX", "From: Пётр Смирнов <petr@example.org>\r\nSubject: Смета\r\n\r\nТекст.\r\n", day)

	// The books read, so that their people are known.
	combined(t, h, sess, "/app/contacts", contactsPoll)
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	if len(rows.Rows) != 2 {
		t.Fatalf("inbox rows = %+v", rows.Rows)
	}
	// The newest letter first: Пётр, whom no book knows.
	unknown := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	if unknown.Sender.Add == nil || unknown.Sender.Timeline != nil || unknown.Sender.Href != "" {
		t.Fatalf("the sender no book knows = %+v", unknown.Sender)
	}
	if unknown.Sender.Name != "Пётр Смирнов" || unknown.Sender.Email != "petr@example.org" {
		t.Errorf("the sender as the header writes it = %+v", unknown.Sender)
	}
	add := unknown.Sender.Add.Href
	if !strings.Contains(add, "fn=") || !strings.Contains(add, "email=petr%40example.org") {
		t.Fatalf("Add to address book = %q", add)
	}
	// The new card's form comes with both.
	form := decode[view.ContactEditPage](t, h.do(get(add, sess)))
	if fn := formRow(form.Form, "fn"); fn == nil || string(fn.Value) != "Пётр Смирнов" {
		t.Errorf("the form's name = %+v", fn)
	}
	if em := formRow(form.Form, "email.0"); em == nil || string(em.Value) != "petr@example.org" {
		t.Errorf("the form's address = %+v", em)
	}

	// Ada is in the book: her card, the book's mark and name, her timeline.
	known := decode[view.MailLetterPage](t, h.do(get(rows.Rows[1].Href, sess)))
	if known.Sender.Add != nil || known.Sender.Href == "" || known.Sender.Colour == "" ||
		!strings.Contains(string(known.Sender.What), "People") || known.Sender.Name != "Ada Lovelace" || known.Sender.Email != "" {
		t.Fatalf("the sender the books know = %+v", known.Sender)
	}
	if known.Sender.Timeline == nil || !strings.HasSuffix(known.Sender.Timeline.Href, "/timeline") {
		t.Errorf("the timeline = %+v", known.Sender.Timeline)
	}
}
