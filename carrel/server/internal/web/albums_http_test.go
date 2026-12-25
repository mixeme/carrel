package web_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/view"
)

// A list marked as albums leaves the Tasks section (docs/plan/server.md,
// «Альбомы»; the owner's decision of 25.12.2026): its tasks are not in the
// combined list, the rail has no row of it, and neither the list nor a task
// of it opens under /app/tasks — it is no task list.
func TestAMarkedListLeavesTheTasksSection(t *testing.T) {
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	dela, albomy := davtest.CalendarHome+"dela/", davtest.CalendarHome+"albomy/"
	srv.AddCalendar(caldav.Calendar{Path: dela, Name: "Дела", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albomy, Name: "Альбомы", SupportedComponentSet: []string{"VTODO"}})
	srv.Seed(dela+"t1.ics", ics("BEGIN:VTODO\nUID:t1\nDTSTAMP:20260101T000000Z\nSUMMARY:Buy milk\nEND:VTODO"))
	srv.Seed(albomy+"a1.ics", ics("BEGIN:VTODO\nUID:a1\nDTSTAMP:20260101T000000Z\nSUMMARY:Ремонт офиса\nEND:VTODO"))
	f := connectFixture(t, srv, dela, nil)
	albumList := "/app/tasks/" + f.id + "/" + url.PathEscape(albomy)
	tickRail(t, f.h, f.sess, "tasks", f.path("tasks"), albumList)

	titles := func(p view.TasksPage) []string {
		var out []string
		for _, g := range p.Groups {
			for _, r := range g.Rows {
				out = append(out, string(r.Summary))
			}
		}
		slices.Sort(out)
		return out
	}
	labels := func(p view.TasksPage) []string {
		var out []string
		for _, sec := range p.Rail.Sections {
			for _, row := range sec.Rows {
				out = append(out, string(row.Label))
			}
		}
		slices.Sort(out)
		return out
	}
	page := func() view.TasksPage {
		return combined(t, f.h, f.sess, "/app/tasks", func(p view.TasksPage) *view.PollBar { return p.Poll })
	}

	before := page()
	if !equalStrings(titles(before), []string{"Buy milk", "Ремонт офиса"}) || !slices.Contains(labels(before), "Альбомы") {
		t.Fatalf("before the mark: rows %v, rail %v", titles(before), labels(before))
	}

	key, _ := f.sess.DataKey()
	if err := f.h.users.SetCollectionAlbum(f.sess.AccountID(), key, f.id, albomy, true); err != nil {
		t.Fatal(err)
	}
	after := page()
	if !equalStrings(titles(after), []string{"Buy milk"}) || slices.Contains(labels(after), "Альбомы") {
		t.Errorf("after the mark: rows %v, rail %v", titles(after), labels(after))
	}
	for _, path := range []string{albumList, albumList + "/a1"} {
		if rec := f.h.do(get(path, f.sess)); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, rec.Code)
		}
	}
	// The form of the rail, sent whole, cannot carry the tick of a list the
	// rail does not show; the tick stays as it was.
	tickRail(t, f.h, f.sess, "tasks", f.path("tasks"))
	if got := selected(t, f.h, f.sess, view.KindTask); !slices.Contains(got, f.id+" "+albomy) {
		t.Errorf("selected = %v, want the marked list still ticked", got)
	}
	// The combined row's toggle, which ticks every list of the rail and then
	// takes them all off again, leaves it alone as well.
	for i := 0; i < 2; i++ {
		if rec := f.h.do(postForm("/app/sources/tasks", f.sess, url.Values{"toggle": {"/app/tasks"}})); rec.Code != http.StatusSeeOther {
			t.Fatalf("toggle: %d %s", rec.Code, rec.Body.String())
		}
		if got := selected(t, f.h, f.sess, view.KindTask); !slices.Contains(got, f.id+" "+albomy) {
			t.Errorf("selected = %v, want the marked list still ticked", got)
		}
	}
}
