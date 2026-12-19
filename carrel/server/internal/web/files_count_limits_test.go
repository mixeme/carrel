package web_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/view"
)

// theFileRow is the row of the fixture's one file storage.
func theFileRow(t *testing.T, p view.ConnectionsPage) view.CollectionRow {
	t.Helper()
	for _, r := range fileRows(p) {
		return r
	}
	t.Fatal("no file row")
	return view.CollectionRow{}
}

// Review 15.12.2026, finding 15: the walk that counts a storage's files went
// without a limit on the folders or a deadline, so a huge tree meant hours of
// PROPFINDs in the background. It now stops at CARREL_FILES_MAX_ENTRIES
// folders and at CARREL_PROGRESS_TOTAL_TIMEOUT, and the row says why.
func TestTheFileWalkHasALimitAndADeadline(t *testing.T) {
	t.Run("folders", func(t *testing.T) {
		f := filesFixture(t, true)
		f.h.cfg.FilesMaxEntries = 5
		for i := 0; i < 20; i++ {
			f.srv.SeedFolder(fmt.Sprintf("%sd%d/", filesDocs, i))
		}
		f.h.do(get("/app/settings/connections", f.sess))
		deadline := time.Now().Add(10 * time.Second)
		for {
			r := theFileRow(t, decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess))))
			if !r.Counting {
				if r.Objects != nil || !strings.Contains(string(r.ObjectsNote), "Counting stopped") {
					t.Errorf("the walk over the limit: %+v", r)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("still counting: %+v", r)
			}
			// A session gets 120 requests a minute: poll well below it.
			time.Sleep(250 * time.Millisecond)
		}
	})

	t.Run("deadline", func(t *testing.T) {
		f := filesFixture(t, true)
		f.h.cfg.ProgressTotalTimeout = time.Second
		f.srv.SeedFile(filesDocs+"a.md", "a")
		f.srv.SeedFolder(filesDocs + "held/")
		f.srv.SeedFile(filesDocs+"held/b.md", "b")
		release := f.srv.StallAt(filesDocs + "held/")
		defer release()
		f.h.do(get("/app/settings/connections", f.sess))
		deadline := time.Now().Add(15 * time.Second)
		for {
			r := theFileRow(t, decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess))))
			if !r.Counting {
				if r.Objects != nil || !strings.Contains(string(r.ObjectsNote), "Counting stopped") {
					t.Errorf("the walk past its deadline: %+v", r)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the walk outlived its deadline: %+v", r)
			}
			time.Sleep(250 * time.Millisecond)
		}
	})
}
