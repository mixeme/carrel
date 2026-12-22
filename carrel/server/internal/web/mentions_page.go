package web

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// The screen of the mentions (mockup 7.23, mentions-2):
//
//	GET /app/contacts/{account}/{col}/{uid}/mentions
//
// Where the person is named, not where they take part — the timeline has
// that. It is built the way the timeline is, but it asks no server: every
// record the session has read carries its mentions (indexEntry.Mentions), so
// the screen is what is already known, at once. Two groups, as the frame
// draws them: «In other cards» — cards that name this one in RELATED or
// MEMBER — and «Named with @» — records whose text links the card.

// mentionsGroups are the frame's two groups, in its order.
const (
	mentionsOtherCards = "In other cards"
	mentionsWithAt     = "Named with @"
)

func (s *Server) getContactMentions(w http.ResponseWriter, r *http.Request) {
	if m, ok := s.contactMentions(w, r); ok {
		s.writePage(w, r, http.StatusOK, m)
	}
}

// contactMentions is the screen as its address asks it; false — the answer is
// written already (a missing record, a server that did not answer).
func (s *Server) contactMentions(w http.ResponseWriter, r *http.Request) (view.MentionsPage, bool) {
	c, ok := s.openCollection(w, r, "contacts", true)
	if !ok {
		return view.MentionsPage{}, false
	}
	uid := r.PathValue("uid")
	obj, err := c.find(r.Context(), uid)
	switch {
	case notFoundErr(err):
		s.notFound(w, r)
		return view.MentionsPage{}, false
	case err != nil:
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, s.unavailableNotice(c, c.recordPath(uid)+"/mentions", err)))
		return view.MentionsPage{}, false
	}
	page, ok := s.mentionsPage(r, c, uid, obj)
	if !ok {
		return view.MentionsPage{}, false
	}
	return page, true
}

// mentionsPage gathers the rows out of the session's index and lays them out
// as the frame does.
func (s *Server) mentionsPage(r *http.Request, c *collectionCtx, uid string, obj *model.Object) (view.MentionsPage, bool) {
	tf := c.tf
	blob := s.catalogOf(r.Context(), c.sess)
	card := c.recordPath(uid)
	name := contactName(obj)
	sh := s.buildShell(c.sess, name+" · Mentions")
	sh.Rail = s.searchRail(c.sess, blob, nil)
	page := view.MentionsPage{Shell: sh, UID: uid, Name: text(name), Subtitle: text(contactSubtitle(obj))}

	// The card in the panel: the screen's context, as on the timeline
	// (s-contacts-7).
	ops := s.recordOps(c.origin(), c.spec, uid, obj.ETag)
	page.Card = view.Details{Title: text(name), Source: c.source(), Menu: ops.menu,
		Actions: shown(&view.Action{ID: "mentions.card", Label: "Open the card", Href: s.route(card), Method: "GET", Enabled: true}, ops.edit, ops.del)}
	page.Card.Source.UID = text(uid)
	av := avatarFor(uid, name)
	av.Href, _ = s.cardPhoto(c, uid, obj)
	page.Card.Avatar = &av
	q := r.URL.Query()
	if q.Get("card") == "0" {
		page.Card, page.CardClosed = view.Details{}, true
	} else {
		cl := r.URL.Query()
		cl.Set("card", "0")
		page.Card.Close = s.route(card+"/mentions") + "?" + cl.Encode()
	}

	// The rows: every record the session has read that names this card.
	kind := q.Get("kind")
	others, at := s.mentionsRows(tf, c.sess, blob, uid)
	// The strip counts every row of its kind, both groups: a card that names
	// the person is a card, whichever way it says so (mentions-2).
	counts := map[view.Kind]int{}
	for _, row := range append(append([]view.MentionsRow{}, others...), at...) {
		counts[row.Kind]++
	}
	page.Bar.Segments = s.mentionsSegments(card, len(others)+len(at), len(others), counts, kind)
	// passes is the kind filter: a row of the kind asked for, or any when none.
	passes := func(row view.MentionsRow) bool { return kind == "" || string(row.Kind) == kind }
	for _, row := range others {
		if passes(row) {
			page.Groups = appendGroup(page.Groups, mentionsOtherCards, row)
		}
	}
	for _, row := range at {
		if passes(row) {
			page.Groups = appendGroup(page.Groups, mentionsWithAt, row)
		}
	}
	page.Bar.Loaded = len(others) + len(at)

	if len(others)+len(at) == 0 {
		page.Empty = text(s.mentionsEmpty(c, blob, name))
	}
	page.Actions = []view.Action{
		{ID: "mentions.timeline", Label: "Timeline", Icon: "i-clock", Href: s.route(card + "/timeline"), Method: "GET", Enabled: true},
	}
	return page, true
}

