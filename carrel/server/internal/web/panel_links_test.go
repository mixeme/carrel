package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// recordHref is the record a row leads to: the row's address, or, when the
// row opens in the panel, the record its ?open= names.
func recordHref(href string) string {
	if _, query, ok := strings.Cut(href, "?"); ok {
		if q, err := url.ParseQuery(query); err == nil && q.Get("open") != "" {
			return q.Get("open")
		}
	}
	return href
}

// Review 15.12.2026, step 12 (finding 28): under CARREL_BASE_PATH the rows
// of a list lost the prefix — Handler() strips it, and panelRows put the
// stripped r.URL.EscapedPath() into the row's Href, so a click on any row
// of the four lists answered 404. The check of the plan: with
// BasePath=/carrel the first row's Href begins with /carrel/app/.
func TestPanelRowsKeepTheBasePath(t *testing.T) {
	f := bookFixture(t, nil, "BEGIN:VCARD\nVERSION:3.0\nUID:ada\nFN:Ada Lovelace\nEND:VCARD\n")
	f.h.cfg.BasePath = "/carrel"
	f.h.rebuild()
	page := decode[view.ContactsListPage](t, f.h.do(get("/carrel"+f.path("contacts"), f.sess)))
	row := page.Groups[0].Rows[0]
	if !strings.HasPrefix(row.Href, "/carrel/app/") {
		t.Fatalf("a row under the base path leads to %q, want /carrel/app/…", row.Href)
	}
	if !strings.Contains(row.Href, "?open=") || recordHref(row.Href) != "/carrel"+f.path("contacts")+"/ada" {
		t.Errorf("the row = %+v", row)
	}
	// The row's address answers with the record in the panel, as at the root:
	// the panel's own address carries the base path too.
	panel := decode[view.ContactsListPage](t, f.h.do(get(row.Href, f.sess)))
	if panel.Details == nil || panel.Details.Source.UID != "ada" {
		t.Errorf("the row's address under the base path holds no panel: %+v", panel.Details)
	}
}

// «Keep the details panel open» (Look.Panel; Typecase's note 75, task 186
// p. 3): ticked — as it stands without a cookie — a row of a list leads to
// the same list with ?open=, and that answer holds the record in the panel;
// not ticked, to the record's page. The list is otherwise the same.
func TestRowsOpenInThePanel(t *testing.T) {
	f := bookFixture(t, nil, "BEGIN:VCARD\nVERSION:3.0\nUID:ada\nFN:Ada Lovelace\nEND:VCARD\n")
	list := f.path("contacts")
	page := decode[view.ContactsListPage](t, f.h.do(get(list, f.sess)))
	row := page.Groups[0].Rows[0]
	if !strings.Contains(row.Href, "?open=") || recordHref(row.Href) != list+"/ada" || row.Target != "details" {
		t.Fatalf("a row with the panel kept open = %+v", row)
	}
	panel := decode[view.ContactsListPage](t, f.h.do(get(row.Href, f.sess)))
	if panel.Details == nil || panel.Details.Source.UID != "ada" {
		t.Errorf("the row's address holds no panel: %+v", panel.Details)
	}
	req := get(list, f.sess)
	req.AddCookie(&http.Cookie{Name: "carrel_look", Value: "panel=0"})
	page = decode[view.ContactsListPage](t, f.h.do(req))
	if got := page.Groups[0].Rows[0].Href; got != list+"/ada" {
		t.Errorf("a row with the panel not kept = %q", got)
	}
}
