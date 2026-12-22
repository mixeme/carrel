package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The tray's «Today» reads the instance's answer and names each line: the
// clock before a timed one, the title alone for an all-day one.
func TestTodayReadsTheInstance(t *testing.T) {
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local)
	answer := `[{"at":"` + day.Format(time.RFC3339) + `","title":"A birthday","allDay":true},` +
		`{"at":"` + day.Add(15*time.Hour).Format(time.RFC3339) + `","title":"Call the bank"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/today" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()

	got, err := todayRead{client: srv.Client(), base: srv.URL + "/"}.once()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("read %d items: %+v", len(got), got)
	}
	if l := got[0].Label(); l != "A birthday" {
		t.Errorf("all-day label = %q", l)
	}
	if l := got[1].Label(); l != "15:00 Call the bank" {
		t.Errorf("timed label = %q", l)
	}

	// A refused read is an error, and nothing is shown for it.
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	if _, err := (todayRead{client: srv.Client(), base: srv.URL + "/"}).once(); err == nil {
		t.Error("a refused read was no error")
	}
}

// The menu is rebuilt only when the lines change: the same read twice is one
// redraw, and a moved time or a new title is another.
func TestSameToday(t *testing.T) {
	at := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	a := []todayLine{{At: at, Title: "Call the bank"}}
	if !sameToday(a, []todayLine{{At: at, Title: "Call the bank"}}) {
		t.Error("the same read is a change")
	}
	for name, b := range map[string][]todayLine{
		"another time":  {{At: at.Add(time.Minute), Title: "Call the bank"}},
		"another title": {{At: at, Title: "Call mum"}},
		"another count": {},
		"all-day":       {{At: at, Title: "Call the bank", AllDay: true}},
	} {
		if sameToday(a, b) {
			t.Errorf("%s: a change was not seen", name)
		}
	}
}
