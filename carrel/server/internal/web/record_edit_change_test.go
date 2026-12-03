package web

// The tests hold what a change asks of the record before record_edit.go is
// cut into stages (the review of 30.11.2026: the form as it is read, the
// checks, the conversions, the operations). Each case opens the form the
// record read gives out, changes one thing in it the way a person would, and
// holds the lines of the change buildChange returns: an operation, a
// reminder, a flag or a word of an error. A stage that moves code around
// keeps these lines; a stage that changes one of them is a change of
// behaviour, and says so here first.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/provider/card"
	"carrel.dev/carrel/server/view"
)

// editTest is the one clock the cases build their changes at.
var editTest = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// copyValues is the form as another copy of it: a case changes its own.
func copyValues(v formValues) formValues {
	out := make(formValues, len(v))
	for k, rows := range v {
		out[k] = append([]string(nil), rows...)
	}
	return out
}

// rawLine prints property values with their parameters, as the change holds
// them.
func rawLine(values []model.RawValue) string {
	var parts []string
	for _, v := range values {
		s := strconv.Quote(v.Text)
		for _, k := range sortedKeys(v.Params) {
			s += " " + k + "=" + strconv.Quote(v.Params[k])
		}
		parts = append(parts, s)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// opLine prints one patch operation of a change.
func opLine(op model.PatchOp) string {
	switch o := op.(type) {
	case model.SetText:
		return fmt.Sprintf("SetText %s = %q", o.Prop, o.Value)
	case model.SetTextAt:
		return fmt.Sprintf("SetTextAt %s[%d] = %q", o.Prop, o.Index, o.Value)
	case model.RemoveValue:
		return fmt.Sprintf("RemoveValue %s[%d]", o.Prop, o.Index)
	case model.AddValue:
		return fmt.Sprintf("AddValue %s = %q", o.Prop, o.Value)
	case model.SetValues:
		return fmt.Sprintf("SetValues %s = %q", o.Prop, o.Values)
	case model.SetRaw:
		return fmt.Sprintf("SetRaw %s = %s", o.Prop, rawLine(o.Values))
	case model.SetGroup:
		return fmt.Sprintf("SetGroup %s[%d] = %s", o.Prop, o.Index, o.Group)
	case model.RemoveProp:
		return fmt.Sprintf("RemoveProp %s", o.Prop)
	case model.SetParam:
		return fmt.Sprintf("SetParam %s[%d] %s = %q", o.Prop, o.Index, o.Param, o.Value)
	case model.RemoveParam:
		return fmt.Sprintf("RemoveParam %s[%d] %s", o.Prop, o.Index, o.Param)
	}
	return fmt.Sprintf("%#v", op)
}

// changeLines prints what a change asks of the record: each patch operation
// of it, then its reminders and the flags and words it carries.
func changeLines(ch change) []string {
	var out []string
	for _, op := range ch.ops {
		out = append(out, opLine(op))
	}
	for _, a := range ch.alarms {
		out = append(out, "alarm "+a.Trigger)
	}
	if ch.alarmsChanged {
		out = append(out, "alarms changed")
	}
	if ch.movedOn {
		out = append(out, "moved on")
	}
	if ch.zone != nil {
		out = append(out, fmt.Sprintf("zone %s %d", ch.zone, ch.zoneYear))
	}
	for _, k := range sortedKeys(ch.errors) {
		out = append(out, "error "+k+": "+ch.errors[k])
	}
	var restored []string
	for k := range ch.restored {
		restored = append(restored, k)
	}
	sort.Strings(restored)
	for _, k := range restored {
		out = append(out, "restored "+k+" = "+rawLine(ch.restored[k]))
	}
	return out
}

// changed is the change one fix of a form asks of the record, printed as its
// lines — the save builds it just so: the form the record read opens is
// have, want is that form with the fix in it.
func changed(t *testing.T, segment string, obj *model.Object, fix func(formValues)) []string {
	t.Helper()
	s := &Server{cfg: &conf.Config{Timezone: "Europe/Berlin"}}
	spec := recordKinds[segment]
	c := &collectionCtx{spec: spec, tf: timeFmt{tz: s.tz(), week: time.Monday}}
	if spec.kind == view.KindContact {
		c.card = &card.Provider{}
	}
	have, alarms, err := s.currentValues(c, obj)
	if err != nil {
		t.Fatalf("the form of the record: %v", err)
	}
	want := copyValues(have)
	if fix != nil {
		fix(want)
	}
	return changeLines(s.buildChange(c, obj, alarms, have, want, editTest))
}

// calendarOf reads an iCalendar document the way the stand hands it out.
func calendarOf(t *testing.T, doc string) *model.Object {
	t.Helper()
	obj, err := cal.Parse("/edit/x", "etag", strings.NewReader(doc))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return obj
}

// holds checks the lines of a change against the lines it should ask for.
func holds(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the change asks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// eventDoc is an event with a summary and a time in its own zone, as another
// client could have written it.
func eventDoc() string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:e1\nSUMMARY:Standup\n" +
		"DTSTART;TZID=Europe/Berlin:20260924T101200\nDTEND;TZID=Europe/Berlin:20260924T104500\n" +
		"END:VEVENT\nEND:VCALENDAR\n"
}

func TestAFormThatChangedNothingAsksForNothing(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), nil), nil)
}

