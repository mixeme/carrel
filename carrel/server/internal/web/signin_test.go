package web_test

// «Remember this browser» and the desktop app's secret (D-1.3, S-27.2). The
// checks run the real request layer: a password sign-in, the cookie it
// leaves, a new request with no session cookie at all, and the rows of the
// account page. Written after the code of 14.12.2026, which had no such
// cookie — the first check below was red on it (no carrel_remember cookie,
// no session revived).

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/view"
)

// signInPosts the sign-in form with a password, or a form without one.
func (h *harness) signIn(login, password string, form url.Values) *httptest.ResponseRecorder {
	h.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	form.Set("login", login)
	form.Set("password", password)
	return h.do(h.anonPostForm("/login", "/login", form))
}

// rememberOf finds the remember cookie a response set.
func rememberOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "carrel_remember" || c.Name == "__Host-carrel_remember" {
			if c.Value != "" && c.MaxAge >= 0 {
				return c
			}
		}
	}
	return nil
}

func TestRememberThisBrowserOpensASession(t *testing.T) {
	h := newHarness(t)
	adminID := h.admin("alice", "password123")
	h.invite(adminID, "bob", "bobpass123")

	rec := h.signIn("bob", "bobpass123", url.Values{"remember": {"on"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	remember := rememberOf(rec)
	if remember == nil {
		t.Fatal("no remember cookie with the box ticked")
	}
	// The secret is stored, not the password; and it names a record.
	snap := h.st.Snapshot()
	bob := snap.UserByLogin("bob")
	if len(bob.SignInSecrets) != 1 || !strings.HasPrefix(remember.Value, bob.SignInSecrets[0].ID+".") {
		t.Fatalf("secrets = %+v, cookie = %q", bob.SignInSecrets, remember.Value)
	}
	if bob.SignInSecrets[0].From != store.SignInFromBrowser || bob.SignInSecrets[0].Name != "Unknown browser" {
		t.Errorf("record = %+v", bob.SignInSecrets[0])
	}

	// A request with no session cookie at all opens the shell: the process
	// has restarted, the cookie has not.
	req := get("/app/contacts", nil)
	req.AddCookie(remember)
	rec = h.do(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("revive: %d %s", rec.Code, rec.Body)
	}
	revived := rememberOf(rec)
	if revived == nil || revived.Value == remember.Value {
		t.Error("a browser's secret did not rotate on use")
	}
	// The new one opens the next request: the session cookie wrote itself, so
	// the rotate-and-continue holds.
	req = get("/app/contacts", nil)
	req.AddCookie(revived)
	rec = h.do(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("the rotated-in secret did not open: %d %s", rec.Code, rec.Body)
	}
}

// A rotated-out secret coming back right after the rotation is the other tab
// of one browser (finding 55, the owner's decision of 20.12.2026, E): it
// opens nothing, but the record stands, the journal is quiet, and the
// browser's next load carries the winner's cookie. Coming back later, it is
// a stolen one (S-27.2): the record is revoked, the secret the thief did not
// get dies with it, and the browser signs in again with the password.
func TestAStaleRememberedSecretIsRevoked(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	rec := h.signIn("alice", "password123", url.Values{"remember": {"on"}})
	remember := rememberOf(rec)
	if remember == nil {
		t.Fatal("no remember cookie")
	}
	// Use it once: the good browser gets the next secret.
	req := get("/app/contacts", nil)
	req.AddCookie(remember)
	revived := rememberOf(h.do(req))
	if revived == nil {
		t.Fatal("no rotation")
	}
	// The old one turns up again at once: a race, not a theft.
	req = get("/app/contacts", nil)
	req.AddCookie(remember)
	if rec := h.do(req); rec.Code != http.StatusSeeOther {
		t.Errorf("the stale secret opened: %d", rec.Code)
	}
	snap := h.st.Snapshot()
	if n := len(snap.UserByLogin("alice").SignInSecrets); n != 1 {
		t.Errorf("a race left %d records, want the browser's one", n)
	}
	for _, e := range snap.Audit {
		if e.What == "signin.stale" {
			t.Errorf("a race wrote a theft line: %+v", e)
		}
	}
	// Past the window (the user service's clock moves), it is a theft.
	h.users.SetClock(time.Now().Add(11 * time.Second))
	req = get("/app/contacts", nil)
	req.AddCookie(remember)
	if rec := h.do(req); rec.Code != http.StatusSeeOther {
		t.Errorf("the stale secret opened past the window: %d", rec.Code)
	}
	snap = h.st.Snapshot()
	if n := len(snap.UserByLogin("alice").SignInSecrets); n != 0 {
		t.Errorf("the record of the stale secret stands: %d", n)
	}
	var stale bool
	for _, e := range snap.Audit {
		if e.What == "signin.stale" {
			stale = true
		}
	}
	if !stale {
		t.Error("the stale secret left no line in the journal")
	}
	// And the honest browser's next secret is dead too: revoked with the
	// record. It types the password again.
	req = get("/app/contacts", nil)
	req.AddCookie(revived)
	if rec := h.do(req); rec.Code != http.StatusSeeOther {
		t.Errorf("the rotated-in secret outlived the record: %d", rec.Code)
	}
}

func TestRememberUntickedLeavesNothing(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	rec := h.signIn("alice", "password123", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign in: %d", rec.Code)
	}
	if c := rememberOf(rec); c != nil {
		t.Error("a remember cookie without the box")
	}
	snap := h.st.Snapshot()
	if n := len(snap.UserByLogin("alice").SignInSecrets); n != 0 {
		t.Errorf("records: %d", n)
	}
}

func TestDesktopAppGetsASecretWithoutATick(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	req := h.anonPostForm("/login", "/login", url.Values{"login": {"alice"}, "password": {"password123"}})
	req.Header.Set("User-Agent", "Carrel desktop/0.1.0 (Windows)")
	rec := h.do(req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	remember := rememberOf(rec)
	if remember == nil {
		t.Fatal("the app got no secret")
	}
	snap := h.st.Snapshot()
	recs := snap.UserByLogin("alice").SignInSecrets
	if len(recs) != 1 || recs[0].From != store.SignInFromApp || recs[0].Name != "Carrel desktop · Windows" {
		t.Fatalf("records = %+v", recs)
	}
	// The app's secret does not rotate: it is not in a browser profile, so
	// the same cookie opens the next session.
	req = get("/app/contacts", nil)
	req.AddCookie(remember)
	req.Header.Set("User-Agent", "Carrel desktop/0.1.0 (Windows)")
	if rec := h.do(req); rec.Code != http.StatusOK {
		t.Fatalf("revive: %d", rec.Code)
	}
}

func TestEndingTheRowRevokesTheSecret(t *testing.T) {
	h := newHarness(t)
	adminID := h.admin("alice", "password123")
	h.invite(adminID, "bob", "bobpass123")
	rec := h.signIn("bob", "bobpass123", url.Values{"remember": {"on"}})
	remember := rememberOf(rec)
	if remember == nil {
		t.Fatal("no remember cookie")
	}
	// The session the secret opened, as the account page lists it.
	req := get("/app/contacts", nil)
	req.AddCookie(remember)
	opened := h.do(req)
	sid := sessionOf(opened)
	if sid == nil {
		t.Fatal("no session cookie from the revive")
	}
	// End that session from another one of the same account.
	other := h.login("bob", "bobpass123")
	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", other)))
	var row view.SessionRow
	haveRow := false
	for _, r := range page.Sessions {
		// The session the secret opened names the browser the record was
		// issued to; the password's session was made without a client.
		if !r.Current && r.End.Enabled && r.Agent == "Unknown browser" {
			row, haveRow = r, true
		}
	}
	if !haveRow {
		t.Fatalf("no other session row: %+v", page.Sessions)
	}
	u, err := url.Parse(row.End.Href)
	if err != nil || u.Query().Get("s") == "" {
		t.Fatalf("the row's End names no session: %q", row.End.Href)
	}
	endPath := u.Path + "?" + u.RawQuery
	if rec := h.do(postForm(endPath, other, url.Values{})); rec.Code != http.StatusSeeOther {
		t.Fatalf("end: %d %s", rec.Code, rec.Body)
	}
	// The secret is gone: the cookie opens nothing.
	req = get("/app/contacts", nil)
	req.AddCookie(remember)
	if rec := h.do(req); rec.Code != http.StatusSeeOther {
		t.Errorf("the secret survived the end of its row: %d", rec.Code)
	}
	snapB := h.st.Snapshot()
	if n := len(snapB.UserByLogin("bob").SignInSecrets); n != 0 {
		t.Errorf("records left: %d", n)
	}
}

// sessionOf is the session cookie a response set.
func sessionOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "carrel_sid" || c.Name == "__Host-carrel_sid" {
			if c.Value != "" && c.MaxAge >= 0 {
				return c
			}
		}
	}
	return nil
}
