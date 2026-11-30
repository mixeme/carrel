package proxy_test

import (
	"net/http"
	"strings"
	"testing"
)

// S-27.3: davloom passes DAV on, it is not a general proxy. A method it does
// not advertise in Allow — TRACE, CONNECT, whatever a client invents — is
// answered 405 here and never reaches the collection's server with the
// person's credentials (audit №3, Ф3-9).
func TestOnlyAdvertisedMethodsAreForwarded(t *testing.T) {
	f := newFixture(t)
	for _, method := range []string{"TRACE", "CONNECT", "PURGE", "SEARCH"} {
		resp, _ := f.do(method, f.col(work), "", nil)
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", method, resp.StatusCode)
		}
		if resp.Header.Get("Allow") == "" {
			t.Errorf("%s: no Allow header", method)
		}
		if n := f.far.CountRequests(method, ""); n != 0 {
			t.Errorf("%s reached the far server %d times", method, n)
		}
	}
	// What is advertised still goes through.
	if resp, _ := f.do("PROPFIND", f.col(work), "", map[string]string{"Depth": "0"}); resp.StatusCode != http.StatusMultiStatus {
		t.Errorf("PROPFIND: %d", resp.StatusCode)
	}
}

// Review 30.11.2026, item 4: MKCALENDAR is passed on, as MKCOL is, and
// advertised in Allow; the far server answers it, whatever it answers.
func TestMkcalendarIsPassedOn(t *testing.T) {
	f := newFixture(t)
	before := f.far.CountRequests("MKCALENDAR", "")
	resp, body := f.do("MKCALENDAR", f.col(work)+"inner/", "", nil)
	if resp.StatusCode == http.StatusMethodNotAllowed && f.far.CountRequests("MKCALENDAR", "") == before {
		t.Fatalf("MKCALENDAR stopped here: %d %s", resp.StatusCode, body)
	}
	if f.far.CountRequests("MKCALENDAR", "") == before {
		t.Errorf("MKCALENDAR did not reach the far server: %d %s", resp.StatusCode, body)
	}
	opts, _ := f.do("OPTIONS", f.col(work), "", nil)
	if !strings.Contains(opts.Header.Get("Allow"), "MKCALENDAR") {
		t.Errorf("Allow = %q", opts.Header.Get("Allow"))
	}
}
