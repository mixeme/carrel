package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/view"
	"github.com/emersion/go-webdav/caldav"
)

func menuHref(t *testing.T, menu []view.MenuItem, id string) string {
	t.Helper()
	for _, m := range menu {
		if m.ID == id {
			return m.Href
		}
	}
	t.Fatalf("no menu item %q in %+v", id, menu)
	return ""
}

func lastAudit(h *harness) (what, detail string) {
	snap := h.st.Snapshot()
	e := snap.Audit[len(snap.Audit)-1]
	return e.What, e.Detail
}

// S-12.1–12.2: a new calendar takes its address from the name, carries name,
// colour and component set in one MKCALENDAR, joins the catalog at exactly the
// path discovery reports, and a second one with the same name gets a suffix.
func TestNewCalendarTakesItsAddressFromTheName(t *testing.T) {
	f := calendarFixture(t, nil)

	sheet := decode[view.CollectionNewSheet](t, f.h.do(get("/app/collections/new?kind=task&a="+f.id, f.sess)))
	if sheet.Kind != view.KindTask || sheet.Target.Chosen != f.id || sheet.Failure != nil {
		t.Fatalf("sheet = %+v", sheet)
	}
	var selected []string
	for _, o := range rowNamed(t, sheet.Form, "components").Options {
		if o.Selected {
			selected = append(selected, o.Value)
		}
	}
	if strings.Join(selected, " ") != "VTODO" {
		t.Errorf("components selected = %v, want the kind the sheet was opened for", selected)
	}
	if n := len(rowNamed(t, sheet.Form, "colour").Options); n != 6 {
		t.Errorf("palette = %d tones, want the six of C-10", n)
	}
	// The hint in pieces since Кл3, the address in mono.
	address := rowNamed(t, sheet.Form, "address")
	if len(address.HintRuns) == 0 || address.HintRuns[0].Mark != view.RunMono || !strings.Contains(string(address.HintRuns[0].Text), davtest.CalendarHome) {
		t.Errorf("address hint = %+v, want the home it goes into, in mono", address.HintRuns)
	}

	form := url.Values{"account": {f.id}, "name": {"Дни рождения"}, "colour": {"#6B4E7A"}, "components": {"VTODO", "VEVENT"}}
	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess, form))
	path := davtest.CalendarHome + "dni-rozhdeniya/"
	// Done, to the collection itself: opened from nowhere in particular, a
	// new calendar stays in Calendar (the owner's word of 08.12.2026).
	want := "/app/calendar/" + f.id + "/" + url.PathEscape(path)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Fatalf("create: %d %q, want %q", rec.Code, rec.Header().Get("Location"), want)
	}
	cal, ok := f.srv.Calendar(path)
	if !ok || cal.Name != "Дни рождения" || strings.Join(cal.SupportedComponentSet, " ") != "VEVENT VTODO" {
		t.Errorf("server calendar = %+v (found %v)", cal, ok)
	}
	if c := f.srv.Colour(path); c != "#6b4e7a" {
		t.Errorf("calendar-color = %q", c)
	}
	entry, ok := catalogOf(t, f).Collection(f.id, path)
	if !ok || entry.Name != "Дни рождения" || entry.Colour != "#6b4e7a" || !entry.Has(view.KindEvent) || !entry.Has(view.KindTask) || entry.Has(view.KindNote) {
		t.Errorf("catalog entry = %+v (found %v)", entry, ok)
	}
	if what, detail := lastAudit(f.h); what != "collection.create" || detail != f.id {
		t.Errorf("audit = %s %s", what, detail)
	}
	decode[view.AgendaPage](t, f.h.do(get("/app/calendar/"+f.id+"/"+url.PathEscape(path), f.sess)))

	// The same name again: its address is taken, and the save is refused
	// at the name — no address of its own is made up (the owner's decision
	// of 16.10.2026, Кл5).
	again := decode[view.CollectionNewSheet](t, f.h.do(postForm("/app/collections/new?kind=event", f.sess, form)))
	if row := rowNamed(t, again.Form, "name"); row.Error != "Something already lives at dni-rozhdeniya/ on this server. Give it another name." || row.Value != "Дни рождения" {
		t.Errorf("same name again: %+v", row)
	}
	if _, ok := f.srv.Calendar(davtest.CalendarHome + "dni-rozhdeniya-2/"); ok {
		t.Error("an address of its own was made up")
	}
	if a := rowNamed(t, again.Form, "address"); a.From != "name" || a.Placeholder != "dni-rozhdeniya" {
		t.Errorf("address = %+v, want it to follow the name", a)
	}

	if n := rediscoverPage(t, f).Notices; len(n) != 1 || !strings.Contains(string(n[0].Body), "the list is the same as on the server") {
		t.Errorf("re-discovery sees the new calendars as new: the catalog path differs from the server's: %+v", n)
	}
}

