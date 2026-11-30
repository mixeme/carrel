package web_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// from-typecase note 19 (to-typecase 26): the connections as the frames now
// draw them, each read off its frame.

// s-profile-16: editing a connection is a dialog over the page — the page
// under it as it is, its title and its line, and the dialog with a head of
// its own. s-profile-2: Connect account is the same kind of dialog.
func TestEditConnectionIsADialogOverThePage(t *testing.T) {
	f := calendarFixture(t, nil)
	list := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	for _, one := range []struct{ frame, href string }{
		{"s-profile-16", actionHref(t, list.Accounts[0].Actions, "connection.edit")},
		{"s-profile-2", actionHref(t, list.Actions, "connection.add")},
	} {
		head := frameHeadText.FindStringSubmatch(mockupFrame(t, one.frame))
		if head == nil || !strings.Contains(mockupFrame(t, one.frame), `<div class="tc-dialog`) {
			t.Fatalf("%s draws no dialog head: read it again", one.frame)
		}
		page := decode[view.ConnectionsPage](t, f.h.do(get(one.href, f.sess)))
		if page.Add == nil || string(page.DialogTitle) != frameText(head[1]) || string(page.DialogSubtitle) != frameText(head[2]) {
			t.Errorf("%s: dialog %v, head %q · %q, the frame %q · %q", one.frame, page.Add != nil,
				page.DialogTitle, page.DialogSubtitle, frameText(head[1]), frameText(head[2]))
		}
		if page.Title != list.Title || saidRuns(page.Subtitle) != saidRuns(list.Subtitle) || len(page.Accounts) != len(list.Accounts) {
			t.Errorf("%s: the page under it = %q · %q with %d cards, want %q · %q with %d", one.frame,
				page.Title, page.Subtitle, len(page.Accounts), list.Title, list.Subtitle, len(list.Accounts))
		}
	}
	if list.DialogTitle != "" || list.DialogSubtitle != "" {
		t.Errorf("the list has a dialog head: %q · %q", list.DialogTitle, list.DialogSubtitle)
	}
}

var frameMenuReason = regexp.MustCompile(`(?s)<(?:button|a) class="tc-menu__item[^"]*"[^>]*role="menuitem"(?: title="([^"]*)")?( disabled)?>(.*?)</(?:button|a)>`)

// s-profile-17: the whole storage — the address the connection was made
// with — has Rename and Delete on the server… off with the frame's reason;
// it moves and copies to another server (Р-74: what it holds goes, the
// address stays).
func TestWholeStorageMenuIsTheFrame(t *testing.T) {
	type item struct{ label, reason string }
	var want []item
	for _, m := range frameMenuReason.FindAllStringSubmatch(mockupFrame(t, "s-profile-17"), -1) {
		reason := ""
		if m[2] != "" {
			reason = html.UnescapeString(m[1])
		}
		want = append(want, item{frameText(m[3]), reason})
	}
	if len(want) != 5 || want[0].reason == "" {
		t.Fatalf("s-profile-17 = %+v: read it again", want)
	}
	f := calendarFixture(t, nil)
	fileStorage(t, f, "vps", "Docs")
	_, bID := fileStorage(t, f, "nas", "Archive")
	editBlob(t, f.h, f.sess, func(blob *sealed.Blob) {
		blob.Collections = append(blob.Collections, sealed.Collection{AccountID: bID, Path: "/", Name: "/", Kinds: []view.Kind{view.KindFile}})
	})
	page := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	menu := connectionRow(t, page, bID, "/").Menu
	sameMenu(t, "the whole storage", menu, "s-profile-17")
	var got []item
	for _, m := range menu {
		got = append(got, item{string(m.Label), string(m.Reason)})
		if m.Enabled == (m.Reason != "") {
			t.Errorf("%s: enabled %v with reason %q", m.ID, m.Enabled, m.Reason)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("menu = %+v, the frame %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %+v, the frame %+v", i, got[i], want[i])
		}
	}
}

var (
	frameSheetInput  = regexp.MustCompile(`(?s)<div class="tc-field[^"]*"><label>([^<]*)</label><input(?:[^>]*?placeholder="([^"]*)")?[^>]*>(?:<span class="tc-field__hint[^"]*">(.*?)</span>)?</div>`)
	frameSheetButton = regexp.MustCompile(`(?s)<div class="tc-sheet__foot"><button class="tc-btn is-(?:primary|danger-solid)"[^>]*>(.*?)</button>`)
	frameRefItem     = regexp.MustCompile(`(?s)<span class="tc-stack__item">(.*?)</span></span>`)
	// «Open in Files» is a link since note 73 (task 187): a button that only
	// goes somewhere is an <a>.
	frameOpenIn = regexp.MustCompile(`(?s)<div class="tc-line tc-line--normal">\s*<(?:button|a) class="tc-btn"[^>]*>(.*?)</(?:button|a)>\s*<span[^>]*>(.*?)</span>`)
)

