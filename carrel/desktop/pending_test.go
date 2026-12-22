package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// D-5.3: if the server does not answer, the quick sheet's window does not lose
// what was typed. The entry stays in the app's memory and goes to the instance
// at the next attempt — not on disk, and not silently dropped.
func TestTheQuickSheetKeepsItsEntryWhenTheServerIsAway(t *testing.T) {
	fakeKeychain(t)
	var up atomic.Bool
	up.Store(false)
	var gotBody atomic.Value
	saved := make(chan struct{}, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			// A server that does not answer as a server: the connection
			// closes under the proxy's feet.
			hj, ok := w.(http.Hijacker)
			if !ok {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/quick") {
			gotBody.Store(r.PostFormValue("body"))
			http.Redirect(w, r, "/app/notes/nextcloud/x/", http.StatusSeeOther)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	p, err := startProxy(backend.URL+"/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	p.onQuickSheetSaved = func() { saved <- struct{}{} }

	// The save with the server away: the answer is the page that says so,
	// and the window stays open (nothing closes it).
	form := "body=Ask+Viktor+about+the+migration"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Post(p.addr+"app/notes/quick", "application/x-www-form-urlencoded", strings.NewReader(form))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if !strings.Contains(string(page), "kept in this app") {
		t.Errorf("the window does not say the entry is kept:\n%s", page)
	}
	select {
	case <-saved:
		t.Fatal("the window closed although nothing was sent")
	default:
	}
	if n := p.pendingCount(); n != 1 {
		t.Fatalf("kept %d entries, want 1", n)
	}

	// The server is back: the next attempt sends it, and the window closes.
	up.Store(true)
	if err := p.retryPending(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := gotBody.Load(); got != "Ask Viktor about the migration" {
		t.Errorf("the server got %q", got)
	}
	if n := p.pendingCount(); n != 0 {
		t.Errorf("%d entries stay after they went", n)
	}
	select {
	case <-saved:
	case <-time.After(2 * time.Second):
		t.Error("the window did not close after its entry went")
	}
}

// The retry link of the kept page: it attempts the send now and says what
// happened, without the minute's wait.
func TestTheKeptPageRetriesOnDemand(t *testing.T) {
	fakeKeychain(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	page := getText(t, p.addr+"app-pending")
	if !strings.Contains(page, "Nothing is waiting") {
		t.Errorf("an empty page does not say it:\n%s", page)
	}
}

func TestNothingIsKeptWhenTheServerAnswersRefused(t *testing.T) {
	fakeKeychain(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A refusal is an answer, and the entry is the server's to judge.
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/quick") {
			http.Error(w, "503 Service Unavailable", http.StatusServiceUnavailable)
			return
		}
	}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	resp, err := http.Post(p.addr+"app/notes/quick", "application/x-www-form-urlencoded", strings.NewReader("body=x"))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if n := p.pendingCount(); n != 0 {
		t.Errorf("a refused save is kept as unsent: %d", n)
	}
}

// The edit of a record is kept too (D-5.3, the plan's item 5): its form carries
// the etag of the version it was typed on, so the replay either writes or meets
// the instance's conflict screen. What must never be replayed waits as well:
// a send of a letter would go twice.
func TestTheEditIsKeptAndTheLetterSendIsNot(t *testing.T) {
	fakeKeychain(t)
	var up atomic.Bool
	var gotPath atomic.Value
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
				return
			}
		}
		gotPath.Store(r.URL.Path)
		http.Redirect(w, r, "/app/contacts/nextcloud/x/", http.StatusSeeOther)
	}))
	defer backend.Close()

	p, err := startProxy(backend.URL+"/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	post := func(path string) {
		t.Helper()
		resp, err := http.Post(p.addr+path, "application/x-www-form-urlencoded", strings.NewReader("etag=abc&fn=Anna"))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}

	// Away: the edit is kept, the letter's send is not.
	post("app/contacts/nextcloud/x/u1/edit")
	post("app/mail/send")
	if n := p.pendingCount(); n != 1 {
		t.Fatalf("kept %d entries, want only the edit", n)
	}
	if kept := p.pending.all(); kept[0].Path != "/app/contacts/nextcloud/x/u1/edit" {
		t.Errorf("kept %q", kept[0].Path)
	}

	// Back: the replay sends the edit, and the box empties.
	up.Store(true)
	if err := p.retryPending(); err != nil {
		t.Fatal(err)
	}
	if got := gotPath.Load(); got != "/app/contacts/nextcloud/x/u1/edit" {
		t.Errorf("the instance got %v", got)
	}
	if n := p.pendingCount(); n != 0 {
		t.Errorf("%d entries stay after the retry", n)
	}
}
