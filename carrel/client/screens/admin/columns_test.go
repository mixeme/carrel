package admin_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/admin"
	"carrel.dev/carrel/server/view"
)

// heading returns the labels of the table's head in the rendered shell.
func heading(t *testing.T, html string) []string {
	t.Helper()
	i := strings.Index(html, "<thead>")
	j := strings.Index(html, "</thead>")
	if i < 0 || j < i {
		t.Fatalf("no table head in:\n%s", html)
	}
	var labels []string
	for _, part := range strings.Split(html[i:j], "<th")[1:] {
		k := strings.Index(part, ">")
		e := strings.Index(part, "</th>")
		if k < 0 || e < k {
			continue
		}
		labels = append(labels, strings.TrimSpace(part[k+1:e]))
	}
	return labels
}

// Review 15.12.2026, step 19 (finding 64): the admin tables walked their
// canonical column lists and only filtered by the chosen set, so the order a
// person chose in the Columns menu never reached the table.
func TestAdminUsersTableFollowsTheChosenColumnOrder(t *testing.T) {
	p := &view.AdminUsersPage{
		Bar: view.ListBar{Columns: &view.Columns{Items: []view.ColumnItem{
			{ID: "login", Label: "Login", On: true},
			{ID: "created", Label: "Created", On: true},
			{ID: "role", Label: "Role", On: true},
			{ID: "last-login", Label: "Last login"},
		}}},
		Rows: []view.AdminUserRow{{Login: "mix", Role: "Administrator"}},
	}
	got := heading(t, admin.Users(p).Render())
	want := []string{"Login", "Created", "Role", ""}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("head = %v, want %v", got, want)
	}
}

func TestAdminAuditTableFollowsTheChosenColumnOrder(t *testing.T) {
	p := &view.AdminAuditPage{
		Bar: view.ListBar{Columns: &view.Columns{Items: []view.ColumnItem{
			{ID: "when", Label: "When", On: true},
			{ID: "detail", Label: "Detail", On: true},
			{ID: "action", Label: "Action", On: true},
			{ID: "actor", Label: "Actor"},
		}}},
		Rows: []view.AuditRow{{When: "18.12.2026 10:00", What: "login", Who: "mix", Detail: "ok"}},
	}
	got := heading(t, admin.Audit(p).Render())
	want := []string{"When", "Detail", "Action"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("head = %v, want %v", got, want)
	}
}
