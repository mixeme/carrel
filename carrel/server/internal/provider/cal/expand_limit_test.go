package cal

import (
	"strings"
	"testing"
	"time"
)

// Review 15.12.2026, step 6 (finding 16): Expand returned every occurrence
// rrule-go collected between DTSTART and the window's end, so a rule with a
// sub-minute step — FREQ=SECONDLY without COUNT or UNTIL — put tens of
// millions of instants into memory on one record page. The limit: at most
// maxInstances per window, and a rule with a step under a minute is not
// expanded at all. The test is red while Expand hands out all of them.
func TestExpandIsBounded(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"UID:sec\r\nDTSTAMP:20260101T120000Z\r\nDTSTART:20260101T000000Z\r\n" +
		"RRULE:FREQ=SECONDLY\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	obj, err := Parse("/cal/sec.ics", "s", strings.NewReader(ics))
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	started := time.Now()
	times, err := Expand(obj, from, to, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(started); d > 100*time.Millisecond {
		t.Errorf("Expand of FREQ=SECONDLY over a day took %s, want under 100 ms", d)
	}
	if len(times) > 1000 {
		t.Errorf("Expand returned %d instances, want at most 1000", len(times))
	}
}

// An ordinary weekly event keeps its first three occurrences: the limit does
// not cut what a page or a list needs.
func TestExpandWeeklyFirstThreeStay(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"UID:wk\r\nDTSTAMP:20260101T120000Z\r\nDTSTART:20260105T100000Z\r\n" +
		"RRULE:FREQ=WEEKLY\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	obj, err := Parse("/cal/wk.ics", "w", strings.NewReader(ics))
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	times, err := Expand(obj, from, to, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 12, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC),
	}
	if len(times) < 3 {
		t.Fatalf("weekly expanded to %d instances: %v", len(times), times)
	}
	for i := range want {
		if !times[i].Equal(want[i]) {
			t.Errorf("occurrence %d = %v, want %v", i, times[i], want[i])
		}
	}
}
