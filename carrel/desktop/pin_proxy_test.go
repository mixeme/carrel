package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The pin is what makes the window reach a self-signed instance: without it
// the certificate is refused (the page is the proxy's 502), with the confirmed
// fingerprint saved the page arrives. The pin is the app's setting.
func TestTheProxyReachesASelfSignedInstanceOnlyWithItsPin(t *testing.T) {
	backend := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body>the product</body></html>"))
	}))
	defer backend.Close()
	dir := t.TempDir()

	open := func() (int, *appProxy) {
		p, err := startProxy(backend.URL+"/", "", "", dir, "")
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Get(p.addr)
		if err != nil {
			p.stop()
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode, p
	}

	if code, p := open(); code != http.StatusBadGateway {
		t.Errorf("an unpinned self-signed instance answered %d, want 502", code)
		p.stop()
	}
	if err := saveSettings(dir, appSettings{CertPin: fingerprintOf(backend.Certificate())}); err != nil {
		t.Fatal(err)
	}
	code, p := open()
	defer func() { _ = p.stop() }()
	if code != http.StatusOK {
		t.Errorf("the pinned instance answered %d, want 200", code)
	}
}
