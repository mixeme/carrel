package web_test

import (
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// The screen of the mentions (mockup 7.23, mentions-2) says where the person
// is named, not where they take part: the cards that relate to them and the
// records whose text says @them, out of what the session has read — the
// screen asks no server of its own.
func TestTheMentionsScreenSaysWhoNamesThePerson(t *testing.T) {
	f := contactsFixture(t, false,
		"BEGIN:VCARD\nVERSION:4.0\nUID:anna\nFN:Anna Kovalyova\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:petr\nFN:Petr Kovalyov\nRELATED:urn:uuid:anna\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:team\nFN:Editorial\nKIND:group\nMEMBER:anna\nEND:VCARD\n",
		"BEGIN:VCARD\nVERSION:4.0\nUID:vitya\nFN:Viktor\nNOTE:Asked [Anna](urn:uuid:anna) to read it.\nEND:VCARD\n",
	)
	// The list is read first: the screen reads the session's index, not the
	// book (D-5.3 of the plan: «no second ask»).
	_ = decode[view.ContactsListPage](t, f.h.do(get(f.path("contacts"), f.sess)))

	page := decode[view.MentionsPage](t, f.h.do(get(f.path("contacts")+"/"+url.PathEscape("anna")+"/mentions", f.sess)))
	if string(page.Name) != "Anna Kovalyova" {
		t.Errorf("the head names %q", page.Name)
	}
	var rubrics []string
	rows := map[string]string{}
	for _, g := range page.Groups {
		rubrics = append(rubrics, string(g.Rubric))
		for _, r := range g.Rows {
			rows[string(r.Title)] = string(g.Rubric) + " · " + string(r.Why)
		}
	}
	if len(rubrics) != 2 || rubrics[0] != "In other cards" || rubrics[1] != "Named with @" {
		t.Fatalf("the groups = %v, want «In other cards» then «Named with @»", rubrics)
	}
	// A card that relates to her, a group that lists her as a member, and a
	// card whose note says @her: the group is how it names her, not the kind
	// of the record.
	for title, want := range map[string]string{
		"Petr Kovalyov": "In other cards · related to this card",
		"Editorial":     "In other cards · lists them as a member",
		"Viktor":        "Named with @ · Asked [Anna](urn:uuid:anna) to read it.",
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
}

// The empty screen (mentions-5) says «nobody names them», and a session that
// read nothing says that instead: «not looked» is not «nobody names them».
func TestTheMentionsScreenSaysWhatWasNotRead(t *testing.T) {
	f := contactsFixture(t, false, "BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada\nEND:VCARD\n")
	here := f.path("contacts") + "/" + url.PathEscape("ada") + "/mentions"

	page := decode[view.MentionsPage](t, f.h.do(get(here, f.sess)))
	if len(page.Groups) != 0 || page.Empty == "" {
		t.Fatalf("an unread session: %d groups, empty %q", len(page.Groups), page.Empty)
	}

	_ = decode[view.ContactsListPage](t, f.h.do(get(f.path("contacts"), f.sess)))
	page = decode[view.MentionsPage](t, f.h.do(get(here, f.sess)))
	if page.Empty == "" || page.Empty == "No list has been read in this session yet: open one, and the screen will show who names Ada." {
		t.Errorf("a read session says %q", page.Empty)
	}
}
