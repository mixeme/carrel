package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// firstContactIDs are the names of the first n cards of a combined list.
func firstContactIDs(p view.ContactsListPage, n int) []string {
	var out []string
	for _, g := range p.Groups {
		for _, r := range g.Rows {
			if len(out) == n {
				return out
			}
			out = append(out, r.UID)
		}
	}
	return out
}

// firstAgendaIDs are the names of the first n events of a combined calendar,
// each once: a series stands in several days and is one record.
func firstAgendaIDs(p view.AgendaPage, n int) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range p.Days {
		for _, r := range d.Rows {
			if len(out) == n {
				return out
			}
			if r.UID == "" || seen[r.UID] {
				continue
			}
			seen[r.UID] = true
			out = append(out, r.UID)
		}
	}
	return out
}

// firstTaskIDs are the names of the first n tasks of a combined list.
func firstTaskIDs(p view.TasksPage, n int) []string {
	var out []string
	for _, g := range p.Groups {
		for _, r := range g.Rows {
			if len(out) == n {
				return out
			}
			if r.UID != "" {
				out = append(out, r.UID)
			}
		}
	}
	return out
}

// firstNoteIDs are the names of the first n notes of a combined notebook.
func firstNoteIDs(p view.NotesPage, n int) []string {
	var out []string
	for _, g := range p.Groups {
		for _, r := range g.Rows {
			if len(out) == n {
				return out
			}
			out = append(out, r.UID)
		}
	}
	return out
}

// posted sends a form of the selection bar and expects the list again.
func posted(t *testing.T, app *mockupApp, path string, form url.Values) {
	t.Helper()
	rec := app.h.do(postForm(path, app.sess, form))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body.String())
	}
}

// The list with ?select= answers with the same list: the rows ticked, the
// count, the bar of operations and the form of the selection (Typecase's
// notes 293, 294; s-contacts-39). With nothing ticked there are no operations
// of the bar and no Select all; ?item= names a tick as ?select= does.
func TestSelectionIsTheListsQuery(t *testing.T) {
	app := newMockupApp(t)
	page := combined(t, app.h, app.sess, "/app/contacts", contactsPoll)
	uids := firstContactIDs(page, 3)
	if len(uids) < 3 {
		t.Fatalf("cards of the set: %d", len(uids))
	}
	q := url.Values{"task": {page.Poll.TaskID}}
	for _, uid := range uids {
		q.Add("select", uid)
	}
	sel := decode[view.ContactsListPage](t, app.h.do(get("/app/contacts?"+q.Encode(), app.sess)))
	if sel.Selected != 3 {
		t.Errorf("Selected = %d, want 3", sel.Selected)
	}
	if sel.Select == nil || sel.Select.Target != "main" || sel.SelectField != "item" {
		t.Fatalf("the selection form = %+v, field %q", sel.Select, sel.SelectField)
	}
	if !strings.Contains(sel.Select.Select, "/app/contacts?") || strings.Contains(sel.Select.Select, "select=") {
		t.Errorf("Select = %q, want the list's own address without the selection", sel.Select.Select)
	}
	if len(sel.Select.Actions) != 2 || sel.Select.Actions[0].Pick != "all" || sel.Select.Actions[1].Pick != "none" {
		t.Fatalf("the selection form's actions = %+v", sel.Select.Actions)
	}
	if !strings.Contains(sel.Select.Actions[0].Href, "select=") {
		t.Errorf("Select all = %q, want every shown row ticked", sel.Select.Actions[0].Href)
	}
	ticked := 0
	for _, g := range sel.Groups {
		for _, r := range g.Rows {
			if r.Selected {
				ticked++
			}
		}
	}
	if ticked != 3 {
		t.Errorf("ticked rows = %d, want 3", ticked)
	}
	// The bar in the frame's order: Export works on any list; the sheets of
	// Move, Copy, Add to album and Publish come in the next step and are off
	// with their reasons.
	want := []struct {
		label string
		on    bool
	}{
		{"Move", false}, {"Copy", false}, {"Add to album", false},
		{"Export .vcf", true}, {"Publish a link", false}, {"Delete", true},
	}
	if len(sel.Actions) != len(want) {
		t.Fatalf("the bar's operations = %d, want %d", len(sel.Actions), len(want))
	}
	for i, w := range want {
		a := sel.Actions[i]
		if string(a.Label) != w.label || a.Enabled != w.on {
			t.Errorf("operation %d = %q enabled %v, want %q enabled %v", i, a.Label, a.Enabled, w.label, w.on)
		}
		if !a.Submits || a.Name != "op" {
			t.Errorf("operation %q is not a button of the selection form: %+v", a.Label, a)
		}
		if !w.on && a.Reason == "" {
			t.Errorf("operation %q is off without a reason", a.Label)
		}
	}
	one := url.Values{"task": {page.Poll.TaskID}, "item": {uids[0]}}
	named := decode[view.ContactsListPage](t, app.h.do(get("/app/contacts?"+one.Encode(), app.sess)))
	if named.Selected != 1 {
		t.Errorf("?item= one card: Selected = %d, want 1", named.Selected)
	}
	// Nothing ticked: the form stands (pages without a script ask it), the
	// bar has nothing to offer, Select all has nobody to tick.
	plain := decode[view.ContactsListPage](t, app.h.do(get("/app/contacts?task="+page.Poll.TaskID, app.sess)))
	if plain.Selected != 0 || plain.Select == nil || len(plain.Select.Actions) != 0 {
		t.Errorf("nothing ticked: Selected %d, form %+v", plain.Selected, plain.Select)
	}
}

