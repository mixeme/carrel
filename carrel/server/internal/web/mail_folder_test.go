package web_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

func mailNavCount(nav []view.NavRow, id string) *int {
	for _, n := range nav {
		if n.ID == id {
			return n.Count
		}
	}
	return nil
}

func railBox(boxes []view.MailRailBox, label string) view.MailRailBox {
	for _, b := range boxes {
		if string(b.Label) == label {
			return b
		}
	}
	return view.MailRailBox{}
}

func railUnread(b view.MailRailBox, label string) int {
	for _, f := range b.Folders {
		if string(f.Label) == label && f.Unread != nil {
			return *f.Unread
		}
	}
	return 0
}

// The section Mail does what its frames promise (s-mailbox-1…5): off on the
// instance it is not there; a row's flag and the bar's buttons act on the
// server and the rail counts again; a mailbox that did not answer stays
// failed until Retry; the section's count follows the person to the other
// sections without asking any mailbox there (M-4).
func TestTheMailSectionActs(t *testing.T) {
	app := newMockupApp(t)
	seedMockupWhole(t, app)
	openSections(t, app)
	ownMailboxes(t, app, true)
	_, answer := mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})

	inbox := "/app/mail/home/inbox"
	page := decode[view.MailFolderPage](t, app.h.do(get(inbox, app.sess)))
	if n := mailNavCount(page.Rail.Nav, "nav.mail"); n == nil || *n != 12 {
		t.Fatalf("Mail counts %v", n)
	}
	office := railBox(page.Rail.Mailboxes, "office")
	if office.Failed != "no reply · 8 s" || office.Retry == nil || office.Retry.Href != "?retry=office" {
		t.Errorf("office = %+v", office)
	}

	// The row's flag: Анна's letter is important, Пётр's becomes so.
	petr := page.Rows[1]
	if rec := app.h.do(postForm(petr.Flag.Href, app.sess, url.Values{})); rec.Code != 303 {
		t.Fatalf("flag: %d", rec.Code)
	}
	// Two read by the bar: the rail and the section count ten.
	form := url.Values{"letter": {page.Rows[0].UID, page.Rows[1].UID}}
	if rec := app.h.do(postForm(inbox+"?op=read", app.sess, form)); rec.Code != 303 {
		t.Fatalf("read: %d", rec.Code)
	}
	page = decode[view.MailFolderPage](t, app.h.do(get(inbox, app.sess)))
	if !page.Rows[1].Important || page.Rows[0].Unread || page.Rows[1].Unread {
		t.Errorf("rows after = %+v %+v", page.Rows[0], page.Rows[1])
	}
	if n := mailNavCount(page.Rail.Nav, "nav.mail"); n == nil || *n != 10 || railUnread(railBox(page.Rail.Mailboxes, "home"), "Inbox") != 10 {
		t.Errorf("Mail counts %v after reading two", n)
	}
	// Archived: gone from Inbox, in Архив.
	if rec := app.h.do(postForm(inbox+"?op=archive", app.sess, url.Values{"letter": {page.Rows[0].UID}})); rec.Code != 303 {
		t.Fatalf("archive: %d", rec.Code)
	}
	page = decode[view.MailFolderPage](t, app.h.do(get(inbox, app.sess)))
	if !strings.Contains(string(page.Subtitle[len(page.Subtitle)-1].Text), "1 283 letters") {
		t.Errorf("subtitle = %v", page.Subtitle)
	}
	archive := decode[view.MailFolderPage](t, app.h.do(get("/app/mail/home/"+url.PathEscape("Архив"), app.sess)))
	if archive.Title != "Archive" || len(archive.Rows) != 1 || archive.Rows[0].From != "Анна Ковалёва" {
		t.Errorf("archive = %s %d rows", archive.Title, len(archive.Rows))
	}
	// The open folder's own button is not on its bar.
	for _, a := range archive.Actions {
		if a.ID == "mail.archive" {
			t.Error("Archive on the archive's bar")
		}
	}

	// office answers now: the rail keeps its failure until Retry.
	answer()
	page = decode[view.MailFolderPage](t, app.h.do(get(inbox, app.sess)))
	if railBox(page.Rail.Mailboxes, "office").Failed == "" {
		t.Error("office answered before Retry")
	}
	page = decode[view.MailFolderPage](t, app.h.do(get(inbox+"?retry=office", app.sess)))
	if b := railBox(page.Rail.Mailboxes, "office"); b.Failed != "" || len(b.Folders) == 0 {
		t.Errorf("office after Retry = %+v", b)
	}

	// The section's count on another section, no mailbox asked there.
	contacts := decode[view.ContactsListPage](t, app.h.do(get("/app/contacts", app.sess)))
	if n := mailNavCount(contacts.Rail.Nav, "nav.mail"); n == nil || *n != 10 {
		t.Errorf("Mail on Contacts counts %v", n)
	}

	// Off on the instance: no section, no address of it.
	ownMailboxes(t, app, false)
	for _, path := range []string{"/app/mail", inbox} {
		if rec := app.h.do(get(path, app.sess)); rec.Code != 404 {
			t.Errorf("%s with mail off: %d", path, rec.Code)
		}
	}
	contacts = decode[view.ContactsListPage](t, app.h.do(get("/app/contacts", app.sess)))
	for _, n := range contacts.Rail.Nav {
		if n.ID == "nav.mail" {
			t.Error("Mail in the rail with mail off")
		}
	}
}
