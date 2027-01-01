package web_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Remove from album (C-5.10, s-album-10): the selection of the album's list
// by date — the selection form, the ticks and the bar — and the POST that
// takes the ticked links out of the album's record. The materials stay in
// their own collections and the rest of the links keep their order.
func TestAlbumRemove(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/remove"

	// The list by date without a selection: no form, no ticks, no bar
	// (s-album-3).
	plain := decode[view.AlbumPage](t, h.do(get(board+"?view=date", sess)))
	if plain.Date == nil {
		t.Fatalf("no date view: %+v", plain)
	}
	if plain.Date.Select != nil || plain.Date.Selected != 0 || plain.Date.SelectField != "" {
		t.Errorf("the plain list carries a selection: select %+v, selected %d, field %q", plain.Date.Select, plain.Date.Selected, plain.Date.SelectField)
	}
	for _, g := range plain.Date.Groups {
		for _, r := range g.Rows {
			if r.Selected || r.Value != "" {
				t.Errorf("the plain row %q is ticked: %+v", r.Title, r)
			}
		}
	}
	if rm := actionByID(plain.Date.Bar.Actions, "album.remove"); rm == nil || rm.Label != "Remove from album" || rm.Method != "POST" || rm.Primary || !rm.Enabled || !rm.Submits || !rm.Plain {
		t.Errorf("Remove from album = %+v", rm)
	}

	// One row ticked (s-album-10): the form posting to the remove address, the
	// bar's operation, Select all and Clear selection; every row says its
	// value, the ticked one is marked.
	sel := decode[view.AlbumPage](t, h.do(get(board+"?view=date&select=letter:letter1@example.org", sess)))
	d := sel.Date
	if d == nil || d.Select == nil || d.Selected != 1 || d.SelectField != "item" {
		t.Fatalf("selection = %+v", d)
	}
	if d.Select.Action != address || d.Select.Method != "POST" || d.Select.Target != "main" || d.Select.Select != board+"?view=date" ||
		len(d.Select.Sets) != 1 || formRowOf(*d.Select, "_csrf") == nil {
		t.Errorf("selection form = %+v", d.Select)
	}
	all, clear := actionByID(d.Select.Actions, "album.select.all"), actionByID(d.Select.Actions, "album.select.clear")
	if len(d.Select.Actions) != 2 || all == nil || all.Label != "Select all" || all.Pick != "all" || all.Icon != "i-selectall" || all.Href != "" || !all.Enabled ||
		clear == nil || clear.Label != "Clear selection" || clear.Pick != "none" || clear.Icon != "i-close" || clear.Href != "" || !clear.Enabled {
		t.Errorf("selection actions = %+v", d.Select.Actions)
	}
	var ticked []string
	rows := 0
	for _, g := range d.Groups {
		for _, r := range g.Rows {
			if r.Value == "" {
				t.Errorf("row %q has no value", r.Title)
			}
			rows++
			if r.Selected {
				ticked = append(ticked, r.Value)
			}
		}
	}
	if !slices.Equal(ticked, []string{"letter:letter1@example.org"}) || rows != 15 {
		t.Errorf("ticked = %v over %d rows", ticked, rows)
	}

	// A value the list does not show is no selection.
	bogus := decode[view.AlbumPage](t, h.do(get(board+"?view=date&select=bogus", sess)))
	if bogus.Date.Select != nil || bogus.Date.Selected != 0 {
		t.Errorf("a bogus select drew a selection: %+v", bogus.Date.Select)
	}

	// Two links out: the letter and the task. An unknown, a malformed and a
	// missing value are skipped; the rest keep their order, and the materials
	// stay in their own collections — the Add sheet finds them again.
	rec := h.do(postForm(address, sess, url.Values{"item": {"letter:letter1@example.org", "record:t1", "bogus", "letter:", "record:nope"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
		t.Fatalf("remove: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	if !ok {
		t.Fatalf("the album is gone after removing")
	}
	wantLinks := []string{
		"file:/alice/files/Сканы/объект-1.jpg", "card:card1", "card:card2", "card:card3",
		"record:ev2", "record:n1", "record:t2",
		"file:/alice/files/Сканы/плакат.png", "file:/alice/files/Сканы/отчёт-июль.pdf", "file:/alice/files/Сканы",
		"record:ev1", "letter:letter2@example.org", "record:n2",
	}
	if got := albumICSLinkKeys(body); !slices.Equal(got, wantLinks) {
		t.Errorf("links after removing =\n %v\nwant %v", got, wantLinks)
	}
	if page := albumReady(t, app, board); page.Subtitle != "album · 13 materials" {
		t.Errorf("page after removing = %q", page.Subtitle)
	}
	again := decode[view.AlbumAddSheet](t, h.do(get(board+"/add", sess)))
	var found []string
	for _, g := range again.Groups {
		for _, r := range g.Rows {
			found = append(found, r.Value)
		}
	}
	slices.Sort(found)
	if !slices.Equal(found, []string{"letter:letter1@example.org", "record:t1", "record:t3", "record:t4"}) {
		t.Errorf("the materials of the removed links are gone: %v", found)
	}

	// Nothing to remove, or a value the album does not hold: the page again
	// and the record as it was.
	before := body
	same, _, _ := app.servers["nextcloud"].Object(albumAls + "druzya.ics")
	for _, vals := range []url.Values{{}, {"item": {"bogus"}}, {"item": {"letter:letter1@example.org"}}} {
		rec = h.do(postForm(address, sess, vals))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != board {
			t.Fatalf("remove %v: %d %q %s", vals, rec.Code, rec.Header().Get("Location"), rec.Body.String())
		}
	}
	if after, _, _ := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); after != same || before == "" {
		t.Errorf("a remove of nothing changed the album:\n%q", after)
	}

	// A material the album holds by a LINK goes out with its LINK; the
	// RELATED-TO that is no material stays.
	linked := albumFixtureApp(t, true)
	seeded := strings.Replace(albumDruzya, "RELATED-TO;RELTYPE=CHILD:ev2\n",
		"RELATED-TO;RELTYPE=PARENT:roditel\nLINK;LINKREL=related;VALUE=URI;LABEL=Синк:urn:uuid:card2\n", 1)
	seeded = strings.Replace(seeded, "RELATED-TO;RELTYPE=CHILD;VALUE=URI:urn:uuid:card2\n", "", 1)
	linked.servers["nextcloud"].Seed(albumAls+"druzya.ics", ics(seeded))
	lboard := albumSheetsBoard(t, linked)
	rec = linked.h.do(postForm(lboard+"/remove", linked.sess, url.Values{"item": {"card:card2", "record:ev2"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != lboard {
		t.Fatalf("remove of a LINK material: %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	lbody, _, ok := linked.servers["nextcloud"].Object(albumAls + "druzya.ics")
	if !ok {
		t.Fatalf("the album is gone after removing a LINK material")
	}
	plainICS := unfolded(lbody)
	if strings.Contains(plainICS, "LINK;LINKREL=related") || strings.Contains(plainICS, "card2") || strings.Contains(plainICS, ":ev2") {
		t.Errorf("the removed links stay:\n%s", plainICS)
	}
	if !strings.Contains(plainICS, "RELATED-TO;RELTYPE=PARENT:roditel") {
		t.Errorf("a relation that is no material was removed:\n%s", plainICS)
	}

	// The server refuses the write (403): the album's page with the reason,
	// and the record as it was.
	denied := albumFixtureApp(t, true)
	denied.servers["nextcloud"].Refuse("PUT", http.StatusForbidden, "")
	dboard := albumSheetsBoard(t, denied)
	rec = denied.h.do(postForm(dboard+"/remove", denied.sess, url.Values{"item": {"record:t1"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("refused remove: %d %s", rec.Code, rec.Body.String())
	}
	dpage := decode[view.AlbumPage](t, rec)
	if albumNotice(dpage.Notices, "This account can read here but not write") == nil {
		t.Errorf("refused remove notices = %+v", dpage.Notices)
	}
	if body, _, ok := denied.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok || len(albumICSLinkKeys(body)) != 15 {
		t.Errorf("a refused remove changed the album")
	}
}

// A remove asks an album alone: another UID, a task without Carrel's field,
// a collection that holds no tasks — 404.
func TestAlbumRemoveNotFound(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	als, dela, kontakty := app.listPath(t, "albums", "als"), app.listPath(t, "albums", "dela"), app.listPath(t, "albums", "kontakty")
	for _, path := range []string{als + "/nope/remove", als + "/t1/remove", dela + "/t1/remove", kontakty + "/card1/remove"} {
		if rec := h.do(postForm(path, sess, url.Values{"item": {"record:t1"}})); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: %d, want 404", path, rec.Code)
		}
	}
	if body, _, ok := app.servers["nextcloud"].Object(albumAls + "druzya.ics"); !ok || len(albumICSLinkKeys(body)) != 15 {
		t.Errorf("a remove of something that is no album changed the album")
	}
}
