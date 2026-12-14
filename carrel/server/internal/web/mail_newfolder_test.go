package web_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

// New folder of a mailbox (s-mailbox-1, s-files-23; the owner 08.12.2026): the
// rail's foot opens the sheet, its form makes the folder with CREATE, and the
// folder's page stands after it; a taken name is the sheet again, with what was
// typed and why. Without a mailbox the button stands off with its reason.
func TestNewMailFolder(t *testing.T) {
	app := newMockupApp(t)
	seedMockupWhole(t, app)
	openSections(t, app)
	ownMailboxes(t, app, true)
	mailSection(t, app, imap.CapSet{imap.CapIMAP4rev2: {}})

	inbox := "/app/mail/home/inbox"
	page := decode[view.MailFolderPage](t, app.h.do(get(inbox, app.sess)))
	newFolder := newFolderActionOf(page.Rail.Foot, "mail.folder.new")
	if newFolder == nil || !newFolder.Enabled || newFolder.Href == "" {
		t.Fatalf("rail's foot = %+v, want New folder on", page.Rail.Foot)
	}

	// The sheet: one field — the name — over the section, Create and Cancel.
	sheet := decode[view.FileOpSheet](t, app.h.do(get(newFolder.Href, app.sess)))
	if sheet.Op != view.FileNewFolder || sheet.Title != "New folder" || sheet.Form == nil {
		t.Fatalf("sheet = %+v", sheet)
	}
	if fields := formFields(*sheet.Form); fields.Get("name") != "" {
		t.Fatalf("form fields = %v, want an empty name", fields)
	}
	if newFolderActionOf(sheet.Actions, "mail.folder.new.create") == nil {
		t.Fatalf("actions = %+v", sheet.Actions)
	}

	// Create: the folder is made, its page stands, and the rail shows it.
	form := formFields(*sheet.Form)
	form.Set("name", "Отчёты")
	rec := app.h.do(postForm(sheet.Form.Action, app.sess, form))
	if rec.Code != 303 || !strings.HasSuffix(rec.Header().Get("Location"), "/app/mail/home/"+url.PathEscape("Отчёты")) {
		t.Fatalf("create: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	page = decode[view.MailFolderPage](t, app.h.do(get(inbox+"?refresh=1", app.sess)))
	if !railHasFolder(railBox(page.Rail.Mailboxes, "home"), "Отчёты") {
		t.Fatalf("rail = %+v, want the new folder", page.Rail.Mailboxes)
	}

	// A taken name: the sheet again, with what was typed and why.
	rec = app.h.do(postForm(sheet.Form.Action, app.sess, form))
	if rec.Code != 200 {
		t.Fatalf("taken: %d, want the sheet", rec.Code)
	}
	again := decode[view.FileOpSheet](t, rec)
	if again.Failure == nil {
		t.Fatal("taken name: no failure on the sheet")
	}
	if got := formFields(*again.Form).Get("name"); got != "Отчёты" {
		t.Errorf("typed = %q, want the name kept", got)
	}
}

// Without a mailbox New folder is not drawn: there is no mailbox to make a
// folder in, and the empty instance draws no button of a section (states-1).
// The frame s-mailbox-2 still draws it — Typecase's task 326, held in
// frameTodo until the pin takes it.
func TestNewMailFolderWithoutMailbox(t *testing.T) {
	app := newMockupApp(t)
	seedMockupWhole(t, app)
	openSections(t, app)
	ownMailboxes(t, app, true)

	page := decode[view.MailFolderPage](t, app.h.do(get("/app/mail", app.sess)))
	if a := newFolderActionOf(page.Rail.Foot, "mail.folder.new"); a != nil {
		t.Fatalf("New folder without a mailbox = %+v, want none", page.Rail.Foot)
	}
	if c := newFolderActionOf(page.Rail.Foot, "mailbox.connect"); c == nil {
		t.Fatalf("Connect a mailbox is not in the foot: %+v", page.Rail.Foot)
	}
}

// actionOf is the action of the id among a run, or nil.
func newFolderActionOf(actions []view.Action, id string) *view.Action {
	for i := range actions {
		if actions[i].ID == id {
			return &actions[i]
		}
	}
	return nil
}

// railHasFolder says whether the rail's box draws a folder of that label.
func railHasFolder(b view.MailRailBox, label string) bool {
	for _, f := range b.Folders {
		if string(f.Label) == label {
			return true
		}
	}
	return false
}
