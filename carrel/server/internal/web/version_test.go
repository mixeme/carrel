package web_test

// The status line of the desktop app (D-1.2) reads the server's build: both
// versions are named as a pair, so a machine answer with the version and the
// commit is owed. Written red on the code of 15.12.2026 (C-16).

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestVersionAnswer(t *testing.T) {
	h := newHarness(t)
	h.srv.SetBuild("0.6.6", "abc12345")

	rec := h.do(get("/api/version", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Version string `json:"version"`
		Commit  string `json:"commit"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body: %v (%s)", err, rec.Body)
	}
	if out.Version != "0.6.6" || out.Commit != "abc12345" {
		t.Errorf("got %q / %q", out.Version, out.Commit)
	}
}
