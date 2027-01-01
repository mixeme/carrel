package web_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// The albums section, step 2 (C-5.10): the six sheets of an album — Edit,
// Move, Copy, Delete, Add to album, Arrange — and the page after the step:
// Add, Edit, Arrange, Move, Copy and Delete on, Export, Publish and the Add
// arrow off with their reasons.

// albumSheetsBoard is the address of the album «Друзья».
func albumSheetsBoard(t *testing.T, app *mockupApp) string {
	return app.listPath(t, "albums", "als") + "/druzya"
}

// albumNotice is the notice of that title on a page, or nil.
func albumNotice(notices []view.Notice, title string) *view.Notice {
	for i := range notices {
		if string(notices[i].Title) == title {
			return &notices[i]
		}
	}
	return nil
}

// albumICSLinkKeys are the child links of an album's record, in order, as
// the Value of Add and Arrange writes them.
func albumICSLinkKeys(body string) []string {
	var out []string
	for _, line := range strings.Split(unfolded(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "RELATED-TO;RELTYPE=CHILD") {
			continue
		}
		_, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(val, "urn:uuid:"):
			out = append(out, "card:"+strings.TrimPrefix(val, "urn:uuid:"))
		case strings.HasPrefix(val, "mid:"):
			out = append(out, "letter:"+strings.TrimPrefix(val, "mid:"))
		case strings.Contains(line, "VALUE=URI"):
			out = append(out, "file:"+strings.TrimSuffix(val, "/"))
		default:
			out = append(out, "record:"+val)
		}
	}
	return out
}

// albumAddCode is the source of a collection on the Add to album sheet.
func albumAddCode(t *testing.T, app *mockupApp, slug string) string {
	t.Helper()
	key, _ := app.sess.DataKey()
	blob, _ := app.h.users.Catalog(app.sess.AccountID(), key)
	for _, c := range blob.Collections {
		if collectionSlugOf(c.Path) == slug {
			return "col:" + c.AccountID + ":" + c.Path
		}
	}
	t.Fatalf("the set has no %q", slug)
	return ""
}

// albumAddQuery is the query of the Add to album sheet with a source and a
// word; "" when both are empty.
func albumAddQuery(code, word string) string {
	q := url.Values{}
	if code != "" {
		q.Set("c", code)
	}
	if word != "" {
		q.Set("q", word)
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// The fixtures of the six sheets (C-14.2): Edit, Move, Copy, Delete, Add to
// album (plain and with two rows ticked, as the frame draws) and Arrange.
func TestFixtureAlbumSheets(t *testing.T) {
	app := albumFixtureApp(t, true)
	board := albumSheetsBoard(t, app)
	app.compare(t, "app-album-edit/normal.json", app.h.do(get(board+"/edit", app.sess)))
	app.compare(t, "app-album-move/normal.json", app.h.do(get(board+"/move", app.sess)))
	app.compare(t, "app-album-copy/normal.json", app.h.do(get(board+"/copy", app.sess)))
	app.compare(t, "app-album-delete/normal.json", app.h.do(get(board+"/delete", app.sess)))
	// The Add to album sheet has a world of its own (note 300, s-album-9):
	// the album «Друзья» and the five materials outside it of the frame's
	// catalog.
	add := albumAddSheetApp(t)
	addBoard := albumSheetsBoard(t, add)
	add.compare(t, "app-album-add/normal.json", add.h.do(get(addBoard+"/add", add.sess)))
	add.compare(t, "app-album-add/picked.json", add.h.do(get(addBoard+"/add?add=record:dokumenty&add=record:remont", add.sess)))
	app.compare(t, "app-album-arrange/normal.json", app.h.do(get(board+"/arrange", app.sess)))
}

// A sheet is of an album alone: another UID, a task without Carrel's field,
// a collection that holds no tasks — 404 on GET and on POST.
func TestAlbumSheetsNotFound(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	als, dela, kontakty := app.listPath(t, "albums", "als"), app.listPath(t, "albums", "dela"), app.listPath(t, "albums", "kontakty")
	for _, sub := range []string{"edit", "move", "copy", "delete", "add", "arrange"} {
		for _, path := range []string{als + "/nope/" + sub, als + "/t1/" + sub, dela + "/t1/" + sub, kontakty + "/card1/" + sub} {
			if rec := h.do(get(path, sess)); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s: %d, want 404", path, rec.Code)
			}
		}
	}
	for _, path := range []string{
		als + "/nope/edit", als + "/t1/edit", dela + "/t1/edit",
		als + "/nope/move", als + "/t1/move", dela + "/t1/copy",
		als + "/nope/delete", als + "/t1/delete", dela + "/t1/delete", kontakty + "/card1/delete",
		als + "/nope/add", als + "/t1/add", dela + "/t1/add", kontakty + "/card1/add",
		als + "/nope/arrange", als + "/t1/arrange", dela + "/t1/arrange",
	} {
		if rec := h.do(postForm(path, sess, url.Values{})); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: %d, want 404", path, rec.Code)
		}
	}
}

