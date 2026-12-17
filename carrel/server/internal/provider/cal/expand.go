package cal

import (
	"errors"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"

	"carrel.dev/carrel/server/internal/model"
)

// Review 15.12.2026, finding 16: a recurrence is expanded at most this many
// times per window, and the iterator is given this many scanned occurrences
// before it is given up — a window far after DTSTART must not spend minutes
// walking a minutely rule to reach it.
const (
	maxInstances = 1000
	maxScan      = 1_000_000
)

// tooFine says the rule steps by less than a minute: FREQ=SECONDLY. Such a
// rule is not expanded: rrule-go walks its occurrences one by one from
// DTSTART, and a page showing three instants must not walk millions.
func tooFine(opt *rrule.ROption) bool {
	return opt != nil && opt.Freq == rrule.SECONDLY
}

// boundedBetween is rrule.Set.Between with both limits above: the window
// keeps at most maxInstances, and the walk from DTSTART stops at maxScan.
func boundedBetween(set *rrule.Set, from, to time.Time, inc bool) []time.Time {
	next := set.Iterator()
	out := make([]time.Time, 0)
	for scanned := 0; scanned < maxScan; scanned++ {
		v, ok := next()
		if !ok || inc && v.After(to) || !inc && !v.Before(to) {
			break
		}
		if inc && !v.Before(from) || !inc && v.After(from) {
			out = append(out, v)
			if len(out) >= maxInstances {
				break
			}
		}
	}
	return out
}

// boundedAfter is rrule.Set.After with the same walk limit. Zero means no
// occurrence was found before the walk was given up.
func boundedAfter(set *rrule.Set, at time.Time, inc bool) time.Time {
	next := set.Iterator()
	for scanned := 0; scanned < maxScan; scanned++ {
		v, ok := next()
		if !ok {
			break
		}
		if inc && !v.Before(at) || !inc && v.After(at) {
			return v
		}
	}
	return time.Time{}
}

// RawRRULE returns the RRULE text on the main component.
func RawRRULE(obj *model.Object) string {
	if obj == nil {
		return ""
	}
	if txt := obj.PropText("RRULE"); len(txt) > 0 {
		return txt[0]
	}
	return ""
}

// Expand returns recurrence instances in [from, to] UTC. The window is the
// caller's; EXDATE is subtracted and RDATE added. RECURRENCE-ID siblings are
// not expanded as a second series (S-11).
func Expand(obj *model.Object, from, to time.Time, loc *time.Location) ([]time.Time, error) {
	if obj == nil || !obj.IsCalendar() {
		return nil, nil
	}
	comp, err := loadMain(obj, seriesProps...)
	if err != nil || comp == nil {
		return nil, err
	}
	if loc == nil {
		loc = time.UTC
	}

	set, err := seriesOf(comp, loc)
	if err != nil {
		return nil, err
	}
	if set == nil {
		start, ok := startOf(comp, loc)
		if !ok {
			return nil, nil
		}
		if !start.Before(from) && !start.After(to) {
			return []time.Time{start.UTC()}, nil
		}
		return nil, nil
	}

	raw := boundedBetween(set, from, to, true)
	out := make([]time.Time, len(raw))
	for i, t := range raw {
		out[i] = t.UTC()
	}
	return out, nil
}

// startOf is DTSTART of a component, false without one.
func startOf(comp *ical.Component, loc *time.Location) (time.Time, bool) {
	p := comp.Props.Get(ical.PropDateTimeStart)
	if p == nil {
		return time.Time{}, false
	}
	start, err := propTime(p, loc)
	return start, err == nil
}

// seriesOf is the recurrence set of a component — RRULE, RDATE and EXDATE
// from its DTSTART — or nil when it neither repeats nor names extra dates.
func seriesOf(comp *ical.Component, loc *time.Location) (*rrule.Set, error) {
	return series(comp, loc, true)
}

