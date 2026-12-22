package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// D-5.4: the app asks its instance what is coming due and puts it in the
// queue; the same reminder coming again in the next poll is not put in twice,
// and a failed read leaves the queue as it was.
func TestThePollFillsTheQueue(t *testing.T) {
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	answer := `[{"at":"2026-12-21T10:00:00Z","title":"Sync-up","body":"Reminder"}]`
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/reminders" {
			http.NotFound(w, r)
			return
		}
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()

	n := &fakeNotifier{}
	q := newReminderQueue(n)
	unreachable := make(chan bool, 1)
	poll := reminderPoll{client: srv.Client(), base: srv.URL + "/", queue: q, unreachable: unreachable}

	if err := poll.once(); err != nil {
		t.Fatal(err)
	}
	if got := <-unreachable; got {
		t.Error("an answered read was reported as unreachable")
	}
	if err := poll.once(); err != nil {
		t.Fatal(err)
	}
	q.tick(at)
	if len(n.shown) != 1 {
		t.Fatalf("two polls of one reminder showed %v", n.shown)
	}

	fail = true
	if err := poll.once(); err == nil {
		t.Error("a refused read was no error")
	}
	if got := <-unreachable; !got {
		t.Error("a refused read was not reported to the tray")
	}
	q.tick(at.Add(time.Hour))
	if len(n.shown) != 1 {
		t.Errorf("a failed poll showed something: %v", n.shown)
	}

	// Answered again: the line goes.
	fail = false
	if err := poll.once(); err != nil {
		t.Fatal(err)
	}
	if got := <-unreachable; got {
		t.Error("the line stays after the instance answered")
	}
}

// The tray reads the state, not a history: a word nobody read is replaced by
// the next one, and the poll never waits.
func TestTheUnreachableWordIsTheLatest(t *testing.T) {
	poll := reminderPoll{unreachable: make(chan bool, 1)}
	poll.report(true)
	poll.report(false)
	if got := <-poll.unreachable; got {
		t.Error("the older word was kept")
	}
	// A full channel with a slow reader still does not block the poll.
	poll.report(true)
	done := make(chan struct{})
	go func() { poll.report(false); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the poll waited for the menu")
	}
}