func TestOneFieldChangedAsksForThatAlone(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), func(w formValues) {
		w["summary"] = []string{"Planning"}
	}), []string{
		`SetTextAt SUMMARY[0] = "Planning"`,
	})
}

func TestAFieldEmptiedAsksForItsValueToGo(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), func(w formValues) {
		w["summary"] = []string{""}
	}), []string{
		`RemoveValue SUMMARY[0]`,
	})
}

func TestATimeMovedWithItsEndAsksForBothTimes(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), func(w formValues) {
		w["start"] = []string{"2026-09-25", "10:12", ""}
		w["end"] = []string{"2026-09-25", "11:12", ""}
	}), []string{
		`SetText DTSTART = "20260925T101200"`,
		`SetParam DTSTART[0] TZID = "Europe/Berlin"`,
		`SetText DTEND = "20260925T111200"`,
		`SetParam DTEND[0] TZID = "Europe/Berlin"`,
	})
}

func TestAnEndBeforeTheStartSaysSo(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), func(w formValues) {
		w["start"] = []string{"2026-09-25", "10:12", ""}
	}), []string{
		`SetText DTSTART = "20260925T101200"`,
		`SetParam DTSTART[0] TZID = "Europe/Berlin"`,
		`SetText DTEND = "20260924T104500"`,
		`SetParam DTEND[0] TZID = "Europe/Berlin"`,
		`error end: The end is before the start.`,
	})
}

func TestAWholeDayItBecomesMovesTheReminder(t *testing.T) {
	doc := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:e1\nSUMMARY:Standup\n" +
		"DTSTART;TZID=Europe/Berlin:20260924T101200\nDTEND;TZID=Europe/Berlin:20260924T104500\n" +
		"BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:Standup\nTRIGGER:-PT5M\nEND:VALARM\n" +
		"END:VEVENT\nEND:VCALENDAR\n"
	holds(t, changed(t, "calendar", calendarOf(t, doc), func(w formValues) {
		w["start"] = []string{"2026-09-24", "", "on"}
		w["end"] = []string{"2026-09-24", "", "on"}
	}), []string{
		`SetText DTSTART = "20260924"`,
		`SetParam DTSTART[0] VALUE = "DATE"`,
		`SetText DTEND = "20260925"`,
		`SetParam DTEND[0] VALUE = "DATE"`,
		`alarm -P1D`,
		`alarms changed`,
	})
}

func TestAZoneChosenAgainRewritesBothTimes(t *testing.T) {
	holds(t, changed(t, "calendar", calendarOf(t, eventDoc()), func(w formValues) {
		w["tz"] = []string{"UTC"}
	}), []string{
		`SetText DTSTART = "20260924T101200Z"`,
		`SetText DTEND = "20260924T104500Z"`,
	})
}

// taskDoc is a repeating task with its times in the zone of the instance.
func taskDoc() string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:t1\nSUMMARY:Ship\n" +
		"DTSTART;TZID=Europe/Berlin:20260924T090000\nDUE;TZID=Europe/Berlin:20260924T170000\n" +
		"RRULE:FREQ=DAILY;COUNT=5\nEND:VTODO\nEND:VCALENDAR\n"
}

// onceTask is the same task with nothing repeating.
func onceTask() string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:t1\nSUMMARY:Ship\n" +
		"DTSTART;TZID=Europe/Berlin:20260924T090000\nDUE;TZID=Europe/Berlin:20260924T170000\n" +
		"END:VTODO\nEND:VCALENDAR\n"
}

func TestDoneMarksTheTaskAndItsPercent(t *testing.T) {
	holds(t, changed(t, "tasks", calendarOf(t, onceTask()), func(w formValues) {
		w["done"] = []string{"on"}
	}), []string{
		`SetText PERCENT-COMPLETE = "100"`,
		`SetText STATUS = "COMPLETED"`,
		`SetText COMPLETED = "20261202T120000Z"`,
	})
}

func TestDoneAndStatusThatDisagreeSaySo(t *testing.T) {
	holds(t, changed(t, "tasks", calendarOf(t, taskDoc()), func(w formValues) {
		w["done"] = []string{"on"}
		w["status"] = []string{"IN-PROCESS"}
	}), []string{
		`SetText COMPLETED = "20261202T120000Z"`,
		`error status: Done is ticked, but Status is In process. Untick Done or set Status to Completed.`,
	})
}

