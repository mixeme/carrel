package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// D-2, the check of a Remote instance: the page of the settings asks the
// proxy to check the typed address, and the answer names what answered — the
// health code, the server's version — not «could not connect». A refused
// address says what refused, with the address in it.
func TestTheSettingsPageChecksAnInstance(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			_, _ = w.Write([]byte("ok"))
		case "/api/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"0.6.39","commit":"abc12345"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer backend.Close()
	p, err := startProxy("http://127.0.0.1:1/", "", "", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	answer := getText(t, p.addr+"app-settings/check?addr="+urlEscape(backend.URL+"/"))
	for _, want := range []string{"200", "0.6.39", "abc12345", backend.URL} {
		if !strings.Contains(answer, want) {
			t.Errorf("the check does not say %q:\n%s", want, answer)
		}
	}

	// A place where nothing answers: the reason, with the address, not a bare no.
	dead := getText(t, p.addr+"app-settings/check?addr="+urlEscape("http://127.0.0.1:1/"))
	if !strings.Contains(dead, "no answer") || !strings.Contains(dead, "127.0.0.1:1") {
		t.Errorf("the refused check says nothing of itself:\n%s", dead)
	}

	// An empty address is asked for nothing.
	empty := getText(t, p.addr+"app-settings/check?addr=")
	if !strings.Contains(empty, "no address") {
		t.Errorf("an empty address: %s", empty)
	}
}

func urlEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, ":", "%3A"), "/", "%2F")
}
