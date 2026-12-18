package web_test

import (
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 15 (finding 44): a feed refused with 401 wrote
// Reading{Refused: now}; a successful read after that wrote
// Reading{Fetched: true, Size, Took} without At, and NoteReading kept the
// later Refused — so the card went on saying «The feed asks for a password
// and the saved one no longer fits» after the password was fixed and a
// check or a visit had read the feed fine. The check of the plan: the feed
// answers 401, then 200; after the second check the card says it answers.
func TestARefusedFeedIsClearAfterASuccessfulCheck(t *testing.T) {
	f := feedHarness(t)
	feed := newFeedServer(t, holidays, "mix")
	subscribe(t, f, url.Values{"url": {feed.URL + "/ru.ics"}, "login": {"mix"}, "password": {"pw"}})
	card := func() view.SubscriptionCard {
		t.Helper()
		p := decode[view.ConnectionsPage](t, f.h.do(get("/app/settings/connections", f.sess)))
		if len(p.Subscriptions) != 1 {
			t.Fatalf("subscriptions = %+v", p.Subscriptions)
		}
		return p.Subscriptions[0]
	}
	recheck := func() {
		t.Helper()
		if rec := f.h.do(postForm("/app/settings/connections?op=feed.recheck&feed="+url.QueryEscape(card().ID), f.sess, url.Values{})); rec.Code != 200 {
			t.Fatalf("recheck: %d %s", rec.Code, rec.Body.String())
		}
	}

	// The password stops fitting: the feed answers 401 to the check, and the
	// card is an alarm.
	feed.mu.Lock()
	feed.login = "somebody-else"
	feed.mu.Unlock()
	recheck()
	if c := card(); c.State != view.CollectionUnavailable {
		t.Fatalf("after 401 the card = state %q, note %q", c.State, c.Note)
	}

	// The password fits again: a successful check must clear the alarm.
	feed.mu.Lock()
	feed.login = "mix"
	feed.mu.Unlock()
	recheck()
	c := card()
	if c.State != view.CollectionOK || c.Note != "" {
		t.Errorf("after a successful check the card stays refused: state %q, note %q", c.State, c.Note)
	}
}
