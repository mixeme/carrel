package web

import (
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/conf"
)

// Review 15.12.2026, step 9: the reminder rows were matched to the record's
// alarms by their place in the form. Deleting the first row shifted every row
// up, and a kept alarm's description and its RELATED=END went to the reminder
// of the row above. Rows now match by their trigger.
func TestAReminderTakesItsOwnAlarmNotTheRowsBefore(t *testing.T) {
	doc := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//T//EN\nBEGIN:VEVENT\nUID:e1\nDTSTAMP:20260101T000000Z\nSUMMARY:Standup\n" +
		"DTSTART:20260924T100000Z\nDTEND:20260924T110000Z\n" +
		"BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:first-one\nTRIGGER:-PT5M\nEND:VALARM\n" +
		"BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:second-one\nTRIGGER:-PT1H\nEND:VALARM\n" +
		"END:VEVENT\nEND:VCALENDAR\n"
	obj := calendarOf(t, doc)
	s := &Server{cfg: &conf.Config{Timezone: "Europe/Berlin"}}
	c := &collectionCtx{spec: recordKinds["calendar"], tf: timeFmt{tz: s.tz(), week: time.Monday}}
	have, alarms, err := s.currentValues(c, obj)
	if err != nil {
		t.Fatal(err)
	}
	want := copyValues(have)
	// The first row is taken out, «30 minutes before» is added at the end:
	// the row of -PT1H is now first.
	var kept []string
	for _, v := range want["reminder"][:len(want["reminder"])-1] { // the last is the empty template row
		if v != "-PT5M" {
			kept = append(kept, v)
		}
	}
	want["reminder"] = append(kept, "-PT30M", "")
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	ch := s.buildChange(c, obj, alarms, have, want, now)
	if len(ch.alarms) != 2 {
		t.Fatalf("alarms = %+v", ch.alarms)
	}
	if got := ch.alarms[0]; got.Trigger != "-PT1H" || got.Description != "second-one" {
		t.Errorf("the first row = %q %q, want -PT1H second-one: it took the alarm of the row before", got.Trigger, got.Description)
	}
	if got := ch.alarms[1]; got.Trigger != "-PT30M" {
		t.Errorf("the added row = %q, want -PT30M", got.Trigger)
	}
}
