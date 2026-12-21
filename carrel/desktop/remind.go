// Reminders (D-5.4): the app shows the system notifications of what is due —
// an event's reminder, a task's day. This file is the queue and its rules
// (once each, the title hidden unless allowed, the quiet hours); where the
// reminders come from is the instance's, and the clock is passed in, so the
// rules are tested without waiting.
package main

import (
	"sort"
	"time"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// notifier is the system's notifications, one call.
type notifier interface {
	Send(title, body string) error
}

// systemNotifier shows a notification through Wails' notification service.
type systemNotifier struct {
	ns *notifications.NotificationService
}

func (n systemNotifier) Send(title, body string) error {
	return n.ns.SendNotification(notifications.NotificationOptions{Title: title, Body: body})
}

// reminder is one thing to say at a time.
type reminder struct {
	At    time.Time
	Title string
	Body  string
}

// reminderQueue holds what is due and says each once.
type reminderQueue struct {
	out       notifier
	items     []reminder
	showTitle bool // «показывать название на заблокированном экране», off by default
	quietFrom time.Time
	quietTo   time.Time
}

func newReminderQueue(out notifier) *reminderQueue { return &reminderQueue{out: out} }

func (q *reminderQueue) add(r reminder) { q.items = append(q.items, r) }

// setQuiet sets the quiet hours by their ends of a day; the same ends for both
// is no quiet hours.
func (q *reminderQueue) setQuiet(from, to time.Time) { q.quietFrom, q.quietTo = from, to }

// setQuietClock sets the quiet hours from the settings' «22:00» and «08:00».
// A half that does not parse leaves the hours unset: a broken setting is no
// quiet hours, never a reason the app stops.
func (q *reminderQueue) setQuietClock(from, to string) {
	f, errF := time.Parse("15:04", from)
	t, errT := time.Parse("15:04", to)
	if errF != nil || errT != nil {
		q.quietFrom, q.quietTo = time.Time{}, time.Time{}
		return
	}
	q.setQuiet(f, t)
}

// hasQuiet tells whether the quiet hours were set at all: one end or the
// other left at zero is none.
func (q *reminderQueue) hasQuiet() bool {
	return !q.quietFrom.IsZero() && !q.quietTo.IsZero() &&
		(q.quietFrom.Hour() != q.quietTo.Hour() || q.quietFrom.Minute() != q.quietTo.Minute())
}

// showTitles allows the record's title in the notification.
func (q *reminderQueue) showTitles(on bool) { q.showTitle = on }

// inQuiet tells whether now is in the quiet hours, across midnight too.
func (q *reminderQueue) inQuiet(now time.Time) bool {
	if !q.hasQuiet() {
		return false
	}
	from := time.Date(now.Year(), now.Month(), now.Day(), q.quietFrom.Hour(), q.quietFrom.Minute(), 0, 0, now.Location())
	to := time.Date(now.Year(), now.Month(), now.Day(), q.quietTo.Hour(), q.quietTo.Minute(), 0, 0, now.Location())
	if !to.After(from) {
		// Over midnight: the quiet hours began yesterday when now is before to.
		if now.Before(to) {
			from = from.AddDate(0, 0, -1)
		} else {
			to = to.AddDate(0, 0, 1)
		}
	}
	return !now.Before(from) && now.Before(to)
}

// tick says what is due at now and is not said yet; in the quiet hours nothing
// goes, and the due stays for after them.
func (q *reminderQueue) tick(now time.Time) {
	if q.inQuiet(now) {
		return
	}
	sort.SliceStable(q.items, func(i, j int) bool { return q.items[i].At.Before(q.items[j].At) })
	kept := q.items[:0]
	for _, it := range q.items {
		if it.At.After(now) {
			kept = append(kept, it)
			continue
		}
		body := it.Body
		if q.showTitle && it.Title != "" {
			body = it.Title
			if it.Body != "" {
				body += " · " + it.Body
			}
		}
		if body == "" {
			body = "A reminder is due."
		}
		_ = q.out.Send("Carrel", body)
	}
	q.items = kept
}