// storageRoot is a plain file storage «vps» as one collection, its address
// (the owner's decision of 27.11.2026: a storage is one collection), with a
// folder Docs of one file at its root.
func storageRoot(t *testing.T) (davFixture, string) {
	t.Helper()
	f := calendarFixture(t, nil)
	srv := davtest.New(t)
	srv.Login, srv.Password = "carol", "secret"
	srv.SeedFile(davtest.FileRoot+"Docs/readme.txt", "in Docs")
	key, _ := f.sess.DataKey()
	id, err := f.h.users.AddConnection(f.sess.AccountID(), key, sealed.Connection{
		Label: "vps", Server: srv.URL, Login: srv.Login, Password: srv.Password, FileRoot: srv.URL,
	}, []sealed.Collection{{Path: davtest.FileRoot, Name: "Files", Kinds: []view.Kind{view.KindFile}}})
	if err != nil {
		t.Fatal(err)
	}
	return f, id
}

// rootSheet asks Files for the sheet of op over the folder Docs at the root
// of the storage of storageRoot.
func rootSheet(t *testing.T, f davFixture, id, op string) view.FileOpSheet {
	t.Helper()
	at := "/app/files/" + id + "/" + url.PathEscape(davtest.FileRoot) + "/op/?" + url.Values{"op": {op}, "item": {"Docs"}}.Encode()
	return decode[view.FileOpSheet](t, f.h.do(postForm(at, f.sess, url.Values{})))
}

// s-profile-18 (Typecase's note 244): a folder at the storage's root is
// renamed in Files as any folder; the head names the storage, the one field
// is Name, and the line under it says that links, devices and backups lose
// the old address.
func TestRootFolderRenameSheetIsTheFrame(t *testing.T) {
	frame := mockupFrame(t, "s-profile-18")
	subject := frameText(frameOne(t, frameSheetSub, frame, "subject")[1])
	msg := frameText(frameOne(t, frameSheetMsg, frame, "message")[1])
	button := frameOne(t, frameSheetButton, frame, "main button")[1]
	var fields []string
	for _, m := range frameSheetInput.FindAllStringSubmatch(frame, -1) {
		fields = append(fields, m[1])
	}
	if subject != "sftpgo · vps" || len(fields) != 1 {
		t.Fatalf("s-profile-18 subject %q, fields %q: read it again", subject, fields)
	}
	f, id := storageRoot(t)
	sheet := rootSheet(t, f, id, "rename")
	if sheet.Subject != "vps" {
		t.Errorf("head = %q, the frame %q (the storage)", sheet.Subject, subject)
	}
	if plainText(sheet.Warning) != msg {
		t.Errorf("line = %q, the frame %q", plainText(sheet.Warning), msg)
	}
	var got []string
	for _, r := range sheet.Form.Sets[0].Rows {
		if r.Kind != view.InputHidden {
			got = append(got, string(r.Label))
		}
	}
	if !equalStrings(got, fields) || actionByID(sheet.Actions, "file.rename.confirm") == nil || string(actionByID(sheet.Actions, "file.rename.confirm").Label) != button {
		t.Errorf("fields %q, actions %+v; the frame %q and %q", got, sheet.Actions, fields, button)
	}
}