// mentionsRows sorts what the index holds about this card into the frame's
// two groups: other cards, and records whose text names it. The group is how
// the record names the person, not the record's kind: a note whose text says
// @Анна is «Named with @», and a card that relates to her is «In other
// cards». Rows are newest first, as the frame's strip says; an undated one
// goes last.
func (s *Server) mentionsRows(tf timeFmt, sess *session.Session, blob sealed.Blob, uid string) (others, at []view.MentionsRow) {
	conns := map[string]sealed.Connection{}
	for _, conn := range blob.Connections {
		conns[conn.ID] = conn
	}
	var otherAt, atAt []int64
	for _, col := range blob.Collections {
		if col.Gone {
			continue
		}
		conn, ok := conns[col.AccountID]
		if !ok {
			continue
		}
		o := origin{conn: conn, col: col}
		for _, e := range indexedIn(sess, col) {
			ref, ok := refTo(e, uid)
			if !ok {
				continue
			}
			row := view.MentionsRow{
				Href:   o.recordPath(segmentOf(e.Kind), e.UID),
				Target: "details",
				Colour: catalogColour(col),
				Kind:   e.Kind,
				Title:  text(e.Title),
				Why:    text(mentionWhy(e, ref)),
				Stamp:  o.stamp(),
			}
			row.When = text("—")
			if e.At != 0 {
				row.When = text(tf.shortDay(time.Unix(e.At, 0)))
			}
			if ref.Via == "text" {
				at, atAt = append(at, row), append(atAt, e.At)
				continue
			}
			others, otherAt = append(others, row), append(otherAt, e.At)
		}
	}
	newestMentionFirst(others, otherAt)
	newestMentionFirst(at, atAt)
	return others, at
}

// refTo is the mention of uid in the entry, when the entry names the card.
func refTo(e indexEntry, uid string) (namedRef, bool) {
	for _, ref := range e.Mentions {
		if ref.UID == uid {
			return ref, true
		}
	}
	return namedRef{}, false
}

// mentionWhy is the row's line: how the record names the person. A card says
// its label («named as spouse») or that it lists them as a member; a text
// gives the words around its @-link.
func mentionWhy(e indexEntry, ref namedRef) string {
	switch {
	case ref.Via == "text" && ref.Excerpt != "":
		return ref.Excerpt
	case ref.Member:
		return "lists them as a member"
	case ref.Label != "":
		return "named as " + ref.Label
	}
	return "related to this card"
}

// mentionsSegments is the strip: All, then the kinds with their counts, as
// the frame draws them (mentions-2).
func (s *Server) mentionsSegments(here string, all, cards int, counts map[view.Kind]int, kind string) []view.Action {
	out := []view.Action{{ID: "mentions.kind.all", Label: "All", Tally: text(strconv.Itoa(all)), Href: s.route(here), Method: "GET", Enabled: true, On: kind == ""}}
	for _, seg := range []struct {
		kind  view.Kind
		label string
	}{
		{view.KindContact, "Cards"},
		{view.KindEvent, "Events"},
		{view.KindTask, "Tasks"},
		{view.KindNote, "Notes"},
	} {
		n := counts[seg.kind]
		if seg.kind == view.KindContact {
			n = cards
		}
		out = append(out, view.Action{
			ID: "mentions.kind." + string(seg.kind), Label: text(seg.label), Tally: text(strconv.Itoa(n)),
			Href: s.route(withQuery(here, "kind", string(seg.kind))), Method: "GET", Enabled: true,
			On: kind == string(seg.kind),
		})
	}
	return out
}

// mentionsEmpty is the frame's empty screen (mentions-5): nobody names the
// person in what was read, and what to do about it. A screen that read
// nothing says so instead — «not looked» is not «nobody names them».
func (s *Server) mentionsEmpty(c *collectionCtx, blob sealed.Blob, name string) string {
	read := 0
	for _, col := range blob.Collections {
		if !col.Gone && len(indexedIn(c.sess, col)) > 0 {
			read++
		}
	}
	if read == 0 {
		return "No list has been read in this session yet: open one, and the screen will show who names " + name + "."
	}
	return "Nobody names " + name + " in the " + plural(read, "source") + " read so far. Type @ in a note, an event, a task or a card's note to name them."
}

// appendGroup adds the row to its group, opening the group when it is first.
func appendGroup(groups []view.MentionsGroup, rubric string, row view.MentionsRow) []view.MentionsGroup {
	if n := len(groups); n == 0 || string(groups[n-1].Rubric) != rubric {
		groups = append(groups, view.MentionsGroup{Rubric: text(rubric)})
	}
	g := &groups[len(groups)-1]
	g.Rows = append(g.Rows, row)
	g.Count = len(g.Rows)
	return groups
}

// newestFirst puts the dated rows newest first; the undated go last, in the
// order they came. The day is compared as the entry has it, Unix seconds, not
// as the row writes it: «9 Dec» sorts before «10 Aug» as a string.
func newestMentionFirst(rows []view.MentionsRow, at []int64) {
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		i, j := idx[a], idx[b]
		di, dj := at[i] != 0, at[j] != 0
		if di != dj {
			return di
		}
		return at[i] > at[j]
	})
	sorted := make([]view.MentionsRow, len(rows))
	for k, i := range idx {
		sorted[k] = rows[i]
	}
	copy(rows, sorted)
}
