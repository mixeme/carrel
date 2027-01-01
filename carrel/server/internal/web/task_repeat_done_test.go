package web_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/view"
)

// А2 of the audit of 11.10.2026 (docs/plan/scans/silent-choices.md), the
// owner's decision of 11.10.2026 («Первый»): a repeating task marked done is
// done this time, and the series goes on — its start and its due move to the
// next time and it stays open. Carrel completed the whole series: there was
// no next Monday, and nothing said so. After the last time it is done as any
// task is.

func repeatingTask(rule string) string {
	return ics("BEGIN:VTODO\nUID:water\nDTSTAMP:20260101T000000Z\nSUMMARY:Water the plants\n" +
		"DTSTART;TZID=Europe/Moscow:20260112T090000\nDUE;TZID=Europe/Moscow:20260112T180000\n" +
		"RRULE:" + rule + "\nSTATUS:IN-PROCESS\nPERCENT-COMPLETE:60\nEND:VTODO")
}

func TestARepeatingTaskMarkedDoneGoesOnToItsNextTime(t *testing.T) {
	f := calendarFixture(t, nil, "water.ics", repeatingTask("FREQ=WEEKLY;BYDAY=MO;COUNT=3"))
	rec := f.path("tasks") + "/water"
	done := func() string {
		t.Helper()
		page := decode[view.TaskPage](t, f.h.do(get(rec, f.sess)))
		if resp := f.h.do(postForm(actionHref(t, page.Actions, "task.done"), f.sess, url.Values{})); resp.Code != 303 {
			t.Fatalf("mark done: %d %s", resp.Code, resp.Body.String())
		}
		return body(t, f, "water.ics")
	}

	// The first Monday done: the second stands, open, and two are left.
	got := done()
	mustContain(t, got, "DTSTART;TZID=Europe/Moscow:20260119T090000", "DUE;TZID=Europe/Moscow:20260119T180000",
		"RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=2", "STATUS:NEEDS-ACTION")
	for _, gone := range []string{"COMPLETED:", "PERCENT-COMPLETE", "STATUS:COMPLETED"} {
		if strings.Contains(got, gone) {
			t.Errorf("the next time of the task holds %q:\n%s", gone, got)
		}
	}
	if page := decode[view.TaskPage](t, f.h.do(get(rec, f.sess))); page.Done {
		t.Errorf("the task reads as done after its first time")
	}

	// The second: the third, the last one.
	mustContain(t, done(), "DTSTART;TZID=Europe/Moscow:20260126T090000", "RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=1")

	// The last one done is the task done: there is no next time.
	got = done()
	mustContain(t, got, "DTSTART;TZID=Europe/Moscow:20260126T090000", "STATUS:COMPLETED", "COMPLETED:")
	if page := decode[view.TaskPage](t, f.h.do(get(rec, f.sess))); !page.Done {
		t.Errorf("the task does not read as done after its last time")
	}
}

// The form says what the tick will do before it is ticked, and the same
// tick in the form does the same.
func TestTheFormOfARepeatingTaskSaysWhatDoneDoes(t *testing.T) {
	f := calendarFixture(t, nil, "water.ics", repeatingTask("FREQ=WEEKLY;BYDAY=MO"))
	// The set's day, not the wall clock: the hint names the next time's day
	// without its year while that day is this year's (shortDay, C-10).
	f.h.srv.SetClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	rec := f.path("tasks") + "/water"
	page := decode[view.TaskEditPage](t, f.h.do(get(rec+"/edit", f.sess)))
	hint := ""
	for _, set := range page.Form.Sets {
		for _, row := range set.Rows {
			if row.Name == "done" {
				hint = string(row.Hint)
			}
		}
	}
	// The owner's words of 02.11.2026, direct and precise.
	if want := "Repeating task: Done completes this occurrence and moves the task to the next one, 19 Jan."; hint != want {
		t.Errorf("hint under Done = %q, want %q", hint, want)
	}
	// On its last occurrence Done completes the task.
	last := calendarFixture(t, nil, "water.ics", repeatingTask("FREQ=WEEKLY;BYDAY=MO;COUNT=1"))
	lastHint := ""
	for _, set := range decode[view.TaskEditPage](t, last.h.do(get(last.path("tasks")+"/water/edit", last.sess))).Form.Sets {
		for _, row := range set.Rows {
			if row.Name == "done" {
				lastHint = string(row.Hint)
			}
		}
	}
	if want := "Repeating task, last occurrence: Done completes the task."; lastHint != want {
		t.Errorf("hint under Done on the last occurrence = %q, want %q", lastHint, want)
	}
	form := formFields(page.Form)
	form.Set("done", "on")
	if resp := f.h.do(postForm(rec+"/edit", f.sess, form)); resp.Code != 303 {
		t.Fatalf("save: %d %s", resp.Code, resp.Body.String())
	}
	got := body(t, f, "water.ics")
	mustContain(t, got, "DTSTART;TZID=Europe/Moscow:20260119T090000", "DUE;TZID=Europe/Moscow:20260119T180000", "RRULE:FREQ=WEEKLY;BYDAY=MO")
	if strings.Contains(got, "STATUS:COMPLETED") {
		t.Errorf("the series was completed:\n%s", got)
	}
}

