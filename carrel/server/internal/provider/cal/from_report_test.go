package cal

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/internal/model"
)

// A report entry is read through an encode of the body go-webdav handed over
// decoded: the document the record keeps is that encoding, and every value
// keeps the line it stands in (S-7). The lines are pinned here before the
// second decode leaves that path (review 30.11.2026): the encoder quotes a
// parameter value only when a ;:, is in it and writes parameter names in
// order, so a line with the quotes left out and a line of many parameters go
// back exactly as these tests say. A line that moved would make a write
// report a kept value as lost (C-9).
func TestReportKeepsTheLineOfEveryValue(t *testing.T) {
	doc := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:wire-1\r\nDTSTAMP:20260315T090000Z\r\n" +
		"DTSTART;TZID=Europe/Moscow:20260315T100000\r\n" +
		"SUMMARY:Team\\, sync\r\n" +
		"ATTENDEE;ROLE=CHAIR;CN=Anna Karenina;PARTSTAT=ACCEPTED:mailto:anna@example.com\r\n" +
		"ATTENDEE;CN=\"Doe, John\";MEMBER=\"mailto:a,b\",\"mailto:c\":mailto:john@example.com\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"
	data, err := ical.NewDecoder(strings.NewReader(doc)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	obj, err := fromReport(caldav.CalendarObject{
		Path:    "/c/wire-1.ics",
		ETag:    `"e1"`,
		ModTime: time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC),
		Data:    data,
	})
	if err != nil {
		t.Fatal(err)
	}
	props := obj.Props()

	if got := props["SUMMARY"]; len(got) != 1 ||
		got[0].Text != `Team\, sync` ||
		got[0].Wire != `SUMMARY:Team\, sync` {
		t.Errorf("SUMMARY = %+v", got)
	}
	if got := props["DTSTART"]; len(got) != 1 ||
		got[0].Text != "20260315T100000" ||
		got[0].Params["TZID"] != "Europe/Moscow" ||
		got[0].Wire != "DTSTART;TZID=Europe/Moscow:20260315T100000" {
		t.Errorf("DTSTART = %+v", got)
	}

	att := props["ATTENDEE"]
	if len(att) != 2 {
		t.Fatalf("ATTENDEE = %+v", att)
	}
	// The quotes stand aside (a space holds no ;:,) and the parameters are
	// in the order the encoder writes them.
	if a := att[0]; a.Text != "mailto:anna@example.com" ||
		a.Params["CN"] != "Anna Karenina" ||
		a.Params["PARTSTAT"] != "ACCEPTED" ||
		a.Params["ROLE"] != "CHAIR" ||
		a.Wire != "ATTENDEE;CN=Anna Karenina;PARTSTAT=ACCEPTED;ROLE=CHAIR:mailto:anna@example.com" {
		t.Errorf("ATTENDEE[0] = %+v", a)
	}
	// A parameter value with a comma in it is quoted, and the line keeps the
	// quotes and the values they end: the joined parameter of the record
	// ("mailto:a,b,mailto:c") cannot say where one value ends.
	if a := att[1]; a.Text != "mailto:john@example.com" ||
		a.Params["CN"] != "Doe, John" ||
		a.Params["MEMBER"] != "mailto:a,b,mailto:c" ||
		a.Wire != `ATTENDEE;CN="Doe, John";MEMBER="mailto:a,b","mailto:c":mailto:john@example.com` {
		t.Errorf("ATTENDEE[1] = %+v", a)
	}
}

// What nobody touched is written back as the line it came in: the quotes that
// end a parameter value with a comma in it survive the write, and so do the
// parameters and their order. Without the line the write would send
// MEMBER=mailto:a,b,mailto:c — three values where two came in (S-7).
func TestWrittenBackValuesKeepTheirLines(t *testing.T) {
	doc := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:wire-1\r\nDTSTAMP:20260315T090000Z\r\n" +
		"DTSTART;TZID=Europe/Moscow:20260315T100000\r\n" +
		"SUMMARY:Team\\, sync\r\n" +
		"ATTENDEE;ROLE=CHAIR;CN=Anna Karenina;PARTSTAT=ACCEPTED:mailto:anna@example.com\r\n" +
		"ATTENDEE;CN=\"Doe, John\";MEMBER=\"mailto:a,b\",\"mailto:c\":mailto:john@example.com\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"
	data, err := ical.NewDecoder(strings.NewReader(doc)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	obj, err := fromReport(caldav.CalendarObject{
		Path:    "/c/wire-1.ics",
		ETag:    `"e1"`,
		ModTime: time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC),
		Data:    data,
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, obj); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range model.LogicalLines(buf.Bytes()) {
		if strings.HasPrefix(l, "ATTENDEE") {
			lines = append(lines, l)
		}
	}
	want := []string{
		"ATTENDEE;CN=Anna Karenina;PARTSTAT=ACCEPTED;ROLE=CHAIR:mailto:anna@example.com",
		`ATTENDEE;CN="Doe, John";MEMBER="mailto:a,b","mailto:c":mailto:john@example.com`,
	}
	if len(lines) != len(want) {
		t.Fatalf("wrote %d ATTENDEE lines: %q", len(lines), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("ATTENDEE line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}
