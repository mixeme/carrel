package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/view"
)

// The screen of the mentions (mockup 7.23, mentions-2) is a search for one
// person over the ticked sources, as the timeline is: it says where the
// person is named — the cards that relate to them, the records whose text
// says @them — and the poll says what it asked and who did not answer.
func TestTheMentionsScreenSaysWhoNamesThePerson(t *testing.T) {
	f := contactsFixture(t, false,
		"BEGIN:VCARD\nVERSION:4.0\nUID:anna\nFN:Anna Kovalyova\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:petr\nFN:Petr Kovalyov\nRELATED:urn:uuid:anna\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:team\nFN:Editorial\nKIND:group\nMEMBER:anna\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:vitya\nFN:Viktor\nNOTE:Asked [Anna](urn:uuid:anna) to read it.\nEND:VCARD\n",
	)
	// The list is ticked and asked, as any search is (the fixture starts
	// unticked).
	tickAll(t, f.h, f.sess)

	page := mentionsOf(t, f, "anna")
	if string(page.Name) != "Anna Kovalyova" {
		t.Errorf("the head names %q", page.Name)
	}
	var rubrics []string
	rows := map[string]string{}
	for _, g := range page.Groups {
		rubrics = append(rubrics, string(g.Rubric))
		for _, r := range g.Rows {
			rows[string(r.Title)] = string(g.Rubric) + " · " + runsText(r.Why)
		}
	}
	if len(rubrics) != 2 || rubrics[0] != "In other cards" || rubrics[1] != "Named with @" {
		t.Fatalf("the groups = %v, want «In other cards» then «Named with @»", rubrics)
	}
	// A card that relates to her, a group that lists her as a member, and a
	// card whose note says @her: the group is how it names her, not the kind
	// of the record. The @-line names the person the way a reader does — the
	// link's words after an @ — not as the Markdown is written.
	for title, want := range map[string]string{
		"Petr Kovalyov": "In other cards · related to this card",
		"Editorial":     "In other cards · lists them as a member",
		"Viktor":        "Named with @ · Asked @Anna to read it.",
	} {
		if got := rows[title]; got != want {
			t.Errorf("%s = %q, want %q", title, got, want)
		}
	}
	// She does not name herself: her own card is no mention of her.
	if _, ok := rows["Anna Kovalyova"]; ok {
		t.Error("the person's own card stands among the mentions")
	}
	if page.Empty != "" {
		t.Errorf("a screen with mentions says %q", page.Empty)
	}
	// The search ran over the sources: the poll says what it polled.
	if page.Poll.TaskID == "" {
		t.Error("the screen started no search")
	}
	if n := len(page.Poll.Sources); n == 0 {
		t.Error("the poll names no source")
	}
	// «Write a note» is the head's primary button, the timeline its companion.
	if len(page.Actions) != 2 || !page.Actions[0].Primary || page.Actions[0].Label != "Write a note" || page.Actions[1].Label != "Timeline" {
		t.Errorf("the head's actions = %+v", page.Actions)
	}
	// The @-line names the person in the accent piece (tc-dim--accent,
	// mentions-2 draws it so): «Asked » · «@Anna» · « to read it.».
	for _, g := range page.Groups {
		for _, r := range g.Rows {
			if string(r.Title) != "Viktor" {
				continue
			}
			accent := ""
			for _, part := range r.Why {
				if part.Mark == view.RunAccent {
					accent = string(part.Text)
				}
			}
			if accent != "@Anna" {
				t.Errorf("the accent piece = %q, want @Anna (pieces %+v)", accent, r.Why)
			}
		}
	}
}

// The empty screen (mentions-5) says what the frame says — «No mentions.» and
// what to do — and nothing else: how many sources answered and who did not is
// the bar's. A search still running says nothing yet.
func TestTheMentionsScreenSaysWhatWasNotRead(t *testing.T) {
	f := contactsFixture(t, false, "BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada\nEND:VCARD\n")
	// A second book on a server that is held: the search is still running
	// when the screen is first drawn.
	other := searchServer(t)
	other.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "Office"})
	if rec := f.h.do(postForm("/app/settings/connections", f.sess, url.Values{
		"server": {other.URL}, "login": {other.Login}, "password": {other.Password},
	})); rec.Code != http.StatusSeeOther {
		t.Fatalf("second connection: %d", rec.Code)
	}
	tickAll(t, f.h, f.sess)
	release := other.Stall("REPORT")
	here := f.path("contacts") + "/" + url.PathEscape("ada") + "/mentions"
	first := decode[view.MentionsPage](t, f.h.do(get(here, f.sess)))
	if first.Poll.TaskID == "" || !first.Poll.Running || first.Empty != "" {
		t.Fatalf("while the search runs: poll %+v, empty %q", first.Poll, first.Empty)
	}
	release()
	page := mentionsOf(t, f, "ada")
	if len(page.Groups) != 0 || page.Empty == "" {
		t.Fatalf("an empty screen: %d groups, empty %q", len(page.Groups), page.Empty)
	}
	if want := "No mentions. Type @ in a note, an event, a task or a card's note to name them."; string(page.Empty) != want {
		t.Errorf("the empty screen says %q, want %q", page.Empty, want)
	}
}

// mentionsOf opens the screen and waits for its search to finish, as any
// screen with a poll does (the timeline's own test).
func mentionsOf(t *testing.T, f davFixture, uid string) view.MentionsPage {
	t.Helper()
	here := f.path("contacts") + "/" + url.PathEscape(uid) + "/mentions"
	rec := f.h.do(get(here, f.sess))
	if rec.Code != 200 {
		t.Fatalf("GET %s: %d %s", here, rec.Code, rec.Body.String())
	}
	first := decode[view.MentionsPage](t, rec)
	if first.Poll.TaskID == "" {
		t.Fatalf("the screen started no search: %+v", first.Bar)
	}
	waitPoll(t, f.h, f.sess, first.Poll.TaskID, nil)
	rec2 := f.h.do(get(here, f.sess))
	if rec2.Code != 200 {
		t.Fatalf("GET %s (after the poll): %d %s", here, rec2.Code, rec2.Body.String())
	}
	return decode[view.MentionsPage](t, rec2)
}
