package web

import (
	"context"
	"time"

	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// agendaAlbums reads the albums of every collection that holds tasks
// (albumPlaces) and lays each on the day it stands on: its DTSTART, else the
// day it last changed (noteTime). only narrows the places to one collection —
// an agenda of one calendar reads the albums that lie in it. The read of a
// place is the one the albums section makes (calQuery of its tasks, kept by
// the session, S-4.2), so a list read before is not asked again — and a
// session that has read no list of tasks yet sees the albums all the same;
// nothing here puts down an index or a read of the tasks list, so the rail's
// counts stay as the lists made them and the poll bar counts only events.
//
// An album is no event: its row is the task's record with the badge «album»,
// the place of the album as its source and its UID as the tick (s-agenda-1;
// Typecase's note 296), laid after the events of its day. The items are what
// ?open= looks the album's panel up in; the filter narrows the albums by
// their categories as it does the events.
func (s *Server) agendaAlbums(ctx context.Context, sess *session.Session, tf timeFmt, blob sealed.Blob, from, to time.Time, mark bool, only *origin, filter tagFilter) ([]occurrence, []kinded) {
	spec := recordKinds["tasks"]
	var occs []occurrence
	var items []kinded
	for _, o := range albumPlaces(blob) {
		if only != nil && (o.conn.ID != only.conn.ID || o.col.Path != only.col.Path) {
			continue
		}
		c, err := s.newCollectionCtx(sess, spec, o.conn, o.col)
		if err != nil {
			continue
		}
		objs, _, err := c.calQuery(ctx, spec.component, nil, nil)
		if err != nil {
			continue
		}
		for _, obj := range objs {
			if !isAlbum(obj) {
				continue
			}
			day := noteTime(obj, tf.tz)
			if day.IsZero() || day.Before(from) || !day.Before(to) {
				continue
			}
			if filter.tag != "" && !filter.has(view.KindTask, obj) {
				continue
			}
			uid := cal.UID(obj)
			it := listed{obj: obj, from: o}
			items = append(items, kinded{listed: it, kind: view.KindTask})
			var changed view.Text
			if at := changedAt(obj, tf.tz); !at.IsZero() {
				changed = text(tf.shortStamp(at))
			}
			occ := occurrence{album: true, at: day, allDay: true,
				order: string(o.stamp()) + "\x00" + o.listPath(spec.segment), row: view.AgendaRow{
					Kind:    view.KindTask,
					Href:    s.route(it.from.recordPath(spec.segment, uid)),
					Target:  render.TargetDetails,
					UID:     uid,
					Time:    text(tf.timeLabel(day, true)),
					Summary: text(titleOr(cal.Text(obj, "SUMMARY"), "Untitled album")),
					Badges:  []view.Badge{{Label: "album", Role: view.BadgeNeutral}},
					Tags:    filter.rowTags(categoriesOf(view.KindTask, obj)),
					Changed: changed,
					Menu:    s.recordOps(o, spec, uid, obj.ETag).rowMenu(),
					State:   linkedState(it),
				}}
			if mark {
				occ.row.Stamp, occ.row.Colour = o.stamp(), catalogColour(o.col)
			}
			occs = append(occs, occ)
		}
	}
	return occs, items
}