// s-profile-19 (Typecase's note 244): a folder at the storage's root is
// deleted in Files; the head names the storage, what goes is said, and the
// attachment folder in it is named among what points at it. The typed name,
// the backup job and its archive of the frame are Typecase's task 306: a
// backup job copies a collection — the whole storage —, not a folder in it.
func TestRootFolderDeleteSheetIsTheFrame(t *testing.T) {
	frame := mockupFrame(t, "s-profile-19")
	subject := frameText(frameOne(t, frameSheetSub, frame, "subject")[1])
	var refs []string
	for _, m := range frameRefItem.FindAllStringSubmatch(frame, -1) {
		refs = append(refs, frameText(m[1]))
	}
	if subject != "sftpgo · vps" || len(refs) == 0 || !strings.HasPrefix(refs[0], "Attachments — ") {
		t.Fatalf("s-profile-19 subject %q, references %q: read it again", subject, refs)
	}
	f, id := storageRoot(t)
	editBlob(t, f.h, f.sess, func(b *sealed.Blob) {
		b.Attachments = &sealed.AttachmentFolder{AccountID: id, Path: davtest.FileRoot, Folder: []string{"Docs", "carrel"}}
	})
	sheet := rootSheet(t, f, id, "delete")
	if sheet.Title != "Delete folder" || sheet.Subject != "vps" {
		t.Errorf("head = %q %q, the frame «Delete folder» %q (the storage)", sheet.Title, sheet.Subject, subject)
	}
	if len(sheet.References) == 0 || sheet.References[0].What != "Attachments" {
		t.Errorf("references = %+v, the frame names the attachment folder first", sheet.References)
	}
}

// s-profile-20 (Typecase's note 244): New folder at the storage's root is the
// sheet of Files, «in» the storage, the one field Name and the line under it
// that the name is the address.
func TestRootNewFolderSheetIsTheFrame(t *testing.T) {
	frame := mockupFrame(t, "s-profile-20")
	hint := frameSheetInput.FindStringSubmatch(frame)
	subject := frameText(frameOne(t, frameSheetSub, frame, "subject")[1])
	if hint == nil || hint[1] != "Name" || hint[3] == "" || subject != "in sftpgo · vps" || strings.Contains(frame, "<label>On which server</label>") {
		t.Fatalf("s-profile-20 subject %q, Name %q: read it again", subject, hint)
	}
	f, id := storageRoot(t)
	at := "/app/files/" + id + "/" + url.PathEscape(davtest.FileRoot) + "/mkcol/"
	sheet := decode[view.FileOpSheet](t, f.h.do(postForm(at, f.sess, url.Values{})))
	if sheet.Subject != "in vps" {
		t.Errorf("head = %q, the frame %q", sheet.Subject, subject)
	}
	var got []string
	for _, r := range sheet.Form.Sets[0].Rows {
		if r.Kind != view.InputHidden {
			got = append(got, string(r.Label))
		}
	}
	if !equalStrings(got, []string{"Name"}) {
		t.Errorf("fields = %q", got)
	}
	if h := string(rowNamed(t, *sheet.Form, "name").Hint); h != frameText(hint[3]) {
		t.Errorf("Name hint = %q, the frame %q", h, frameText(hint[3]))
	}
}

func texts(v []view.Text) []string {
	out := []string{}
	for _, t := range v {
		out = append(out, string(t))
	}
	return out
}

// refLines are the references as the frames read them: what, the screen's
// dash, what becomes of it (s-profile-9, Кл16).
func refLines(v []view.Reference) []string {
	out := []string{}
	for _, r := range v {
		out = append(out, string(r.What)+" — "+string(r.Then))
	}
	return out
}

// s-profile-21: when no server of the kind answers, there is nothing to
// send: no fields, the line as the sheet's message, Try again — the sheet
// asked again — and Cancel (note 112 p. 9). s-profile-28: when no server
// holds the kind at all, the way on is Connect account.
func TestNewCollectionWhenNoServerAnswers(t *testing.T) {
	frame := mockupFrame(t, "s-profile-21")
	msg := frameOne(t, frameSheetMsg, frame, "message")[1]
	if !strings.Contains(msg, "baikal") || strings.Contains(frame, "name=") || !strings.Contains(frame, ">Try again</a>") {
		t.Fatalf("s-profile-21 message %q: read it again", msg)
	}
	f := calendarFixture(t, nil)
	f.srv.Refuse("PROPFIND", http.StatusUnauthorized, "")
	f.h.do(postForm("/app/settings/connections?"+url.Values{"op": {"test"}, "account": {f.id}}.Encode(), f.sess, url.Values{}))
	sheet := decode[view.CollectionNewSheet](t, f.h.do(get("/app/collections/new?kind=event", f.sess)))
	want := strings.Replace(msg, "baikal", string(sheet.Target.Options[0].Label), 1)
	if string(sheet.Note) != want {
		t.Errorf("message = %q, want %q", sheet.Note, want)
	}
	for _, set := range sheet.Form.Sets {
		if len(set.Rows) > 0 {
			t.Errorf("fields with nowhere to send them: %+v", set.Rows)
		}
	}
	if a := actionByID(sheet.Actions, "collection.again"); a == nil || a.Label != "Try again" || a.Method != "GET" || a.Href != "/app/collections/new?kind=event" || !a.Primary {
		t.Errorf("Try again = %+v", a)
	}
	sameActionMarks(t, "s-profile-21", "no server", sheet.Actions, nil)

	none := mockupFrame(t, "s-profile-28")
	msg = frameOne(t, frameSheetMsg, none, "message")[1]
	g := calendarFixture(t, nil)
	editBlob(t, g.h, g.sess, func(blob *sealed.Blob) {
		for i := range blob.Connections {
			blob.Connections[i].CalendarHome = ""
		}
	})
	sheet = decode[view.CollectionNewSheet](t, g.h.do(get("/app/collections/new?kind=event", g.sess)))
	if string(sheet.Note) != msg {
		t.Errorf("message = %q, the frame %q", sheet.Note, msg)
	}
	if a := actionByID(sheet.Actions, "collection.connect"); a == nil || a.Label != "Connect account" || a.Href != "/app/settings/connections/new" || !a.Primary {
		t.Errorf("Connect account = %+v", a)
	}
}

