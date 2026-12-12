package web_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

func icsDay(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

func timelineRows(p view.ContactTimelinePage) map[string]view.TimelineRow {
	out := map[string]view.TimelineRow{}
	for _, g := range p.Groups {
		for _, r := range g.Rows {
			out[string(r.Title)] = r
		}
	}
	return out
}

// S-15.4: the person's timeline is a search for one person over the ticked
// sources. A record matches by an address of the card in ATTENDEE or
// ORGANIZER, or by RELATED-TO its UID; a file by the person's family name
// in its name (s-contacts-7: «ковалёва-обложка-v2.pdf · in the file name»,
// Typecase's note 178 p. 3); nothing by a name in the text. 12 months back to 3 ahead, widened
// back 3 months at a time; newest first, by month, the undated last.
func TestContactTimeline(t *testing.T) {
	now := time.Now()
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	srv.Seed(searchBook+"ann.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:ann\nFN:Anna Kovaleva\nN:Kovaleva;Anna;;;\nEMAIL:anna@example.com\nEMAIL:a.k@work.example\nEND:VCARD\n")
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT", "VTODO", "VJOURNAL"}})
	ev := func(uid, extra string, at time.Time) string {
		return ics("BEGIN:VEVENT\nUID:" + uid + "\nDTSTAMP:20260101T000000Z\nDTSTART:" + icsDay(at) + "\nDTEND:" + icsDay(at.Add(time.Hour)) + "\n" + extra + "END:VEVENT")
	}
	srv.Seed(searchWork+"e1.ics", ev("e1", "SUMMARY:Review with Anna\nATTENDEE;PARTSTAT=ACCEPTED:mailto:anna@example.com\n", now.AddDate(0, -1, 0)))
	srv.Seed(searchWork+"e2.ics", ev("e2", "SUMMARY:Planning ahead\nORGANIZER:mailto:A.K@work.example\n", now.AddDate(0, 1, 0)))
	srv.Seed(searchWork+"e3.ics", ev("e3", "SUMMARY:Anna Kovaleva mentioned\nDESCRIPTION:Anna Kovaleva said hello\n", now.AddDate(0, -1, 0)))
	srv.Seed(searchWork+"e4.ics", ev("e4", "SUMMARY:Old meeting\nATTENDEE:mailto:anna@example.com\n", now.AddDate(0, -14, 0)))
	srv.Seed(searchWork+"t1.ics", ics("BEGIN:VTODO\nUID:t1\nDTSTAMP:20260101T000000Z\nSUMMARY:Send Anna the slides\nRELATED-TO:ann\nEND:VTODO"))
	srv.Seed(searchWork+"n1.ics", ics("BEGIN:VJOURNAL\nUID:n1\nDTSTAMP:20260101T000000Z\nDTSTART:"+icsDay(now.AddDate(0, -2, 0))+"\nSUMMARY:Call notes\nRELATED-TO:ann\nEND:VJOURNAL"))
	srv.SeedFile(searchDocs+"Anna Kovaleva contract.pdf", "pdf")
	srv.SeedFile(searchDocs+"kovaleva-cover-v2.pdf", "pdf")
	srv.SeedFile(searchDocs+"unrelated.txt", "x")
	f := connectFixture(t, srv, searchBook, nil)
	tickAll(t, f.h, f.sess, sealed.Collection{AccountID: f.id, Path: searchDocs, Name: "Docs", Kinds: []view.Kind{view.KindFile}})
	card := f.path("contacts") + "/ann"

	// The card does not gather the timeline: its inset is empty until the
	// timeline is opened, and More is always there.
	contact := decode[view.ContactPage](t, f.h.do(get(card, f.sess)))
	if len(contact.Timeline) != 0 || contact.More.Href != card+"/timeline" {
		t.Fatalf("before: inset %+v, more %+v", contact.Timeline, contact.More)
	}
	reports := f.srv.CountRequests("REPORT", "")

	page := decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	if page.Poll.TaskID == "" || page.Name != "Anna Kovaleva" || page.Card.Title != "Anna Kovaleva" {
		t.Fatalf("page = %+v", page)
	}
	waitPoll(t, f.h, f.sess, page.Poll.TaskID, nil)
	if f.srv.CountRequests("REPORT", "") == reports {
		t.Error("the timeline asked no server")
	}
	page = decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	rows := timelineRows(page)
	want := map[string]string{
		"Review with Anna":           "attendee · accepted",
		"Planning ahead":             "organiser",
		"Send Anna the slides":       "related to this person",
		"Call notes":                 "related to this person",
		"Anna Kovaleva contract.pdf": "in the file name",
		"kovaleva-cover-v2.pdf":      "in the file name",
	}
	for title, why := range want {
		if r, ok := rows[title]; !ok || string(r.Why) != why {
			t.Errorf("row %q = %+v (found %v), want why %q", title, r, ok, why)
		}
	}
	for _, absent := range []string{"Anna Kovaleva mentioned", "Old meeting", "unrelated.txt"} {
		if _, ok := rows[absent]; ok {
			t.Errorf("%q is in the timeline", absent)
		}
	}
	if len(page.Groups) < 3 || page.Groups[len(page.Groups)-1].Rubric != "Without a date" ||
		string(page.Groups[len(page.Groups)-1].Rows[0].Title) != "Send Anna the slides" {
		t.Errorf("groups = %+v", page.Groups)
	}
	if first := page.Groups[0].Rows[0]; string(first.Title) != "Planning ahead" {
		t.Errorf("first row %q, want the newest — the one ahead", first.Title)
	}
	// The segments are the frame's (s-contacts-7): links by kind, the label
	// and its count apart — a narrow strip folds them into a choice that
	// writes them apart (SegFold, from-typecase note 28); the one shown now
	// is on and stays a choice.
	sameSegments(t, "timeline", page.Bar.Segments, "s-contacts-7", 0)
	var segments, names []string
	for _, a := range page.Bar.Segments {
		segments = append(segments, segmentWords(a))
		if a.On != (a.ID == "timeline.kind.all") || !a.Enabled || a.Reason != "" {
			t.Errorf("segment %+v: only All is on, and every one can be taken", a)
		}
	}
	for _, o := range frameSegments(t, "s-contacts-7", 0) {
		names = append(names, frameCount.FindStringSubmatch(o.text)[1])
	}
	if want := fmt.Sprintf("%s 6|%s 2|%s 1|%s 1|%s 2", names[0], names[1], names[2], names[3], names[4]); len(names) != 5 || strings.Join(segments, "|") != want {
		t.Errorf("segments = %v, want %s", segments, want)
	}
	if all := page.Bar.Segments[0].Href; all != card+"/timeline" {
		t.Errorf("All goes to %q, want the timeline itself", all)
	}
	events := decode[view.ContactTimelinePage](t, f.h.do(get(actionHref(t, page.Bar.Segments, "timeline.kind.event"), f.sess)))
	if n := len(timelineRows(events)); n != 2 {
		t.Errorf("events segment has %d rows", n)
	}

	// The inset now shows what was opened.
	contact = decode[view.ContactPage](t, f.h.do(get(card, f.sess)))
	if len(contact.Timeline) == 0 {
		t.Error("the inset stays empty after the timeline was opened")
	}

	// The range stays on the strip (s-contacts-7, s-contacts-14): From and
	// To hold the window, Show asks again; «Widen the range» is answered
	// with it, so there is no button of that name.
	if len(page.Range.Presets) != 0 || page.Range.Form == nil {
		t.Fatalf("range = %+v, want the form and no presets", page.Range)
	}
	values := map[string]string{}
	for _, set := range page.Range.Form.Sets {
		for _, r := range set.Rows {
			values[r.Name] = string(r.Value)
		}
	}
	utc := now.UTC()
	today := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	// The strip's fields are typed days now (Typecase ca67dc2, task 322):
	// DD.MM.YYYY, not the ISO the address still takes.
	if values["from"] != today.AddDate(-1, 0, 0).Format("02.01.2006") || values["to"] != today.AddDate(0, 3, 0).Format("02.01.2006") {
		t.Errorf("range form = %v, want 12 months back to 3 ahead", values)
	}
	show := actionByID(page.Range.Form.Actions, "range.show")
	if show == nil || show.Label != "Show" || show.Method != "GET" {
		t.Fatalf("form actions = %+v", page.Range.Form.Actions)
	}
	widened := page.Range.Form.Action + "?" + url.Values{"from": {today.AddDate(0, -15, 0).Format("2006-01-02")}, "to": {values["to"]}}.Encode()
	wide := decode[view.ContactTimelinePage](t, f.h.do(get(widened, f.sess)))
	waitPoll(t, f.h, f.sess, wide.Poll.TaskID, nil)
	wide = decode[view.ContactTimelinePage](t, f.h.do(get(widened, f.sess)))
	if _, ok := timelineRows(wide)["Old meeting"]; !ok {
		t.Errorf("fifteen months back, the meeting 14 months back is missing: %+v", wide.Groups)
	}
	// To is the end of the window: a month ahead leaves out what is later.
	near := page.Range.Form.Action + "?" + url.Values{"to": {today.AddDate(0, 0, 7).Format("2006-01-02")}}.Encode()
	short := decode[view.ContactTimelinePage](t, f.h.do(get(near, f.sess)))
	waitPoll(t, f.h, f.sess, short.Poll.TaskID, nil)
	short = decode[view.ContactTimelinePage](t, f.h.do(get(near, f.sess)))
	if _, ok := timelineRows(short)["Planning ahead"]; ok || string(short.Range.To) != today.AddDate(0, 0, 7).Format("2 January 2006") {
		t.Errorf("to a week ahead: rows %v, range %+v", timelineRows(short), short.Range)
	}

	// Creating from here relates to the person.
	note := actionByID(page.Actions, "timeline.note")
	if note == nil || !strings.Contains(note.Href, "related=ann") {
		t.Errorf("actions = %+v, want Write a note related to the person", page.Actions)
	}
	// An event too (the owner's decisions of 12.10.2026, А10: nobody is
	// invited from here; and a relation is every kind's): New event relates
	// to the person as the note and the task do, and names no attendee.
	event := actionByID(page.Actions, "timeline.event")
	if event == nil || !event.Enabled || !strings.Contains(event.Href, "related=ann") || strings.Contains(event.Href, "attendee") {
		t.Errorf("actions = %+v, want New event related to the person, with no attendee", page.Actions)
	}

	// Followed, the sheets carry the person into what is written.
	f.h.do(get(f.path("calendar"), f.sess)) // any collection works as the last used one
	follow := func(a *view.Action) view.NewSheet {
		t.Helper()
		resp := f.h.do(get(a.Href, f.sess))
		for resp.Code == 303 {
			resp = f.h.do(get(resp.Header().Get("Location"), f.sess))
		}
		return decode[view.NewSheet](t, resp)
	}
	sheet := follow(event)
	if len(sheet.Target.Options) == 0 {
		t.Fatalf("event sheet = %+v", sheet)
	}
	// Nothing chosen yet (s-notes-34): the sheet's fields at once, the
	// relation carried in them; «where» is the first calendar.
	form := formFields(sheet.Form)
	if sheet.Target.Chosen == "" {
		form.Set("into", sheet.Target.Options[0].Value)
	}
	if form.Get("related") != "ann" || form.Get("attendee") != "" {
		t.Fatalf("event quick form = %v, want the person as its relation and no attendee", form)
	}
	form.Set("summary", "Coffee with Anna")
	form.Set("start.date", now.AddDate(0, 0, 7).Format("2006-01-02"))
	form.Set("start.time", "10:00")
	u, _ := url.Parse(sheet.Form.Action)
	if resp := f.h.do(postForm(u.EscapedPath(), f.sess, form)); resp.Code != 303 {
		t.Fatalf("save event: %d %s", resp.Code, resp.Body.String())
	}
	found := false
	for _, p := range f.srv.Paths(searchWork) {
		b, _, _ := f.srv.Object(p)
		found = found || strings.Contains(unfolded(b), "SUMMARY:Coffee with Anna") && strings.Contains(unfolded(b), "RELATED-TO;RELTYPE=SIBLING:ann") && !strings.Contains(unfolded(b), "ATTENDEE")
	}
	if !found {
		t.Error("the new event is not related to the person, or invites somebody")
	}
	// And it stands in the person's timeline by that relation.
	page = decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline?again=1", f.sess)))
	waitPoll(t, f.h, f.sess, page.Poll.TaskID, nil)
	if _, ok := timelineRows(decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess))))["Coffee with Anna"]; !ok {
		t.Error("the event made from the timeline is not in it")
	}
}

