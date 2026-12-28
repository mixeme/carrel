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

// A list of tasks stays a task list (the owner's decision of 27.12.2026, note
// 288): an album is a task with links, and the list it lies in is not marked
// and does not leave the Tasks section. Its tasks stand in the combined list,
// the rail has a row of it, and both the list and a task of it open.
func TestAListOfTasksStaysATaskList(t *testing.T) {
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	dela, albomy := davtest.CalendarHome+"dela/", davtest.CalendarHome+"albomy/"
	srv.AddCalendar(caldav.Calendar{Path: dela, Name: "Дела", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albomy, Name: "Альбомы", SupportedComponentSet: []string{"VTODO"}})
	srv.Seed(dela+"t1.ics", ics("BEGIN:VTODO\nUID:t1\nDTSTAMP:20260101T000000Z\nSUMMARY:Buy milk\nEND:VTODO"))
	// A task with links — an album by its own right, in a list nobody marked.
	srv.Seed(albomy+"a1.ics", ics("BEGIN:VTODO\nUID:a1\nDTSTAMP:20260101T000000Z\nSUMMARY:Ремонт офиса\nRELATED-TO;RELTYPE=CHILD:t1\nEND:VTODO"))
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
	// The combined list is a poll: its rows stand once the poll has ended.
	page := combined(t, f.h, f.sess, "/app/tasks", func(p view.TasksPage) *view.PollBar { return p.Poll })

	if !equalStrings(titles(page), []string{"Buy milk", "Ремонт офиса"}) || !slices.Contains(labels(page), "Альбомы") {
		t.Errorf("rows %v, rail %v", titles(page), labels(page))
	}
	for _, path := range []string{albumList, albumList + "/a1"} {
		if rec := f.h.do(get(path, f.sess)); rec.Code != http.StatusOK {
			t.Errorf("%s: %d, want 200", path, rec.Code)
		}
	}
}
