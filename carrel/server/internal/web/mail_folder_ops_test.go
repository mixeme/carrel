package web_test

import (
	"archive/zip"
	"bytes"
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

// foldersHome is home's mailbox with its roles chosen, the folders «Стройка»
// (two letters), «Рассылки» (none) and «Архив» (none — the archive by its
// name, a system folder), and one letter in the Inbox.
func foldersHome(t *testing.T) (*harness, *session.Session, *mailboxtest.Servers) {
	t.Helper()
	ms := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Рассылки": nil, "Архив": nil,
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
	ms.Append(t, "Стройка", "From: ann@example.org\r\nSubject: Первое\r\n\r\nРаз.\r\n", day)
	ms.Append(t, "Стройка", "From: bob@example.org\r\nSubject: Второе\r\n\r\nДва.\r\n", day.Add(time.Hour))
	ms.Append(t, "INBOX", "From: carol@example.org\r\nSubject: Входящее\r\n\r\nТекст.\r\n", day)
	return h, alice, ms
}

// folderPage is the page of a folder of home's mailbox.
func folderPage(t *testing.T, h *harness, alice *session.Session, name string) view.MailFolderPage {
	t.Helper()
	rec := h.do(get("/app/mail/home/"+url.PathEscape(name), alice))
	if rec.Code != 200 {
		t.Fatalf("the page of %q: %d %s", name, rec.Code, rec.Body)
	}
	return decode[view.MailFolderPage](t, rec)
}

// menuItemOf is the item of the folder's menu by its id, nil when it is not
// there.
func menuItemOf(menu []view.MenuItem, id string) *view.MenuItem {
	for i := range menu {
		if menu[i].ID == id {
			return &menu[i]
		}
	}
	return nil
}

// The «⋯» of a folder's head (s-mailbox-40): New folder inside it, Download
// as .zip, Rename folder, Move, Copy, Delete folder last — and none of Add
// to album, whose product is not there. A system folder (s-mailbox-43) has
// Rename, Move and Delete off with the reason.
func TestMailFolderMenu(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	var ids []string
	for _, it := range page.Menu {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, " ") != "mail.folder.new.in mail.folder.download mail.folder.rename mail.folder.move mail.folder.copy mail.folder.delete" {
		t.Fatalf("the menu = %v", ids)
	}
	for _, id := range ids {
		if it := menuItemOf(page.Menu, id); it == nil || !it.Enabled || it.Href == "" {
			t.Errorf("the item %s = %+v, want on with an address", id, it)
		}
	}
	if del := menuItemOf(page.Menu, "mail.folder.delete"); !del.Separator || !del.Danger {
		t.Errorf("Delete folder = %+v, want last, after a rule, in the danger's colour", del)
	}
	inbox := folderPage(t, h, alice, "inbox")
	for _, id := range []string{"mail.folder.rename", "mail.folder.move", "mail.folder.delete"} {
		if it := menuItemOf(inbox.Menu, id); it == nil || it.Enabled || it.Reason != "Inbox is a system folder." {
			t.Errorf("the Inbox's %s = %+v, want off with the reason", id, it)
		}
	}
	for _, id := range []string{"mail.folder.new.in", "mail.folder.download", "mail.folder.copy"} {
		if it := menuItemOf(inbox.Menu, id); it == nil || !it.Enabled {
			t.Errorf("the Inbox's %s = %+v, want on", id, it)
		}
	}
}

// s-mailbox-41: the sheet of a folder's rename names the folder it has and
// says the letters stay; the form renames it and the folder's page stands
// under the new name. A taken name, and a name that holds the separator,
// are the sheet again with what was typed and why. A system folder is not
// renamed.
func TestMailFolderRename(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.FileOpSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.rename").Href, alice)))
	if sheet.Op != view.FileRename || sheet.Title != "Rename folder" || sheet.Subject != "home" ||
		saidRuns(sheet.Warning) != "Letters stay in it: only the name changes." {
		t.Fatalf("the sheet = %+v", sheet)
	}
	form := formFields(*sheet.Form)
	if form.Get("name") != "Стройка" {
		t.Fatalf("the field = %q, want the name it has", form.Get("name"))
	}
	form.Set("name", "Ремонт")
	rec := h.do(postForm(sheet.Form.Action, alice, form))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/"+url.PathEscape("Ремонт") {
		t.Fatalf("rename: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	after := folderPage(t, h, alice, "Ремонт")
	if len(after.Rows) != 2 {
		t.Errorf("letters after the rename = %d, want 2", len(after.Rows))
	}
	if !railHasFolder(railBox(after.Rail.Mailboxes, "home"), "Ремонт") || railHasFolder(railBox(after.Rail.Mailboxes, "home"), "Стройка") {
		t.Errorf("the rail = %+v", after.Rail.Mailboxes)
	}
	// A taken name: the sheet again, with what was typed and why.
	again := decode[view.FileOpSheet](t, h.do(get(menuItemOf(after.Menu, "mail.folder.rename").Href, alice)))
	taken := formFields(*again.Form)
	taken.Set("name", "Архив")
	rec = h.do(postForm(again.Form.Action, alice, taken))
	if rec.Code != 200 {
		t.Fatalf("a taken name: %d, want the sheet", rec.Code)
	}
	refused := decode[view.FileOpSheet](t, rec)
	if refused.Failure == nil || formFields(*refused.Form).Get("name") != "Архив" {
		t.Errorf("a taken name: %+v, typed %q", refused.Failure, formFields(*refused.Form).Get("name"))
	}
	// A name that holds the separator is not a folder's own name.
	taken.Set("name", "Этап/1")
	rec = h.do(postForm(again.Form.Action, alice, taken))
	bad := decode[view.FileOpSheet](t, rec)
	if rec.Code != 200 || bad.Failure == nil || !strings.Contains(string(bad.Failure.Body), "cannot hold") {
		t.Errorf("a name with a separator: %d %+v", rec.Code, bad.Failure)
	}
	// The Inbox is not renamed: no sheet, and nothing done.
	if rec := h.do(get("/app/mail/rename?mailbox=home&folder=inbox", alice)); rec.Code != 404 {
		t.Errorf("the Inbox's sheet: %d, want 404", rec.Code)
	}
	if rec := h.do(postForm("/app/mail/rename?mailbox=home&folder=inbox", alice, url.Values{"name": {"Почта"}})); rec.Code != 404 {
		t.Errorf("the Inbox renamed: %d, want 404", rec.Code)
	}
}

// s-mailbox-42: the sheet of a folder's deletion names the folder and the
// letters that go with it; its button deletes both, and the Inbox answers
// saying so. An empty folder is named without that line. A system folder is
// not deleted.
func TestMailFolderDelete(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.MailDeleteSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.delete").Href, alice)))
	if sheet.Title != "Delete folder" || sheet.Subject != "home / Стройка" ||
		saidRuns(sheet.Warning) != "2 letters go with it. Carrel keeps no copy: this cannot be undone." || sheet.Download != nil {
		t.Fatalf("the sheet = %+v", sheet)
	}
	empty := decode[view.MailDeleteSheet](t, h.do(get(menuItemOf(folderPage(t, h, alice, "Рассылки").Menu, "mail.folder.delete").Href, alice)))
	if saidRuns(empty.Warning) != "Carrel keeps no copy: this cannot be undone." {
		t.Errorf("an empty folder's sheet = %q", saidRuns(empty.Warning))
	}
	rec := h.do(postForm(sheet.Form.Action, alice, formFields(sheet.Form)))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/inbox" {
		t.Fatalf("delete: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Folder “Стройка” deleted.") {
		t.Errorf("the Inbox does not say it: %q", said)
	}
	after := folderPage(t, h, alice, "inbox")
	if railHasFolder(railBox(after.Rail.Mailboxes, "home"), "Стройка") {
		t.Errorf("the rail still has the folder: %+v", after.Rail.Mailboxes)
	}
	if len(after.Rows) != 1 {
		t.Errorf("the Inbox holds %d letters, want 1", len(after.Rows))
	}
	if rec := h.do(get("/app/mail/delete?mailbox=home&folder=inbox", alice)); rec.Code != 404 {
		t.Errorf("the Inbox's sheet: %d, want 404", rec.Code)
	}
	if rec := h.do(postForm("/app/mail/delete?mailbox=home&folder=inbox", alice, url.Values{})); rec.Code != 404 {
		t.Errorf("the Inbox deleted: %d, want 404", rec.Code)
	}
}

// s-mailbox-42: a folder with folders inside it is not deleted, and nothing
// in it is touched: the folder's page says so, and both folders are there.
// The server is not asked to delete it — one that would not refuse (SoGo,
// 26.12.2026) would take the folder and leave the one inside with a parent
// that is gone.
func TestMailFolderWithFoldersInsideIsNotDeleted(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.FileOpSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.new.in").Href, alice)))
	form := formFields(*sheet.Form)
	form.Set("name", "Этап 1")
	if rec := h.do(postForm(sheet.Form.Action, alice, form)); rec.Code != 303 {
		t.Fatalf("new folder: %d %s", rec.Code, rec.Body)
	}

	page = folderPage(t, h, alice, "Стройка")
	del := decode[view.MailDeleteSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.delete").Href, alice)))
	rec := h.do(postForm(del.Form.Action, alice, formFields(del.Form)))
	if rec.Code != 200 {
		t.Fatalf("delete: %d %q, want the folder's page with the refusal", rec.Code, rec.Header().Get("Location"))
	}
	refused := decode[view.MailFolderPage](t, rec)
	said := false
	for _, n := range refused.Notices {
		if strings.Contains(string(n.Title), "not deleted") && strings.Contains(string(n.Body), "folders inside it") {
			said = true
		}
	}
	if !said {
		t.Errorf("the page does not say the folder was not deleted: %+v", refused.Notices)
	}
	after := folderPage(t, h, alice, "Стройка")
	if !railHasFolder(railBox(after.Rail.Mailboxes, "home"), "Стройка") || !railHasFolder(railBox(after.Rail.Mailboxes, "home"), "Стройка/Этап 1") {
		t.Errorf("the rail = %+v, want both folders", after.Rail.Mailboxes)
	}
	if len(after.Rows) != 2 {
		t.Errorf("letters of the folder = %d, want 2", len(after.Rows))
	}
}

// s-mailbox-40: New folder of the menu makes a folder inside this one, and
// Download as .zip gives the letters of the folder whole, newest first.
func TestMailFolderInsideAndZip(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.FileOpSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.new.in").Href, alice)))
	if sheet.Op != view.FileNewFolder || sheet.Subject != "in home / Стройка" {
		t.Fatalf("the sheet = %+v", sheet)
	}
	form := formFields(*sheet.Form)
	form.Set("name", "Этап 1")
	rec := h.do(postForm(sheet.Form.Action, alice, form))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/"+url.PathEscape("Стройка/Этап 1") {
		t.Fatalf("create: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	inside := folderPage(t, h, alice, "Стройка/Этап 1")
	if inside.Title != "Стройка/Этап 1" {
		t.Errorf("the folder inside = %q", inside.Title)
	}
	again := folderPage(t, h, alice, "Стройка")
	if !railHasFolder(railBox(again.Rail.Mailboxes, "home"), "Стройка/Этап 1") {
		t.Errorf("the rail = %+v, want the folder inside", again.Rail.Mailboxes)
	}
	all := h.do(get(menuItemOf(page.Menu, "mail.folder.download").Href, alice))
	if all.Code != 200 || all.Header().Get("Content-Type") != "application/zip" || !strings.Contains(all.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("the zip: %d %v", all.Code, all.Header())
	}
	zr, err := zip.NewReader(bytes.NewReader(all.Body.Bytes()), int64(all.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, " ") != "Второе.eml Первое.eml" {
		t.Errorf("the zip holds %v", names)
	}
}
