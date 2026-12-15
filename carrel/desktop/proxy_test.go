package main

// The proxy's one job (D-1.3): the server must see a desktop application in
// the User-Agent, not the engine's agent, or it hands out a browser's secret.

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestProxyNamesTheApplication(t *testing.T) {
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

	p, err := startProxy(backend.URL + "/")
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

func TestProxyStopIsIdempotent(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer backend.Close()
	p, err := startProxy(backend.URL + "/")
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