// The Edit album sheet (s-album-5): the name and the colour mark, the write
// that keeps every link and every other property, and the refusals.
func TestAlbumEditSheetAndSave(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/edit"

	sheet := decode[view.AlbumEditSheet](t, h.do(get(address, sess)))
	if sheet.Title != "Edit album" || sheet.Subject != "nextcloud · Альбомы / Друзья" || sheet.Under != nil {
		t.Errorf("sheet head = %q, %q, under %+v", sheet.Title, sheet.Subject, sheet.Under)
	}
	if sheet.Form.Action != address || sheet.Form.Method != "POST" {
		t.Errorf("form = %q %q", sheet.Form.Action, sheet.Form.Method)
	}
	name := formRowOf(sheet.Form, "name")
	if name == nil || name.Kind != view.InputText || name.Value != "Друзья" || !name.Focus || !name.Required {
		t.Errorf("name row = %+v", name)
	}
	colour := formRowOf(sheet.Form, "colour")
	if colour == nil || colour.Kind != view.InputRadio || colour.Value != "#3f6e8c" || len(colour.Options) != 6 ||
		colour.Hint != "The mark goes on the album's row in the rail and its name line." {
		t.Fatalf("colour row = %+v", colour)
	}
	selectedColours := 0
	for _, o := range colour.Options {
		if o.Selected {
			selectedColours++
			if o.Value != "#3f6e8c" {
				t.Errorf("selected colour = %q", o.Value)
			}
		}
	}
	if selectedColours != 1 {
		t.Errorf("selected colours = %d, want 1", selectedColours)
	}
	if csrf := formRowOf(sheet.Form, "_csrf"); csrf == nil || csrf.Value == "" || csrf.Kind != view.InputHidden {
		t.Errorf("csrf row = %+v", csrf)
	}
	save, cancel := actionByID(sheet.Actions, "album.edit.save"), actionByID(sheet.Actions, "album.edit.cancel")
	if save == nil || save.Label != "Save" || save.Method != "POST" || !save.Primary || !save.Enabled || !save.Submits ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board || cancel.Method != "GET" || !cancel.Enabled {
		t.Errorf("sheet actions = %+v", sheet.Actions)
	}

	// An empty name changes nothing: the album's page says why.
	rec := h.do(postForm(address, sess, url.Values{"name": {"  "}, "colour": {"#a05a2c"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty name edit: %d %s", rec.Code, rec.Body.String())
	}
	refused := decode[view.AlbumPage](t, rec)
	if n := albumNotice(refused.Notices, "The album was not changed"); n == nil || n.Role != view.NoticeAlert || n.Body != "Type a name for the album." {
		t.Errorf("empty name notices = %+v", refused.Notices)
	}
	if body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok || !strings.Contains(unfolded(body), "SUMMARY:Друзья") {
		t.Errorf("an empty name changed the album: %q", body)
	}

	// The server refuses the write (403): the album's page with the reason,
	// and the record is as it was.
	app.servers["nextcloud"].Refuse("PUT", http.StatusForbidden, "")
	rec = h.do(postForm(address, sess, url.Values{"name": {"Семья"}, "colour": {"#a05a2c"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("refused edit: %d %s", rec.Code, rec.Body.String())
	}
	refused = decode[view.AlbumPage](t, rec)
	if albumNotice(refused.Notices, "This account can read here but not write") == nil {
		t.Errorf("refused edit notices = %+v", refused.Notices)
	}
	if body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok || !strings.Contains(unfolded(body), "SUMMARY:Друзья") {
		t.Errorf("a refused edit changed the album: %q", body)
	}
	app.servers["nextcloud"].Accept("PUT")

	// The save: the new name and colour, the links and the other properties
	// kept; the answer leads to the album's page.
	rec = h.do(postForm(address, sess, url.Values{"name": {"Семья"}, "colour": {"#a05a2c"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
		t.Fatalf("edit: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	if !ok {
		t.Fatalf("the album is gone after the edit")
	}
	mustContain(t, unfolded(body), "SUMMARY:Семья", "X-CARREL-ALBUM-COLOR:#a05a2c", "DUE:20260801T090000Z")
	if keys := albumICSLinkKeys(body); len(keys) != 15 {
		t.Errorf("links after the edit = %v", keys)
	}
	page := albumReady(t, app, board)
	if page.Title != "Семья" || page.Colour != "#a05a2c" || page.Subtitle != "album · 15 materials" {
		t.Errorf("page after the edit = %q %q %q", page.Title, page.Colour, page.Subtitle)
	}

	// A form without a colour keeps the album's own; a colour outside the
	// palette does not go in.
	rec = h.do(postForm(address, sess, url.Values{"name": {"Семья 2"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit without colour: %d %s", rec.Code, rec.Body.String())
	}
	body, _, _ = app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	mustContain(t, unfolded(body), "SUMMARY:Семья 2", "X-CARREL-ALBUM-COLOR:#a05a2c")
	rec = h.do(postForm(address, sess, url.Values{"name": {"Семья 3"}, "colour": {"#123456"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit with a foreign colour: %d %s", rec.Code, rec.Body.String())
	}
	body, _, _ = app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	mustContain(t, unfolded(body), "SUMMARY:Семья 3", "X-CARREL-ALBUM-COLOR:#a05a2c")
}

// The Move album sheet (s-album-18): the places of the albums rail, the
// current one closed as «already there»; the move writes the album into the
// chosen collection under its own UID and deletes the old record.
func TestAlbumMoveSheetAndMove(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/move"
	alsVal, radVal := albumPlaceValue(t, app, "als"), albumPlaceValue(t, app, "albumy")

	sheet := decode[view.AlbumPlaceSheet](t, h.do(get(address, sess)))
	if sheet.Copy || sheet.Title != "Move album" || sheet.Subject != "Друзья · from nextcloud · Альбомы" || sheet.Rubric != "Write into" || sheet.Under != nil {
		t.Errorf("sheet head = %+v", sheet)
	}
	if sheet.Target.Field != "to" || len(sheet.Target.Options) != 2 {
		t.Fatalf("target = %+v", sheet.Target)
	}
	here, there := sheet.Target.Options[0], sheet.Target.Options[1]
	if here.Label != "nextcloud · Альбомы" || here.Stamp != "nextcloud" || here.Colour != "#4a6b52" || here.Value != alsVal ||
		!here.ReadOnly || here.Reason != "already there" || !here.Here || here.Href != "" {
		t.Errorf("option here = %+v", here)
	}
	if there.Label != "radicale · vps · Альбомы" || there.Stamp != "radicale · vps" || there.Colour != "#6b4e7a" || there.Value != radVal ||
		there.ReadOnly || there.Reason != "" || there.Here || !strings.Contains(there.Href, "?to=") {
		t.Errorf("option there = %+v", there)
	}
	if sheet.Target.Chosen != there.ID || there.ID != there.Href {
		t.Errorf("target chosen = %q, ids %q %q", sheet.Target.Chosen, here.ID, there.ID)
	}
	move, cancel := actionByID(sheet.Actions, "album.move.confirm"), actionByID(sheet.Actions, "album.move.cancel")
	if move == nil || move.Label != "Move" || move.Method != "POST" || !move.Primary || !move.Enabled || !move.Submits || move.Href != there.ID ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board || cancel.Method != "GET" || !cancel.Enabled {
		t.Errorf("sheet actions = %+v", sheet.Actions)
	}
	if sheet.Form.Action != address || sheet.Form.Method != "POST" || len(sheet.Form.Sets) != 1 || len(sheet.Form.Sets[0].Rows) != 1 || formRowOf(sheet.Form, "_csrf") == nil {
		t.Errorf("sheet form = %+v", sheet.Form)
	}

	refuse := func(to, want string) {
		t.Helper()
		rec := h.do(postForm(address, sess, url.Values{"to": {to}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("refused move %q: %d %s", to, rec.Code, rec.Body.String())
		}
		page := decode[view.AlbumPage](t, rec)
		n := albumNotice(page.Notices, "The album was not moved")
		if n == nil || n.Role != view.NoticeAlert || string(n.Body) != want {
			t.Errorf("refused move %q notices = %+v, want %q", to, page.Notices, want)
		}
	}
	refuse(alsVal+"nope%2F", "Choose a collection for the album.")
	refuse(alsVal, "The album is already here.")
	refuse(albumPlaceValue(t, app, "kontakty"), "That collection no longer holds tasks.")
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok {
		t.Fatalf("a refused move removed the album")
	}

	// A collection that grants no write: closed with its reason, and the
	// move refused there before anything is written.
	editBlob(t, h, sess, func(b *sealed.Blob) {
		for i := range b.Collections {
			if b.Collections[i].Path == albumAlbumy {
				b.Collections[i].ReadOnly = true
			}
		}
	})
	ro := decode[view.AlbumPlaceSheet](t, h.do(get(address, sess)))
	if len(ro.Target.Options) != 2 || !ro.Target.Options[1].ReadOnly || ro.Target.Options[1].Reason != "read-only" ||
		ro.Target.Options[1].Href != "" || ro.Target.Chosen != "" {
		t.Errorf("read-only target = %+v", ro.Target)
	}
	if m := actionByID(ro.Actions, "album.move.confirm"); m == nil || m.Enabled || m.Reason != "There is nowhere to move the album." {
		t.Errorf("read-only confirm = %+v", m)
	}
	refuse(radVal, "The server granted no write access to that collection.")
	editBlob(t, h, sess, func(b *sealed.Blob) {
		for i := range b.Collections {
			if b.Collections[i].Path == albumAlbumy {
				b.Collections[i].ReadOnly = false
			}
		}
	})

	rec := h.do(postForm(address, sess, url.Values{"to": {radVal}}))
	loc := app.listPath(t, "albums", "albumy") + "/druzya"
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != loc {
		t.Fatalf("move: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); ok {
		t.Errorf("the album stays in the old collection after the move")
	}
	body, _, ok := app.servers["radicale · vps"].Object(albumAlbumy + "druzya.ics")
	if !ok {
		t.Fatalf("no album in the new collection")
	}
	mustContain(t, unfolded(body), "UID:druzya", "SUMMARY:Друзья", "X-CARREL-ALBUM-COLOR:#3f6e8c")
	if keys := albumICSLinkKeys(body); len(keys) != 15 {
		t.Errorf("moved links = %v", keys)
	}
	page := albumReady(t, app, loc)
	if page.Title != "Друзья" || page.Place != "radicale · vps · Альбомы" || page.Subtitle != "album · 15 materials" {
		t.Errorf("page after the move = %q %q %q", page.Title, page.Place, page.Subtitle)
	}
	if rec := h.do(get(board, sess)); rec.Code != http.StatusNotFound {
		t.Errorf("old address after the move: %d, want 404", rec.Code)
	}
}

// The Copy album sheet (s-album-8): the same places; the copy is a task of
// its own with a new UID, the name, the colour and the links, and the
// original stays. A place that already holds an album of this name is closed.
func TestAlbumCopySheetAndCopy(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/copy"
	radVal := albumPlaceValue(t, app, "albumy")

	sheet := decode[view.AlbumPlaceSheet](t, h.do(get(address, sess)))
	if !sheet.Copy || sheet.Title != "Copy album" || sheet.Subject != "Друзья · from nextcloud · Альбомы" || sheet.Rubric != "Write into" || sheet.Under != nil {
		t.Errorf("copy sheet head = %+v", sheet)
	}
	if len(sheet.Target.Options) != 2 || !sheet.Target.Options[0].Here || sheet.Target.Options[0].Reason != "already there" ||
		sheet.Target.Options[1].ReadOnly || sheet.Target.Chosen != sheet.Target.Options[1].ID {
		t.Errorf("copy target = %+v", sheet.Target)
	}
	confirm, cancel := actionByID(sheet.Actions, "album.copy.confirm"), actionByID(sheet.Actions, "album.copy.cancel")
	if confirm == nil || confirm.Label != "Copy" || confirm.Method != "POST" || !confirm.Primary || !confirm.Enabled || !confirm.Submits ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board {
		t.Errorf("copy actions = %+v", sheet.Actions)
	}

	rec := h.do(postForm(address, sess, url.Values{"to": {radVal}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("copy: %d %s", rec.Code, rec.Body.String())
	}
	place := app.listPath(t, "albums", "albumy") + "/"
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, place) {
		t.Fatalf("Location = %q, want under %q", loc, place)
	}
	fresh := strings.TrimPrefix(loc, place)
	if len(fresh) != 32 {
		t.Errorf("copy UID = %q, want 32 hex digits", fresh)
	}
	body, _, ok := app.servers["radicale · vps"].Object(albumAlbumy + fresh + ".ics")
	if !ok {
		t.Fatalf("no copy at %s", albumAlbumy+fresh+".ics")
	}
	mustContain(t, unfolded(body), "UID:"+fresh, "SUMMARY:Друзья", "X-CARREL-ALBUM-COLOR:#3f6e8c")
	if keys := albumICSLinkKeys(body); len(keys) != 15 {
		t.Errorf("copy links = %v", keys)
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok {
		t.Errorf("the original is gone after the copy")
	}
	page := albumReady(t, app, loc)
	if page.Title != "Друзья" || page.Subtitle != "album · 15 materials" || page.Place != "radicale · vps · Альбомы" {
		t.Errorf("copy page = %q %q %q", page.Title, page.Subtitle, page.Place)
	}

	// The second place already holds an album with this name: it is closed
	// with the same reason, and there is nowhere to copy.
	clash := albumFixtureApp(t, true)
	clash.servers["radicale · vps"].Seed(albumAlbumy+"druzya-rad.ics", ics(
		"BEGIN:VTODO\nUID:druzya-rad\nDTSTAMP:20260809T120000Z\nSUMMARY:Друзья\nX-CARREL-ALBUM-COLOR:#4a6b52\nEND:VTODO"))
	csheet := decode[view.AlbumPlaceSheet](t, clash.h.do(get(albumSheetsBoard(t, clash)+"/copy", clash.sess)))
	if len(csheet.Target.Options) != 2 || !csheet.Target.Options[1].ReadOnly || !csheet.Target.Options[1].Here ||
		csheet.Target.Options[1].Reason != "already there" || csheet.Target.Options[1].Href != "" || csheet.Target.Chosen != "" {
		t.Errorf("clash target = %+v", csheet.Target)
	}
	if c := actionByID(csheet.Actions, "album.copy.confirm"); c == nil || c.Enabled || c.Reason != "There is nowhere to copy the album." {
		t.Errorf("clash confirm = %+v", c)
	}
}

// The Delete album sheet (s-album-7): what goes, what stays; the record is
// deleted, the materials stay in their collections, and the section says so.
func TestAlbumDeleteSheetAndDelete(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/delete"

	sheet := decode[view.AlbumDeleteSheet](t, h.do(get(address, sess)))
	if sheet.Title != "Delete album" || sheet.Subject != "nextcloud · Альбомы / Друзья" ||
		sheet.Warning != "The album goes with its 15 links. Carrel keeps no copy: this cannot be undone." ||
		sheet.Note != "The materials stay in their collections." || sheet.Under != nil {
		t.Errorf("sheet = %+v", sheet)
	}
	if sheet.Form.Action != address || sheet.Form.Method != "POST" || formRowOf(sheet.Form, "_csrf") == nil {
		t.Errorf("form = %+v", sheet.Form)
	}
	del, cancel := actionByID(sheet.Actions, "album.delete.confirm"), actionByID(sheet.Actions, "album.delete.cancel")
	if del == nil || del.Label != "Delete" || del.Method != "POST" || !del.Danger || del.Primary || !del.Enabled || !del.Submits ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board || cancel.Method != "GET" || !cancel.Enabled {
		t.Errorf("actions = %+v", sheet.Actions)
	}

	app.servers["nextcloud"].Refuse("DELETE", http.StatusInternalServerError, "")
	rec := h.do(postForm(address, sess, url.Values{}))
	if rec.Code != http.StatusOK {
		t.Fatalf("refused delete: %d %s", rec.Code, rec.Body.String())
	}
	refused := decode[view.AlbumPage](t, rec)
	if albumNotice(refused.Notices, "The server refused the change") == nil {
		t.Errorf("refused delete notices = %+v", refused.Notices)
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok {
		t.Fatalf("a refused delete removed the album")
	}
	app.servers["nextcloud"].Accept("DELETE")

	rec = h.do(postForm(address, sess, url.Values{}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/app/albums" {
		t.Fatalf("delete: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); ok {
		t.Errorf("the album stays after the delete")
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumLichnyj + "ev1.ics"); !ok {
		t.Errorf("the materials went with the album")
	}
	if _, _, ok := app.servers["nextcloud"].Object(albumAls + "poezdki.ics"); !ok {
		t.Errorf("a neighbour album went with the deleted one")
	}
	list := decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	found := false
	for _, n := range list.Notices {
		if string(n.Body) == "Album “Друзья” deleted." {
			found = true
		}
	}
	if !found {
		t.Errorf("the section after the delete notices = %+v", list.Notices)
	}
	if rec := h.do(get(board, sess)); rec.Code != http.StatusNotFound {
		t.Errorf("the deleted album's address: %d, want 404", rec.Code)
	}
}

// The Add to album sheet (s-album-9): the sources rail, the found rows of
// every kind, the ticks and the count on the Add button, the word and the
// source; the POST puts the ticked materials last in the album's links.
func TestAlbumAddSheetAndAdd(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/add"
	home := mailboxID(t, app, "home")

	sheet := decode[view.AlbumAddSheet](t, h.do(get(address, sess)))
	if sheet.Title != "Add to album" || sheet.Under != nil {
		t.Errorf("sheet head = %q, under %+v", sheet.Title, sheet.Under)
	}
	if sheet.Filter.Action != address || sheet.Filter.Method != "GET" || len(sheet.Filter.Sets) != 1 {
		t.Errorf("filter = %+v", sheet.Filter)
	}
	for i, r := range sheet.Filter.Sets {
		if len(r.Rows) != 1 || r.Rows[0].Name != "q" {
			t.Errorf("filter set %d rows = %+v", i, r.Rows)
		}
	}
	if q := formRowOf(sheet.Filter, "q"); q == nil || q.Label != "Filter by word" || q.Kind != view.InputText || q.Value != "" {
		t.Errorf("q row = %+v", q)
	}

	code := map[string]string{}
	for _, slug := range []string{"dela", "rabota", "als", "lichnyj", "zapisi", "dnevnik", "kontakty", "albumy", "komanda", "files"} {
		code[slug] = albumAddCode(t, app, slug)
	}
	link := func(c string) string { return board + "/add" + albumAddQuery(c, "") }
	wantLabels := []string{
		"All",
		"nextcloud", "Дела", "Работа", "Альбомы", "Личный", "Записи", "Дневник", "Контакты",
		"radicale · vps", "Альбомы", "Команда",
		"sftpgo · vps", "Files",
		"home", "Inbox",
	}
	if len(sheet.Rail) != len(wantLabels) {
		t.Fatalf("rail rows = %d, want %d: %+v", len(sheet.Rail), len(wantLabels), sheet.Rail)
	}
	for i, want := range wantLabels {
		if string(sheet.Rail[i].Label) != want {
			t.Errorf("rail row %d = %q, want %q", i, sheet.Rail[i].Label, want)
		}
	}
	if all := sheet.Rail[0]; !all.On || all.Href != address || all.Head || all.Depth != 0 {
		t.Errorf("All row = %+v", all)
	}
	for i, icon := range map[int]string{1: "i-server", 9: "i-server", 12: "i-server", 14: "i-mail"} {
		if r := sheet.Rail[i]; !r.Head || r.Icon != icon || r.Depth != 0 || r.On || r.Href != "" {
			t.Errorf("head %d = %+v", i, r)
		}
	}
	checkSource := func(i int, wantLabel, wantHref, wantColour string) {
		t.Helper()
		r := sheet.Rail[i]
		if r.Head || r.Depth != 1 || r.On || r.Href != wantHref || (wantColour != "" && r.Colour != view.Colour(wantColour)) {
			t.Errorf("source %d (%s) = %+v, want href %q colour %q", i, wantLabel, r, wantHref, wantColour)
		}
	}
	checkSource(2, "Дела", link(code["dela"]), "#4a6b52")
	checkSource(4, "Альбомы", link(code["als"]), "#4a6b52")
	checkSource(10, "Альбомы", link(code["albumy"]), "#6b4e7a")
	checkSource(15, "Inbox", link("mail:"+home+":INBOX"), "#a05a2c")
	for i := range sheet.Rail {
		if sheet.Rail[i].Depth == 1 && sheet.Rail[i].Colour == "" {
			t.Errorf("source %d (%s) has no colour", i, sheet.Rail[i].Label)
		}
	}

	if len(sheet.Groups) != 1 || sheet.Groups[0].Rubric != "Found" || sheet.Groups[0].Count != 2 || len(sheet.Groups[0].Rows) != 2 {
		t.Fatalf("groups = %+v", sheet.Groups)
	}
	t3, t4 := sheet.Groups[0].Rows[0], sheet.Groups[0].Rows[1]
	delaHref := app.listPath(t, "tasks", "dela")
	if t3.Value != "record:t3" || t3.Ticked || t3.Item.Title != "Позвонить в типографию" || t3.Item.Kind != view.KindTask ||
		t3.Item.Stamp != "nextcloud · Дела" || t3.Item.Colour != "#4a6b52" || t3.Item.When != "5 Aug" ||
		t3.Item.Detail != "not done" || t3.Item.Done || t3.Item.Letter || t3.Item.Href != delaHref+"/t3" {
		t.Errorf("row t3 = %+v", t3)
	}
	if t4.Value != "record:t4" || t4.Ticked || t4.Item.Title != "Проверить вёрстку" || t4.Item.When != "3 Aug" ||
		t4.Item.Detail != "done" || !t4.Item.Done || t4.Item.Href != delaHref+"/t4" {
		t.Errorf("row t4 = %+v", t4)
	}
	add, cancel := actionByID(sheet.Actions, "album.add.confirm"), actionByID(sheet.Actions, "album.add.cancel")
	if add == nil || add.Label != "Add" || add.Method != "POST" || !add.Primary || add.Enabled || add.Reason != "Tick the materials to add." || !add.Submits ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board || cancel.Method != "GET" || !cancel.Enabled {
		t.Errorf("actions = %+v", sheet.Actions)
	}
	if sheet.Form.Action != address || sheet.Form.Method != "POST" || len(sheet.Form.Sets) != 1 || len(sheet.Form.Sets[0].Rows) != 1 || formRowOf(sheet.Form, "_csrf") == nil {
		t.Errorf("form = %+v", sheet.Form)
	}

	// Two rows ticked, as the frame draws: the ticks come back and the
	// button counts them. Values that are not rows, or are already in the
	// album, are not ticks.
	picked := decode[view.AlbumAddSheet](t, h.do(get(address+"?add=record:t3&add=record:t4", sess)))
	if len(picked.Groups) != 1 || len(picked.Groups[0].Rows) != 2 || !picked.Groups[0].Rows[0].Ticked || !picked.Groups[0].Rows[1].Ticked {
		t.Errorf("picked rows = %+v", picked.Groups)
	}
	if a := actionByID(picked.Actions, "album.add.confirm"); a == nil || !a.Enabled || a.Label != "Add 2" || !a.Primary || a.Reason != "" {
		t.Errorf("picked Add = %+v", a)
	}
	part := decode[view.AlbumAddSheet](t, h.do(get(address+"?add=bogus&add=record:t3&add=record:t1", sess)))
	if len(part.Groups) != 1 || len(part.Groups[0].Rows) != 2 || !part.Groups[0].Rows[0].Ticked || part.Groups[0].Rows[1].Ticked {
		t.Errorf("part rows = %+v", part.Groups)
	}
	if a := actionByID(part.Actions, "album.add.confirm"); a == nil || !a.Enabled || a.Label != "Add 1" {
		t.Errorf("part Add = %+v", a)
	}

	// One source chosen: only it is asked; an unknown source leaves All on.
	sel := decode[view.AlbumAddSheet](t, h.do(get(address+albumAddQuery(code["dela"], ""), sess)))
	if sel.Rail[0].On || !sel.Rail[2].On || len(sel.Groups) != 1 || sel.Groups[0].Count != 2 || len(sel.Groups[0].Rows) != 2 ||
		sel.Groups[0].Rows[0].Value != "record:t3" || sel.Groups[0].Rows[1].Value != "record:t4" {
		t.Errorf("source «Дела» = all %+v, row %+v, groups %+v", sel.Rail[0], sel.Rail[2], sel.Groups)
	}
	if sel.Filter.Action != address || formRowOf(sel.Filter, "c") == nil || formRowOf(sel.Filter, "c").Value != view.Text(code["dela"]) {
		t.Errorf("selected filter = %+v", sel.Filter)
	}
	if sel.Form.Action != address+albumAddQuery(code["dela"], "") {
		t.Errorf("selected form action = %q", sel.Form.Action)
	}
	personal := decode[view.AlbumAddSheet](t, h.do(get(address+albumAddQuery(code["lichnyj"], ""), sess)))
	if personal.Rail[0].On || !personal.Rail[5].On || len(personal.Groups) != 1 || personal.Groups[0].Count != 0 {
		t.Errorf("source «Личный» = all %+v, group %+v", personal.Rail[0], personal.Groups)
	}
	unknown := decode[view.AlbumAddSheet](t, h.do(get(address+"?c=nope", sess)))
	if !unknown.Rail[0].On || len(unknown.Groups) != 1 || unknown.Groups[0].Count != 2 {
		t.Errorf("an unknown source = all %+v, groups %+v", unknown.Rail[0], unknown.Groups)
	}

	// A word: the sources are searched as the search does, and the filter
	// keeps it with its cross.
	sifted := decode[view.AlbumAddSheet](t, h.do(get(address+albumAddQuery("", "типограф"), sess)))
	if len(sifted.Groups) != 1 || sifted.Groups[0].Count != 1 || len(sifted.Groups[0].Rows) != 1 || sifted.Groups[0].Rows[0].Value != "record:t3" {
		t.Errorf("word «типограф» rows = %+v", sifted.Groups)
	}
	if r := formRowOf(sifted.Filter, "q"); r == nil || r.Value != "типограф" || sifted.Filter.Clear == "" {
		t.Errorf("word filter = %+v", sifted.Filter)
	}

	// The add: unknown, duplicate and already-present values are skipped;
	// the new links go last, in the order they were sent.
	rec := h.do(postForm(address, sess, url.Values{"add": {"record:t3", "record:t4", "record:t3", "bogus", "record:", "record:t1"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
		t.Fatalf("add: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	if !ok {
		t.Fatalf("the album is gone after the add")
	}
	keys := albumICSLinkKeys(body)
	if len(keys) != 17 || keys[15] != "record:t3" || keys[16] != "record:t4" {
		t.Errorf("links after the add = %v", keys)
	}
	page := albumReady(t, app, board)
	if page.Subtitle != "album · 17 materials" {
		t.Errorf("page after the add = %q", page.Subtitle)
	}
	again := decode[view.AlbumAddSheet](t, h.do(get(address, sess)))
	if len(again.Groups) != 1 || again.Groups[0].Count != 0 {
		t.Errorf("rows after the add = %+v", again.Groups)
	}

	// An empty album offers every material of its sources; an add of
	// nothing writes nothing; an add of one puts it in the album.
	emptyBoard := app.listPath(t, "albums", "als") + "/empty"
	esheet := decode[view.AlbumAddSheet](t, h.do(get(emptyBoard+"/add", sess)))
	if len(esheet.Groups) != 1 || esheet.Groups[0].Count != 16 {
		t.Fatalf("empty album add rows = %+v", esheet.Groups)
	}
	hasT3 := false
	for _, r := range esheet.Groups[0].Rows {
		if r.Value == "record:t3" {
			hasT3 = true
		}
	}
	if !hasT3 {
		t.Errorf("the empty album's candidates hold no t3")
	}
	rec = h.do(postForm(emptyBoard+"/add", sess, url.Values{}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != emptyBoard {
		t.Fatalf("empty add: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if body, _, ok := app.servers["nextcloud"].Object(albumAls + "empty.ics"); !ok || strings.Contains(body, "RELATED-TO") {
		t.Errorf("an add of nothing changed the album: %q", body)
	}
	rec = h.do(postForm(emptyBoard+"/add", sess, url.Values{"add": {"record:t3"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != emptyBoard {
		t.Fatalf("empty add t3: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	epat := albumReady(t, app, emptyBoard)
	if epat.Subtitle != "album · 1 material" {
		t.Errorf("empty album after the add = %q", epat.Subtitle)
	}

	// The server refuses the write (403): the album's page with the reason,
	// and the record is as it was.
	denied := albumFixtureApp(t, true)
	denied.servers["nextcloud"].Refuse("PUT", http.StatusForbidden, "")
	dboard := albumSheetsBoard(t, denied)
	rec = denied.h.do(postForm(dboard+"/add", denied.sess, url.Values{"add": {"record:t3"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("refused add: %d %s", rec.Code, rec.Body.String())
	}
	dpage := decode[view.AlbumPage](t, rec)
	if albumNotice(dpage.Notices, "This account can read here but not write") == nil {
		t.Errorf("refused add notices = %+v", dpage.Notices)
	}
	if body, _, ok := denied.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok || len(albumICSLinkKeys(body)) != 15 {
		t.Errorf("a refused add changed the album")
	}
}

// The Arrange album sheet (s-album-19): the materials in the album's own
// order; the POST lays the sent values first and keeps the rest in their
// order; a material held by a LINK becomes a child link, and links that are
// no material stay.
func TestAlbumArrangeSheetAndApply(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/arrange"

	sheet := decode[view.AlbumArrangeSheet](t, h.do(get(address, sess)))
	if sheet.Title != "Arrange album" || sheet.Subject != "nextcloud · Альбомы / Друзья" || sheet.Rubric != "In this order" || sheet.Under != nil {
		t.Errorf("sheet head = %+v", sheet)
	}
	wantValues := []string{
		"file:/alice/files/Сканы/объект-1.jpg", "card:card1", "card:card2", "card:card3", "letter:letter1@example.org",
		"record:ev2", "record:n1", "record:t2", "file:/alice/files/Сканы/плакат.png", "file:/alice/files/Сканы/отчёт-июль.pdf",
		"file:/alice/files/Сканы", "record:t1", "record:ev1", "letter:letter2@example.org", "record:n2",
	}
	wantTitles := []string{
		"объект-1.jpg", "Анна Ковалёва", "Артём Белов", "Алексей Смирнов", "Вёрстка сборника: правки и встреча в четверг",
		"Синк-ап по релизу", "Заметка со встречи 10.08", "Собрать чемодан", "плакат.png", "отчёт-июль.pdf", "Сканы",
		"Продлить страховку", "Ретро спринта", "Смета по второму этапу", "Что почитать про CRDT",
	}
	if len(sheet.Rows) != len(wantValues) {
		t.Fatalf("rows = %d, want %d", len(sheet.Rows), len(wantValues))
	}
	for i, want := range wantValues {
		if sheet.Rows[i].Value != want || string(sheet.Rows[i].Item.Title) != wantTitles[i] || sheet.Rows[i].Item.Href == "" {
			t.Errorf("row %d = value %q title %q, want %q %q", i, sheet.Rows[i].Value, sheet.Rows[i].Item.Title, want, wantTitles[i])
		}
	}
	apply, cancel := actionByID(sheet.Actions, "album.arrange.apply"), actionByID(sheet.Actions, "album.arrange.cancel")
	if apply == nil || apply.Label != "Apply" || apply.Method != "POST" || !apply.Primary || !apply.Enabled || !apply.Submits ||
		cancel == nil || cancel.Label != "Cancel" || cancel.Href != board || cancel.Method != "GET" || !cancel.Enabled {
		t.Errorf("actions = %+v", sheet.Actions)
	}
	if sheet.Form.Action != address || sheet.Form.Method != "POST" || len(sheet.Form.Sets) != 1 || len(sheet.Form.Sets[0].Rows) != 1 || formRowOf(sheet.Form, "_csrf") == nil {
		t.Errorf("form = %+v", sheet.Form)
	}

	rec := h.do(postForm(address, sess, url.Values{"m": {"record:n2", "record:t2", "bogus", "file:/alice/files/Сканы/плакат.png", "record:n2"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
		t.Fatalf("arrange: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	if !ok {
		t.Fatalf("the album is gone after arranging")
	}
	wantOrder := []string{
		"record:n2", "record:t2", "file:/alice/files/Сканы/плакат.png",
		"file:/alice/files/Сканы/объект-1.jpg", "card:card1", "card:card2", "card:card3", "letter:letter1@example.org",
		"record:ev2", "record:n1", "file:/alice/files/Сканы/отчёт-июль.pdf", "file:/alice/files/Сканы",
		"record:t1", "record:ev1", "letter:letter2@example.org",
	}
	if got := albumICSLinkKeys(body); !slices.Equal(got, wantOrder) {
		t.Errorf("order after arranging =\n %v\nwant %v", got, wantOrder)
	}
	mosaic := decode[view.AlbumPage](t, albumSettled(t, app, board+"?view=mosaic"))
	if mosaic.Mosaic == nil || len(mosaic.Mosaic.Tiles) != 15 ||
		mosaic.Mosaic.Tiles[0].Item.Title != "Что почитать про CRDT" || mosaic.Mosaic.Tiles[1].Item.Title != "Собрать чемодан" ||
		mosaic.Mosaic.Tiles[2].Item.Title != "плакат.png" {
		t.Errorf("mosaic after arranging = %+v", mosaic.Mosaic)
	}

	// A form with no values changes nothing.
	before := body
	rec = h.do(postForm(address, sess, url.Values{}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
		t.Fatalf("arrange without m: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if after, _, _ := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); after != before {
		t.Errorf("an arrange without m changed the album")
	}

	// A material the album holds by a LINK, with a RELATED-TO that is no
	// material: the arrange sees the material last; the applied order makes
	// it a child link, and the other relation stays after the materials.
	linked := albumFixtureApp(t, true)
	seeded := strings.Replace(albumDruzya, "RELATED-TO;RELTYPE=CHILD;VALUE=URI:urn:uuid:card2\n",
		"RELATED-TO;RELTYPE=PARENT:roditel\nLINK;LINKREL=related;VALUE=URI;LABEL=Анна:urn:uuid:card2\n", 1)
	linked.servers["nextcloud"].Seed(albumAls+"druzya.ics", ics(seeded))
	lboard := albumSheetsBoard(t, linked)
	lsheet := decode[view.AlbumArrangeSheet](t, linked.h.do(get(lboard+"/arrange", linked.sess)))
	if len(lsheet.Rows) != 15 || lsheet.Rows[14].Value != "card:card2" || string(lsheet.Rows[14].Item.Title) != "Артём Белов" {
		t.Fatalf("rows with a LINK material = %d, last %+v", len(lsheet.Rows), lsheet.Rows)
	}
	rec = linked.h.do(postForm(lboard+"/arrange", linked.sess, url.Values{"m": {"card:card2"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("arrange card2: %d %s", rec.Code, rec.Body.String())
	}
	body, _, _ = linked.servers["nextcloud"].Object(albumAls + "druzya.ics")
	keys := albumICSLinkKeys(body)
	if len(keys) != 15 || keys[0] != "card:card2" {
		t.Errorf("links after arranging card2 = %v", keys)
	}
	plain := unfolded(body)
	if strings.Contains(plain, "LINK;LINKREL=related") {
		t.Errorf("the material's LINK stays after it became a child:\n%s", plain)
	}
	var related []string
	for _, line := range strings.Split(plain, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "RELATED-TO") {
			related = append(related, line)
		}
	}
	if len(related) != 16 || related[15] != "RELATED-TO;RELTYPE=PARENT:roditel" || !strings.Contains(related[0], "card2") {
		t.Errorf("RELATED-TO after arranging card2 = %v", related)
	}
	lpage := albumReady(t, linked, lboard)
	if lpage.Subtitle != "album · 15 materials" {
		t.Errorf("page after arranging card2 = %q", lpage.Subtitle)
	}
}

// The album's page after step 2: Add (primary, with its arrow), Edit and
// the menu's Arrange, Move, Copy, Delete album are on; Export, Publish a
// link and the Add arrow's items are off with their reasons; in an empty
// album Add stands in the empty state, on.
func TestAlbumPageAfterStep(t *testing.T) {
	app := albumFixtureApp(t, true)
	board := albumSheetsBoard(t, app)
	page := albumReady(t, app, board)

	add, edit := actionByID(page.Actions, "album.add"), actionByID(page.Actions, "album.edit")
	if add == nil || !add.Enabled || add.Reason != "" || !add.Primary || add.Target != "sheet" || add.Href != board+"/add" || len(add.Arrow) != 6 {
		t.Errorf("Add = %+v", add)
	}
	if add != nil {
		for _, it := range add.Arrow {
			if it.Enabled || it.Reason != "Creating material from an album comes in the next step." {
				t.Errorf("arrow item %s = %+v", it.ID, it.Action)
			}
		}
	}
	if edit == nil || !edit.Enabled || edit.Reason != "" || edit.Target != "sheet" || edit.Href != board+"/edit" {
		t.Errorf("Edit = %+v", edit)
	}
	menu := map[string]view.MenuItem{}
	for _, m := range page.Menu {
		menu[m.ID] = m
	}
	for id, sub := range map[string]string{"album.arrange": "arrange", "album.move": "move", "album.copy": "copy", "album.delete": "delete"} {
		m, ok := menu[id]
		if !ok || !m.Enabled || m.Reason != "" || m.Method != "GET" || m.Href != board+"/"+sub || m.Target != "sheet" {
			t.Errorf("menu %s = %+v", id, m)
		}
	}
	if m := menu["album.delete"]; !m.Danger || !m.Separator {
		t.Errorf("Delete album = %+v", m)
	}
	for _, id := range []string{"album.export", "publish"} {
		if m, ok := menu[id]; !ok || m.Enabled || m.Reason == "" {
			t.Errorf("menu %s = %+v", id, m)
		}
	}

	emptyBoard := app.listPath(t, "albums", "als") + "/empty"
	empty := albumReady(t, app, emptyBoard)
	if actionByID(empty.Actions, "album.add") != nil {
		t.Errorf("the empty album's head holds Add: %+v", empty.Actions)
	}
	if e := actionByID(empty.Actions, "album.edit"); e == nil || !e.Enabled || e.Href != emptyBoard+"/edit" || e.Target != "sheet" {
		t.Errorf("empty Edit = %+v", e)
	}
	if actionByID(empty.Actions, "album.print") == nil {
		t.Errorf("empty Print is gone: %+v", empty.Actions)
	}
	if empty.Empty == nil || len(empty.Empty.Actions) != 1 {
		t.Fatalf("empty notice = %+v", empty.Empty)
	}
	if ea := empty.Empty.Actions[0]; ea.ID != "album.add" || !ea.Enabled || ea.Reason != "" || !ea.Primary || ea.Target != "sheet" || ea.Href != emptyBoard+"/add" || len(ea.Arrow) != 6 {
		t.Errorf("empty Add = %+v", ea)
	}
}
