package web_test

import (
	"archive/zip"
	"bytes"
	"io"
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

// deleteHome is home's mailbox with its Sent, Drafts, Trash and Junk roles
// chosen, and one letter in each of the Inbox and the Trash.
func deleteHome(t *testing.T) (*harness, *session.Session, *mailboxtest.Servers, string) {
	t.Helper()
	ms := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Sent": {imap.MailboxAttrSent}, "Drafts": {imap.MailboxAttrDrafts}, "Trash": {imap.MailboxAttrTrash}, "Junk": {imap.MailboxAttrJunk},
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	h, alice := homeConnected(t, ms)
	h.relayed()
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
				b.Mailboxes[i].Folders = sealed.MailFolders{Sent: "Sent", Drafts: "Drafts", Trash: "Trash", Junk: "Junk"}
			}
		}
	})
	day := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Входящее\r\n\r\nТекст.\r\n", day)
	ms.Append(t, "Trash", "From: bob@example.org\r\nSubject: Первое\r\n\r\nРаз.\r\n", day)
	ms.Append(t, "Trash", "From: carol@example.org\r\nSubject: Второе\r\n\r\nДва.\r\n", day)
	return h, alice, ms, id
}

// folderAction is the bar's button by its id, nil when it is not there.
func folderAction(page view.MailFolderPage, id string) *view.Action {
	for i, a := range page.Actions {
		if a.ID == id {
			return &page.Actions[i]
		}
	}
	return nil
}

// M-5, s-mailbox-30: in Trash letters go for good. The bar's «Delete
// forever» opens the sheet that names the price and offers to take the
// letters along as .eml; its button deletes them and the folder says so.
func TestLettersOfTrashAreDeletedForGood(t *testing.T) {
	h, alice, _, _ := deleteHome(t)
	page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/Trash", alice)))
	if len(page.Rows) != 2 {
		t.Fatalf("Trash rows = %+v", page.Rows)
	}
	del := folderAction(page, "mail.delete")
	if del == nil || del.Label != "Delete forever" || !strings.Contains(del.Href, "op=delete") {
		t.Fatalf("the bar's button = %+v", del)
	}
	uids := make([]string, 0, len(page.Rows))
	for _, r := range page.Rows {
		uids = append(uids, strings.TrimPrefix(r.Href, "/app/mail/home/Trash/"))
	}
	// The button of the bar sends the letters chosen to the sheet.
	rec := h.do(postForm("/app/mail/home/Trash?op=delete", alice, url.Values{"letter": uids}))
	if rec.Code != 303 || !strings.Contains(rec.Header().Get("Location"), "/app/mail/delete?") {
		t.Fatalf("delete: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	sheet := decode[view.MailDeleteSheet](t, h.do(get(rec.Header().Get("Location"), alice)))
	if sheet.Title != "Delete forever" || sheet.Subject != "home · Trash · 2 letters" ||
		saidRuns(sheet.Warning) != "Carrel keeps no copy: this cannot be undone." {
		t.Fatalf("the sheet = %+v", sheet)
	}
	if sheet.Download == nil || sheet.Download.Label != "Download" || !strings.Contains(sheet.Download.Href, "/app/mail/eml?") ||
		sheet.DownloadNote != "2 files, straight to you" {
		t.Fatalf("the copy to take along = %+v %q", sheet.Download, sheet.DownloadNote)
	}
	// The copy: the two letters whole, in a zip of .eml named by their topics.
	eml := h.do(get(sheet.Download.Href, alice))
	if eml.Code != 200 || !strings.Contains(eml.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("the .eml: %d %s", eml.Code, eml.Header().Get("Content-Disposition"))
	}
	zr, err := zip.NewReader(bytes.NewReader(eml.Body.Bytes()), int64(eml.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		body, _ := f.Open()
		raw, _ := io.ReadAll(body)
		body.Close()
		if !strings.Contains(string(raw), "Subject:") {
			t.Errorf("%s is not a letter: %q", f.Name, raw)
		}
	}
	// Newest first, as the folder lists them.
	if strings.Join(names, " ") != "Второе.eml Первое.eml" {
		t.Errorf("the zip holds %v", names)
	}
	// The press: gone for good, and the folder says so.
	if rec := h.do(postForm(sheet.Form.Action, alice, url.Values{"letter": uids})); rec.Code != 303 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Deleted 2 letters for good.") {
		t.Errorf("the folder does not say it: %q", said)
	}
	after := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/Trash", alice)))
	if len(after.Rows) != 0 {
		t.Errorf("Trash still holds %+v", after.Rows)
	}
	// The letter of the Inbox is where it was.
	if inbox := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice))); len(inbox.Rows) != 1 {
		t.Errorf("the Inbox = %+v", inbox.Rows)
	}
}

// M-5, s-mailbox-31: where the mailbox has no Trash, the same «Trash» button
// deletes — and the sheet says in plain words that the letter goes at once.
func TestWithoutTrashTheButtonDeletes(t *testing.T) {
	h, alice, ms, id := deleteHome(t)
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Folders.Trash = ""
			}
		}
	})
	page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	trash := folderAction(page, "mail.trash")
	if trash == nil || trash.Label != "Trash" || !strings.Contains(trash.Href, "op=delete") {
		t.Fatalf("the bar's button = %+v", trash)
	}
	uid := strings.TrimPrefix(page.Rows[0].Href, "/app/mail/home/inbox/")
	rec := h.do(postForm("/app/mail/home/inbox?op=delete", alice, url.Values{"letter": {uid}}))
	sheet := decode[view.MailDeleteSheet](t, h.do(get(rec.Header().Get("Location"), alice)))
	if sheet.Title != "Delete" || sheet.Subject != "home · Inbox · 1 letter" || sheet.Download != nil ||
		!strings.Contains(saidRuns(sheet.Warning), "home has no Trash folder:") ||
		!strings.Contains(saidRuns(sheet.Warning), "the letter is deleted at once and cannot be restored") {
		t.Fatalf("the sheet = %+v", sheet)
	}
	if rec := h.do(postForm(sheet.Form.Action, alice, url.Values{"letter": {uid}})); rec.Code != 303 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if after := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice))); len(after.Rows) != 0 {
		t.Errorf("the Inbox still holds %+v", after.Rows)
	}
	// A letter's own button says the same: its «Trash» is the deletion.
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Ещё\r\n\r\nТекст.\r\n", time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC))
	page = decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	letter := decode[view.MailLetterPage](t, h.do(get(page.Rows[0].Href, alice)))
	if letter.Trash == nil || letter.Trash.Label != "Delete" || !strings.Contains(letter.Trash.Href, "op=delete") {
		t.Errorf("the letter's button = %+v", letter.Trash)
	}
}
