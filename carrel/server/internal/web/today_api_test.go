package web_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// «Today» of the tray (D-5.2): the instance says what is today in the ticked
// calendars, as JSON, soonest first. The day is the instance's own, so the
// times are made from now in its zone — and the zone is the instance's, set
// here: a day built in the machine's zone is another day for a few hours each
// night, when the two are on either side of midnight.
func TestTheInstanceSaysWhatIsToday(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(zone)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	// One event later today, one tomorrow (not today), one all-day today.
	later := day.Add(15 * time.Hour)
	event := ics("BEGIN:VEVENT\nUID:today-1\nDTSTAMP:20260101T000000Z\nDTSTART:" + later.UTC().Format("20060102T150405Z") +
		"\nSUMMARY:Call the bank\nEND:VEVENT")
	tomorrow := ics("BEGIN:VEVENT\nUID:tomorrow-1\nDTSTAMP:20260101T000000Z\nDTSTART:" + day.Add(30*time.Hour).UTC().Format("20060102T150405Z") +
		"\nSUMMARY:Not yet\nEND:VEVENT")
	allDay := ics("BEGIN:VEVENT\nUID:today-2\nDTSTAMP:20260101T000000Z\nDTSTART;VALUE=DATE:" + day.Format("20060102") +
		"\nSUMMARY:A birthday\nEND:VEVENT")
	f := calendarFixture(t, func(h *harness) { h.cfg.Timezone = "Europe/Berlin" }, "a.ics", event, "b.ics", tomorrow, "c.ics", allDay)
	// Only what the person ticked is asked: the fixture starts unticked.
	tickAll(t, f.h, f.sess, sealed.Collection{AccountID: f.id, Path: f.col, Name: "Work",
		Kinds: []view.Kind{view.KindEvent}})

	rec := f.h.do(get("/api/today", f.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/today: %d %s", rec.Code, rec.Body.String())
	}
	var got []struct {
		At     time.Time `json:"at"`
		Title  string    `json:"title"`
		AllDay bool      `json:"allDay"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("not the app's JSON: %v\n%s", err, rec.Body.String())
	}
	if len(got) != 2 {
		t.Fatalf("got %d items %+v, want the two of today", len(got), got)
	}
	// All-day first, then by the clock: the agenda's order.
	if got[0].Title != "A birthday" || !got[0].AllDay {
		t.Errorf("first = %+v, want the all-day one", got[0])
	}
	if got[1].Title != "Call the bank" || got[1].AllDay || !got[1].At.Equal(later.Truncate(time.Second)) {
		t.Errorf("second = %+v, want the call at %v", got[1], later)
	}
}

// A session is needed, as for any page: no cookie is a plain 401.
func TestTodayNeedsASession(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	rec := h.do(get("/api/today", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("/api/today without a session: %d", rec.Code)
	}
}