// The operations of the selection bar (Typecase's note 294): done and undone
// mark every chosen task; export hands the records over in one file of the
// kind's format; delete removes them; a read-only list turns every writing
// operation off with a reason while export stays on.
func TestSelectionBarOperations(t *testing.T) {
	app := newMockupApp(t)
	page := combined(t, app.h, app.sess, "/app/tasks", func(p view.TasksPage) *view.PollBar { return p.Poll })
	type picked struct{ uid, href string }
	var chosen []picked
	for _, g := range page.Groups {
		for _, r := range g.Rows {
			if len(chosen) == 2 {
				break
			}
			if r.UID != "" {
				href := r.Page
				if href == "" {
					href = r.Href
				}
				if strings.Contains(href, r.UID) {
					chosen = append(chosen, picked{r.UID, href})
				}
			}
		}
	}
	if len(chosen) < 2 {
		t.Fatalf("open tasks to mark: %d", len(chosen))
	}
	status := func(href string) string {
		t.Helper()
		rec := app.h.do(get(href, app.sess))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", href, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "\"groups\"") {
			t.Fatalf("GET %s is a list, not the task: %.200s", href, rec.Body.String())
		}
		tp := decode[view.TaskPage](t, rec)
		for _, f := range tp.Fields {
			if string(f.Label) == "Status" {
				return string(f.Value)
			}
		}
		t.Fatalf("no Status field on %s", href)
		return ""
	}
	before := status(chosen[0].href)
	form := url.Values{"op": {"done"}}
	for _, c := range chosen {
		form.Add("item", c.uid)
	}
	posted(t, app, "/app/tasks/op", form)
	for _, c := range chosen {
		if got := status(c.href); got == before {
			t.Errorf("task %s after Mark as done: Status %q, want changed", c.uid, got)
		}
	}
	back := url.Values{"op": {"undone"}}
	for _, c := range chosen {
		back.Add("item", c.uid)
	}
	posted(t, app, "/app/tasks/op", back)
	for _, c := range chosen {
		if got := status(c.href); got != before {
			t.Errorf("task %s after Mark as not done: Status %q, want %q", c.uid, got, before)
		}
	}

	// Export of contacts is one .vcf file of every chosen card.
	cpage := combined(t, app.h, app.sess, "/app/contacts", contactsPoll)
	cuids := firstContactIDs(cpage, 2)
	cf := url.Values{"op": {"export"}}
	for _, uid := range cuids {
		cf.Add("item", uid)
	}
	rec := app.h.do(postForm("/app/contacts/op", app.sess, cf))
	if rec.Code != http.StatusOK {
		t.Fatalf("export contacts: %d %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, ".vcf") {
		t.Errorf("contacts export Content-Disposition = %q, want .vcf", cd)
	}
	if n := strings.Count(rec.Body.String(), "BEGIN:VCARD"); n != len(cuids) {
		t.Errorf("contacts export holds %d cards, want %d", n, len(cuids))
	}

	// Export of notes is one .md file of every chosen note; delete removes
	// the chosen note from its notebook.
	npage := combined(t, app.h, app.sess, "/app/notes", func(p view.NotesPage) *view.PollBar { return p.Poll })
	nuids := firstNoteIDs(npage, 2)
	nf := url.Values{"op": {"export"}}
	for _, uid := range nuids {
		nf.Add("item", uid)
	}
	nrec := app.h.do(postForm("/app/notes/op", app.sess, nf))
	if nrec.Code != http.StatusOK {
		t.Fatalf("export notes: %d %s", nrec.Code, nrec.Body.String())
	}
	if cd := nrec.Header().Get("Content-Disposition"); !strings.Contains(cd, ".md") {
		t.Errorf("notes export Content-Disposition = %q, want .md", cd)
	}
	if nrec.Body.Len() == 0 {
		t.Error("notes export is empty")
	}
	posted(t, app, "/app/notes/op", url.Values{"op": {"delete"}, "item": {nuids[0]}})
	again := combined(t, app.h, app.sess, "/app/notes?again=1", func(p view.NotesPage) *view.PollBar { return p.Poll })
	for _, g := range again.Groups {
		for _, r := range g.Rows {
			if r.UID == nuids[0] {
				t.Errorf("note %s is still in the list after Delete", nuids[0])
			}
		}
	}

	// A read-only list: every writing operation is off with a reason, Export
	// alone works.
	notes := combined(t, app.h, app.sess, "/app/notes", func(p view.NotesPage) *view.PollBar { return p.Poll })
	editBlob(t, app.h, app.sess, func(b *sealed.Blob) {
		for i := range b.Collections {
			if b.Collections[i].Has(view.KindNote) {
				b.Collections[i].ReadOnly = true
			}
		}
	})
	uid := firstNoteIDs(notes, 1)[0]
	ro := decode[view.NotesPage](t, app.h.do(get("/app/notes?task="+notes.Poll.TaskID+"&select="+url.QueryEscape(uid), app.sess)))
	if ro.Selected != 1 {
		t.Fatalf("read-only list: Selected = %d, want 1", ro.Selected)
	}
	for _, a := range ro.Actions {
		if string(a.Label) == "Export .md" {
			if !a.Enabled {
				t.Error("Export is off on a read-only list")
			}
			continue
		}
		if a.Enabled || a.Reason == "" {
			t.Errorf("read-only list: %q enabled %v, reason %q", a.Label, a.Enabled, a.Reason)
		}
	}
}

