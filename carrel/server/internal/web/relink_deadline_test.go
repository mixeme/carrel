package web_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 27): relink walked every record of
// every ticked collection and wrote them one by one with no deadline of its
// own; a slow server held one request for tens of seconds. It now works under
// CARREL_PROGRESS_TOTAL_TIMEOUT and a cap on the records it reads, and the
// report says what was not looked at.
func TestRelinkStopsAtItsDeadline(t *testing.T) {
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	srv.AddAddressBook(carddav.AddressBook{Path: peopleBook, Name: "People"})
	srv.AddAddressBook(carddav.AddressBook{Path: friendsBook, Name: "Friends"})
	tasks := davtest.CalendarHome + "tasks/"
	srv.AddCalendar(caldav.Calendar{Path: tasks, Name: "Tasks", SupportedComponentSet: []string{"VTODO"}})
	srv.Seed(peopleBook+"ada.vcf", movedCard)
	for i := 0; i < 6; i++ {
		srv.Seed(tasks+"t"+string(rune('a'+i))+".ics", strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//T//EN", "BEGIN:VTODO",
			"UID:t" + string(rune('a'+i)), "DTSTAMP:20260101T000000Z", "SUMMARY:t", "RELATED-TO:ada",
			"END:VTODO", "END:VCALENDAR", ""}, "\r\n"))
	}
	srv.MoveRewritesUID = true
	f := moveFixture{davFixture: connectFixture(t, srv, peopleBook, func(h *harness) {
		h.cfg.ProgressTotalTimeout = 200 * time.Millisecond
	})}
	key, _ := f.sess.DataKey()
	if err := f.h.users.SetSelection(f.sess.AccountID(), key, view.KindTask,
		[]sealed.Selection{{Kind: view.KindTask, AccountID: f.id, Path: tasks}}); err != nil {
		t.Fatal(err)
	}
	// Each UPDATE of a task is held: the walk cannot finish in time.
	release := srv.Stall(http.MethodPut)
	defer release()
	start := time.Now()
	page := decode[view.ContactPage](t, f.h.do(postConfirm(t, f, sheetFor(f, peopleBook, "ada", f.id, friendsBook, false))))
	took := time.Since(start)
	if took > 5*time.Second {
		t.Errorf("the request took %s with a 200 ms deadline", took)
	}
	var said string
	for _, n := range page.Notices {
		said += string(n.Title) + " " + string(n.Body) + " "
	}
	if !strings.Contains(said, "could not be pointed") {
		t.Errorf("the notice does not say the links were not all mended: %q", said)
	}
}
