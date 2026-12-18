package web

import (
	"testing"
)

// Review 15.12.2026, step 19 (finding 25): textFrom took the chosen option's
// first holder without looking at o.none, so a note linked with «—» chosen
// (a copy without text) still showed «text from» and the collection where no
// text lies.
func TestTextFromOfAnEmptyChoiceIsNil(t *testing.T) {
	empty := groupMember{col: "Empty"}
	withText := groupMember{col: "Notes"}
	lr := linkedRecord{
		asked: []groupMember{withText, empty},
		qs: []question{{
			id:     "TEXT",
			chosen: 1,
			opts: []answerOption{
				{value: recValue{Key: "abc"}, holders: []groupMember{withText}},
				{none: true, holders: []groupMember{empty}},
			},
		}},
	}
	if got := lr.textFrom(); got != nil {
		t.Errorf("textFrom of an empty choice = %+v, want nil", got)
	}
	lr.qs[0].chosen = 0
	if got := lr.textFrom(); got == nil || string(got.Name) != "Notes" {
		t.Errorf("textFrom of the copy with text = %+v, want Notes", got)
	}
}
