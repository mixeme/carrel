package web_test

import (
	"net/url"
	"slices"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 57): postDavloomScope started sc.Kinds
// from the device's old kinds and only added; unticking every collection of
// a kind left the kind listed. Kinds now come from the ticked collections
// alone.
func TestDavloomScopeKindsComeFromTheTickedCollections(t *testing.T) {
	h := newHarness(t)
	h.cfg.DAVloomPort = 8081
	h.rebuild()
	h.admin("alice", "password123")
	alice := h.login("alice", "password123")
	key, _ := alice.DataKey()
	h.putConnections("alice", key, "a1")
	h.do(fragment(postForm("/app/settings/unlock", alice, url.Values{"password": {"password123"}}), "sheet"))
	form := url.Values{"op": {"issue"}, "name": {"Phone"}, "kind.contact": {"on"}, "kind.file": {"on"},
		"col.a1|" + seedBook: {"on"}, "col.a1|" + seedFiles: {"on"}}
	if rec := h.do(postForm("/app/settings/davloom", alice, form)); rec.Code != 303 {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body)
	}
	page := decode[view.DavloomPage](t, h.do(get("/app/settings/davloom", alice)))
	change := actionByID(page.Devices[0].Actions, "davloom.scope")
	if change == nil {
		t.Fatalf("no scope action in %+v", page.Devices[0].Actions)
	}
	if rec := h.do(postForm(change.Href, alice, url.Values{"col": {"a1|" + seedBook}})); rec.Code != 303 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	d := h.users.Devices(alice.AccountID())[0]
	if !slices.Contains(d.ScopeKinds, string(view.KindContact)) || slices.Contains(d.ScopeKinds, string(view.KindFile)) {
		t.Errorf("ScopeKinds = %v, want only contact", d.ScopeKinds)
	}
}
