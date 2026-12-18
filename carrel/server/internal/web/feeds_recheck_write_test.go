package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 48): recheckFeed dropped the error of
// EditFeed — the kinds a feed carries now were not saved, yet the page said
// it answered — and built connectionsPage twice. A failed write answers 500,
// not 200.
func TestARecheckNotWrittenIsNotSaidChecked(t *testing.T) {
	f := feedHarness(t)
	feed := newFeedServer(t, holidays, "mix")
	subscribe(t, f, url.Values{"url": {feed.URL + "/ru.ics"}, "login": {"mix"}, "password": {"pw"}})
	p := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
	if len(p.Subscriptions) != 1 {
		t.Fatalf("subscriptions = %+v", p.Subscriptions)
	}
	f.h.st.FailWrites(errors.New("disk full"))
	rec := f.h.do(postForm("/app/settings/connections?op=feed.recheck&feed="+url.QueryEscape(p.Subscriptions[0].ID), f.sess, url.Values{}))
	f.h.st.FailWrites(nil)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("a recheck whose kinds were not saved: %d, want 500", rec.Code)
	}
}
