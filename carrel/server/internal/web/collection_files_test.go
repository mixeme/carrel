package web_test

import (
	"net/url"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 15 (finding 42): runFiles picked the name of the
// new folder by a PROPFIND, then CopyTree began with MKCOL; when another
// client made the same name between the two, MKCOL answered 405 and the
// handler deleted what stood there — the other client's folder, with
// everything in it. The check of the plan: a folder with files made on the
// destination between the look-up and the copy stays, and nothing of it is
// lost.
func TestAFolderMadeMeanwhileOnTheDestinationIsNotDeleted(t *testing.T) {
	f := calendarFixture(t, nil)
	_, vpsID := fileStorage(t, f, "vps", "trip")
	nas, nasID := fileStorage(t, f, "nas", "Archive")
	dest := davtest.FileRoot + "trip/"
	q := url.Values{"a": {vpsID}, "c": {davtest.FileRoot + "trip/"}}
	sheet := decode[view.CollectionMoveSheet](t, f.h.do(get("/app/collections/move?"+q.Encode(), f.sess)))
	if len(sheet.Actions) == 0 || !sheet.Actions[0].Enabled {
		t.Fatalf("Move = %+v", sheet.Actions)
	}

	// The copy's MKCOL hangs: the name was looked up free, and this folder
	// appears at the destination while the MKCOL is on its way.
	release := nas.Stall("MKCOL")
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.h.do(postForm(sheet.Form.Action, f.sess, url.Values{"to": {nasID}}))
	}()
	deadline := time.Now().Add(20 * time.Second)
	for nas.CountRequests("MKCOL", dest) == 0 {
		if time.Now().After(deadline) {
			release()
			t.Fatal("the move never sent its MKCOL")
		}
		time.Sleep(20 * time.Millisecond)
	}
	nas.SeedFolder(dest)
	nas.SeedFile(dest+"keep.txt", "made by another client")
	nas.SeedFile(dest+"also.txt", "and this one")
	release()
	<-done

	if got, ok := nas.File(dest + "keep.txt"); !ok || got != "made by another client" {
		t.Errorf("the other client's folder was deleted: keep.txt = %q (%v), names %v", got, ok, nas.Names(davtest.FileRoot))
	}
	if got, ok := nas.File(dest + "also.txt"); !ok || got != "and this one" {
		t.Errorf("the other client's folder was deleted: also.txt = %q (%v)", got, ok)
	}
}
