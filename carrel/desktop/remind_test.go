package main

import (
	"testing"
	"time"
)

// fakeNotifier records what the system would show.
type fakeNotifier struct {
	shown []string
}

func (f *fakeNotifier) Send(title, body string) error {
	f.shown = append(f.shown, title+" | "+body)
	return nil
}

// D-5.4: a reminder fires at its time, once, with the record's title; a
// title is hidden unless the person allows it on the lock screen; nothing
// fires in the quiet hours, and what was due waits for their end.
func TestRemindersFireOnceAtTheirTime(t *testing.T) {
	n := &fakeNotifier{}
	q := newReminderQueue(n)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	q.add(reminder{At: at, Title: "Sync-up", Body: "10:00 – 11:00"})
	q.add(reminder{At: at.Add(time.Hour), Title: "Call Anna"})

	q.tick(at.Add(-time.Minute))
	if len(n.shown) != 0 {
		t.Fatalf("fired early: %v", n.shown)
	}
	q.tick(at)
	// The title is hidden by default (D-5.4): the time alone is shown.
	if len(n.shown) != 1 || n.shown[0] != "Carrel | 10:00 – 11:00" {
		t.Fatalf("shown = %v", n.shown)
	}
	// Once: the next tick has nothing of it.
	q.tick(at.Add(time.Second))
	if len(n.shown) != 1 {
		t.Fatalf("fired twice: %v", n.shown)
	}
}

func TestAReminderTitleIsHiddenUnlessAllowed(t *testing.T) {
	n := &fakeNotifier{}
	q := newReminderQueue(n)
	q.showTitle = true
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	q.add(reminder{At: at, Title: "Sync-up"})
	q.tick(at)
	if len(n.shown) != 1 || n.shown[0] != "Carrel | Sync-up" {
		t.Fatalf("allowed, shown = %v", n.shown)
	}
}

func TestQuietHoursHoldWhatIsDue(t *testing.T) {
	n := &fakeNotifier{}
	q := newReminderQueue(n)
	// Quiet from 22:00 to 08:00.
	q.setQuiet(time.Date(0, 1, 1, 22, 0, 0, 0, time.UTC), time.Date(0, 1, 1, 8, 0, 0, 0, time.UTC))
	at := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	q.add(reminder{At: at, Title: "Late"})
	q.tick(at)
	if len(n.shown) != 0 {
		t.Fatalf("fired in the quiet hours: %v", n.shown)
	}
	q.tick(time.Date(2026, 12, 22, 7, 59, 0, 0, time.UTC))
	if len(n.shown) != 0 {
		t.Fatalf("fired before the quiet hours ended: %v", n.shown)
	}
	q.tick(time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC))
	if len(n.shown) != 1 {
		t.Fatalf("held reminder not shown after the quiet hours: %v", n.shown)
	}
}