// docs/servers.md, SV-41: a server that makes the calendar and drops the
// colour the MKCALENDAR carried, saying so in a propstat of the answer and
// still calling it 201. The colour is sent again on its own, and the catalog
// keeps what the server holds — a swatch kept here alone would be one no
// other client draws, while C-10 went on calling it the colour the server
// sent.
// A calendar deleted on Nextcloud stays in its trash bin at its address
// (docs/servers.md, SV-30): the address is taken by something the person no
// longer sees, and the refusal says so (the owner's decision of 18.11.2026).
func TestAnAddressHeldByTheServersTrashBinSaysSo(t *testing.T) {
	f := calendarFixture(t, nil)
	gone := davtest.CalendarHome + "lichnyi/"
	f.srv.AddCalendar(caldav.Calendar{Path: gone, Name: "Личный"})
	f.srv.Trash(gone, "2026-11-17T21:53:30+00:00")

	post := func(v url.Values) view.CollectionNewSheet {
		t.Helper()
		v.Set("account", f.id)
		v.Set("components", "VEVENT")
		return decode[view.CollectionNewSheet](t, f.h.do(postForm("/app/collections/new?kind=event", f.sess, v)))
	}
	if row := rowNamed(t, post(url.Values{"name": {"Личный"}}).Form, "name"); row.Error != "Something deleted at lichnyi/ is still in this server's trash bin. Give it another name, or empty the trash bin on the server." {
		t.Errorf("name held by the trash bin: %+v", row)
	}
	if row := rowNamed(t, post(url.Values{"name": {"Мой"}, "address": {"lichnyi"}}).Form, "address"); row.Error != "Something deleted at this address is still in the server's trash bin." {
		t.Errorf("address held by the trash bin: %+v", row)
	}
	if n := f.srv.CountRequests("MKCALENDAR", ""); n != 0 {
		t.Errorf("%d MKCALENDAR sent to an address the trash bin holds", n)
	}
}

func TestCreateSettlesAColourTheServerDroppedAtCreation(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.CreateDropsColour = true

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Trips"}, "colour": {"#6B4E7A"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	path := davtest.CalendarHome + "trips/"
	if n := f.srv.CountRequests("PROPPATCH", path); n != 1 {
		t.Errorf("PROPPATCH requests = %d, want the one that sends the dropped colour again", n)
	}
	if c := f.srv.Colour(path); c != "#6b4e7a" {
		t.Errorf("the server holds %q, want the colour sent again after the create dropped it", c)
	}
	entry, ok := catalogOf(t, f).Collection(f.id, path)
	if !ok || entry.Colour != "#6b4e7a" {
		t.Errorf("catalog colour = %q (found %v), want the one the server holds", entry.Colour, ok)
	}
}

// docs/servers.md, SV-19: a server that answers 201 and puts the collection at
// an address of its own, saying nothing about it. What goes into the catalog
// is where it went, not where it was asked to go: an entry that points at
// nothing opens nothing, and every write after it would go to the wrong place.
func TestCreateWhereTheServerPicksTheAddress(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.CreateAssignsItsOwnAddress = true
	before := map[string]bool{}
	for _, c := range catalogOf(t, f).Collections {
		before[c.Path] = true
	}

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Trips"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	asked := davtest.CalendarHome + "trips/"
	if _, ok := f.srv.Calendar(asked); ok {
		t.Fatal("the fixture kept the address it was given: this test would hold nothing")
	}

	var placed string
	for _, c := range catalogOf(t, f).Collections {
		if !before[c.Path] {
			placed = c.Path
		}
	}
	if placed == "" || placed == asked {
		t.Fatalf("the catalog holds %q, want the address the server picked", placed)
	}
	if cal, ok := f.srv.Calendar(placed); !ok || cal.Name != "Trips" {
		t.Errorf("the catalog points at %q, which the server does not hold as Trips: %+v %v", placed, cal, ok)
	}
	// And the page at that address opens.
	decode[view.AgendaPage](t, f.h.do(get("/app/calendar/"+f.id+"/"+url.PathEscape(placed), f.sess)))
}