func TestATimeOfASeriesMarkedDoneMovesOn(t *testing.T) {
	holds(t, changed(t, "tasks", calendarOf(t, taskDoc()), func(w formValues) {
		w["done"] = []string{"on"}
		w[taskNext] = []string{"on"}
	}), []string{
		`SetTextAt RRULE[0] = "FREQ=DAILY;COUNT=4"`,
		`SetText DTSTART = "20260925T090000"`,
		`SetParam DTSTART[0] TZID = "Europe/Berlin"`,
		`SetText DUE = "20260925T170000"`,
		`SetParam DUE[0] TZID = "Europe/Berlin"`,
		`moved on`,
	})
}

func TestARepeatingTaskMarkedDoneMovesOnToo(t *testing.T) {
	holds(t, changed(t, "tasks", calendarOf(t, taskDoc()), func(w formValues) {
		w["done"] = []string{"on"}
	}), []string{
		`SetTextAt RRULE[0] = "FREQ=DAILY;COUNT=4"`,
		`SetText DTSTART = "20260925T090000"`,
		`SetParam DTSTART[0] TZID = "Europe/Berlin"`,
		`SetText DUE = "20260925T170000"`,
		`SetParam DUE[0] TZID = "Europe/Berlin"`,
		`moved on`,
	})
}

// contact is a card with its name and one address of each kind.
func contact() map[string][]model.RawValue {
	return map[string][]model.RawValue{
		"UID":   {{Text: "c1"}},
		"FN":    {{Text: "Ada Lovelace"}},
		"N":     {{Text: "Lovelace;Ada;Augusta;Countess;PhD"}},
		"EMAIL": {{Text: "ada@example.com", Params: map[string]string{"TYPE": "work"}}},
		"TEL":   {{Text: "+44 20 1", Params: map[string]string{"TYPE": "cell"}}},
	}
}

func TestANameTypedInOneFieldKeepsTheOtherParts(t *testing.T) {
	holds(t, changed(t, "contacts", model.NewObject("/edit/x", "etag", contact()), func(w formValues) {
		w["n"] = []string{"Grace", "Hopper"}
	}), []string{
		`SetTextAt FN[0] = "Grace Hopper"`,
		`SetText N = "Hopper;Grace;Augusta;Countess;PhD"`,
	})
}

func TestAnEmailRowChangedAsksForTheRow(t *testing.T) {
	holds(t, changed(t, "contacts", model.NewObject("/edit/x", "etag", contact()), func(w formValues) {
		w["email"] = []string{"ada@example.org", ""}
	}), []string{
		`SetValues EMAIL = ["ada@example.com"]`,
		`SetTextAt EMAIL[0] = "ada@example.org"`,
		`SetParam EMAIL[0] TYPE = "work"`,
	})
}

func TestANoteTextChangeAsksForTheText(t *testing.T) {
	doc := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VJOURNAL\nUID:n1\nSUMMARY:Shopping\n" +
		"DESCRIPTION:Milk\nEND:VJOURNAL\nEND:VCALENDAR\n"
	holds(t, changed(t, "notes", calendarOf(t, doc), func(w formValues) {
		w["description"] = []string{"Milk and bread"}
	}), []string{
		`SetTextAt DESCRIPTION[0] = "Milk and bread"`,
	})
}

// TestTheFormOfARecordCarriesItsRowsInOrder holds the rows of the form the
// screen posts: a row's name and the kind of its input, in the order the
// rows stand. The stages cannot move a row or rename it. A card's form is
// the one this holds whole: a form with a relation asks a session for what
// it may point at (relatedOptions), and the stand holds that of its own.
func TestTheFormOfARecordCarriesItsRowsInOrder(t *testing.T) {
	s := &Server{cfg: &conf.Config{Timezone: "Europe/Berlin"}}
	spec := recordKinds["contacts"]
	c := &collectionCtx{spec: spec, tf: timeFmt{tz: s.tz(), week: time.Monday}, card: &card.Provider{}}
	obj := model.NewObject("/edit/x", "etag", contact())
	have, alarms, err := s.currentValues(c, obj)
	if err != nil {
		t.Fatalf("the form of the record: %v", err)
	}
	form := s.recordFormOf(c, editState{obj: obj, values: have, alarms: alarms, etag: "etag", readAt: editTest}, editFields[view.KindContact])
	var got []string
	for si, set := range form.Sets {
		for _, row := range set.Rows {
			got = append(got, fmt.Sprintf("%d %s %s", si, row.Name, row.Kind))
		}
	}
	holds(t, got, []string{
		`0 _csrf hidden`,
		`0 etag hidden`,
		`0 readat hidden`,
		`0 fn text`,
		`0 n.given text`,
		`0 n.family text`,
		`0 nickname text`,
		`0 bday text`,
		`1 tel.0.type select`,
		`1 tel.0 text`,
		`1 remove remove`,
		`1 add add`,
		`2 email.0.type select`,
		`2 email.0 email`,
		`2 remove remove`,
		`2 add add`,
		`3 org text`,
		`3 title text`,
		`3 add add`,
		`3 add add`,
		`3 add add`,
		`3 categories text`,
		`3 note area`,
	})
}
