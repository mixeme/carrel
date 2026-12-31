package bind_test

import (
	"testing"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 53): bind.Form and bind.PostForm
// dropped view.Form.Target, so a form the server marks as answering into a
// zone (the folder's selection form, a queue's answer) printed no
// data-tc-target and the live layer loaded the whole page instead.
func TestFormKeepsItsTarget(t *testing.T) {
	old := bind.Zones
	bind.Zones = render.Targets()
	defer func() { bind.Zones = old }()
	f := view.Form{Action: "/app/files/select", Method: "POST", Target: render.TargetSheet, Select: "/app/files/docs"}
	if got := bind.Form(f, "f"); got.Target != render.TargetSheet {
		t.Errorf("bind.Form Target = %q, want %q", got.Target, render.TargetSheet)
	}
	if got := bind.PostForm(f, "f"); got.Target != render.TargetSheet || got.Select != "/app/files/docs" {
		t.Errorf("bind.PostForm = Target %q, Select %q; want %q, %q", got.Target, got.Select, render.TargetSheet, "/app/files/docs")
	}
	q := view.TransferQueue{Rows: []view.TransferRow{{
		Question: &view.NameClash{Form: &view.Form{Action: "/app/upload/answer", Method: "POST", Target: render.TargetQueue}},
	}}}
	forms := bind.QueueForms(q)
	if len(forms) != 1 || forms[0].Target != render.TargetQueue {
		t.Errorf("queue answer form = %+v, want Target %q", forms, render.TargetQueue)
	}
	// A target the pages do not carry is dropped, as on a button.
	f.Target = "nonsense"
	if got := bind.Form(f, "f"); got.Target != "" {
		t.Errorf("unknown target kept: %q", got.Target)
	}
}
