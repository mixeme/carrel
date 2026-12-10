package cal

import (
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/model"
)

// Overrides answers no siblings without reading the document: a record that
// carries no RECURRENCE-ID line has none, and decoding the whole document for
// that answer was the expensive part of a big calendar's reads (review
// 30.11.2026). A document that go-ical cannot read at all is no sibling
// either — the record it belongs to was read from it already, or it would not
// be here.
func TestOverridesReadNothingWithoutRecurrenceIds(t *testing.T) {
	obj := model.NewCalendarObject("/c/x.ics", "e", "VEVENT",
		map[string][]model.RawValue{"UID": {{Text: "plain"}}},
		[]byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:plain\nBROKEN LINE WITHOUT A COLON"))
	ovs, err := Overrides(obj, nil)
	if err != nil {
		t.Fatalf("a document without RECURRENCE-ID needs no decode: %v", err)
	}
	if len(ovs) != 0 {
		t.Fatalf("overrides = %+v", ovs)
	}
}

// hasRecurrenceID reads the document as it came: the name in any case, with
// parameters, after a fold that began another line, and anywhere else a
// content line may stand.
func TestHasRecurrenceIDSeesTheLine(t *testing.T) {
	for _, c := range []struct {
		doc  string
		want bool
	}{
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:a\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", false},
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nRECURRENCE-ID:20260122T100000Z\r\n", true},
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nrecurrence-id:20260122T100000Z\r\n", true},
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nRECURRENCE-ID;RANGE=THISANDFUTURE:20260122T100000Z\r\n", true},
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nX-RECURRENCE-ID:1\r\n", false},
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nX-NOTE:RECURRENCE-ID:1\r\n", false},
		// A folded continuation never begins a line of its own.
		{"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nX-NOTE:a\r\n RECURRENCE-ID:1\r\n", false},
		{"", false},
	} {
		if got := hasRecurrenceID([]byte(c.doc)); got != c.want {
			t.Errorf("hasRecurrenceID(%q) = %v, want %v", c.doc, got, c.want)
		}
	}
}

// A document with the line still reads its siblings as before.
func TestOverridesStillReadsSiblings(t *testing.T) {
	obj, err := Parse("/c/s.ics", "e", strings.NewReader(strings.ReplaceAll(
		"BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//T//EN\nBEGIN:VEVENT\nUID:s\nDTSTAMP:20260101T000000Z\n"+
			"DTSTART:20260115T100000Z\nSUMMARY:Series\nRRULE:FREQ=WEEKLY;COUNT=4\nEND:VEVENT\n"+
			"BEGIN:VEVENT\nUID:s\nRECURRENCE-ID:20260122T100000Z\nDTSTAMP:20260101T000000Z\n"+
			"DTSTART:20260122T110000Z\nSUMMARY:Exception\nEND:VEVENT\nEND:VCALENDAR\n", "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	ovs, err := Overrides(obj, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ovs) != 1 || ovs[0].Summary != "Exception" {
		t.Fatalf("overrides = %+v", ovs)
	}
}
