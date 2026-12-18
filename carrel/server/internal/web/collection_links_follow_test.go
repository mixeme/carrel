package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 15 (finding 43): a folder-collection moved to
// another storage, or renamed, left the published links of the files in it
// at the old place — the guest read «No longer there» while Б41 of the spec
// (carrel-server.md) says a collection Carrel moved is opened by its link at
// the new place. runFiles and renameFileCollection did not call
// FollowPublished, unlike a move of a calendar in collectionMove.run. The
// check of the plan: publish a file inside the folder-collection, move it,
// then rename it — the link opens it at every new place.
func TestPublishedLinksFollowAFolderCollection(t *testing.T) {
	f := calendarFixture(t, nil)
	nas, nasID := fileStorage(t, f, "nas", "Docs")
	nas.SeedFolder(davtest.FileRoot + "trip/")
	nas.SeedFile(davtest.FileRoot+"trip/a.txt", "alpha")
	editBlob(t, f.h, f.sess, func(b *sealed.Blob) {
		b.Collections = append(b.Collections, sealed.Collection{AccountID: nasID, Path: davtest.FileRoot + "trip/", Name: "Trip", Kinds: []view.Kind{view.KindFile}})
	})
	_, vpsID := fileStorage(t, f, "vps", "Docs")

	// A file in the folder-collection is published.
	col := davtest.FileRoot + "trip/"
	link := publishLink(t, f, "/app/publish?"+url.Values{"k": {"files"}, "a": {nasID}, "c": {col}, "f": {"a.txt"}}.Encode(), false)

	// The folder-collection moves to vps.
	q := url.Values{"a": {nasID}, "c": {col}}
	sheet := decode[view.CollectionMoveSheet](t, f.h.do(get("/app/collections/move?"+q.Encode(), f.sess)))
	f.h.do(postForm(sheet.Form.Action, f.sess, url.Values{"to": {vpsID}}))
	if _, ok := nas.File(davtest.FileRoot + "trip/a.txt"); ok {
		t.Fatal("the folder was not moved")
	}
	if got := f.h.do(anon(link + "/download")); got.Code != http.StatusOK || got.Body.String() != "alpha" {
		t.Errorf("the link after the move: %d %q", got.Code, got.Body.String())
	}

	// The folder-collection on vps is renamed.
	blob := catalogOf(t, f)
	renamed, ok := blob.Collection(vpsID, davtest.FileRoot+"trip/")
	if !ok {
		t.Fatalf("the moved folder is not in the catalog: %+v", blob.CollectionsOf(vpsID))
	}
	page := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	var href string
	for _, acc := range page.Accounts {
		for _, row := range acc.Collections {
			if string(row.Path) == renamed.Path {
				href = menuHref(t, row.Menu, "collection.rename")
			}
		}
	}
	if href == "" {
		t.Fatal("no rename menu on the moved folder")
	}
	rec := f.h.do(postForm(href, f.sess, url.Values{"name": {"Excursion"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	if got := f.h.do(anon(link + "/download")); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "alpha") {
		t.Errorf("the link after the rename: %d %q", got.Code, got.Body.String())
	}
}
