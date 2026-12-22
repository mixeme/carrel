package web

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/view"
)

// «Today» of the tray (D-5.2, carrel-desktop.md):
//
//	GET /api/today
//
// The app has no data of its own, so the instance says what is today in the
// collections the person ticked, as JSON, soonest first: {at, title,
// allDay}. The window is the instance's own day, midnight to midnight in
// its zone (the agenda's window), and a repeating event is expanded there,
// as the agenda expands it. An all-day event is at the start of its day and
// says allDay, and stands first, as the agenda draws it. A session is
// needed, as for any page: no cookie is a plain 401.
//
// A collection that does not answer is left out with the others; the app
// asks again.

// todayItem is one line of the answer.
type todayItem struct {
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	AllDay bool      `json:"allDay,omitempty"`
}

func (s *Server) getToday(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.sessionFrom(r)
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("sign in first\n"))
		return
	}
	tf := s.timeFor(sess)
	from := time.Date(s.now().In(tf.tz).Year(), s.now().In(tf.tz).Month(), s.now().In(tf.tz).Day(), 0, 0, 0, 0, tf.tz)
	to := from.AddDate(0, 0, 1)
	out := []todayItem{}
	for _, src := range s.tickedCollections(sess, s.catalogOf(r.Context(), sess)) {
		if src.broken != nil || src.cal == nil {
			continue
		}
		for _, k := range src.kinds {
			if k != view.KindEvent {
				continue
			}
			spec, known := recordKinds[segmentOf(k)]
			if !known {
				continue
			}
			// The query's window is a day wider on each side: an all-day
			// event starts at midnight, on the window's edge, and a server's
			// time-range filter sometimes drops what starts exactly there.
			// todayOf keeps only what falls in the day itself.
			objs, _, err := src.cal.Query(r.Context(), src.col.Path, spec.component, ptrDay(from.AddDate(0, 0, -1)), ptrDay(to.AddDate(0, 0, 1)))
			if err != nil {
				continue
			}
			for _, obj := range objs {
				out = append(out, s.todayOf(obj, from, to, tf.tz)...)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AllDay != out[j].AllDay {
			return out[i].AllDay
		}
		return out[i].At.Before(out[j].At)
	})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// ptrDay is a time as the query window takes it.
func ptrDay(t time.Time) *time.Time { return &t }

// todayOf is one event's occurrences in the day: an all-day one at the
// start of the day, a timed one at its clock, a series expanded as the
// agenda expands it. A record that cannot be read is left out.
func (s *Server) todayOf(obj *model.Object, from, to time.Time, loc *time.Location) []todayItem {
	tm, err := cal.TimingOf(obj, loc)
	if err != nil {
		return nil
	}
	title := strings.Join(obj.PropText("SUMMARY"), " ")
	if title == "" {
		title = "Untitled event"
	}
	instants, err := cal.Expand(obj, from, to, loc)
	if err != nil {
		return nil
	}
	var out []todayItem
	for _, at := range instants {
		if at.Before(from) || !at.Before(to) {
			continue
		}
		it := todayItem{At: at, Title: title, AllDay: tm.AllDay}
		if tm.AllDay {
			it.At = from
		}
		out = append(out, it)
	}
	return out
}