// «⋯» of an album's row is the album's own menu (s-album-17; Typecase's note
// 295), and the list on paper is the frame print-9: the heading, the places
// read, the foot saying how many are shown.
func TestAlbumRowMenuAndPaper(t *testing.T) {
	app := albumFixtureApp(t, true)
	page := decode[view.AlbumsPage](t, app.h.do(get("/app/albums", app.sess)))
	n := 0
	for _, g := range page.Groups {
		for _, r := range g.Rows {
			n++
			if len(r.Menu) == 0 {
				t.Errorf("album %q has no menu", r.Title)
				continue
			}
			labels := map[string]bool{}
			for _, it := range r.Menu {
				labels[string(it.Label)] = true
			}
			for _, want := range []string{"Arrange", "Move", "Copy", "Delete album"} {
				if !labels[want] {
					t.Errorf("album %q menu has no %q", r.Title, want)
				}
			}
			if !strings.HasPrefix(string(r.PaperLine), "album") {
				t.Errorf("album %q PaperLine = %q, want the word «album» and its tags", r.Title, r.PaperLine)
			}
		}
	}
	if n == 0 {
		t.Fatal("no albums in the list")
	}
	on := decode[view.AlbumsPage](t, app.h.do(get(onPaper("/app/albums"), app.sess)))
	if !on.Print.Paper {
		t.Fatal("?print=1 is not on paper")
	}
	if on.Print.Heading != "Albums · Combined album" {
		t.Errorf("print Heading = %q", on.Print.Heading)
	}
	if on.Print.Sources == "" {
		t.Error("print Sources are empty")
	}
	foot := string(on.Print.Foot)
	if !strings.HasPrefix(foot, "Carrel · albums · ") || !strings.Contains(foot, "4 of 4 shown") {
		t.Errorf("print Foot = %q", foot)
	}
}

