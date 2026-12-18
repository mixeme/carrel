package tasks_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/tasks"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 69): the server fills TaskGroup.Rubric
// only when sorted by due; the client always printed a ListGroup and a
// PrintRubric with that rubric — an empty header on screen and an empty line
// on paper when sorted by priority. notes already skips an empty rubric.
func TestATaskGroupWithoutRubricPrintsNoEmptyHeader(t *testing.T) {
	p := &view.TasksPage{Groups: []view.TaskGroup{{
		Rubric: "",
		Count:  1,
		Rows:   []view.TaskRow{{UID: "t1", Summary: "Купить хлеб", Href: "/t/t1"}},
	}}}
	html := tasks.Screen(p).Render()
	if strings.Contains(html, `<span class="tc-rubric"></span>`) {
		t.Errorf("an empty group header is drawn:\n%s", html)
	}
	paper := tasks.Paper(p).Render()
	if strings.Contains(paper, `<div class="tc-print__rub"></div>`) {
		t.Errorf("an empty group rubric is printed:\n%s", paper)
	}
	if !strings.Contains(paper, "Купить хлеб") {
		t.Errorf("the task is missing on paper:\n%s", paper)
	}
}
