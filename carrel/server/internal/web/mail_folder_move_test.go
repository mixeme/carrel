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

// treeRow is the row of a sheet's tree by its ID; nil — it is not there.
func treeRow(tree view.MailFolderTree, id string) *view.MailFolderTreeRow {
	for i := range tree.Rows {
		if tree.Rows[i].ID == id {
			return &tree.Rows[i]
		}
	}
	return nil
}

// treeIDs are the IDs of a sheet's rows in order.
func treeIDs(tree view.MailFolderTree) []string {
	var out []string
	for _, r := range tree.Rows {
		out = append(out, r.ID)
	}
	return out
}

// inside makes a folder inside another of home's mailbox, with a letter in it.
func inside(t *testing.T, h *harness, alice *session.Session, ms *mailboxtest.Servers, parent, name string) {
	t.Helper()
	rec := h.do(postForm("/app/mail/newfolder?"+url.Values{"mailbox": {"home"}, "folder": {parent}}.Encode(), alice, url.Values{"name": {name}}))
	if rec.Code != 303 {
		t.Fatalf("a folder inside %q: %d %s", parent, rec.Code, rec.Body)
	}
	ms.Append(t, parent+"/"+name, "From: petr@example.org\r\nSubject: "+name+"\r\n\r\nТекст.\r\n", time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC))
}

// officeConnected adds office's mailbox over the server ms to the session
// homeConnected answers: its own host, its own memory IMAP server.
func officeConnected(t *testing.T, h *harness, alice *session.Session, ms *mailboxtest.Servers) {
	t.Helper()
	p := h.srv.MailProber()
	dial, srv := p.Dial, p.SRV
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		if strings.HasSuffix(host, "office.example") && (port == 993 || port == 143) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", ms.IMAP)
		}
		return dial(ctx, host, port, implicitTLS, pin)
	}
	p.SRV = func(ctx context.Context, service, domain string) ([]*net.SRV, error) {
		if domain == "office.example" {
			switch service {
			case "imaps":
				return []*net.SRV{{Target: "mail.office.example.", Port: 993}}, nil
			case "submissions":
				return []*net.SRV{{Target: "mail.office.example.", Port: 465}}, nil
			}
		}
		return srv(ctx, service, domain)
	}
	rec := h.do(postForm("/app/settings/mailboxes/new", alice, url.Values{"address": {"m.yenuchenko@office.example"}, "label": {"office"}, "password": {"secret"}}))
	if rec.Code != 303 && rec.Code != 200 {
		t.Fatalf("connect office: %d %s", rec.Code, rec.Body)
	}
}