// The album's row in the lists of other kinds (Typecase's notes 296 and
// 297; task 345): the search, the person's timeline and the card's «Related
// to» carry the album's row without a task's tick and without a badge after
// its name — the wire has no titleBadge field at all (note 297).
func TestAlbumMarkInLists(t *testing.T) {
	app := albumFixtureApp(t, true)
	// Search: «Друзья» found among the albums, in a group of its own.
	at := "/app/search?q=" + url.QueryEscape("Друзья")
	first := decode[view.SearchPage](t, app.h.do(get(at+"&again=1", app.sess)))
	if first.Poll.TaskID == "" {
		t.Fatal("the search asked nobody")
	}
	waitPoll(t, app.h, app.sess, first.Poll.TaskID, nil)
	searchRec := app.h.do(get(at, app.sess))
	search := decode[view.SearchPage](t, searchRec)
	if strings.Contains(searchRec.Body.String(), "titleBadge") {
		t.Errorf("the search carries a name badge (note 297): %s", searchRec.Body.String())
	}
	var albumRow *view.FindRow
	for i := range search.Results {
		if search.Results[i].Album {
			albumRow = &search.Results[i]
			break
		}
	}
	if albumRow == nil {
		t.Fatalf("no album row in the search: %+v", search.Results)
	}
	if albumRow.Done || albumRow.Progress != "" {
		t.Errorf("album row carries a task's tick: %+v", albumRow)
	}
	if string(albumRow.Detail) != "15 materials" {
		t.Errorf("album row Detail = %q, want 15 materials", albumRow.Detail)
	}
	segment := false
	for _, a := range search.Bar.Segments {
		if string(a.Label) == "Albums" {
			segment = true
		}
	}
	if !segment {
		t.Errorf("no Albums segment in the search: %+v", search.Bar.Segments)
	}

	// Timeline: Анна's card names the album (it links card1).
	card := app.listPath(t, "contacts", "kontakty") + "/card1"
	tlFirst := decode[view.ContactTimelinePage](t, app.h.do(get(card+"/timeline", app.sess)))
	if tlFirst.Poll.TaskID == "" {
		t.Fatal("the timeline gathered nothing")
	}
	waitPoll(t, app.h, app.sess, tlFirst.Poll.TaskID, nil)
	tlRec := app.h.do(get(card+"/timeline", app.sess))
	tl := decode[view.ContactTimelinePage](t, tlRec)
	if strings.Contains(tlRec.Body.String(), "titleBadge") {
		t.Errorf("the timeline carries a name badge (note 297): %s", tlRec.Body.String())
	}
	found := false
	for _, g := range tl.Groups {
		for _, r := range g.Rows {
			if !r.Album {
				continue
			}
			found = true
			if string(r.Why) != "15 materials" {
				t.Errorf("timeline album Why = %q, want 15 materials", r.Why)
			}
		}
	}
	if !found {
		t.Errorf("no album row in the timeline: %+v", tl.Groups)
	}

	// Related to: a record that names the album by RELATED-TO shows the
	// album's row with its mark and without a tick. «Дела» holds the task
	// and the album it names.
	nc := app.servers["nextcloud"]
	relAlbum := "BEGIN:VTODO\nUID:relalb\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260801T090000Z\nSUMMARY:Связанный альбом\nX-CARREL-ALBUM-COLOR:#4a6b52\nEND:VTODO"
	nc.Seed(albumDela+"relalb.ics", ics(relAlbum))
	nc.Seed(albumDela+"t2.ics", ics(strings.Replace(albumTask2, "END:VTODO", "RELATED-TO;RELTYPE=CHILD:relalb\nEND:VTODO", 1)))
	openList(t, app, "/app/tasks")
	taskCard := app.listPath(t, "tasks", "dela") + "/t2"
	rec := app.h.do(get(taskCard, app.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", taskCard, rec.Code, rec.Body.String())
	}
	tp := decode[view.TaskPage](t, rec)
	if strings.Contains(rec.Body.String(), "titleBadge") {
		t.Errorf("«Related to» carries a name badge (note 297): %s", rec.Body.String())
	}
	found = false
	for _, r := range tp.Related {
		if !r.Album {
			continue
		}
		found = true
	}
	if !found {
		t.Errorf("no album in Related to: %+v", tp.Related)
	}
}
