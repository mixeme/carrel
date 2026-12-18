package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"carrel.dev/carrel/server/view"
)

// direct sends a request to the handler as a browser sends it: the one cookie
// it holds, and no twin under the other name — h.do adds the twin for the
// tests' convenience, and that convenience hides exactly this defect.
func direct(h *harness, req *http.Request) *httptest.ResponseRecorder {
	h.t.Helper()
	rec := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec, req)
	return rec
}

// Review 15.12.2026, step 17 (finding 54): postAdminInstall wrote
// cfg.PublicURL = origin in the middle of a request, and every cookie name
// came from that field. An instance started without CARREL_PUBLIC_URL, whose
// administrator enters https://…, read the next request's cookies under
// __Host- names the browser does not have: the admin was thrown to /login
// along with every signed-in person. The check of the plan: PublicURL empty
// at start, sign in, POST /admin/install with https://…, then a GET with
// the one cookie the sign-in gave — the admin page opens, and the cookie
// names this process issues stay the ones it issued at start.
func TestSavingThePublicAddressKeepsEveryCookieName(t *testing.T) {
	h := newHarness(t)
	h.admin("alice", "password123")
	alice := h.login("alice", "password123")
	if h.cfg.PublicURL != "" {
		t.Fatalf("the harness starts with a public address: %q", h.cfg.PublicURL)
	}

	// A parallel reader of the same config the handler writes: under
	// `go test -race` the unsynchronised write is seen here.
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					direct(h, get("/login", nil))
				}
			}
		}()
	}

	rec := direct(h, postForm("/admin/install", alice, url.Values{"url": {"https://carrel.example.org"}}))
	close(stop)
	wg.Wait()
	page := decode[view.AdminInstallPage](t, rec)
	if len(page.Rows) == 0 {
		t.Fatalf("the check answered no rows: %d %s", rec.Code, rec.Body.String())
	}

	// The one cookie the sign-in issued opens the admin page: its name did
	// not change under the browser.
	if got := direct(h, get("/admin/install", alice)); got.Code != http.StatusOK {
		t.Fatalf("the admin was thrown out after the address was saved: %d %s", got.Code, got.Body.String())
	}
	// And the names a fresh answer writes are still the start ones — no
	// __Host- appeared under the browser's feet.
	csrf := csrfOf(direct(h, get("/login", nil)))
	if csrf == nil || csrf.Name != "carrel_csrf" {
		t.Errorf("the sign-in form's cookie is %+v, want the plain name the process started with", csrf)
	}
}

// csrfOf is the anonymous CSRF cookie a response set, under either name.
func csrfOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "carrel_csrf" || c.Name == "__Host-carrel_csrf" {
			return c
		}
	}
	return nil
}