// s-mailbox-44, -45: the sheet of a folder's move and of its copy — the tree
// of mailboxes and their folders, the folder itself off with «this folder»,
// what goes with it, and the buttons. A system folder is not moved; a copy
// of it is.
func TestMailFolderMoveAndCopySheets(t *testing.T) {
	h, alice, _ := foldersHome(t)
	page := folderPage(t, h, alice, "Стройка")
	var ids []string
	for _, it := range page.Menu {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, " ") != "mail.folder.new.in mail.folder.download mail.folder.rename mail.folder.move mail.folder.copy mail.folder.delete" {
		t.Fatalf("the menu = %v", ids)
	}
	moveHref := menuItemOf(page.Menu, "mail.folder.move").Href
	sheet := decode[view.MailFolderMoveSheet](t, h.do(get(moveHref+"&to="+url.QueryEscape("home/Рассылки"), alice)))
	if sheet.Title != "Move folder" || sheet.Icon != "i-move" || sheet.ID != "mail-move-sheet" ||
		sheet.Subject != "from home / Стройка" || sheet.Rubric != "Where to put it" {
		t.Errorf("the sheet = %+v", sheet)
	}
	if sheet.Note != "Letters and folders inside go with it. Into another mailbox they arrive there before they leave this one." {
		t.Errorf("the note = %q", sheet.Note)
	}
	if got := strings.Join(treeIDs(sheet.Tree), " "); got != "home home/inbox home/Drafts home/Sent home/Архив home/Junk home/Trash home/Рассылки home/Стройка" {
		t.Errorf("the tree = %s", got)
	}
	if sheet.Tree.Field != "to" || sheet.Tree.Chosen != "home/Рассылки" {
		t.Errorf("the tree's field = %q, chosen = %q", sheet.Tree.Field, sheet.Tree.Chosen)
	}
	if top := treeRow(sheet.Tree, "home"); top == nil || top.Icon != "i-mail" || top.Note != "top level" || top.Depth != 0 || top.Href != moveHref+"&to=home" {
		t.Errorf("the mailbox's row = %+v", top)
	}
	if inbox := treeRow(sheet.Tree, "home/inbox"); inbox == nil || inbox.Label != "Inbox" || inbox.Icon != "i-inbox" || inbox.Depth != 1 || inbox.Off {
		t.Errorf("the Inbox's row = %+v", inbox)
	}
	if own := treeRow(sheet.Tree, "home/Стройка"); own == nil || !own.Off || own.Badge != "this folder" || own.Href != "" {
		t.Errorf("the folder's own row = %+v", own)
	}
	if sheet.Form.Action != moveHref || sheet.Form.Method != "POST" {
		t.Errorf("the form = %+v", sheet.Form)
	}
	var acts []string
	for _, a := range sheet.Actions {
		acts = append(acts, a.ID)
	}
	if strings.Join(acts, " ") != "mail.folder.move.confirm mail.folder.open mail.folder.move.cancel" {
		t.Errorf("the sheet's actions = %v", acts)
	}
	if c := sheet.Actions[0]; !c.Enabled || !c.Primary || !c.Submits || c.Label != "Move" {
		t.Errorf("Move = %+v", c)
	}
	if c := sheet.Actions[2]; c.Href != "/app/mail/home/"+url.PathEscape("Стройка") || c.Method != "GET" {
		t.Errorf("Cancel = %+v", c)
	}
	// Nothing chosen: the button stands off and says why.
	none := decode[view.MailFolderMoveSheet](t, h.do(get(moveHref, alice)))
	if none.Tree.Chosen != "" || none.Actions[0].Enabled || none.Actions[0].Reason != "Choose where to put the folder." {
		t.Errorf("the sheet with nothing chosen = %+v", none.Actions[0])
	}
	// The copy: the same sheet with its own words.
	copyHref := menuItemOf(page.Menu, "mail.folder.copy").Href
	copySheet := decode[view.MailFolderMoveSheet](t, h.do(get(copyHref, alice)))
	if copySheet.Title != "Copy folder" || copySheet.Icon != "i-dup" || copySheet.ID != "mail-copy-sheet" ||
		copySheet.Note != "Letters and folders inside are copied with it." || copySheet.Actions[0].Label != "Copy" {
		t.Errorf("the copy's sheet = %+v", copySheet)
	}
	// The Inbox: not moved, copied.
	inbox := folderPage(t, h, alice, "inbox")
	for _, id := range []string{"mail.folder.rename", "mail.folder.move", "mail.folder.delete"} {
		if it := menuItemOf(inbox.Menu, id); it == nil || it.Enabled || it.Reason != "Inbox is a system folder." {
			t.Errorf("the Inbox's %s = %+v, want off with the reason", id, it)
		}
	}
	if it := menuItemOf(inbox.Menu, "mail.folder.copy"); it == nil || !it.Enabled {
		t.Errorf("the Inbox's Copy = %+v, want on", it)
	}
	if rec := h.do(get("/app/mail/move?mailbox=home&folder=inbox", alice)); rec.Code != 404 {
		t.Errorf("the Inbox's sheet of a move: %d, want 404", rec.Code)
	}
	if rec := h.do(get("/app/mail/copy?mailbox=home&folder=inbox", alice)); rec.Code != 200 {
		t.Errorf("the Inbox's sheet of a copy: %d, want 200", rec.Code)
	}
}

