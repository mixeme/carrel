package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Review 15.12.2026, step 8: serverVersion glued "api/version" to the address
// as typed, so an address without its trailing slash (CARREL_DESKTOP_URL
// often comes so) asked "…:8090api/version" and the line said «unknown» of
// an instance that answers. The address is normalised first.
func TestAnAddressWithoutItsSlashStillNamesTheVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.6.26","commit":"abc"}`))
	}))
	defer srv.Close()
	if got := serverVersion(srv.URL); got != "0.6.26" {
		t.Errorf("serverVersion(%q) = %q, want 0.6.26", srv.URL, got)
	}
	if got := serverVersion(srv.URL + "/"); got != "0.6.26" {
		t.Errorf("serverVersion(%q) = %q, want 0.6.26", srv.URL+"/", got)
	}
	line := statusLine("0.1.5", srv.URL, false, "", false)
	if !strings.Contains(line, "server 0.6.26") || !strings.Contains(line, srv.URL) {
		t.Errorf("the line = %q", line)
	}
}