// Yandex puts a new calendar at an address of its own and, for a moment,
// does not list it in the home (docs/servers.md, SV-19, SV-62): the home
// read once right after the create held nothing new, and the sheet said
// «Made, but not at the address it was given … could not tell which» to
// every calendar made there (acceptance on our test servers, 18.11.2026).
// The home is read again for a short while.
func TestCreateFindsACalendarTheServerListsLate(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.CreateAssignsItsOwnAddress = true
	f.srv.ListsNewLate = 2

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Trips"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, c := range catalogOf(t, f).Collections {
		if cal, ok := f.srv.Calendar(c.Path); ok && cal.Name == "Trips" {
			found = true
		}
	}
	if !found {
		t.Error("the calendar the server listed late is not in the catalog")
	}
}

// A calendar made a moment before and listed late is new in the home too
// when the next one is made (Yandex, SV-62: «Записи» then «Дневник» on the
// acceptance stand, 18.11.2026): of two new children, the new collection is
// the one with the name it was given.
func TestCreateTellsItsCalendarByNameAmongTwoNew(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.CreateAssignsItsOwnAddress = true
	other := davtest.CalendarHome + "events-900/"
	f.srv.AddCalendar(caldav.Calendar{Path: other, Name: "Записи"})
	f.srv.ListLate(other, 1) // the sheet's read of the home does not see it

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Дневник"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %.600s", rec.Code, rec.Body.String())
	}
	var named []string
	for _, c := range catalogOf(t, f).Collections {
		if c.Path != f.col {
			named = append(named, c.Name)
		}
	}
	if len(named) != 1 || named[0] != "Дневник" {
		t.Errorf("the catalog took %q, want Дневник alone", named)
	}
}

// An address typed by hand is kept as typed, refused when it is not one
// segment, and not suffixed when taken: the person chose it.
func TestNewAddressBookWithAddressByHand(t *testing.T) {
	f := contactsFixture(t, false)
	post := func(v url.Values) view.CollectionNewSheet {
		t.Helper()
		v.Set("account", f.id)
		return decode[view.CollectionNewSheet](t, f.h.do(postForm("/app/collections/new?kind=contact", f.sess, v)))
	}

	if sheet := post(url.Values{"name": {"Team"}, "address": {"../team"}}); rowNamed(t, sheet.Form, "address").Error == "" {
		t.Error("an address with a slash was not refused")
	}
	if sheet := post(url.Values{"name": {"Team"}, "address": {"people"}}); rowNamed(t, sheet.Form, "address").Error == "" ||
		rowNamed(t, sheet.Form, "name").Value != "Team" {
		t.Errorf("a taken address: %+v", sheet.Form)
	}
	if sheet := post(url.Values{"name": {""}}); rowNamed(t, sheet.Form, "name").Error == "" {
		t.Error("an empty name was not refused")
	}
	if n := f.srv.CountRequests("MKCOL", ""); n != 0 {
		t.Fatalf("%d MKCOL sent for refused forms", n)
	}

	rec := f.h.do(postForm("/app/collections/new?kind=contact", f.sess, url.Values{"account": {f.id}, "name": {"Team & Co"}, "address": {"Team_1"}}))
	path := davtest.AddressBookHome + "Team_1/"
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || loc != "/app/contacts/"+f.id+"/"+url.PathEscape(path) {
		t.Fatalf("create: %d %q, want the book's own list", rec.Code, loc)
	}
	if book, ok := f.srv.AddressBook(path); !ok || book.Name != "Team & Co" {
		t.Errorf("server book = %+v (found %v)", book, ok)
	}
	if entry, ok := catalogOf(t, f).Collection(f.id, path); !ok || !entry.Has(view.KindContact) {
		t.Errorf("catalog entry = %+v (found %v)", entry, ok)
	}

	// From a connection card the kind is not known yet: the sheet asks.
	page := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	sheet := decode[view.CollectionNewSheet](t, f.h.do(get(actionHref(t, page.Accounts[0].Actions, "collection.new"), f.sess)))
	if kind := rowNamed(t, sheet.Form, "kind"); len(kind.Options) != 2 || sheet.Target.Chosen != f.id {
		t.Errorf("kind row %+v, chosen %q", kind, sheet.Target.Chosen)
	}
}

