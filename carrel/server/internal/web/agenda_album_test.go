package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// findAgendaRow finds a row of an agenda by its UID: the day it stands on and
// the row itself.
func findAgendaRow(page view.AgendaPage, uid string) (view.AgendaDay, view.AgendaRow, bool) {
	for _, d := range page.Days {
		for _, r := range d.Rows {
			if r.UID == uid {
				return d, r, true
			}
		}
	}
	return view.AgendaDay{}, view.AgendaRow{}, false
}

// dayUIDs are the UIDs of a day's rows in the order the day draws them.
func dayUIDs(d view.AgendaDay) []string {
	var out []string
	for _, r := range d.Rows {
		out = append(out, r.UID)
	}
	return out
}

// The album's row in the agenda (Typecase's note 296; s-agenda-1): the agenda
// and the combined agenda lay an album of the collections the session knows
// it in on the day it stands on — DTSTART when it has one, else the day it
// last changed — as an all-day row with the badge «album», the place of the
// album as its source and the album's UID as its tick, after the events of
// the day; the count of events leaves the album out.
func TestAlbumRowInAgenda(t *testing.T) {
	t.Run("one-calendar", func(t *testing.T) {
		srv := davtest.New(t)
		srv.Login, srv.Password = "alice", "secret"
		work := davtest.CalendarHome + "work/"
		srv.AddCalendar(caldav.Calendar{Path: work, Name: "Work", SupportedComponentSet: []string{"VEVENT", "VTODO"}})
		srv.SetColour(work, "#4a6b52")
		srv.Seed(work+"e1.ics", ics("BEGIN:VEVENT\nUID:e1\nDTSTAMP:20260801T090000Z\nDTSTART:20260811T063000Z\nDTEND:20260811T073000Z\nSUMMARY:Ревью архитектуры\nEND:VEVENT"))
		srv.Seed(work+"alb1.ics", ics("BEGIN:VTODO\nUID:alb1\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260801T090000Z\nDTSTART;VALUE=DATE:20260811\nSUMMARY:Казань 2026\nX-CARREL-ALBUM-COLOR:#8c6239\nEND:VTODO"))
		f := connectFixture(t, srv, work, func(h *harness) { h.cfg.Timezone = mockupZone })
		f.h.srv.SetClock(mockupNow(t))
		// The session has read no list of tasks yet: the agenda reads the
		// album itself, as the albums section does (S-4.2).
		page := decode[view.AgendaPage](t, f.h.do(get(f.path("calendar"), f.sess)))
		d, row, ok := findAgendaRow(page, "alb1")
		if !ok {
			t.Fatalf("no album row in the agenda: %+v", page.Days)
		}
		if d.Rubric != "Tuesday · 11 August" {
			t.Errorf("the album stands on %q, want «Tuesday · 11 August» (its DTSTART)", d.Rubric)
		}
		if got := strings.Join(dayUIDs(d), ","); got != "e1,alb1" {
			t.Errorf("the day's rows = %q, want the event first and the album after it", got)
		}
		if row.Kind != view.KindTask {
			t.Errorf("album row Kind = %q, want %q (not an event: the count leaves it out)", row.Kind, view.KindTask)
		}
		if row.Time != "all day" {
			t.Errorf("album row Time = %q, want «all day»", row.Time)
		}
		if row.Summary != "Казань 2026" {
			t.Errorf("album row Summary = %q", row.Summary)
		}
		if row.Location != "" {
			t.Errorf("album row Location = %q, want the dash from the client", row.Location)
		}
		wantBadge := view.Badge{Label: "album", Role: view.BadgeNeutral}
		if len(row.Badges) != 1 || row.Badges[0] != wantBadge {
			t.Errorf("album row Badges = %+v, want [%+v]", row.Badges, wantBadge)
		}
		if row.Target != render.TargetDetails {
			t.Errorf("album row Target = %q, want %q", row.Target, render.TargetDetails)
		}
		if page := row.Page; page != "" && !strings.HasPrefix(page, f.path("tasks")+"/alb1") ||
			row.Page == "" && !strings.HasPrefix(row.Href, f.path("tasks")+"/alb1") {
			t.Errorf("album row leads to %q (page %q), want the record of the album in tasks", row.Href, row.Page)
		}
		if row.Stamp != "" || row.Colour != "" {
			t.Errorf("one calendar's row carries a source %q and a colour %q; it shows neither", row.Stamp, row.Colour)
		}
		if page.Bar.Loaded != 1 {
			t.Errorf("the bar counted %d rows, want 1 event", page.Bar.Loaded)
		}
		if n := len(page.Subtitle); n != 3 || string(page.Subtitle[2].Text) != " · 1 event" {
			t.Errorf("subtitle = %+v, want « · 1 event» — the album is no event", page.Subtitle)
		}
		// ?open= opens the album in the panel, as any other row of the agenda.
		open := f.path("calendar") + "?open=" + url.QueryEscape(f.path("tasks")+"/alb1")
		opened := decode[view.AgendaPage](t, f.h.do(get(open, f.sess)))
		if opened.Details == nil {
			t.Fatalf("?open= the album opened no panel: %+v", opened.Days)
		}
		if opened.Details.Title != "Казань 2026" {
			t.Errorf("the album's panel = %q, want its name", opened.Details.Title)
		}
		if _, onRow, found := findAgendaRow(opened, "alb1"); !found || !onRow.On {
			t.Errorf("the album's row is not marked on with the panel: %+v", onRow)
		}
	})

	t.Run("combined", func(t *testing.T) {
		app := albumFixtureApp(t, true)
		nc, rad := app.servers["nextcloud"], app.servers["radicale · vps"]
		nc.Seed(albumLichnyj+"ev3.ics", ics("BEGIN:VEVENT\nUID:ev3\nDTSTAMP:20260801T090000Z\nDTSTART:20260811T063000Z\nDTEND:20260811T073000Z\nSUMMARY:Ревью архитектуры\nEND:VEVENT"))
		// «Казань 2026» stands on its DTSTART (Tuesday); «Поиск» has no
		// DTSTART and stands on its LAST-MODIFIED (Thursday); «Только штамп»
		// has neither and stands on its DTSTAMP (Wednesday); «Весна» lies on
		// the other account; «Позже» falls outside the week.
		nc.Seed(albumAls+"kazan.ics", ics("BEGIN:VTODO\nUID:kazan\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260801T090000Z\nDTSTART;VALUE=DATE:20260811\nSUMMARY:Казань 2026\nCATEGORIES:поездка\nX-CARREL-ALBUM-COLOR:#8c6239\nEND:VTODO"))
		nc.Seed(albumAls+"poisk.ics", ics("BEGIN:VTODO\nUID:poisk\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260813T090000Z\nSUMMARY:Поиск\nX-CARREL-ALBUM-COLOR:#4a6b52\nEND:VTODO"))
		nc.Seed(albumDela+"stamp.ics", ics("BEGIN:VTODO\nUID:stamp\nDTSTAMP:20260812T070000Z\nSUMMARY:Только штамп\nX-CARREL-ALBUM-COLOR:#3f6e8c\nEND:VTODO"))
		nc.Seed(albumAls+"later.ics", ics("BEGIN:VTODO\nUID:later\nDTSTAMP:20260801T090000Z\nDTSTART;VALUE=DATE:20260820\nSUMMARY:Позже\nX-CARREL-ALBUM-COLOR:#a05a2c\nEND:VTODO"))
		rad.Seed(albumAlbumy+"vesna.ics", ics("BEGIN:VTODO\nUID:vesna\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260810T120000Z\nSUMMARY:Весна\nX-CARREL-ALBUM-COLOR:#6b4e7a\nEND:VTODO"))
		// The session has read no list of tasks yet: the combined agenda
		// reads the albums of the collections that hold tasks itself.
		at := "/app/calendar?from=2026-08-10"
		page := combined(t, app.h, app.sess, at, func(p view.AgendaPage) *view.PollBar { return p.Poll })

		type want struct {
			rubric, time, stamp, colour, href string
		}
		wants := map[string]want{
			"kazan": {"Tuesday · 11 August", "all day", "nextcloud · Альбомы", "#4a6b52", app.listPath(t, "tasks", "als") + "/kazan"},
			"poisk": {"Thursday · 13 August", "all day", "nextcloud · Альбомы", "#4a6b52", app.listPath(t, "tasks", "als") + "/poisk"},
			"stamp": {"Wednesday · 12 August", "all day", "nextcloud · Дела", "#4a6b52", app.listPath(t, "tasks", "dela") + "/stamp"},
			"vesna": {"Monday · 10 August", "all day", "radicale · vps · Альбомы", "#6b4e7a", app.listPath(t, "tasks", "albumy") + "/vesna"},
		}
		for uid, w := range wants {
			d, row, ok := findAgendaRow(page, uid)
			if !ok {
				t.Errorf("no album row %q in the combined agenda: %+v", uid, page.Days)
				continue
			}
			if string(d.Rubric) != w.rubric {
				t.Errorf("%s: the day = %q, want %q", uid, d.Rubric, w.rubric)
			}
			if row.Kind != view.KindTask || string(row.Time) != w.time {
				t.Errorf("%s: Kind %q Time %q, want %q «all day»", uid, row.Kind, row.Time, view.KindTask)
			}
			if string(row.Summary) != map[string]string{"kazan": "Казань 2026", "poisk": "Поиск", "stamp": "Только штамп", "vesna": "Весна"}[uid] {
				t.Errorf("%s: Summary = %q", uid, row.Summary)
			}
			if string(row.Stamp) != w.stamp {
				t.Errorf("%s: Stamp = %q, want %q", uid, row.Stamp, w.stamp)
			}
			if string(row.Colour) != w.colour {
				t.Errorf("%s: Colour = %q, want the colour of its collection %q", uid, row.Colour, w.colour)
			}
			if len(row.Badges) != 1 || row.Badges[0] != (view.Badge{Label: "album", Role: view.BadgeNeutral}) {
				t.Errorf("%s: Badges = %+v, want [album]", uid, row.Badges)
			}
			page := row.Page
			if page == "" {
				page = row.Href
			}
			if row.Target != render.TargetDetails || !strings.HasPrefix(page, w.href) {
				t.Errorf("%s: Href %q Page %q Target %q, want the record %q", uid, row.Href, row.Page, row.Target, w.href)
			}
		}
		if _, _, ok := findAgendaRow(page, "later"); ok {
			t.Errorf("an album outside the week is drawn")
		}
		// The album stands after the events of its day (s-agenda-1).
		if tue, _, ok := findAgendaRow(page, "kazan"); ok {
			if got := strings.Join(dayUIDs(tue), ","); got != "ev3,kazan" {
				t.Errorf("Tuesday = %q, want the event first and the album after it", got)
			}
		}
		if wed, _, ok := findAgendaRow(page, "stamp"); ok {
			if got := strings.Join(dayUIDs(wed), ","); got != "ev2,stamp" {
				t.Errorf("Wednesday = %q, want the event first and the album after it", got)
			}
		}
		// The count of events leaves the albums out: ev1, ev2, ev3.
		if page.Bar.Loaded != 3 {
			t.Errorf("the bar counted %d rows, want 3 events", page.Bar.Loaded)
		}
		if n := len(page.Subtitle); n == 0 || !strings.HasSuffix(string(page.Subtitle[n-1].Text), " · 3 events") {
			t.Errorf("subtitle = %+v, want « · 3 events»", page.Subtitle)
		}
		// Tag filter: the album's own categories narrow the agenda too.
		tagged := decode[view.AgendaPage](t, app.h.do(get(at+"&task="+page.Poll.TaskID+"&tag="+url.QueryEscape("поездка"), app.sess)))
		if _, _, ok := findAgendaRow(tagged, "kazan"); !ok {
			t.Errorf("the tag of the album took it away: %+v", tagged.Days)
		}
		for _, uid := range []string{"poisk", "stamp", "vesna", "ev2"} {
			if _, _, ok := findAgendaRow(tagged, uid); ok {
				t.Errorf("%s stands under the tag filter though it has no such category", uid)
			}
		}
		// The tick of the row is the album's UID: selected in the form of
		// the agenda, as an event's is.
		sel := decode[view.AgendaPage](t, app.h.do(get(at+"&task="+page.Poll.TaskID+"&select=kazan", app.sess)))
		if _, selRow, ok := findAgendaRow(sel, "kazan"); !ok || !selRow.Selected {
			t.Errorf("the album's row is not ticked: %+v", selRow)
		}
		if sel.Selected != 1 || sel.SelectField != "item" || sel.Select == nil {
			t.Errorf("selection = %d, field %q, form %v; want one tick in the field item", sel.Selected, sel.SelectField, sel.Select != nil)
		}
	})
}

