package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// D-1.2, the frame's «Trust this instance's self-signed certificate»: the app
// trusts exactly the one fingerprint it was shown and confirmed, and the
// check stays on for everything else. Nothing is trusted without a pin.
func TestTheCertificateCheckTrustsOnlyThePinnedPrint(t *testing.T) {
	backend := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()
	pinned := fingerprintOf(backend.Certificate())

	round := func(print string) (*http.Response, error) {
		client := &http.Client{Transport: pinnedTransport(print)}
		return client.Get(backend.URL + "/")
	}

	// Unpinned: the self-signed certificate is refused.
	if _, err := round(""); err == nil {
		t.Fatal("an unpinned self-signed certificate was accepted")
	}
	// Another certificate's print: still refused.
	if _, err := round(strings.Repeat("00", 32)); err == nil {
		t.Fatal("a wrong pin was accepted")
	}
	// The confirmed one: accepted.
	resp, err := round(pinned)
	if err != nil {
		t.Fatalf("the confirmed certificate was refused: %v", err)
	}
	_ = resp.Body.Close()

	if got := fingerprintOf(backend.Certificate()); got != pinned {
		t.Errorf("the fingerprint changed between reads: %q / %q", got, pinned)
	}
}

// The fingerprint is the one the check shows: the SHA-256 of the certificate,
// lowercase hex, as `openssl x509 -fingerprint -sha256` prints it.
func TestTheFingerprintIsTheSaidOne(t *testing.T) {
	backend := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer backend.Close()
	got := fingerprintOf(backend.Certificate())
	if len(got) != 64 || strings.ToLower(got) != got || strings.Contains(got, ":") {
		t.Errorf("fingerprint %q is not 32 hex bytes without colons", got)
	}
	if sum := x509Sha256(backend.Certificate()); sum != got {
		t.Errorf("fingerprint %q is not the certificate's %q", got, sum)
	}
}
