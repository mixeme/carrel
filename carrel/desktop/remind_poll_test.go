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
	poll := reminderPoll{client: srv.Client(), base: srv.URL + "/", queue: q}

	if err := poll.once(); err != nil {
		t.Fatal(err)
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
	q.tick(at.Add(time.Hour))
	if len(n.shown) != 1 {
		t.Errorf("a failed poll showed something: %v", n.shown)
	}
}
