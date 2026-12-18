package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 58): changeAddress returned early when
// the address typed was the confirmed one and something was pending, so the
// RequestEmail branch that clears the pending address was unreachable from
// the form — typing the address in use did not cancel the change. It now
// goes to RequestEmail, which clears it.
func TestTypingTheAddressInUseCancelsThePendingOne(t *testing.T) {
	h := newHarness(t)
	adminID := h.admin("alice", "password123")
	h.invite(adminID, "bob", "bobpass123")
	h.confirmAddress("bob", "bob@example.org")
	h.relayed()
	bob := h.login("bob", "bobpass123")
	if rec := h.do(postForm("/app/settings/account", bob, url.Values{"email": {"other@example.org"}})); rec.Code != http.StatusSeeOther {
		t.Fatalf("request the change: %d %s", rec.Code, rec.Body)
	}
	if snap := h.st.Snapshot(); snap.UserByLogin("bob").PendingEmail != "other@example.org" {
		t.Fatalf("pending = %q, want other@example.org", snap.UserByLogin("bob").PendingEmail)
	}
	// Typing the address in use cancels it: no pending address, the token gone.
	if rec := h.do(postForm("/app/settings/account", bob, url.Values{"email": {"bob@example.org"}})); rec.Code != http.StatusSeeOther {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
	}
	snap := h.st.Snapshot()
	u := snap.UserByLogin("bob")
	if u.PendingEmail != "" {
		t.Errorf("pending = %q after typing the address in use", u.PendingEmail)
	}
	for _, tok := range snap.Tokens {
		if tok.Kind == "email_confirm" && tok.UserID == u.ID && !tok.Used {
			t.Errorf("the pending link is still live: %+v", tok)
		}
	}
	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", bob)))
	if page.Email.State == view.EmailPending {
		t.Errorf("the page still says pending: %+v", page.Email)
	}
}