var _ = davtest.CalendarHome

// A person can be in a record without a line of their own. SENT-BY names
// who really sent it — the assistant who put the meeting in for someone
// else — and DELEGATED-FROM names the one who handed participation over,
// who is often struck from the attendee list in the same breath. Reading
// only ORGANIZER and ATTENDEE gave both of them an empty timeline over a
// record that names them (RFC 5545 §3.2.18, §3.2.4, §3.2.5).
func TestTimelineFindsThePersonBehindAnotherLine(t *testing.T) {
	now := time.Now()
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	srv.Seed(searchBook+"sec.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:sec\nFN:Vera Sokolova\nEMAIL:vera@example.com\nEND:VCARD\n")
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT"}})
	ev := func(uid, extra string, at time.Time) string {
		return ics("BEGIN:VEVENT\nUID:" + uid + "\nDTSTAMP:20260101T000000Z\nDTSTART:" + icsDay(at) + "\nDTEND:" + icsDay(at.Add(time.Hour)) + "\n" + extra + "END:VEVENT")
	}
	// Sent for the boss, who is the organiser and is not Vera.
	srv.Seed(searchWork+"s1.ics", ev("s1", "SUMMARY:Board meeting\nORGANIZER;SENT-BY=\"mailto:VERA@example.com\":mailto:boss@example.com\n", now.AddDate(0, -1, 0)))
	// Vera gave her seat away and was struck from the list: only the line
	// of the person who took it still names her.
	srv.Seed(searchWork+"s2.ics", ev("s2", "SUMMARY:Standup\nATTENDEE;DELEGATED-FROM=\"mailto:vera@example.com\":mailto:pavel@example.com\n", now.AddDate(0, -2, 0)))
	// And the other way round: Vera is on the list but handed it to Pavel.
	srv.Seed(searchWork+"s3.ics", ev("s3", "SUMMARY:Retro\nATTENDEE;DELEGATED-TO=\"mailto:vera@example.com\":mailto:pavel@example.com\n", now.AddDate(0, -3, 0)))
	// Someone else's delegation is not hers.
	srv.Seed(searchWork+"s4.ics", ev("s4", "SUMMARY:Not hers\nATTENDEE;DELEGATED-FROM=\"mailto:someone@example.com\":mailto:pavel@example.com\n", now.AddDate(0, -1, 0)))
	f := connectFixture(t, srv, searchBook, nil)
	tickAll(t, f.h, f.sess)
	card := f.path("contacts") + "/sec"

	page := decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	waitPoll(t, f.h, f.sess, page.Poll.TaskID, nil)
	rows := timelineRows(decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess))))
	want := map[string]string{
		"Board meeting": "sent for the organiser",
		"Standup":       "delegated this to an attendee",
		"Retro":         "given this by an attendee",
	}
	for title, why := range want {
		if r, ok := rows[title]; !ok || string(r.Why) != why {
			t.Errorf("row %q = %+v (found %v), want why %q", title, r, ok, why)
		}
	}
	if _, ok := rows["Not hers"]; ok {
		t.Errorf("someone else's delegation is in her timeline: %v", rows)
	}
}

