package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 61): postAccountSessions threw away
// the error of RevokeSignInSecret. With the write failing, the session was
// ended in memory, the remember record stayed live, and the page said
// nothing; the next request without the session cookie revived the session
// as if End had never been pressed. A failed revoke now refuses the end and
// says so.
func TestAnEndWhoseSecretIsNotRevokedSaysSo(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	rec := h.signIn("alice", "password123", url.Values{"remember": {"on"}})
	if rememberOf(rec) == nil {
		t.Fatal("no remember cookie")
	}
	// Another session, without remember: from it the first one is ended.
	other := h.anonPostForm("/login", "/login", url.Values{"login": {"alice"}, "password": {"password123"}})
	otherRec := h.do(other)
	var sid string
	for _, c := range otherRec.Result().Cookies() {
		if c.Name == "carrel_sid" || c.Name == "__Host-carrel_sid" {
			sid = c.Value
		}
	}
	if sid == "" {
		t.Fatalf("no session: %d", otherRec.Code)
	}
	sess, _ := h.mgr.Get(sid)
	// Find the first session's shown name (not current, has a remember).
	var target string
	for _, in := range h.mgr.SessionsOf(sess.AccountID()) {
		if in.PublicID != sess.PublicID() && in.SignIn != "" {
			target = in.PublicID
		}
	}
	if target == "" {
		t.Fatal("no other remembered session")
	}
	h.st.FailWrites(errors.New("disk full"))
	body := h.do(postForm("/app/settings/account", sess, url.Values{"op": {"end"}, "s": {target}}))
	h.st.FailWrites(nil)
	if body.Code != http.StatusSeeOther {
		t.Fatalf("end: %d", body.Code)
	}
	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", sess)))
	var said string
	for _, n := range page.Notices {
		said += string(n.Title) + " " + string(n.Body) + " "
	}
	if !strings.Contains(strings.ToLower(said), "not ended") && !strings.Contains(strings.ToLower(said), "remember") {
		t.Errorf("a failed revoke was not said: notices %q", said)
	}
	if n := h.mgr.LiveCount(sess.AccountID()); n != 2 {
		t.Errorf("live sessions = %d, want the remembered one kept while its record stands", n)
	}
}