// А2, the rest: a time of the series changed by hand (RECURRENCE-ID) that
// the task has moved past goes with the time it stood for — it was done —
// and does not stay in the file as a time the series no longer has, read by
// other clients as an open task of its own. One ahead of the new start
// stays.
func TestARepeatingTaskMovedOnDropsTheTimesItPassed(t *testing.T) {
	doc := ics("BEGIN:VTODO\nUID:water\nDTSTAMP:20260101T000000Z\nSUMMARY:Water the plants\n" +
		"DTSTART;TZID=Europe/Moscow:20260112T090000\nDUE;TZID=Europe/Moscow:20260112T180000\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO\nEND:VTODO\n" +
		"BEGIN:VTODO\nUID:water\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;TZID=Europe/Moscow:20260112T090000\nSUMMARY:Water the plants and the palm\n" +
		"DTSTART;TZID=Europe/Moscow:20260112T100000\nDUE;TZID=Europe/Moscow:20260112T180000\nEND:VTODO\n" +
		"BEGIN:VTODO\nUID:water\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID;TZID=Europe/Moscow:20260126T090000\nSUMMARY:Water the plants early\n" +
		"DTSTART;TZID=Europe/Moscow:20260126T070000\nDUE;TZID=Europe/Moscow:20260126T180000\nEND:VTODO")
	f := calendarFixture(t, nil, "water.ics", doc)
	rec := f.path("tasks") + "/water"
	page := decode[view.TaskPage](t, f.h.do(get(rec, f.sess)))
	if resp := f.h.do(postForm(actionHref(t, page.Actions, "task.done"), f.sess, url.Values{})); resp.Code != 303 {
		t.Fatalf("mark done: %d %s", resp.Code, resp.Body.String())
	}
	got := unfolded(body(t, f, "water.ics"))
	mustContain(t, got, "DTSTART;TZID=Europe/Moscow:20260119T090000", "RECURRENCE-ID;TZID=Europe/Moscow:20260126T090000")
	if strings.Contains(got, "RECURRENCE-ID;TZID=Europe/Moscow:20260112T090000") {
		t.Errorf("the time done stays as a time of its own:\n%s", got)
	}
}

// A task that repeats by its due day alone, a day skipped in the series.
func TestARepeatingTaskSkipsADayLeftOut(t *testing.T) {
	f := calendarFixture(t, nil, "bins.ics", ics("BEGIN:VTODO\nUID:bins\nDTSTAMP:20260101T000000Z\nSUMMARY:Bins\n"+
		"DUE;VALUE=DATE:20260112\nRRULE:FREQ=WEEKLY\nEXDATE;VALUE=DATE:20260119\nEND:VTODO"))
	rec := f.path("tasks") + "/bins"
	page := decode[view.TaskPage](t, f.h.do(get(rec, f.sess)))
	if resp := f.h.do(postForm(actionHref(t, page.Actions, "task.done"), f.sess, url.Values{})); resp.Code != 303 {
		t.Fatalf("mark done: %d %s", resp.Code, resp.Body.String())
	}
	got := body(t, f, "bins.ics")
	mustContain(t, got, "DUE;VALUE=DATE:20260126")
	if strings.Contains(got, "STATUS:COMPLETED") || strings.Contains(got, "DTSTART") {
		t.Errorf("after the first time:\n%s", got)
	}
}

// А2, the row: the tick of a repeating task's row says what it will do, as
// the form does under Done — the words of the form, as the tick's hint. A
// task that does not repeat has none.
func TestTheTickOfARepeatingTaskRowSaysWhatDoneDoes(t *testing.T) {
	f := calendarFixture(t, nil, "water.ics", repeatingTask("FREQ=WEEKLY;BYDAY=MO"))
	// The set's day, not the wall clock: the tick's hint names the next
	// time's day without its year while that day is this year's.
	f.h.srv.SetClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	f.srv.Seed(f.col+"once.ics", ics("BEGIN:VTODO\nUID:once\nDTSTAMP:20260101T000000Z\nSUMMARY:Once\nEND:VTODO"))
	page := decode[view.TasksPage](t, f.h.do(get(f.path("tasks"), f.sess)))
	hints, badges := map[string]string{}, map[string][]string{}
	for _, g := range page.Groups {
		for _, r := range g.Rows {
			if r.Tick == nil {
				t.Fatalf("%s has no tick", r.UID)
			}
			hints[r.UID] = string(r.Tick.Hint)
			for _, b := range r.Badges {
				badges[r.UID] = append(badges[r.UID], string(b.Label))
			}
		}
	}
	// s-tasks-21 (Typecase's note 206): the row says it repeats, as an
	// event's row in the agenda does.
	if got := badges["water"]; len(got) != 1 || got[0] != "repeats weekly" {
		t.Errorf("the badges of the repeating task = %v, want [repeats weekly]", got)
	}
	if got := badges["once"]; len(got) != 0 {
		t.Errorf("the badges of a task that does not repeat = %v", got)
	}
	if want := "Repeating task: Done completes this occurrence and moves the task to the next one, 19 Jan."; hints["water"] != want {
		t.Errorf("the tick of the repeating task = %q, want %q", hints["water"], want)
	}
	if h, ok := hints["once"]; !ok || h != "" {
		t.Errorf("the tick of a task that does not repeat = %q (listed %v)", h, ok)
	}
}