// A series is one record with several components, and an occurrence that
// was overridden carries an organiser and attendees of its own. Someone
// added to one Thursday is named nowhere else in the record, so reading
// only the main component left them out of their own timeline (S-15.4).
func TestTimelineReadsEveryComponentOfASeries(t *testing.T) {
	now := time.Now()
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	srv.Seed(searchBook+"guest.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:guest\nFN:Pavel Orlov\nEMAIL:pavel@example.com\nEND:VCARD\n")
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT"}})
	at := now.AddDate(0, 0, -7)
	// The series names someone else throughout; Pavel is on one occurrence.
	srv.Seed(searchWork+"weekly.ics", ics(
		"BEGIN:VEVENT\nUID:weekly\nDTSTAMP:20260101T000000Z\nDTSTART:"+icsDay(at)+"\nDTEND:"+icsDay(at.Add(time.Hour))+
			"\nSUMMARY:Weekly sync\nRRULE:FREQ=WEEKLY;COUNT=6\nATTENDEE:mailto:someone@example.com\nEND:VEVENT\n"+
			"BEGIN:VEVENT\nUID:weekly\nDTSTAMP:20260101T000000Z\nRECURRENCE-ID:"+icsDay(at)+
			"\nDTSTART:"+icsDay(at)+"\nDTEND:"+icsDay(at.Add(time.Hour))+
			"\nSUMMARY:Weekly sync\nATTENDEE;PARTSTAT=ACCEPTED:mailto:pavel@example.com\nEND:VEVENT"))
	f := connectFixture(t, srv, searchBook, nil)
	tickAll(t, f.h, f.sess)
	card := f.path("contacts") + "/guest"

	page := decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	waitPoll(t, f.h, f.sess, page.Poll.TaskID, nil)
	rows := timelineRows(decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess))))
	if r, ok := rows["Weekly sync"]; !ok || string(r.Why) != "attendee · accepted" {
		t.Errorf("the occurrence Pavel was added to: %+v (found %v, all %v)", r, ok, rows)
	}
}

