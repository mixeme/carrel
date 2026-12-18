package agenda_test

import (
	"testing"

	"carrel.dev/carrel/client/screens/agenda"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 18 (finding 62): fields took the last element of
// the value for the zone badge, but FieldsItem appends From after the badge,
// so a field with both — a linked event in two books, made in another zone —
// made the assertion fail and the panel panicked (500). event.go already
// searches for the badge from the end; agenda did not. The check: an
// AgendaPage whose Details carry a When field with Runs, Badge and From
// draws without a panic.
func TestThePanelWithAZoneBadgeAndFromDraws(t *testing.T) {
	p := &view.AgendaPage{Details: &view.Details{
		Title: "Событие",
		Fields: []view.Field{{
			Label: "When",
			Runs:  view.Runs{{Text: "10:00 – 11:00", Mark: view.RunMono}, {Text: ", Monday 10 August"}},
			Badge: view.Badge{Label: "created 12:00 Asia/Yekaterinburg"},
			From:  &view.FieldFrom{Name: "Team", Colour: "#3366CC"},
		}},
	}}
	html := agenda.Screen(p).Render()
	if html == "" {
		t.Fatal("the agenda drew nothing")
	}
}
