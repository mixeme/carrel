package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 56): postSettingsUnlock redirected to
// back for davloom, profile and trigger, but for a connection, a feed or a
// mailbox sent by the live layer (fragment, target sheet) it returned the
// same sheet — Show password → password → «Show» gave the sheet again, with
// no password. The right password now directs to back as for the rest.
func TestShowingAPasswordThroughTheLiveLayerLeavesTheSheet(t *testing.T) {
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "davpass"
	people := davtest.AddressBookHome + "people/"
	srv.AddAddressBook(carddav.AddressBook{Path: people, Name: "People"})
	f := connectFixture(t, srv, people, nil)
	back := "/app/settings/connections"
	req := fragment(postForm("/app/settings/unlock", f.sess, url.Values{
		"for": {f.id}, "back": {back}, "password": {"password123"},
	}), "sheet")
	rec := f.h.do(req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("unlock for a connection: %d, want 303: %.200s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != back {
		t.Errorf("Location = %q, want %q", loc, back)
	}
	// The window is open: reveal now shows the password.
	page := decode[view.ConnectionsPage](t, f.h.do(get(back+"?reveal="+f.id, f.sess)))
	if pw := page.Accounts[0].Password; pw == nil || !pw.Shown || pw.Value != "davpass" {
		t.Errorf("password after the unlock = %+v", pw)
	}
	_ = strings.TrimSpace
}