// s-contacts-7, owner's decision 24.09.2026: the timeline's rail is «Where
// to look» — the calendars with the calendar's own ticks, each counting what
// it found of this person, the combined row their sum — and Apply there
// changes those ticks and comes back to the timeline, which asks again. A
// way back is taken only to a timeline of this Carrel.
func TestTimelineRailIsWhereItLooks(t *testing.T) {
	now := time.Now()
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	srv.Seed(searchBook+"ann.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:ann\nFN:Anna Kovaleva\nEMAIL:anna@example.com\nEND:VCARD\n")
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT"}})
	srv.Seed(searchWork+"e1.ics", ics("BEGIN:VEVENT\nUID:e1\nDTSTAMP:20260101T000000Z\nDTSTART:"+icsDay(now.AddDate(0, -1, 0))+
		"\nSUMMARY:Review with Anna\nATTENDEE:mailto:anna@example.com\nEND:VEVENT"))
	f := connectFixture(t, srv, searchBook, nil)
	tickAll(t, f.h, f.sess)
	card := f.path("contacts") + "/ann"

	page := decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	waitPoll(t, f.h, f.sess, page.Poll.TaskID, nil)
	page = decode[view.ContactTimelinePage](t, f.h.do(get(card+"/timeline", f.sess)))
	rail := page.Rail
	// The sections come first (TestTimelineRailHasTheSectionsAndNoFeedNumber);
	// the way back is the last row.
	if len(rail.Nav) == 0 {
		t.Fatal("no nav")
	}
	if back := rail.Nav[len(rail.Nav)-1]; back.Action.Label != "Back to list" || back.Action.Href != f.path("contacts") {
		t.Errorf("nav = %+v", rail.Nav)
	}
	if len(rail.Sections) != 1 || rail.Sections[0].Account != "Where to look" {
		t.Fatalf("sections = %+v", rail.Sections)
	}
	rows := rail.Sections[0].Rows
	if len(rows) != 2 || rows[0].Label != "Combined calendar" || rows[1].Label != "Work" || rows[1].Tick != view.TickOn {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].Count == nil || *rows[1].Count != 1 || rows[0].Count == nil || *rows[0].Count != 1 {
		t.Errorf("counts: combined %v, Work %v", rows[0].Count, rows[1].Count)
	}

	if rail.Ticks == nil {
		t.Fatal("the rail has no form for its ticks")
	}
	sent := url.Values{}
	for _, r := range rail.Ticks.Sets[0].Rows {
		sent.Set(r.Name, string(r.Value))
	}
	rec := f.h.do(postForm(rail.Ticks.Action, f.sess, sent))
	if rec.Code != 303 || rec.Header().Get("Location") != card+"/timeline?again=1" {
		t.Fatalf("apply: %d → %q, want %q", rec.Code, rec.Header().Get("Location"), card+"/timeline?again=1")
	}
	if got := selected(t, f.h, f.sess, view.KindEvent); len(got) != 0 {
		t.Errorf("the calendar's own ticks did not change: %v", got)
	}
	for _, back := range []string{"https://evil.example/app/contacts/x/timeline", "/app/settings/connections", "/app/contacts/../settings/timeline"} {
		rec := f.h.do(postForm("/app/sources/calendar", f.sess, url.Values{"back": {back}}))
		if loc := rec.Header().Get("Location"); loc != "/app/calendar" {
			t.Errorf("back %q led to %q", back, loc)
		}
	}
}
