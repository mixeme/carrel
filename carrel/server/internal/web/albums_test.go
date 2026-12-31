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
func albumObject(t *testing.T, lines ...string) *model.Object {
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
	a := albumOf(albumObject(t,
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
	empty := albumOf(albumObject(t, "UID:album-2", "DTSTAMP:20261225T120000Z", "SUMMARY:Поездка"))
	if empty.Colour != "" || len(empty.Links) != 0 {
		t.Errorf("an empty album = %+v", empty)
	}
}

// Albums are read from every collection that holds tasks (the owner's
// decision of 27.12.2026, note 288): no mark tells one list from another. A
// list of tasks alone and a mixed calendar are both places an album lies in;
// an address book and a list the server no longer holds are not.
func TestAlbumsAreReadFromEveryListOfTasks(t *testing.T) {
	blob := sealed.Blob{
		Connections: []sealed.Connection{{ID: "a1", Server: "https://dav.example.org/"}},
		Collections: []sealed.Collection{
			{AccountID: "a1", Path: "/dela/", Name: "Дела", Kinds: []view.Kind{view.KindTask}},
			{AccountID: "a1", Path: "/work/", Name: "Работа", Kinds: []view.Kind{view.KindEvent, view.KindTask}},
			{AccountID: "a1", Path: "/book/", Name: "Book", Kinds: []view.Kind{view.KindContact}},
			{AccountID: "a1", Path: "/gone/", Name: "Было", Kinds: []view.Kind{view.KindTask}, Gone: true},
		},
	}
	var paths []string
	for _, o := range albumCollections(blob) {
		paths = append(paths, o.col.Path)
	}
	if strings.Join(paths, " ") != "/dela/ /work/" {
		t.Errorf("the collections albums are read from = %v", paths)
	}
}

// An album is the task that carries Carrel's own field (the owner's decision
// of 28.12.2026): the colour of its theme mark. A task with the standard's
// links and no field is another client's task — a parent with subtasks — and
// is no album.
func TestAnAlbumIsTheTaskWithCarrelsField(t *testing.T) {
	withField := albumObject(t, "UID:album-1", "DTSTAMP:20261225T120000Z", "SUMMARY:Ремонт офиса",
		"X-CARREL-ALBUM-COLOR:#4A6B52", "RELATED-TO;RELTYPE=CHILD:event-1")
	if !isAlbum(withField) {
		t.Error("a task with Carrel's field is not an album")
	}
	parent := albumObject(t, "UID:parent-1", "DTSTAMP:20261225T120000Z", "SUMMARY:Подготовить выставку",
		"RELATED-TO;RELTYPE=CHILD:sub-1", "RELATED-TO;RELTYPE=CHILD:sub-2", "RELATED-TO;RELTYPE=CHILD:sub-3")
	if isAlbum(parent) {
		t.Error("a parent task with subtasks is taken for an album")
	}
	plain := albumObject(t, "UID:t1", "DTSTAMP:20261225T120000Z", "SUMMARY:Buy milk")
	if isAlbum(plain) {
		t.Error("a plain task is taken for an album")
	}
}
