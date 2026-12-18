package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Review 15.12.2026, step 19 (finding 50): JSONRenderer.Page, Fragment and
// JSON go through withEmptyLists, but Event marshalled directly, so a nil
// slice inside a poll event's body went out as null where C-6.1 demands [].
func TestEventCarriesEmptyListsAsLists(t *testing.T) {
	type body struct {
		Sources []string `json:"sources"`
		Actions []string `json:"actions"`
	}
	var buf bytes.Buffer
	if err := (JSONRenderer{}).Event(&buf, EventPoll, TargetPoll, body{}, nil); err != nil {
		t.Fatal(err)
	}
	i := strings.Index(buf.String(), "data: ")
	if i < 0 {
		t.Fatalf("no data line in %q", buf.String())
	}
	line := strings.TrimSpace(buf.String()[i+len("data: "):])
	var raw map[string]any
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		t.Fatalf("data line %q: %v", line, err)
	}
	inner, _ := raw["body"].(map[string]any)
	for _, key := range []string{"sources", "actions"} {
		if v, ok := inner[key]; !ok || v == nil {
			t.Errorf("%s = %v in %s, want []", key, v, line)
		}
	}
}