// s-mailbox-44: the folder moved into another folder of its mailbox takes
// its letters and the folder inside it; the page of its new place answers.
// Into the place it is in already it does not go twice, and into itself it
// cannot go.
func TestMailFolderMove(t *testing.T) {
	h, alice, ms := foldersHome(t)
	inside(t, h, alice, ms, "Стройка", "Этап 1")
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.MailFolderMoveSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.move").Href, alice)))
	rec := h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки"}}))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/"+url.PathEscape("Рассылки/Стройка") {
		t.Fatalf("move: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Folder “Стройка” moved to home / Рассылки.") {
		t.Errorf("the page does not say it: %q", said)
	}
	if rows := folderPage(t, h, alice, "Рассылки/Стройка").Rows; len(rows) != 2 {
		t.Errorf("letters after the move = %d, want 2", len(rows))
	}
	if rows := folderPage(t, h, alice, "Рассылки/Стройка/Этап 1").Rows; len(rows) != 1 {
		t.Errorf("letters of the folder inside = %d, want 1", len(rows))
	}
	rail := railBox(folderPage(t, h, alice, "Рассылки/Стройка").Rail.Mailboxes, "home")
	if !railHasFolder(rail, "Рассылки/Стройка") || railHasFolder(rail, "Стройка") {
		t.Errorf("the rail = %+v", rail.Folders)
	}
	// The place it is in already.
	sheet = decode[view.MailFolderMoveSheet](t, h.do(get(menuItemOf(folderPage(t, h, alice, "Рассылки/Стройка").Menu, "mail.folder.move").Href, alice)))
	rec = h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки"}}))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/"+url.PathEscape("Рассылки/Стройка") {
		t.Fatalf("move to where it is: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "is already there") {
		t.Errorf("the page does not say it: %q", said)
	}
	// Into itself: the sheet again, and nothing done.
	rec = h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки/Стройка"}}))
	refused := decode[view.MailFolderMoveSheet](t, rec)
	if rec.Code != 200 || refused.Failure == nil || !strings.Contains(string(refused.Failure.Body), "into itself") {
		t.Fatalf("move into itself: %d %+v", rec.Code, refused.Failure)
	}
	if rows := folderPage(t, h, alice, "Рассылки/Стройка").Rows; len(rows) != 2 {
		t.Errorf("letters after the refusal = %d, want 2", len(rows))
	}
	// A system folder is not moved.
	if rec := h.do(postForm("/app/mail/move?mailbox=home&folder=inbox", alice, url.Values{"to": {"home/Рассылки"}})); rec.Code != 404 {
		t.Errorf("the Inbox moved: %d, want 404", rec.Code)
	}
}

// s-mailbox-45: the folder copied into another folder of its mailbox — the
// copy with the folder inside it, the first one as it was. A name taken
// there is the server's refusal, and the sheet says so.
func TestMailFolderCopy(t *testing.T) {
	h, alice, ms := foldersHome(t)
	inside(t, h, alice, ms, "Стройка", "Этап 1")
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.MailFolderMoveSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.copy").Href, alice)))
	rec := h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки"}}))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/home/"+url.PathEscape("Рассылки/Стройка") {
		t.Fatalf("copy: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Folder “Стройка” copied to home / Рассылки.") {
		t.Errorf("the page does not say it: %q", said)
	}
	for _, f := range []struct {
		name string
		want int
	}{
		{"Рассылки/Стройка", 2}, {"Рассылки/Стройка/Этап 1", 1}, {"Стройка", 2}, {"Стройка/Этап 1", 1},
	} {
		if rows := folderPage(t, h, alice, f.name).Rows; len(rows) != f.want {
			t.Errorf("letters of %q = %d, want %d", f.name, len(rows), f.want)
		}
	}
	// A name taken there: the sheet again with why.
	again := h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки"}}))
	refused := decode[view.MailFolderMoveSheet](t, again)
	if again.Code != 200 || refused.Failure == nil || !strings.Contains(string(refused.Failure.Body), "refused") {
		t.Fatalf("a copy onto a taken name: %d %+v", again.Code, refused.Failure)
	}
}

// «Open the folder» of the sheet on a page without a script: the sheet again
// with the folder chosen and the folders inside it shown, nothing done.
func TestMailFolderSheetOpensTheChosenFolder(t *testing.T) {
	h, alice, ms := foldersHome(t)
	inside(t, h, alice, ms, "Рассылки", "Август")
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.MailFolderMoveSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.move").Href, alice)))
	if treeRow(sheet.Tree, "home/Рассылки/Август") != nil {
		t.Error("the folder inside is shown before it is opened")
	}
	opened := decode[view.MailFolderMoveSheet](t, h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"home/Рассылки"}, "open": {"1"}})))
	if row := treeRow(opened.Tree, "home/Рассылки/Август"); row == nil || row.Depth != 2 || row.Off || row.Label != "Август" {
		t.Fatalf("the folder inside = %+v", row)
	}
	if opened.Tree.Chosen != "home/Рассылки" {
		t.Errorf("chosen = %q", opened.Tree.Chosen)
	}
	if rows := folderPage(t, h, alice, "Стройка").Rows; len(rows) != 2 {
		t.Errorf("«Open the folder» moved something: %d letters", len(rows))
	}
}

