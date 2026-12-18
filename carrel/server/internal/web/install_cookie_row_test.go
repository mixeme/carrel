package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 20 (finding "install.go:289"): the Cookie row of
// the installation check said «came back» without checking that the cookie
// did: probeSeen.Cookie was never read, and the probe request carried no
// cookie at all. Behind a proxy that drops cookies the row must say so.
func TestTheCookieRowChecksThatTheCookieCameBack(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	alice := h.login("alice", "password123")
	// A proxy in front of Carrel that forwards everything but the cookie.
	strip := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		h.srv.Handler().ServeHTTP(w, r)
	}))
	defer strip.Close()
	page := decode[view.AdminInstallPage](t, h.do(postForm("/admin/install", alice, url.Values{"url": {strip.URL}})))
	for _, r := range page.Rows {
		if r.Check != "Cookie" {
			continue
		}
		if r.State == view.CheckOK && r.Value != "" {
			t.Errorf("the Cookie row is %q (%q) though the cookie never came back", r.State, r.Value)
		}
		return
	}
	t.Fatal("no Cookie row")
}
