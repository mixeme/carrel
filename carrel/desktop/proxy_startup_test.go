package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// D-5.1, the row «Служба не поднялась»: when the local server did not start,
// the window says what was started, how it ended, where the log is and what
// to try — not an empty screen, and not no window at all.
func TestProxySaysWhyTheServiceDidNotStart(t *testing.T) {
	startErr := "listen tcp 127.0.0.1:8090: bind: address already in use"
	p, err := startProxy("http://127.0.0.1:1/", "", "", "C:\\data\\carrel", startErr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	resp, err := http.Get(p.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		body.Write(buf[:n])
		if err != nil {
			break
		}
	}
	text := body.String()
	for _, want := range []string{startErr, "C:\\data\\carrel", "carrel", "Try"} {
		if !strings.Contains(text, want) {
			t.Errorf("the failure page does not say %q:\n%s", want, text)
		}
	}

	// A proxy that started fine forwards, and says nothing of a failure.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("the product"))
	}))
	defer backend.Close()
	good, err := startProxy(backend.URL+"/", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = good.stop() }()
	resp, err = http.Get(good.addr)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("a good proxy answered %d", resp.StatusCode)
	}
}