// series is seriesOf, with the days left out subtracted or not: the days a
// series has whatever it leaves out are the days its exceptions may name.
func series(comp *ical.Component, loc *time.Location, leaveOut bool) (*rrule.Set, error) {
	var start time.Time
	if p := comp.Props.Get(ical.PropDateTimeStart); p != nil {
		var err error
		if start, err = propTime(p, loc); err != nil {
			return nil, err
		}
	}

	set := &rrule.Set{}
	hasRule := false
	opt, err := comp.Props.RecurrenceRule()
	if err != nil {
		return nil, err
	}
	if opt != nil && tooFine(opt) {
		// A rule with a second step is not expanded: see tooFine.
		opt = nil
	}
	if opt != nil {
		rule, err := rrule.NewRRule(*opt)
		if err != nil {
			return nil, err
		}
		set.RRule(rule)
		hasRule = true
	}
	if !start.IsZero() {
		set.DTStart(start)
		if hasRule {
			// The start is always the first occurrence, and the rest go by
			// the rule (the owner's decision of 12.10.2026): a start the rule
			// does not name is an occurrence all the same, and one it names
			// stands once.
			set.RDate(start)
		}
	}

	for _, p := range comp.Props[ical.PropExceptionDates] {
		if !leaveOut {
			break
		}
		ex, err := propTime(&p, loc)
		if err != nil {
			return nil, err
		}
		set.ExDate(ex)
	}
	hasRDate := false
	for _, p := range comp.Props[ical.PropRecurrenceDates] {
		rd, err := propTime(&p, loc)
		if err != nil {
			return nil, err
		}
		set.RDate(rd)
		hasRDate = true
	}
	if !hasRule && !hasRDate {
		return nil, nil
	}
	return set, nil
}

// seriesProps are the properties the occurrences of a record are read from
// (series, startOf); nextProps add the due a task stands on (NextTime, Ended).
// They are what loadMain builds for those readers.
var (
	seriesProps = []string{
		ical.PropDateTimeStart, ical.PropRecurrenceRule,
		ical.PropExceptionDates, ical.PropRecurrenceDates,
	}
	nextProps = []string{
		ical.PropDateTimeStart, ical.PropDue, ical.PropRecurrenceRule,
		ical.PropExceptionDates, ical.PropRecurrenceDates,
	}
)

// loadMain is the main component of a record as the record's properties hold
// it; the document is not decoded for it any more. Every screen read of a
// time or a series re-read the document this way, and those re-reads were the
// largest allocator of the calendar and task screens (review 30.11.2026).
// names are the properties the caller reads — none means all of them, slower
// but never wrong. The component carries no children: VALARM lives in the
// document, and Alarms reads it there (docMain).
func loadMain(obj *model.Object, names ...string) (*ical.Component, error) {
	if obj == nil || !obj.IsCalendar() {
		return nil, errors.New("cal: not a calendar object")
	}
	name := obj.MainComponent()
	if name == "" {
		return nil, nil
	}
	props := make(ical.Props, len(names))
	if len(names) == 0 {
		props = rawToProps(obj.Props())
	} else {
		for _, n := range names {
			for _, v := range obj.Prop(n) {
				props.Add(rawProp(n, v))
			}
		}
	}
	return &ical.Component{Name: name, Props: props}, nil
}

// docMain is the main component of the record's document, children and all.
func docMain(obj *model.Object) (*ical.Component, error) {
	cal, err := decode(obj.CalendarDoc())
	if err != nil {
		return nil, err
	}
	return findMain(cal), nil
}

// NextTime is the time a repeating record stands on now — its DTSTART, or
// its DUE when it is a task without one — and the next time of its series
// after that one, days left out (EXDATE) passed over. ok is false for a
// record that does not repeat and for one standing on its last time.
func NextTime(obj *model.Object, loc *time.Location) (cur, next time.Time, ok bool, err error) {
	if obj == nil || !obj.IsCalendar() {
		return cur, next, false, nil
	}
	comp, err := loadMain(obj, nextProps...)
	if err != nil || comp == nil {
		return cur, next, false, err
	}
	if loc == nil {
		loc = time.UTC
	}
	at := comp.Props.Get(ical.PropDateTimeStart)
	if at == nil {
		at = comp.Props.Get(ical.PropDue)
	}
	if at == nil {
		return cur, next, false, nil
	}
	if cur, err = propTime(at, loc); err != nil {
		return cur, next, false, err
	}
	opt, err := comp.Props.RecurrenceRule()
	if err != nil || opt == nil || tooFine(opt) {
		return cur, next, false, err
	}
	opt.Dtstart = cur
	rule, err := rrule.NewRRule(*opt)
	if err != nil {
		return cur, next, false, err
	}
	set := &rrule.Set{}
	set.RRule(rule)
	set.DTStart(cur)
	for _, p := range comp.Props[ical.PropExceptionDates] {
		if ex, err := propTime(&p, loc); err == nil {
			set.ExDate(ex)
		}
	}
	for _, p := range comp.Props[ical.PropRecurrenceDates] {
		if rd, err := propTime(&p, loc); err == nil {
			set.RDate(rd)
		}
	}
	next = boundedAfter(set, cur, false)
	return cur, next, !next.IsZero(), nil
}