// attachments-4: Browse of the attachment folder — the frame's title and
// line; «Choose this folder» off, until a folder is chosen, with the reason
// the frame's caption gives.
func TestAttachmentsBrowseIsTheFrame(t *testing.T) {
	frame := mockupFrame(t, "attachments-4")
	title := frameOne(t, regexp.MustCompile(`<b class="tc-sheet__title">(.*?)</b>`), frame, "title")[1]
	purpose := frameOne(t, regexp.MustCompile(`(?s)<div class="tc-sheet__body">\s*<span[^>]*>(.*?)</span>`), frame, "line")[1]
	reason := frameOne(t, regexp.MustCompile(`с причиной «([^»]+)»`), frame, "reason")[1]
	f := calendarFixture(t, nil)
	fileStorage(t, f, "vps", "Docs")
	page := decode[view.AttachmentsPage](t, f.h.do(get("/app/settings/attachments", f.sess)))
	folder := rowNamed(t, page.Form, "folder")
	if folder.Extra == nil {
		t.Fatalf("Folder in it has no Browse: %+v", folder)
	}
	sheet := decode[view.FilePickerSheet](t, f.h.do(get(folder.Extra.Href, f.sess)))
	if string(sheet.Title) != title || string(sheet.Purpose) != purpose {
		t.Errorf("sheet %q · %q, the frame %q · %q", sheet.Title, sheet.Purpose, title, purpose)
	}
	if c := actionByID(sheet.Actions, "files.picker.choose"); c == nil || c.Enabled || string(c.Reason) != reason {
		t.Errorf("Choose this folder = %+v, want off with %q", c, reason)
	}
	sameActionMarks(t, "attachments-4", "browse", sheet.Actions, nil)
}

// s-profile-1: the line under the title counts the DAV servers — cards, the
// subscriptions apart — and the collections and folders in those cards,
// unticked ones too; a server that does not answer now counts as many as at
// its last answer.
func TestConnectionsSubtitleCountsTheCards(t *testing.T) {
	sub := frameText(frameOne(t, frameHeadText, mockupFrame(t, "s-profile-1"), "head")[2])
	if !regexp.MustCompile(`^Signed in as \S+ · \d+ servers · \d+ collections · \d+ subscriptions$`).MatchString(sub) {
		t.Fatalf("s-profile-1 line %q: read it again", sub)
	}
	f := calendarFixture(t, nil)
	fileStorage(t, f, "vps", "Docs", "Pics")
	silent, _ := fileStorage(t, f, "nas", "Archive")
	silent.Refuse("PROPFIND", http.StatusUnauthorized, "")
	for _, card := range decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess))).Accounts {
		f.h.do(postForm(actionHref(t, card.Actions, "connection.test"), f.sess, url.Values{}))
	}
	page := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	if page.Accounts[2].State != view.CollectionUnavailable {
		t.Fatalf("nas answers: %+v", page.Accounts[2])
	}
	cols := len(catalogOf(t, f).CollectionsOf(f.id))
	want := regexp.MustCompile(`\d+ servers · \d+ collections · \d+ subscriptions`).ReplaceAllString(
		regexp.MustCompile(`as \S+`).ReplaceAllString(sub, "as owner"), "3 servers · "+strconv.Itoa(cols+3)+" collections · 0 subscriptions")
	if plainText(page.Subtitle) != want {
		t.Errorf("line = %q, want %q", page.Subtitle, want)
	}
}
