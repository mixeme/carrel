package web_test

import (
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// The selection address answers the same page as a fragment (Typecase's
// note 292, C-7.1): the picture with the ticks of the names given, the bar
// counted, the form's selection address and zone, and the operations of the
// bar. Empty, the picture has nothing selected — the client prints the bar
// with NoScript from Bar.Selected.
func TestTheSelectionAddressAnswersItsFragment(t *testing.T) {
	f := filesFixture(t, true)
	for _, name := range []string{"a.txt", "b.txt", "c.md"} {
		f.srv.SeedFile(filesDocs+name, name)
	}
	f.srv.SeedFolder(filesDocs + "sub/")
	here := f.at("")
	type answer struct {
		Target string         `json:"target"`
		Body   view.FilesPage `json:"body"`
	}
	got := decode[answer](t, f.h.do(fragment(get(here+"?item=a.txt&item=b.txt", f.sess), "main")))
	if got.Target != "main" || got.Body.Bar.Selected != 2 || got.Body.Bar.SelectedSize == "" ||
		!fileRow(t, got.Body, "a.txt").Selected || !fileRow(t, got.Body, "b.txt").Selected || fileRow(t, got.Body, "c.md").Selected {
		t.Fatalf("answer %q: selected %d, %qh, rows %+v", got.Target, got.Body.Bar.Selected, got.Body.Bar.SelectedSize, got.Body.Rows)
	}
	if got.Body.Select == nil || got.Body.Select.Target != "main" || got.Body.Select.Select != here {
		t.Fatalf("selection form = %+v, want the selection address %q answering main", got.Body.Select, here)
	}
	if a := actionByID(got.Body.Select.Actions, "files.select.all"); a == nil || a.Pick != "all" || a.Href == "" {
		t.Errorf("Select all = %+v, want Pick all with its address kept", a)
	}
	if a := actionByID(got.Body.Select.Actions, "files.select.clear"); a == nil || a.Pick != "none" || a.Href == "" {
		t.Errorf("Clear selection = %+v, want Pick none with its address kept", a)
	}

	empty := decode[answer](t, f.h.do(fragment(get(here+"?filter=txt", f.sess), "main")))
	if empty.Body.Bar.Selected != 0 || len(empty.Body.Select.Actions) != 0 || empty.Body.Select.Select != here+"?filter=txt" {
		t.Fatalf("empty selection: selected %d, actions %+v, select %q", empty.Body.Bar.Selected, empty.Body.Select.Actions, empty.Body.Select.Select)
	}
}

// The mail folder's selection address is the folder without «letter», with
// «shown» kept, answering main; the letters ticked by «letter» and the bar
// counted. The operations of the bar send the form the plain way: their
// answer is a redirect (303), not a fragment.
func TestTheMailSelectionAnswersItsFragment(t *testing.T) {
	h, alice, _ := foldersHome(t)
	name := "Стройка"
	href := "/app/mail/home/" + url.PathEscape(name)
	page := folderPage(t, h, alice, name)
	if page.SelectField != "letter" || page.Select == nil || page.Select.Target != "main" || page.Select.Select != href {
		t.Fatalf("selection form = %+v, field %q; want the folder %q answering main", page.Select, page.SelectField, href)
	}
	if a := actionByID(page.Select.Actions, "mail.select.all"); a == nil || a.Pick != "all" || a.Href == "" {
		t.Fatalf("Select all = %+v, want Pick all with its address kept", a)
	}
	uid := page.Rows[0].UID
	type answer struct {
		Target string              `json:"target"`
		Body   view.MailFolderPage `json:"body"`
	}
	got := decode[answer](t, h.do(fragment(get(href+"?shown=100&letter="+uid, alice), "main")))
	if got.Target != "main" || got.Body.Selected != 1 || got.Body.SelectedSize == "" || !got.Body.Rows[0].Selected {
		t.Fatalf("answer %q: selected %d, rows %+v", got.Target, got.Body.Selected, got.Body.Rows)
	}
	if got.Body.Select == nil || got.Body.Select.Target != "main" || strings.Contains(got.Body.Select.Select, "letter=") || !strings.Contains(got.Body.Select.Select, "shown=100") {
		t.Fatalf("selection form = %+v, want the folder with shown kept and no letter", got.Body.Select)
	}
	if a := actionByID(got.Body.Select.Actions, "mail.select.clear"); a == nil || a.Pick != "none" {
		t.Errorf("Clear selection = %+v, want Pick none", a)
	}
	if a := actionByID(got.Body.Select.Actions, "mail.select.all"); a == nil || a.Pick != "all" {
		t.Errorf("Select all = %+v, want Pick all", a)
	}
	for _, id := range []string{"mail.read", "mail.unread", "mail.flag"} {
		a := actionByID(got.Body.Actions, id)
		if a == nil || !a.Plain || a.Target != "" {
			t.Errorf("%s = %+v, want a plain send (its answer is a redirect)", id, a)
		}
	}
	for _, it := range actionByID(got.Body.Actions, "mail.move").Arrow {
		if !it.Plain || it.Target != "" {
			t.Errorf("Move to «%s» = %+v, want a plain send", it.Label, it.Action)
		}
	}
}

// Записка 291: a tag in a row of a list whose rows open in the panel and
// the items of a row's menu that are plain moves name no zone themselves
// (Plain) where the list would give them the panel's; the items that open
// a sheet name it (Target sheet) so the menu's zone does not carry them.
func TestRowTagsAndMenuItemsNameTheirOwnZone(t *testing.T) {
	f := calendarFixture(t, nil,
		"a.ics", ics("BEGIN:VTODO\nUID:a\nDTSTAMP:20260101T000000Z\nDUE:20260910T120000Z\nCATEGORIES:home\nSUMMARY:Groceries\nEND:VTODO"),
		"n.ics", ics("BEGIN:VJOURNAL\nUID:n\nDTSTAMP:20260101T000000Z\nDTSTART:20260905T100000Z\nCATEGORIES:home\nSUMMARY:Seeds\nEND:VJOURNAL"),
		"e.ics", ics("BEGIN:VEVENT\nUID:e\nDTSTAMP:20260101T000000Z\nDTSTART:20260908T100000Z\nCATEGORIES:home\nSUMMARY:Plumber\nEND:VEVENT"))
	tasks := decode[view.TasksPage](t, f.h.do(get(f.path("tasks"), f.sess)))
	if len(tasks.Groups) == 0 || len(tasks.Groups[0].Rows) == 0 {
		t.Fatalf("tasks = %+v", tasks.Groups)
	}
	row := tasks.Groups[0].Rows[0]
	if len(row.Tags) != 1 || !row.Tags[0].Plain {
		t.Errorf("task row tags = %+v, want a plain link of its own", row.Tags)
	}
	zone := func(menu []view.MenuItem, id string) (target string, plain bool, ok bool) {
		if it := menuItemOf(menu, id); it != nil {
			return it.Target, it.Plain, true
		}
		return "", false, false
	}
	for _, id := range []string{"record.open", "record.edit"} {
		if target, plain, ok := zone(row.Menu, id); !ok || !plain || target != "" {
			t.Errorf("row menu %s = target %q, plain %v (present %v); want a plain move", id, target, plain, ok)
		}
	}
	for _, id := range []string{"record.move", "record.delete"} {
		if target, plain, ok := zone(row.Menu, id); !ok || plain || target != "sheet" {
			t.Errorf("row menu %s = target %q, plain %v (present %v); want a sheet of its own", id, target, plain, ok)
		}
	}
	notes := decode[view.NotesPage](t, f.h.do(get(f.path("notes"), f.sess)))
	if len(notes.Groups) == 0 || len(notes.Groups[0].Rows) == 0 || len(notes.Groups[0].Rows[0].Tags) != 1 || !notes.Groups[0].Rows[0].Tags[0].Plain {
		t.Errorf("note row tags = %+v, want a plain link of its own", notes.Groups)
	}
	cal := f.path("calendar")
	agenda := decode[view.AgendaPage](t, f.h.do(get(cal+"?from=2026-09-07", f.sess)))
	if len(agenda.Days) == 0 || len(agenda.Days[0].Rows) == 0 || len(agenda.Days[0].Rows[0].Tags) != 1 || !agenda.Days[0].Rows[0].Tags[0].Plain {
		t.Errorf("agenda row tags = %+v", agenda.Days)
	}
}
