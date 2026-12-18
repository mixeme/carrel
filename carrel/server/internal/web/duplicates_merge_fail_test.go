package web

import (
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

const scratchHead = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\n"

// Review 15.12.2026, step 19 (finding 26): when dupes.MergeKeeping failed,
// buildLinked put the first answered copy in place of the chosen one without
// a word. The failure is kept and said; the record is not passed off as the
// choice.
func TestAMergeThatFailsIsNotPassedOffAsTheChoice(t *testing.T) {
	doc := func(uid, start string) string {
		// No DTSTAMP: the record parses, but the document the merge writes is
		// refused once it takes b's time (iCalendar wants exactly one).
		return scratchHead + "BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTART:" + start + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	}
	a, err := cal.Parse("/a.ics", "e1", strings.NewReader(doc("a", "20260810T090000Z")))
	if err != nil {
		t.Fatal(err)
	}
	b, err := cal.Parse("/b.ics", "e2", strings.NewReader(doc("b", "20260811T090000Z")))
	if err != nil {
		t.Fatal(err)
	}
	col := &collectionCtx{spec: recordKinds["calendar"], conn: sealed.Connection{ID: "a-1", Server: "http://h/", Label: "here"},
		col: sealed.Collection{Path: "/c/", Name: "C", Kinds: []view.Kind{view.KindEvent}}}
	ref := func(uid string) sealed.RecordRef { return sealed.RecordRef{AccountID: "a-1", Col: "/c/", UID: uid} }
	g := sealed.LinkedGroup{ID: "g1", Kind: view.KindEvent, Members: []sealed.RecordRef{ref("a"), ref("b")},
		Prefs: map[string]sealed.RecordRef{"WHEN": ref("b")}}
	lr, ok := buildLinked(timeFmt{tz: time.UTC}, view.KindEvent, g, []linkedMember{
		{ref: ref("a"), c: col, obj: a}, {ref: ref("b"), c: col, obj: b},
	})
	if !ok {
		t.Fatal("no record")
	}
	// A choice the merge cannot apply: the time of b asked for, but the
	// document the merge writes is refused (no DTSTAMP after TakeTime).
	if lr.chosen == nil || lr.mergeErr == nil {
		t.Errorf("chosen %v, mergeErr %v: want the failure kept", lr.chosen != nil, lr.mergeErr)
	}
}
