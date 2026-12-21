package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// D-8: the two versions are always named, and the case usually forgotten is
// said: the app is newer than the server. The page keeps working, the notice
// names both numbers and says what to do; an older or equal app says nothing.
func TestANewerAppSaysSoOnThePage(t *testing.T) {
	for _, tc := range []struct {
		app, server string
		warn        bool
	}{
		{"0.8.0", "0.6.6", true},
		{"0.6.10", "0.6.9", true},
		{"0.6.6", "0.6.6", false},
		{"0.6.5", "0.6.6", false},
		{"0.6.6", "unknown", false},
		{"dev", "0.6.6", false},
	} {
		got := newerAppNotice(tc.app, tc.server)
		if (got != "") != tc.warn {
			t.Errorf("app %s, server %s: notice %q", tc.app, tc.server, got)
		}
		if tc.warn {
			for _, want := range []string{tc.app, tc.server, "update the server"} {
				if !strings.Contains(got, want) {
					t.Errorf("app %s, server %s: notice does not say %q: %s", tc.app, tc.server, want, got)
				}
			}
		}
	}
}

// The notice rides on whole HTML pages only, as the status line does.
func TestTheNewerAppNoticeIsOnWholePagesOnly(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if strings.HasPrefix(r.URL.Path, "/fragment") {
			w.Header().Set("Carrel-View", "fragment")
			_, _ = w.Write([]byte("<div>zone</div>"))
			return
		}
		_, _ = w.Write([]byte("<html><body><main>page</main></body></html>"))
	}))
	defer backend.Close()
	p, err := startProxy(backend.URL+"/", "app 0.8.0 · server 0.6.6", newerAppNotice("0.8.0", "0.6.6"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	read := func(path string) string {
		resp, err := http.Get(p.addr + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b strings.Builder
		buf := make([]byte, 1024)
		for {
			n, err := resp.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return b.String()
	}
	if page := read("app/contacts/"); !strings.Contains(page, "update the server") {
		t.Errorf("the page says nothing: %s", page)
	}
	if frag := read("fragment"); strings.Contains(frag, "update the server") {
		t.Errorf("a fragment carries the notice: %s", frag)
	}
}
