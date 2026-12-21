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

// The reminders of the desktop app (D-5.4, carrel-desktop.md):
//
//	GET /api/reminders
//
// The app has no data of its own, so the instance says what is coming due in
// the collections the person ticked, and the app schedules the system
// notifications. The answer is a JSON list of {at, title, body}, soonest
// first: an event's reminder (its VALARM, counted from the start or the end),
// a task's due time, and the whole-day ones at the start of their day. A
// session is needed, as for any page: no cookie is a plain 401.
//
// A collection that does not answer is left out with the others; the app
// asks again.

// reminderDue is one line of the answer.
type reminderDue struct {
	At    time.Time `json:"at"`
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
}

// reminderHorizon is how far ahead the answer looks: a week, as the agenda's
// own window.
const reminderHorizon = 7 * 24 * time.Hour

func (s *Server) getReminders(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.sessionFrom(r)
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("sign in first\n"))
		return
	}
	from, to := s.now(), s.now().Add(reminderHorizon)
	var out []reminderDue
	for _, src := range s.tickedCollections(sess, s.catalogOf(r.Context(), sess)) {
		if src.broken != nil {
			continue
		}
		for _, k := range src.kinds {
			spec, known := recordKinds[segmentOf(k)]
			if !known || src.cal == nil || (k != view.KindEvent && k != view.KindTask) {
				continue
			}
			var objs []*model.Object
			var err error
			if k == view.KindTask {
				// A window's filter of go-webdav knows only events: a task
				// with a due time is dropped from the answer whatever its
				// date (matchCompTimeRange, «TODO handle more than just
				// events»). Tasks are read whole and sifted by dueOf.
				objs, _, err = src.cal.Query(r.Context(), src.col.Path, spec.component, nil, nil)
			} else {
				objs, _, err = src.cal.Query(r.Context(), src.col.Path, spec.component, &from, &to)
			}
			if err != nil {
				continue
			}
			for _, obj := range objs {
				out = append(out, s.dueOf(src.conn.ID, obj, k, from, to)...)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// dueOf is when a record reminds: its alarms for an event, its due time for
// a task, each only when it falls in the window.
func (s *Server) dueOf(account string, obj *model.Object, k view.Kind, from, to time.Time) []reminderDue {
	loc := s.tz()
	var base cal.Timing
	var err error
	if k == view.KindTask {
		base, err = cal.DueOf(obj, loc)
	} else {
		base, err = cal.TimingOf(obj, loc)
	}
	if err != nil || base.Start.IsZero() {
		return nil
	}
	title := strings.Join(obj.PropText("SUMMARY"), " ")
	in := func(at time.Time) bool { return !at.Before(from) && at.Before(to) }
	end := base.End
	if end.IsZero() {
		end = base.Start
	}
	var out []reminderDue
	if k == view.KindTask {
		if in(base.Start) {
			out = append(out, reminderDue{At: base.Start, Title: title, Body: "Due"})
		}
		return out
	}
	alarms, err := cal.Alarms(obj)
	if err != nil {
		return nil
	}
	for _, a := range alarms {
		offset, ok := a.Offset()
		if !ok {
			continue
		}
		at := base.Start.Add(offset)
		if a.RelatedEnd {
			at = end.Add(offset)
		}
		if !in(at) {
			continue
		}
		body := a.Description
		if body == "" {
			body = "Reminder"
		}
		out = append(out, reminderDue{At: at, Title: title, Body: body})
	}
	return out
}
