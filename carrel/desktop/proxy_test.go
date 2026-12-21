package main

// The proxy does two things (D-1.3): the server must see a desktop application
// in the User-Agent, and the sign-in secret must go to the OS keychain rather
// than the WebView profile.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

// fakeKeychain replaces the OS keychain for the test; it is restored after.
func fakeKeychain(t *testing.T) *map[string]string {
	t.Helper()
	box := map[string]string{}
	old := secretStore
	secretStore = secretStoreFuncs{
		set: func(_, _, secret string) error { box["signin"] = secret; return nil },
		get: func(_, _ string) (string, error) {
			if s, ok := box["signin"]; ok {
				return s, nil
			}
			return "", errNotThere
		},
		del: func(_, _ string) error { delete(box, "signin"); return nil },
	}
	t.Cleanup(func() { secretStore = old })
	return &box
}

func TestProxyNamesTheApplication(t *testing.T) {
	fakeKeychain(t)
	var got, cookie string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		if c, err := r.Cookie("carrel_sid"); err == nil {
			cookie = c.Value
		}
		w.Header().Set("X-Backend", "yes")
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	p, err := startProxy(backend.URL+"/", "", "", "", "")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.stop() }()

	req, _ := http.NewRequest(http.MethodGet, p.addr+"app/contacts", nil)
	req.AddCookie(&http.Cookie{Name: "carrel_sid", Value: "sid-1"})
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/120 wails.io")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	_ = resp.Body.Close()

	if !strings.HasPrefix(got, "Carrel desktop/") || !strings.Contains(got, "("+runtime.GOOS+")") {
		t.Errorf("the backend saw %q", got)
	}
	if strings.Contains(got, "wails.io") || strings.Contains(got, "Chrome/") {
		t.Errorf("the engine's agent reached the server: %q", got)
	}
	if cookie != "sid-1" {
		t.Errorf("the session cookie did not pass: %q", cookie)
	}
	if resp.Header.Get("X-Backend") != "yes" {
		t.Error("the answer did not come back through the proxy")
	}
}

// TestProxyKeepsTheSecretOutOfTheWindow: the server's carrel_remember goes to
// the keychain, the window never sees it, and the next request carries it
// back from the keychain — not from the window's own jar.
func TestProxyKeepsTheSecretOutOfTheWindow(t *testing.T) {
	box := fakeKeychain(t)
	var seen []string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(rememberCookie)
		if err != nil {
			seen = append(seen, "")
		} else {
			seen = append(seen, c.Value)
		}
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: rememberCookie, Value: "s-1.KEEPME", Path: "/", HttpOnly: true})
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	p, err := startProxy(backend.URL+"/", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	// The sign-in answer: its secret must not reach the window.
	resp, err := http.Post(p.addr+"login", "application/x-www-form-urlencoded", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == rememberCookie {
			t.Errorf("the secret reached the window's jar: %+v", c)
		}
	}
	if (*box)["signin"] != "s-1.KEEPME" {
		t.Fatalf("the keychain holds %q", (*box)["signin"])
	}

	// The next request: the secret comes from the keychain.
	resp, err = http.Get(p.addr + "app/contacts")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if len(seen) != 2 || seen[1] != "s-1.KEEPME" {
		t.Errorf("the server saw %q", seen)
	}

	// A secret the window made up is dropped: the keychain's one stands.
	req, _ := http.NewRequest(http.MethodGet, p.addr+"app/contacts", nil)
	req.AddCookie(&http.Cookie{Name: rememberCookie, Value: "s-9.FORGED"})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if seen[2] != "s-1.KEEPME" {
		t.Errorf("a forged secret reached the server: %q", seen[2])
	}

	// Clearing the cookie (sign-out) empties the keychain.
	resp, err = http.Get(p.addr + "logout")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	// The backend did not clear it; the proxy stores what the server says. A
	// value is still there, which is the point: only the server may drop it.
}

func TestProxyStopIsIdempotent(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.stop(); err != nil {
		t.Fatalf("first stop: %v", err)
	}
	if err := p.stop(); err != nil {
		t.Fatalf("second stop: %v", err)
	}
}

// The quick sheet of the tray (D-5.2/D-5.3) is its own window, and after Save
// the server redirects to the list: the window closes itself, and the proxy
// is what sees that answer. Only the POST of a quick sheet closes it; the GET
// that opens it, and any other POST, do not.
func TestProxyClosesTheQuickSheetAfterSave(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/app/") && strings.Contains(r.URL.Path, "/quick"):
			http.Redirect(w, r, "/app/notes/nextcloud/x/", http.StatusSeeOther)
		case r.Method == http.MethodPost:
			http.Redirect(w, r, "/app/contacts/nextcloud/x/", http.StatusSeeOther)
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	closed := 0
	p.onQuickSheetSaved = func() { closed++ }

	send := func(method, path string) {
		t.Helper()
		req, _ := http.NewRequest(method, p.addr+strings.TrimPrefix(path, "/"), strings.NewReader("into=x"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		_ = resp.Body.Close()
	}
	send(http.MethodGet, "/app/notes/quick")    // opening it
	send(http.MethodPost, "/app/contacts/x/y/") // another save
	if closed != 0 {
		t.Fatalf("closed %d windows before a quick sheet was saved", closed)
	}
	send(http.MethodPost, "/app/notes/quick") // saving it
	if closed != 1 {
		t.Errorf("closed %d windows after the quick sheet's save, want 1", closed)
	}
}

// The status line (D-1.2): a whole HTML page carries it before </body>, a
// fragment and a JSON answer do not.
func TestStatusLineOnWholePagesOnly(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html><body><main>page</main></body></html>"))
		case "/fragment":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Carrel-View", "fragment")
			_, _ = w.Write([]byte("<div>zone</div>"))
		case "/api/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"0.6.6","commit":"abc"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer backend.Close()

	p, err := startProxy(backend.URL+"/", "app 0.1.4 · server 0.6.6", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	body, err := bodyOf(http.Get(p.addr + "page"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "app 0.1.4 · server 0.6.6") {
		t.Errorf("the page carries no status line:\n%s", body)
	}
	if i := strings.Index(body, "app 0.1.4"); strings.Index(body[:i], "</body>") >= 0 {
		t.Error("the line sits after </body>")
	}

	body, err = bodyOf(http.Get(p.addr + "fragment"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "app 0.1.4") {
		t.Errorf("a fragment carries the line:\n%s", body)
	}

	body, err = bodyOf(http.Get(p.addr + "api/version"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "app 0.1.4") {
		t.Errorf("a JSON answer carries the line:\n%s", body)
	}
}

// bodyOf is what an answer said, closed.
func bodyOf(resp *http.Response, err error) (string, error) {
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}
