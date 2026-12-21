package web_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// D-5.4: the desktop app has no data of its own, so the instance says what is
// coming due, from the collections the person ticked: an event's reminder,
// a task's due day. The answer is the app's to schedule; the server counts
// the times.
func TestTheInstanceSaysWhatIsComingDue(t *testing.T) {
	at := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	event := ics("BEGIN:VEVENT\nUID:due-1\nDTSTAMP:20260101T000000Z\nDTSTART:" + at.Format("20060102T150405Z") +
		"\nSUMMARY:Sync-up\nBEGIN:VALARM\nACTION:DISPLAY\nTRIGGER:-PT10M\nEND:VALARM\nEND:VEVENT")
	task := ics("BEGIN:VTODO\nUID:due-2\nDTSTAMP:20260101T000000Z\nDUE:" + at.Format("20060102T150405Z") +
		"\nSUMMARY:Ship it\nEND:VTODO")
	f := calendarFixture(t, nil, "e.ics", event, "t.ics", task)
	// Only what the person ticked reminds: the fixture starts unticked.
	tickAll(t, f.h, f.sess, sealed.Collection{AccountID: f.id, Path: f.col, Name: "Work",
		Kinds: []view.Kind{view.KindEvent, view.KindTask}})

	rec := f.h.do(get("/api/reminders", f.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/reminders: %d %s", rec.Code, rec.Body.String())
	}
	var got []struct {
		At    time.Time `json:"at"`
		Title string    `json:"title"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("not the app's JSON: %v\n%s", err, rec.Body.String())
	}
	// The event's reminder is ten minutes before its start; the task's is
	// its due time.
	want := []time.Time{at.Add(-10 * time.Minute), at}
	if len(got) != len(want) {
		t.Fatalf("got %d reminders %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if !got[i].At.Equal(want[i]) {
			t.Errorf("reminder %d at %v, want %v", i, got[i].At, want[i])
		}
	}
	titles := map[string]bool{}
	for _, g := range got {
		titles[g.Title] = true
	}
	if !titles["Sync-up"] || !titles["Ship it"] {
		t.Errorf("titles = %+v", got)
	}

	// Nobody signed in is told so plainly, not sent to the sign-in page.
	if rec := f.h.do(get("/api/reminders", nil)); rec.Code != http.StatusUnauthorized {
		t.Errorf("no session: %d", rec.Code)
	}

	// The collections are the person's choice, the same tick as everywhere
	// (D-5.4: reminding everything means reminders stop being read). Unticked,
	// nothing reminds.
	editBlob(t, f.h, f.sess, func(b *sealed.Blob) { b.Selected = nil })
	rec = f.h.do(get("/api/reminders", f.sess))
	var none []struct {
		At time.Time `json:"at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &none); err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Errorf("unticked, still %d reminders", len(none))
	}
}
