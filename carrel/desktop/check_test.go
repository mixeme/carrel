package main

// The instance check of the first Remote launch (D-2): the answer names what
// answered — the health code, the certificate's issuer and day, the server's
// version — not «could not connect». Written red on the code of 15.12.2026
// (C-16).

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckNamesWhatAnswered(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			_, _ = w.Write([]byte("ok"))
		case "/api/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"0.6.6","commit":"abc12345"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer backend.Close()

	got, err := checkInstance(backend.URL + "/")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if got.Healthz != http.StatusOK {
		t.Errorf("healthz = %d", got.Healthz)
	}
	if got.Version != "0.6.6" || got.Commit != "abc12345" {
		t.Errorf("version = %q / %q", got.Version, got.Commit)
	}
	if got.CertIssuer != "" || !got.CertExpires.IsZero() {
		t.Errorf("a plain-http instance named a certificate: %q %v", got.CertIssuer, got.CertExpires)
	}
}

func TestCheckNamesTheCertificate(t *testing.T) {
	// httptest.NewTLSServer carries a self-signed certificate: exactly the
	// case D-2 names — the check must report it, not refuse it.
	backend := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	got, err := checkInstance(backend.URL + "/")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if got.Healthz != http.StatusOK {
		t.Errorf("healthz = %d", got.Healthz)
	}
	if got.CertIssuer == "" {
		t.Error("no certificate issuer named")
	}
	if got.CertExpires.IsZero() || got.CertExpires.Before(time.Now()) {
		t.Errorf("certificate expires %v", got.CertExpires)
	}
}

func TestCheckSaysWhatRefused(t *testing.T) {
	// A closed port: the answer names the failure, not a bare «no».
	_, err := checkInstance("http://127.0.0.1:1/")
	if err == nil {
		t.Fatal("a closed port checked out")
	}
	if !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("the refusal does not name the address: %v", err)
	}
}