// A refusal is the content of the sheet — method, address, code, body — and
// leaves nothing: no collection, no catalog entry, no journal line.
func TestRefusedCreateLeavesNothing(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.Refuse("MKCALENDAR", http.StatusForbidden, `<?xml version="1.0"?><D:error xmlns:D="DAV:"><D:need-privileges/></D:error>`)
	before := len(catalogOf(t, f).Collections)

	sheet := decode[view.CollectionNewSheet](t, f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Trips"}, "components": {"VEVENT"}})))
	// As s-profile-6 draws it (Кл6): one line, the block of C-9.1 — the
	// step, the method, the address and the code, the body, what the code
	// means —, what it means for the person under it, the server in the
	// head; the form travels hidden with Back to the form and Try again.
	n := sheet.Failure
	if n == nil || n.Title != "" || n.Body != "The server would not make it." || n.Details == nil ||
		!strings.HasPrefix(string(n.Details.Summary), "MKCALENDAR "+davtest.CalendarHome+"trips/") {
		t.Fatalf("failure = %+v", n)
	}
	var lines []string
	for _, l := range n.Details.Lines {
		lines = append(lines, string(l))
	}
	if len(lines) != 3 || lines[0] != "[create]  MKCALENDAR "+davtest.CalendarHome+"trips/ → 403" || !strings.Contains(lines[1], "need-privileges") || lines[2] != "no DAV:bind on the calendar home-set" {
		t.Errorf("block = %q", lines)
	}
	// The 403 named with the server (s-profile-6).
	if string(sheet.Explain) != "This account may sign in and read, but "+string(sheet.Stamp)+" would not let it create here. The server does not say why — no such right for the user, or a password issued read-only; whoever runs the server can tell." || sheet.Stamp == "" {
		t.Errorf("explain %q, stamp %q", sheet.Explain, sheet.Stamp)
	}
	for _, set := range sheet.Form.Sets {
		for _, r := range set.Rows {
			if r.Kind != view.InputHidden {
				t.Errorf("a field shown over the refusal: %s", r.Name)
			}
		}
	}
	if formFields(sheet.Form).Get("name") != "Trips" || len(sheet.Actions) != 2 || sheet.Actions[0].Label != "Back to the form" {
		t.Errorf("the form lost what was entered, or the way on: %v %+v", formFields(sheet.Form), sheet.Actions)
	}
	if got := len(catalogOf(t, f).Collections); got != before || auditCount(f.h, "collection.create") != 0 {
		t.Errorf("catalog %d → %d entries, create lines %d", before, got, auditCount(f.h, "collection.create"))
	}
}

// Renaming writes the label and nothing else: displayname and colour in one
// PROPPATCH, no MOVE, the address as it was (S-12.2).
func TestRenameWritesTheLabelNotTheAddress(t *testing.T) {
	f := calendarFixture(t, nil)
	page := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	var href string
	for _, row := range page.Accounts[0].Collections {
		if string(row.Path) == f.col {
			href = menuHref(t, row.Menu, "collection.rename")
		}
	}
	sheet := decode[view.CollectionRenameSheet](t, f.h.do(get(href, f.sess)))
	if !strings.HasSuffix(string(sheet.Address), f.col) || rowNamed(t, sheet.Form, "name").Value != "Work" || sheet.Kind != view.KindEvent {
		t.Fatalf("sheet = %+v", sheet)
	}
	// The address from the server's root, its start an ellipsis; nothing
	// under the colour (s-profile-7; Кл2, Кл9).
	if string(sheet.Address) != "…"+f.col || rowNamed(t, sheet.Form, "colour").Hint != "" {
		t.Errorf("address %q, colour's hint %q", sheet.Address, rowNamed(t, sheet.Form, "colour").Hint)
	}

	u, _ := url.Parse(href)
	rec := f.h.do(postForm(u.Path+"?"+u.RawQuery, f.sess, url.Values{"name": {"Office"}, "colour": {"#3f6e8c"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	if cal, _ := f.srv.Calendar(f.col); cal.Name != "Office" || f.srv.Colour(f.col) != "#3f6e8c" {
		t.Errorf("server = %q %q", cal.Name, f.srv.Colour(f.col))
	}
	if entry, ok := catalogOf(t, f).Collection(f.id, f.col); !ok || entry.Name != "Office" || entry.Colour != "#3f6e8c" {
		t.Errorf("catalog = %+v (found %v)", entry, ok)
	}
	if n := f.srv.CountRequests("MOVE", ""); n != 0 {
		t.Errorf("%d MOVE sent for a rename", n)
	}
	if what, detail := lastAudit(f.h); what != "collection.rename" || detail != f.id {
		t.Errorf("audit = %s %s", what, detail)
	}

	f.srv.Refuse("PROPPATCH", http.StatusForbidden, "")
	sheet = decode[view.CollectionRenameSheet](t, f.h.do(postForm(u.Path+"?"+u.RawQuery, f.sess, url.Values{"name": {"Elsewhere"}})))
	// The refusal stays in the sheet, what was typed in its form (s-profile-30).
	if sheet.Failure == nil || sheet.Failure.Body != "The server would not rename it." ||
		sheet.Failure.Details == nil || !strings.Contains(string(sheet.Failure.Details.Lines[0]), "[rename]  PROPPATCH") || rowNamed(t, sheet.Form, "name").Value != "Elsewhere" {
		t.Errorf("refused rename = %+v", sheet)
	}
	if entry, _ := catalogOf(t, f).Collection(f.id, f.col); entry.Name != "Office" {
		t.Errorf("a refused rename changed the catalog to %q", entry.Name)
	}

	for _, q := range []string{"a=" + f.id + "&c=" + url.QueryEscape(davtest.CalendarHome+"nope/"), "a=a-nobody&c=" + url.QueryEscape(f.col)} {
		if rec := f.h.do(get("/app/collections/rename?"+q, f.sess)); rec.Code != http.StatusNotFound {
			t.Errorf("rename?%s: %d, want 404", q, rec.Code)
		}
	}
}

// A connection that dies after the server has taken the MKCOL, and before
// the answer. The handler asks the home for its children first, so the
// write goes out on a connection the pool had kept idle and the guard sends
// it again (SV-9); the server, which already made the collection, answers
// 405. Until 21.09.2026 Carrel turned that into «The server would not make
// it» over a collection it had just made — the full live run caught it on
// Nextcloud (SV-39).
func TestACollectionMadeOnAConnectionThatDiedIsStillMade(t *testing.T) {
	f := calendarFixture(t, nil)

	f.srv.HangUpOnce("MKCALENDAR")
	form := url.Values{"account": {f.id}, "name": {"Дни рождения"}, "colour": {"#6B4E7A"}, "components": {"VEVENT"}}
	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess, form))
	path := davtest.CalendarHome + "dni-rozhdeniya/"
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	// Made, so done: opened from nowhere in particular, the new calendar
	// stays in Calendar (the owner's word of 08.12.2026).
	if loc := rec.Header().Get("Location"); loc != "/app/calendar/"+f.id+"/"+url.PathEscape(path) {
		t.Fatalf("create went to %q, want the calendar's own list", loc)
	}
	if cal, ok := f.srv.Calendar(path); !ok || cal.Name != "Дни рождения" {
		t.Errorf("server calendar = %+v (found %v)", cal, ok)
	}
	if entry, ok := catalogOf(t, f).Collection(f.id, path); !ok || entry.Name != "Дни рождения" {
		t.Errorf("catalog entry = %+v (found %v)", entry, ok)
	}
}

// docs/servers.md, SV-43: a server that holds every component in every
// calendar whatever the create asked for, with nothing to send again — the
// set is protected, so a PROPPATCH of it is refused. The kinds decide which
// screens a collection appears on, so keeping the narrower set the person
// chose would hide records that are really there: a task written into that
// calendar by another client would show nowhere. The catalog takes the
// server's answer, the way discovery always has.
func TestCreateTakesTheKindsTheServerReports(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.CreateIgnoresComponentSet = true

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess,
		url.Values{"account": {f.id}, "name": {"Trips"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	path := davtest.CalendarHome + "trips/"
	entry, ok := catalogOf(t, f).Collection(f.id, path)
	if !ok {
		t.Fatalf("not in the catalog: %+v", catalogOf(t, f).Collections)
	}
	if !entry.Has(view.KindEvent) || !entry.Has(view.KindTask) || !entry.Has(view.KindNote) {
		t.Errorf("catalog kinds = %v, want the three the server reports", entry.Kinds)
	}
	if strings.Join(entry.Components, " ") != "VEVENT VTODO VJOURNAL VFREEBUSY" {
		t.Errorf("catalog components = %v, want what the server holds", entry.Components)
	}
}

// After a refusal the sheet is the server's answer, and its foot is the way
// on (s-profile-6): «Back to the form» — the form as it was left, no
// refusal, nothing sent — and «Try again», the same form sent once more; no
// Cancel (note 112).
func TestRefusedCreateOffersBackAndAgain(t *testing.T) {
	f := calendarFixture(t, nil)
	f.srv.Refuse("MKCALENDAR", http.StatusForbidden, `<?xml version="1.0"?><D:error xmlns:D="DAV:"><D:need-privileges/></D:error>`)
	form := url.Values{"account": {f.id}, "name": {"Trips"}, "components": {"VEVENT"}}
	sheet := decode[view.CollectionNewSheet](t, f.h.do(postForm("/app/collections/new?kind=event", f.sess, form)))
	var labels []string
	for _, a := range sheet.Actions {
		labels = append(labels, string(a.Label))
	}
	if strings.Join(labels, "|") != "Back to the form|Try again" || !sheet.Actions[0].Primary || sheet.Actions[1].Primary {
		t.Fatalf("actions after a refusal = %+v", sheet.Actions)
	}
	for _, a := range sheet.Actions[:2] {
		if a.Method != "POST" || !a.Enabled || a.Href == "" {
			t.Errorf("%s does not send the form: %+v", a.Label, a)
		}
	}
	tries := f.srv.CountRequests("MKCALENDAR", "")
	back := decode[view.CollectionNewSheet](t, f.h.do(postForm(sheet.Actions[0].Href, f.sess, form)))
	if back.Failure != nil || rowNamed(t, back.Form, "name").Value != "Trips" || len(back.Actions) != 2 || back.Actions[0].Label != "Create" {
		t.Errorf("back to the form = failure %+v, actions %+v", back.Failure, back.Actions)
	}
	if n := f.srv.CountRequests("MKCALENDAR", "") - tries; n != 0 {
		t.Errorf("Back to the form sent %d requests", n)
	}
	again := decode[view.CollectionNewSheet](t, f.h.do(postForm(sheet.Actions[1].Href, f.sess, form)))
	if again.Failure == nil || f.srv.CountRequests("MKCALENDAR", "")-tries != 1 {
		t.Errorf("Try again: failure %+v, sent %d", again.Failure, f.srv.CountRequests("MKCALENDAR", "")-tries)
	}
}

// An account with nothing in it yet is connected: its server named where
// its calendars and address books go, and that is where Carrel makes the
// first one (S-6, S-12). A new account on Radicale is empty; Connect
// refused it at «0 collection(s)» (acceptance on our test servers,
// 18.11.2026), and nothing could be made there.
func TestAnEmptyAccountIsConnectedAndTakesItsFirstCollection(t *testing.T) {
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	f := connectFixture(t, srv, "", nil)

	rec := f.h.do(postForm("/app/collections/new?kind=event", f.sess, url.Values{
		"account": {f.id}, "name": {"Личный"}, "components": {"VEVENT"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create in the empty account: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := srv.Calendar(davtest.CalendarHome + "lichnyi/"); !ok {
		t.Error("the first calendar is not on the server")
	}
}
