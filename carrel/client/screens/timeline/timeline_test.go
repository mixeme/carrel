package timeline

import (
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 18 (finding 66): the timeline's Columns menu saved
// the choice, but every row was still drawn with all four fields — Date,
// Kind, Source — whatever the person unticked. The screen reads Bar.Columns
// now (s-contacts-25: title, date, kind, source; Why follows the title).
func TestChosenTimelineColumnsDrawTheirRow(t *testing.T) {
	cols := &view.Columns{Items: []view.ColumnItem{
		{ID: "title", On: true}, {ID: "date", On: true}, {ID: "kind"}, {ID: "source"},
	}}
	p := &view.ContactTimelinePage{
		Name: "Анна Ковалёва",
		Bar:  view.ListBar{Columns: cols},
		Groups: []view.TimelineGroup{{Rubric: "August", Count: 1, Rows: []view.TimelineRow{{
			Href: "/app/agenda/a/c/e1", Kind: view.KindEvent, When: "10 Aug", Title: "Встреча",
			Why: "attendee · accepted", Stamp: "nextcloud · Работа",
		}}}},
	}
	html := Screen(p).Render()
	if !strings.Contains(html, "tc-col--name") || !strings.Contains(html, "tc-col--date") {
		t.Errorf("the chosen title and date cells are missing:\n%s", html)
	}
	if strings.Contains(html, "tc-col--source") || strings.Contains(html, "tc-col--kind") {
		t.Errorf("a column that was unticked is drawn:\n%s", html)
	}
	if strings.Contains(html, "nextcloud · Работа") {
		t.Errorf("the source stamp is still printed without its column:\n%s", html)
	}
	if !strings.Contains(html, "attendee · accepted") {
		t.Errorf("why the record is here follows the title always:\n%s", html)
	}
}
