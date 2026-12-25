package user

import (
	"context"
	"testing"

	"carrel.dev/carrel/server/internal/crypt"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// albumFixture is a person with one connection holding a list of tasks, a
// mixed calendar and an address book.
func albumFixture(t *testing.T) (*fixture, string, string, [crypt.KeyLen]byte) {
	t.Helper()
	f := newFixture(t)
	id := f.setupAdmin(t)
	_, key, _, _ := f.svc.Authenticate(context.Background(), "admin", "password123")
	connID, err := f.svc.AddConnection(id, key, sealed.Connection{Server: "https://dav.example.org/", Login: "ann", Password: "x"},
		[]sealed.Collection{
			{Path: "/dela/", Name: "Дела", Kinds: []view.Kind{view.KindTask}, Components: []string{"VTODO"}},
			{Path: "/work/", Name: "Работа", Kinds: []view.Kind{view.KindEvent, view.KindTask}, Components: []string{"VEVENT", "VTODO"}},
			{Path: "/book/", Name: "Book", Kinds: []view.Kind{view.KindContact}},
		})
	if err != nil {
		t.Fatal(err)
	}
	return f, id, connID, key
}

// The album mark (docs/plan/server.md, «Альбомы»; the owner's decision of
// 25.12.2026) is Carrel's own: it lives in the blob, only a live list of
// tasks alone can hold it, and it is not an event of the account.
func TestTheAlbumMark(t *testing.T) {
	f, id, connID, key := albumFixture(t)
	marked := func(path string) bool {
		blob, _ := f.svc.Catalog(id, key)
		c, _ := blob.Collection(connID, path)
		return c.Album
	}
	before := len(f.st.Snapshot().Audit)

	if err := f.svc.SetCollectionAlbum(id, key, connID, "/dela/", true); err != nil {
		t.Fatal(err)
	}
	if !marked("/dela/") {
		t.Error("the list of tasks was not marked")
	}
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/work/", true); err != ErrNotAlbumList {
		t.Errorf("a mixed calendar: %v, want ErrNotAlbumList", err)
	}
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/book/", true); err != ErrNotAlbumList {
		t.Errorf("an address book: %v, want ErrNotAlbumList", err)
	}
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/none/", true); err != ErrNotFound {
		t.Errorf("a list the catalog does not hold: %v, want ErrNotFound", err)
	}
	if err := f.svc.SetCollectionAlbum(id, key, "no-connection", "/dela/", true); err != ErrNotFound {
		t.Errorf("a connection the catalog does not hold: %v, want ErrNotFound", err)
	}
	if marked("/work/") || marked("/book/") {
		t.Error("a refused mark was written")
	}
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/dela/", false); err != nil {
		t.Fatal(err)
	}
	if marked("/dela/") {
		t.Error("the mark was not taken off")
	}
	if n := len(f.st.Snapshot().Audit); n != before {
		t.Errorf("the journal grew by %v", f.st.Snapshot().Audit[before:])
	}
	// A list the server no longer holds is not marked either.
	if err := f.svc.ApplyRediscovery(id, key, connID, Rediscovery{Gone: []string{"/dela/"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/dela/", true); err != ErrNotAlbumList {
		t.Errorf("a gone list: %v, want ErrNotAlbumList", err)
	}
}

// The server never holds the mark, so re-discovery keeps it — unless the
// list no longer holds tasks alone: then it is a task list again.
func TestTheAlbumMarkSurvivesRediscovery(t *testing.T) {
	f, id, connID, key := albumFixture(t)
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/dela/", true); err != nil {
		t.Fatal(err)
	}
	tasks := sealed.Collection{Path: "/dela/", Name: "Дела, новое имя", Kinds: []view.Kind{view.KindTask}, Components: []string{"VTODO"}}
	if err := f.svc.ApplyRediscovery(id, key, connID, Rediscovery{Found: []sealed.Collection{tasks}}); err != nil {
		t.Fatal(err)
	}
	blob, _ := f.svc.Catalog(id, key)
	if c, _ := blob.Collection(connID, "/dela/"); !c.Album || c.Name != "Дела, новое имя" {
		t.Errorf("after re-discovery = %+v", c)
	}
	mixed := sealed.Collection{Path: "/dela/", Name: "Дела", Kinds: []view.Kind{view.KindEvent, view.KindTask}, Components: []string{"VEVENT", "VTODO"}}
	if err := f.svc.ApplyRediscovery(id, key, connID, Rediscovery{Found: []sealed.Collection{mixed}}); err != nil {
		t.Fatal(err)
	}
	blob, _ = f.svc.Catalog(id, key)
	if c, _ := blob.Collection(connID, "/dela/"); c.Album {
		t.Errorf("a list that holds events too is still marked: %+v", c)
	}
}

// A move carries the mark with the collection, as it carries the ticks; a
// copy is a new collection and is not marked.
func TestTheAlbumMarkGoesWithAMove(t *testing.T) {
	f, id, connID, key := albumFixture(t)
	if err := f.svc.SetCollectionAlbum(id, key, connID, "/dela/", true); err != nil {
		t.Fatal(err)
	}
	list := func(path string) sealed.Collection {
		return sealed.Collection{Path: path, Name: "Дела", Kinds: []view.Kind{view.KindTask}, Components: []string{"VTODO"}}
	}
	if err := f.svc.PlaceMovedCollection(id, key, connID, "/dela/", connID, list("/dela-2/"), true); err != nil {
		t.Fatal(err)
	}
	blob, _ := f.svc.Catalog(id, key)
	if _, old := blob.Collection(connID, "/dela/"); old {
		t.Error("the old entry is still in the catalog")
	}
	if c, _ := blob.Collection(connID, "/dela-2/"); !c.Album {
		t.Errorf("the moved list = %+v", c)
	}
	if err := f.svc.PlaceMovedCollection(id, key, connID, "/dela-2/", connID, list("/dela-3/"), false); err != nil {
		t.Fatal(err)
	}
	blob, _ = f.svc.Catalog(id, key)
	if c, _ := blob.Collection(connID, "/dela-3/"); c.Album {
		t.Errorf("the copy = %+v", c)
	}
}