// s-mailbox-44 into another mailbox: the letters and the folder inside arrive
// there first, and only then leave home.
func TestMailFolderMoveIntoAnotherMailbox(t *testing.T) {
	h, alice, ms := foldersHome(t)
	inside(t, h, alice, ms, "Стройка", "Этап 1")
	office := mailboxtest.StartCaps(t, "m.yenuchenko@office.example", "secret", map[string][]imap.MailboxAttr{"Архив": nil}, imap.CapSet{imap.CapIMAP4rev2: {}})
	officeConnected(t, h, alice, office)
	page := folderPage(t, h, alice, "Стройка")
	sheet := decode[view.MailFolderMoveSheet](t, h.do(get(menuItemOf(page.Menu, "mail.folder.move").Href+"&to="+url.QueryEscape("office/Архив"), alice)))
	if row := treeRow(sheet.Tree, "office"); row == nil || row.Off || row.Icon != "i-mail" {
		t.Fatalf("the other mailbox's row = %+v", row)
	}
	rec := h.do(postForm(sheet.Form.Action, alice, url.Values{"to": {"office/Архив"}}))
	if rec.Code != 303 || rec.Header().Get("Location") != "/app/mail/office/"+url.PathEscape("Архив/Стройка") {
		t.Fatalf("move into another mailbox: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Folder “Стройка” moved to office / Archive.") {
		t.Errorf("the page does not say it: %q", said)
	}
	moved := decode[view.MailFolderPage](t, h.do(get("/app/mail/office/"+url.PathEscape("Архив/Стройка"), alice)))
	if len(moved.Rows) != 2 {
		t.Errorf("letters in the other mailbox = %d, want 2", len(moved.Rows))
	}
	inner := decode[view.MailFolderPage](t, h.do(get("/app/mail/office/"+url.PathEscape("Архив/Стройка/Этап 1"), alice)))
	if len(inner.Rows) != 1 {
		t.Errorf("letters of the folder inside = %d, want 1", len(inner.Rows))
	}
	if !railHasFolder(railBox(moved.Rail.Mailboxes, "office"), "Архив/Стройка") {
		t.Errorf("the other mailbox's rail = %+v", railBox(moved.Rail.Mailboxes, "office").Folders)
	}
	if railHasFolder(railBox(moved.Rail.Mailboxes, "home"), "Стройка") {
		t.Error("the folder is still in the rail of the mailbox it left")
	}
}
