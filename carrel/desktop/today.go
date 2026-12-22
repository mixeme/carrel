// «Today» of the tray (D-5.2): the lines the instance says are today, read
// from GET /api/today through the window's proxy, so the request carries the
// window's session as any page does. The menu itself is the application's
// (main.go); this file is the read, with the clock passed in, so it is
// tested without waiting.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// todayLine is one item of the answer: when, what, and whether it takes the
// whole day (then At is the start of the day and the time is not shown).
type todayLine struct {
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	AllDay bool      `json:"allDay"`
}

// Label is the line as the menu shows it: «15:00 Call the bank», or the
// title alone for an all-day one.
func (l todayLine) Label() string {
	if l.AllDay {
		return l.Title
	}
	return l.At.Local().Format("15:04") + " " + l.Title
}

// sameToday tells whether two reads say the same: the menu is rebuilt only
// then it differs, so an unchanged minute does not redraw it.
func sameToday(a, b []todayLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].At.Equal(b[i].At) || a[i].Title != b[i].Title || a[i].AllDay != b[i].AllDay {
			return false
		}
	}
	return true
}

// todayRead asks the instance what is today.
type todayRead struct {
	client *http.Client
	base   string // the instance's address (the proxy's, when none is named)
}

// once is one read: the answer is a JSON list of {at, title, allDay}.
func (p todayRead) once() ([]todayLine, error) {
	if p.client == nil || p.base == "" {
		return nil, nil
	}
	resp, err := p.client.Get(instanceURL(p.base, "api/today"))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("today: %s", resp.Status)
	}
	var out []todayLine
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
