package web_test

import (
	"net/http"
	"strings"
	"testing"
)

// The save of a form that holds an error is answered with the form and its
// words (postKindEdit): nothing is written, and the record keeps what it
// held. The change finds the error before the record is patched, and what it
// says is what the answer carries.
func TestASaveTheFormRefusesIsAnsweredWithTheForm(t *testing.T) {
	ended := ics("BEGIN:VEVENT\nUID:e2\nDTSTAMP:20260101T000000Z\nDTSTART;TZID=Europe/Moscow:20260112T100000\n" +
		"DTEND;TZID=Europe/Moscow:20260112T110000\nSUMMARY:Sync\nEND:VEVENT")
	f := calendarFixture(t, nil, "e2.ics", ended)
	rec := f.path("calendar") + "/e2"
	form := formFields(decode[editedForm](t, f.h.do(get(rec+"/edit", f.sess))).Form)
	// The start a day on: the end stands where it stood, before the start.
	form.Set("start.date", "2026-01-13")
	resp := f.h.do(postForm(rec+"/edit", f.sess, form))
	if resp.Code != http.StatusOK {
		t.Fatalf("POST: %d, want the form again: %s", resp.Code, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "The end is before the start.") {
		t.Errorf("the answer says nothing of the error:\n%s", resp.Body.String())
	}
	if body := body(t, f, "e2.ics"); !strings.Contains(body, "DTSTART;TZID=Europe/Moscow:20260112T100000") {
		t.Errorf("the record changed though nothing was sent:\n%s", body)
	}
}
