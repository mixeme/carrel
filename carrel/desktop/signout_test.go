package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The frame's Connection group (desktop-13: «Signed in as … Sign out…»). The
// sign-out is the product's own: its POST carries the session's CSRF token,
// which the proxy does not have, so the app's page links to where it lives
// instead of drawing a second one. The proxy's half is already there: when
// the server's answer clears the remember cookie, the keychain entry goes
// with it (proxy.go) — the first half below holds that as it stands.
func TestSigningOutDropsTheRememberedSecret(t *testing.T) {
	box := fakeKeychain(t)
	(*box)["signin"] = "s-1.KEEPME"
	var asked string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		if r.URL.Path == "/logout" {
			// The server ends the session and clears the remember cookie.
			http.SetCookie(w, &http.Cookie{Name: rememberCookie, Value: "", MaxAge: -1, Path: "/"})
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.PostForm(p.addr+"logout", url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if asked != "/logout" {
		t.Fatalf("the proxy asked %q", asked)
	}
	if _, ok := (*box)["signin"]; ok {
		t.Errorf("the secret stands after the sign-out: %q", (*box)["signin"])
	}

	// The settings page leads to the product's own sign-out, as the frame draws
	// the group.
	page := getText(t, p.addr+"app-settings")
	if !strings.Contains(page, "Sign out…") || !strings.Contains(page, `href="/app/settings/account"`) {
		t.Errorf("the page has no way to the sign-out:\n%s", page)
	}
}
