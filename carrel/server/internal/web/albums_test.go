package web

import (
	"reflect"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// albumTask parses one task as the server would hand it over.
func albumTask(t *testing.T, lines ...string) *model.Object {
	t.Helper()
	doc := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Other client//EN\nBEGIN:VTODO\n" + strings.Join(lines, "\n") + "\nEND:VTODO\nEND:VCALENDAR\n"
	obj, err := cal.Parse("/albomy/a1.ics", "e1", strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// An album is its task: the title and colour of the VTODO, and the links
// that lead to its material (docs/plan/server.md, «Альбомы»). A link that
// does not lead to material is not material.
func TestAnAlbumIsItsTaskWithItsLinks(t *testing.T) {
	a := albumOf(albumTask(t,
		"UID:album-1",
		"DTSTAMP:20261225T120000Z",
		"SUMMARY:Ремонт офиса",
		"X-CARREL-ALBUM-COLOR:#4A6B52",
		"RELATED-TO;RELTYPE=CHILD:event-1",
		"RELATED-TO;VALUE=URI;RELTYPE=CHILD:urn:uuid:4f2b7c9e",
		"RELATED-TO:parent-1",
		`LINK;LINKREL="related";VALUE=URI:urn:uuid:9c3d0a1e`,
		// As SoGo and iCloud write it back: no quotes, another order.
		`LINK;VALUE=URI;LINKREL=related:mid:20261120.4411@stroy.example`,
		`LINK;LINKREL="related";LABEL=Смета;VALUE=URI:https://cloud.example.org/s/%D0%A0%D0%B5%D0%BC%D0%BE%D0%BD%D1%82/`,
		`LINK;LINKREL="describedby";VALUE=URI:https://cloud.example.org/s/estimate.pdf`,
	))
	want := []albumLink{
		{Kind: albumRecord, Ref: "event-1"},
		{Kind: albumCard, Ref: "4f2b7c9e"},
		{Kind: albumCard, Ref: "9c3d0a1e"},
		{Kind: albumLetter, Ref: "20261120.4411@stroy.example"},
		{Kind: albumFile, Ref: "https://cloud.example.org/s/%D0%A0%D0%B5%D0%BC%D0%BE%D0%BD%D1%82/", Label: "Смета"},
	}
	if a.UID != "album-1" || a.Title != "Ремонт офиса" || a.Colour != "#4A6B52" {
		t.Errorf("album = %+v", a)
	}
	if !reflect.DeepEqual(a.Links, want) {
		t.Errorf("links = %+v, want %+v", a.Links, want)
	}
	// An album may hold nothing yet.
	empty := albumOf(albumTask(t, "UID:album-2", "DTSTAMP:20261225T120000Z", "SUMMARY:Поездка"))
	if empty.Colour != "" || len(empty.Links) != 0 {
		t.Errorf("an empty album = %+v", empty)
	}
}

// A list marked as albums leaves the Tasks section (Holds): it is not
// ticked into the combined list, takes no new task, has no row in the rail,
// and its tick stays as it was when the rail's form is sent whole.
func TestAMarkedListIsNotATaskList(t *testing.T) {
	blob := sealed.Blob{
		Connections: []sealed.Connection{{ID: "a1", Server: "https://dav.example.org/"}},
		Collections: []sealed.Collection{
			{AccountID: "a1", Path: "/dela/", Name: "Дела", Kinds: []view.Kind{view.KindTask}},
			{AccountID: "a1", Path: "/albomy/", Name: "Альбомы", Kinds: []view.Kind{view.KindTask}, Album: true},
			{AccountID: "a1", Path: "/work/", Name: "Работа", Kinds: []view.Kind{view.KindEvent, view.KindTask}},
		},
		Selected: []sealed.Selection{
			{Kind: view.KindTask, AccountID: "a1", Path: "/dela/"},
			{Kind: view.KindTask, AccountID: "a1", Path: "/albomy/"},
			{Kind: view.KindTask, AccountID: "a1", Path: "/work/"},
		},
	}
	var tickedPaths []string
	for _, c := range ticked(blob, view.KindTask) {
		tickedPaths = append(tickedPaths, c.Path)
	}
	if strings.Join(tickedPaths, " ") != "/dela/ /work/" {
		t.Errorf("ticked = %v", tickedPaths)
	}
	if o, ok := firstWritable(blob, view.KindTask); !ok || o.col.Path != "/dela/" {
		t.Errorf("first writable = %+v, %v", o.col, ok)
	}
	if lists := albumLists(blob); len(lists) != 1 || lists[0].col.Path != "/albomy/" {
		t.Errorf("album lists = %+v", lists)
	}
	// Only the marked list is ticked here, so no row is counted and the
	// rail needs no session: it must not show that list at all.
	quiet := blob
	quiet.Selected = []sealed.Selection{{Kind: view.KindTask, AccountID: "a1", Path: "/albomy/"}}
	sections, live, on := (&Server{}).railSections(nil, quiet, recordKinds["tasks"], nil, nil)
	var labels []string
	for _, sec := range sections {
		for _, row := range sec.Rows {
			labels = append(labels, string(row.Label))
		}
	}
	if strings.Join(labels, " ") != "Дела Работа" || live != 2 || on != 0 {
		t.Errorf("rail = %v, live %d, on %d", labels, live, on)
	}
	kept := hiddenTicks(blob, recordKinds["tasks"], []sealed.Selection{{Kind: view.KindTask, AccountID: "a1", Path: "/dela/"}})
	if len(kept) != 1 || kept[0].Path != "/albomy/" {
		t.Errorf("kept ticks = %+v", kept)
	}
	if got := hiddenTicks(blob, recordKinds["calendar"], nil); got != nil {
		t.Errorf("kept ticks of another kind = %+v", got)
	}
}