// The album's tick in the agenda's selection bar (Typecase's note 296): the
// row's tick is the album's UID, and the bar's operations find the album in
// the collections that hold tasks — Export .ics hands its record over and
// Delete removes it, in the combined calendar and in one calendar alike.
// Mark as done of the agenda does not change an album.
func TestAlbumSelectionOperationsInAgenda(t *testing.T) {
	t.Run("combined", func(t *testing.T) {
		app := albumFixtureApp(t, true)
		nc := app.servers["nextcloud"]
		nc.Seed(albumAls+"kazan.ics", ics("BEGIN:VTODO\nUID:kazan\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260801T090000Z\nDTSTART;VALUE=DATE:20260811\nSUMMARY:Казань 2026\nX-CARREL-ALBUM-COLOR:#8c6239\nEND:VTODO"))
		nc.Seed(albumAls+"poisk.ics", ics("BEGIN:VTODO\nUID:poisk\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260813T090000Z\nSUMMARY:Поиск\nX-CARREL-ALBUM-COLOR:#4a6b52\nEND:VTODO"))
		at := "/app/calendar?from=2026-08-10"
		page := combined(t, app.h, app.sess, at, func(p view.AgendaPage) *view.PollBar { return p.Poll })
		if _, _, ok := findAgendaRow(page, "kazan"); !ok {
			t.Fatalf("no album row kazan in the combined agenda: %+v", page.Days)
		}
		// The bar's Export .ics and Delete are on for the ticked album.
		sel := decode[view.AgendaPage](t, app.h.do(get(at+"&task="+page.Poll.TaskID+"&select=kazan", app.sess)))
		on := map[string]bool{}
		for _, a := range sel.Actions {
			if string(a.Label) == "Export .ics" || string(a.Label) == "Delete" {
				on[string(a.Label)] = a.Enabled
			}
		}
		for _, label := range []string{"Export .ics", "Delete"} {
			if !on[label] {
				t.Errorf("operation %q is off with the album ticked: %+v", label, sel.Actions)
			}
		}
		// Mark as done of the agenda changes nothing in the album.
		_, etagBefore, ok := nc.Object(albumAls + "kazan.ics")
		if !ok {
			t.Fatal("the album kazan is not on the server before the operations")
		}
		posted(t, app, "/app/calendar/op", url.Values{"op": {"done"}, "item": {"kazan"}})
		if _, etagAfter, ok := nc.Object(albumAls + "kazan.ics"); !ok || etagAfter != etagBefore {
			t.Errorf("Mark as done changed the album: etag %q -> %q (found %v)", etagBefore, etagAfter, ok)
		}
		// Export .ics hands the album's record over.
		rec := app.h.do(postForm("/app/calendar/op", app.sess, url.Values{"op": {"export"}, "item": {"kazan"}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("export album: %d %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
			t.Errorf("album export Content-Type = %q, want text/calendar", ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, ".ics") {
			t.Errorf("album export Content-Disposition = %q, want .ics", cd)
		}
		body := rec.Body.String()
		for _, want := range []string{"BEGIN:VTODO", "UID:kazan", "SUMMARY:Казань 2026"} {
			if !strings.Contains(body, want) {
				t.Errorf("album export has no %q: %s", want, body)
			}
		}
		// Delete removes the album; the other album stays.
		posted(t, app, "/app/calendar/op", url.Values{"op": {"delete"}, "item": {"kazan"}})
		if _, _, ok := nc.Object(albumAls + "kazan.ics"); ok {
			t.Errorf("the album kazan is still on the server after Delete")
		}
		again := combined(t, app.h, app.sess, at+"&again=1", func(p view.AgendaPage) *view.PollBar { return p.Poll })
		if _, _, ok := findAgendaRow(again, "kazan"); ok {
			t.Errorf("the album kazan is still in the agenda after Delete")
		}
		if _, _, ok := findAgendaRow(again, "poisk"); !ok {
			t.Errorf("the album poisk left the agenda though it was not chosen: %+v", again.Days)
		}
	})

	t.Run("one-calendar", func(t *testing.T) {
		srv := davtest.New(t)
		srv.Login, srv.Password = "alice", "secret"
		work := davtest.CalendarHome + "work/"
		srv.AddCalendar(caldav.Calendar{Path: work, Name: "Work", SupportedComponentSet: []string{"VEVENT", "VTODO"}})
		srv.SetColour(work, "#4a6b52")
		srv.Seed(work+"e1.ics", ics("BEGIN:VEVENT\nUID:e1\nDTSTAMP:20260801T090000Z\nDTSTART:20260811T063000Z\nDTEND:20260811T073000Z\nSUMMARY:Ревью архитектуры\nEND:VEVENT"))
		srv.Seed(work+"alb1.ics", ics("BEGIN:VTODO\nUID:alb1\nDTSTAMP:20260801T090000Z\nLAST-MODIFIED:20260801T090000Z\nDTSTART;VALUE=DATE:20260811\nSUMMARY:Казань 2026\nX-CARREL-ALBUM-COLOR:#8c6239\nEND:VTODO"))
		f := connectFixture(t, srv, work, func(h *harness) { h.cfg.Timezone = mockupZone })
		f.h.srv.SetClock(mockupNow(t))
		op := f.path("calendar") + "/op"
		rec := f.h.do(postForm(op, f.sess, url.Values{"op": {"export"}, "item": {"alb1"}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("export album from one calendar: %d %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
			t.Errorf("album export Content-Type = %q, want text/calendar", ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, ".ics") {
			t.Errorf("album export Content-Disposition = %q, want .ics", cd)
		}
		if body := rec.Body.String(); !strings.Contains(body, "BEGIN:VTODO") || !strings.Contains(body, "UID:alb1") {
			t.Errorf("album export has no VTODO of alb1: %s", body)
		}
		// Mark as done changes nothing in the album.
		_, etagBefore, ok := srv.Object(work + "alb1.ics")
		if !ok {
			t.Fatal("the album alb1 is not on the server before the operations")
		}
		done := f.h.do(postForm(op, f.sess, url.Values{"op": {"done"}, "item": {"alb1"}}))
		if done.Code != http.StatusSeeOther {
			t.Fatalf("Mark as done on the calendar's agenda: %d %s", done.Code, done.Body.String())
		}
		if _, etagAfter, ok := srv.Object(work + "alb1.ics"); !ok || etagAfter != etagBefore {
			t.Errorf("Mark as done changed the album: etag %q -> %q (found %v)", etagBefore, etagAfter, ok)
		}
		// Delete removes the album from the calendar's own collection.
		del := f.h.do(postForm(op, f.sess, url.Values{"op": {"delete"}, "item": {"alb1"}}))
		if del.Code != http.StatusSeeOther {
			t.Fatalf("delete album from one calendar: %d %s", del.Code, del.Body.String())
		}
		if _, _, ok := srv.Object(work + "alb1.ics"); ok {
			t.Errorf("the album alb1 is still on the server after Delete")
		}
		page := decode[view.AgendaPage](t, f.h.do(get(f.path("calendar"), f.sess)))
		if _, _, ok := findAgendaRow(page, "alb1"); ok {
			t.Errorf("the album alb1 is still in the calendar's agenda after Delete")
		}
	})
}
