package web_test

import (
	"net/http"
	"strings"
	"testing"
)

// Review 15.12.2026, step 19 (finding 52): C-7.2 lists the zones and says a
// request for a zone the page does not have is an error, not an empty answer.
// FragmentTarget echoed any header value and writePage answered 200.
func TestAnUnknownFragmentTargetIsRefused(t *testing.T) {
	f := contactsFixture(t, false, "BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada Lovelace\nEND:VCARD\n")
	req := get(f.path("contacts"), f.sess)
	req.Header.Set("Carrel-View", "fragment")
	req.Header.Set("Carrel-Target", "nonsense")
	rec := f.h.do(req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown target: status %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "nonsense") {
		t.Errorf("unknown target echoed: %s", rec.Body.String())
	}
	// A known target still answers its fragment.
	req = get(f.path("contacts"), f.sess)
	req.Header.Set("Carrel-View", "fragment")
	req.Header.Set("Carrel-Target", "main")
	if rec := f.h.do(req); rec.Code != http.StatusOK {
		t.Errorf("main target: status %d, want 200", rec.Code)
	}
}
