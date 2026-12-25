package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The screen of the mentions (mockup 7.23, mentions-2):
//
//	GET /app/contacts/{account}/{col}/{uid}/mentions
//
// Where the person is named, not where they take part — the timeline has
// that. It is a search for one person over the ticked sources, as the
// timeline is (S-15.4): the fanout asks every source, the bar says what it
// polled and who did not answer, and the rows stand in the frame's two
// groups — «In other cards» (cards that name this one in RELATED or MEMBER)
// and «Named with @» (records whose text links the card). What a person
// takes part in is the timeline's, not here.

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

// mentionsPage runs the search for the person and lays the rows out as the
// frame does.
func (s *Server) mentionsPage(r *http.Request, c *collectionCtx, uid string, obj *model.Object) (view.MentionsPage, bool) {
	tf := c.tf
	blob := s.catalogOf(r.Context(), c.sess)
	card := c.recordPath(uid)
	name := contactName(obj)
	sh := s.buildShell(c.sess, name+" · Mentions")
	page := view.MentionsPage{Shell: sh, UID: uid, Name: text(name), Subtitle: text(contactSubtitle(obj))}
	// The photo of the head (mentions-2 draws the avatar beside the name).
	av := avatarFor(uid, name)
	av.Href, _ = s.cardPhoto(c, uid, obj)
	page.Avatar = &av
	q := r.URL.Query()

	person := personOf(uid, obj)
	var task *mentionsTask
	if q.Get("again") == "" {
		task = keptMentions(c.sess, c.conn.ID, c.col.Path, uid)
	} else {
		dropAllWholeReads(c.sess, s.catalogOf(nil, c.sess)) // what the servers hold now (S-4.2)
	}
	var notices []view.Notice
	if task == nil {
		var err error
		task, err = s.startMentions(c.sess, person)
		switch {
		case err == nil:
			task.account, task.col, task.uid, task.page = c.conn.ID, c.col.Path, uid, s.route(card+"/mentions")
			c.sess.KeepTask(task)
		case errors.Is(err, fanout.ErrBusy):
			notices = append(notices, view.Notice{Role: view.NoticeAlert, Title: "Too many searches",
				Body: text(fmt.Sprintf("This session already runs %d searches and lists. Stop one or wait for one to finish, then open the mentions again.", conf.MaxLiveFanouts))})
		default:
			return view.MentionsPage{}, false
		}
	}

	// The rows, while the search runs or once it is over: what it found so
	// far, sifted by the kind the strip shows (mentions-2).
	kind := q.Get("kind")
	rows := s.mentionsRows(tf, blob, task.Snapshot(), person)
	counts := map[view.Kind]int{}
	for _, row := range rows {
		counts[row.row.Kind]++
	}
	// The strip's links go to this screen, not to the card: a kind of this
	// screen is the same screen with one kind (mentions-2).
	page.Bar.Segments = s.mentionsSegments(card+"/mentions", len(rows), counts, kind)
	// The frame's two groups, in its order: «In other cards» first, «Named
	// with @» second — the rows stand whole, whatever their titles sort to,
	// so a card between two texts does not tear a group in two.
	passes := func(row mentionsRow) bool { return kind == "" || string(row.row.Kind) == kind }
	for _, at := range []struct {
		rubric string
		via    string
	}{
		{mentionsOtherCards, "card"},
		{mentionsWithAt, "text"},
	} {
		for _, row := range rows {
			if passes(row) && row.ref.Via == at.via {
				page.Groups = appendGroup(page.Groups, at.rubric, row.row)
			}
		}
	}
	page.Bar.Loaded = len(rows)

	snap := task.Snapshot()
	owner := mentionsOwner(task)
	page.Poll = s.pollBar(tf, blob, snap, owner)
	page.Top.Refresh = s.pollRefresh(tf, snap, owner.again, tf.now)
	// The rail over «Where to look» is what the search asked, so it stands
	// after the first snapshot: «All sources» with what answered, then every
	// source flat with what it found (mentions-2 draws seven rows).
	page.Shell.Rail = s.mentionsRail(c, uid, &snap, task)
	// «Columns» on the strip (mentions-2 draws it, as the timeline's
	// s-contacts-25): the choice is this screen's own cookie (columns.go).
	page.Bar.Columns = s.columnsMenu(r, csrfField(c.sess), "mentions", card+"/mentions/columns", q, false)

	if len(rows) == 0 {
		page.Empty = text(s.mentionsEmpty(c, blob, name, snap))
	}
	// «Write a note» is the primary button of the head (mentions-2), and the
	// way to the timeline stands beside it: the two screens are companions.
	page.Actions = []view.Action{
		{ID: "mentions.note", Label: "Write a note", Icon: "i-quill", Primary: true,
			Href: s.postQuery("/app/notes/quick", url.Values{"related": {uid}}), Method: "GET", Enabled: true},
		{ID: "mentions.timeline", Label: "Timeline", Icon: "i-clock", Href: s.route(card + "/timeline"), Method: "GET", Enabled: true},
	}
	return page, true
}

// mentionsTask is the search for one person's mentions, over one windowless
// sweep: a mention is not dated, it stands where it stands.
type mentionsTask struct {
	*fanout.Task
	account, col, uid string
	page              string
	person            timelinePerson
	sources           []*mentionsSource
}

// mentionsOwner is the poll's bar of the search (mentions-2: «Searched · 6 of
// 7 answered · 8 records»).
func mentionsOwner(tt *mentionsTask) pollOwner {
	return pollOwner{
		page:       tt.page,
		again:      withQuery(tt.page, "again", "1"),
		againLabel: "Look again",
		what:       "mentions",
		polled:     true,
		found:      func(n int) string { return plural(n, "mention") },
	}
}

// keptMentions is this session's newest search for the card's mentions.
func keptMentions(sess *session.Session, account, col, uid string) *mentionsTask {
	for _, t := range sess.Tasks() {
		if mt, ok := t.(*mentionsTask); ok && mt.account == account && mt.col == col && mt.uid == uid {
			return mt
		}
	}
	return nil
}

// startMentions asks every ticked source for the records that name the
// person, as the timeline does; mailboxes are not asked: a letter names a
// person by an address, and that is the timeline's «from/to/cc», not a
// mention (S-15.4).
func (s *Server) startMentions(sess *session.Session, person timelinePerson) (*mentionsTask, error) {
	var sources []fanout.Source
	var asked []*mentionsSource
	for _, cs := range s.tickedCollections(sess, s.catalogOf(nil, sess)) {
		src := &mentionsSource{collectionSource: cs, person: person}
		sources, asked = append(sources, src), append(asked, src)
	}
	id, err := user.NewTaskID()
	if err != nil {
		return nil, err
	}
	opts := s.searchOptions(sess)
	opts.Finished = nil // a mentions screen is not a query of the history (S-15.3)
	opts.Key = nil
	ft, err := fanout.Start(id, fanout.Query{Text: person.name}, sources, opts)
	if err != nil {
		return nil, err
	}
	return &mentionsTask{Task: ft, person: person, sources: asked}, nil
}

// mentionsRow is one row with the mention that made it: the group reads how
// the record names the person.
type mentionsRow struct {
	row view.MentionsRow
	ref namedRef
}

// mentionsRows turn the snapshot's items into the screen's rows: what the
// search found, newest first, an undated one last.
func (s *Server) mentionsRows(tf timeFmt, blob sealed.Blob, snap fanout.Snapshot, person timelinePerson) []mentionsRow {
	var out []mentionsRow
	for _, it := range snap.Items {
		o := origin{}
		o.conn, _ = blob.Connection(it.AccountID)
		o.col, _ = blob.Collection(it.AccountID, it.Col)
		o.conn.ID, o.col.Path = it.AccountID, it.Col
		row := view.MentionsRow{Kind: it.Kind, Stamp: o.stamp(), Colour: catalogColour(o.col)}
		ref, _, ok := mentionsMatch(it, person)
		if !ok {
			continue
		}
		row.Title, row.Why = text(recordTitle(it.Kind, it.Object)), mentionWhyRuns(ref)
		row.Href = s.route(o.recordPath(segmentOf(it.Kind), it.UID))
		row.Target = render.TargetDetails // its card in the panel (s-contacts-7)
		if at := mentionsWhen(it.Kind, it.Object, tf.tz); !at.IsZero() {
			row.When = text(tf.shortDay(at))
		} else {
			row.When = text("—")
		}
		out = append(out, mentionsRow{row: row, ref: ref})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].row.Title < out[j].row.Title })
	return out
}

// mentionsSource is one ticked source of the mentions search: it asks the
// collection's kinds and keeps every record that names the person in a way
// Mentions counts — a card's RELATED or MEMBER, or the @-link of a text.
type mentionsSource struct {
	*collectionSource
	person timelinePerson
	// noLinks — книга отдаётся в vCard 3.0: связей между карточками в ней
	// нет (mentions-2).
	noLinks atomic.Bool
}

// Run asks the collection for each of its kinds under a slot of the fanout's
// ceiling, as the timeline's source does.
func (ms *mentionsSource) Run(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
	c := ms.collectionSource
	if c.broken != nil {
		return nil, c.broken
	}
	found := make([][]fanout.Item, len(c.kinds))
	errs := make([]error, len(c.kinds))
	var wg sync.WaitGroup
	for i, k := range c.kinds {
		wg.Add(1)
		go func(i int, k view.Kind) {
			defer wg.Done()
			found[i], errs[i] = fanout.AskingKind(c.id+" "+string(k), func() ([]fanout.Item, error) {
				return ms.askKind(ctx, k)
			})
		}(i, k)
	}
	wg.Wait()
	var items []fanout.Item
	var note error
	for i := range c.kinds {
		for _, it := range found[i] {
			if it.Path != "" {
				items = append(items, it)
			}
		}
		if err := errs[i]; err != nil {
			if errors.Is(err, fanout.ErrIncomplete) {
				note = err
				continue
			}
			return nil, err
		}
	}
	return items, note
}

// askKind is one kind of the collection. A file is not a mention: a file's
// name is the timeline's way, not a person named. The slot of the fanout's
// ceiling is the collection source's own (its askKind takes it), not ours:
// a holder that waited for another slot while holding one would deadlock.
func (ms *mentionsSource) askKind(ctx context.Context, k view.Kind) ([]fanout.Item, error) {
	c := ms.collectionSource
	if k == view.KindFile {
		return nil, nil
	}
	found, err := c.askKind(ctx, k, fanout.Query{})
	if k == view.KindContact {
		// A book whose server hands over vCard 3.0 keeps no links between
		// cards: there is nowhere to look for them (mentions-2, «no links»).
		for i := range found {
			if o := found[i].Object; o != nil {
				if v := o.PropText("VERSION"); len(v) > 0 && strings.TrimSpace(v[0]) != "4.0" {
					ms.noLinks.Store(true)
				}
			}
		}
	}
	for i := range found {
		if !mentionsObject(k, found[i].Object, ms.person) {
			found[i] = fanout.Item{}
		}
	}
	return found, err
}

// mentionsObject says whether a record names the card's person: the card's
// links, or the @-link of its text. A match of the timeline — an address in
// ORGANIZER or ATTENDEE, a name in a file's name — is not a mention.
func mentionsObject(k view.Kind, obj *model.Object, p timelinePerson) bool {
	_, _, ok := mentionsMatch(fanout.Item{Kind: k, Object: obj}, p)
	return ok
}

// mentionsMatch is a snapshot's item as the screen's row, when it names the
// person: the mention and the line of the row's Why. A card names one both
// ways — a link of its own, and the @-link of its NOTE — so both are looked
// at, and the text's naming wins, as the frame's second group reads.
func mentionsMatch(it fanout.Item, p timelinePerson) (namedRef, string, bool) {
	if it.Object == nil {
		return namedRef{}, "", false
	}
	if it.Kind != view.KindContact {
		for _, ref := range mentionsOf(it.Object) {
			if ref.UID == p.uid {
				return ref, mentionWhy(ref), true
			}
		}
		return namedRef{}, "", false
	}
	for _, ref := range mentionsOf(it.Object) {
		if ref.UID == p.uid && ref.Via == "text" {
			return ref, mentionWhy(ref), true
		}
	}
	for _, ref := range cardRefs(it.Object) {
		if ref.UID == p.uid {
			return ref, mentionWhy(ref), true
		}
	}
	return namedRef{}, "", false
}

// mentionsWhen is a row's day: an event's start, a task's due, a note's day.
// A card without a date has none.
func mentionsWhen(k view.Kind, obj *model.Object, tz *time.Location) time.Time {
	if k == view.KindContact || obj == nil {
		return time.Time{}
	}
	return timelineWhen(k, obj, tz)
}

// mentionsSegments is the strip: All, then the kinds with their counts, as
// the frame draws them (mentions-2). A card that names the person is a card,
// whichever way it says so: the counts are of the rows, not of the groups.
func (s *Server) mentionsSegments(here string, all int, counts map[view.Kind]int, kind string) []view.Action {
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
		out = append(out, view.Action{
			ID: "mentions.kind." + string(seg.kind), Label: text(seg.label), Tally: text(strconv.Itoa(counts[seg.kind])),
			Href: s.route(withQuery(here, "kind", string(seg.kind))), Method: "GET", Enabled: true,
			On: kind == string(seg.kind),
		})
	}
	return out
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

// mentionWhy is the row's line: how the record names the person, in the
// frame's words (mentions-2: «names her as colleague», «lists her as a
// member»). The person's own gender is not known, so the line says «them»;
// a card says its label, or that it lists them as a member, and a text gives
// the words around its @-link.
func mentionWhy(ref namedRef) string {
	switch {
	case ref.Via == "text" && ref.Excerpt != "":
		return ref.Excerpt
	case ref.Member:
		return "lists them as a member"
	case ref.Label != "":
		return "names them as " + ref.Label
	}
	return "related to this card"
}

// mentionWhyRuns is the row's line in its pieces: the @-link's naming is the
// accent one (tc-dim--accent, mentions-2 draws «…пишет @Анна Ковалёва к
// вторнику…»), the rest plain. The excerpt carries the link's words with the
// «@» in front, and the name itself is the word after it.
func mentionWhyRuns(ref namedRef) view.Runs {
	line := mentionWhy(ref)
	if ref.Via != "text" || ref.Excerpt == "" {
		return view.Runs{{Text: text(line)}}
	}
	i := strings.Index(line, "@")
	if i < 0 {
		return view.Runs{{Text: text(line)}}
	}
	// The name runs to the next punctuation or the end of the excerpt.
	rest := line[i+1:]
	j := strings.IndexAny(rest, " .,;:!?)]…\n")
	name := rest
	if j >= 0 {
		name = rest[:j]
	}
	if name == "" {
		return view.Runs{{Text: text(line)}}
	}
	end := i + 1 + len(name)
	return view.Runs{
		{Text: text(line[:i])},
		{Text: text(line[i:end]), Mark: view.RunAccent},
		{Text: text(line[end:])},
	}
}

// mentionsEmpty is the frame's empty screen (mentions-5): «Nobody names Анна
// Ковалёва in five sources. Type @ in a note, an event, a task or a card's
// note to name her. Общий did not answer, and Архив does not keep links».
// A source that did not answer is named, and one the server keeps no links
// in too, when the server said so (mentions-5 draws both).
func (s *Server) mentionsEmpty(c *collectionCtx, blob sealed.Blob, name string, snap fanout.Snapshot) string {
	said := "Nobody names " + name + " in the " + plural(len(snap.Sources), "source") + " asked."
	if n := failedSources(snap); n > 0 {
		said += " " + plural(n, "source") + " did not answer."
	}
	said += " Type @ in a note, an event, a task or a card's note to name them."
	return said
}

// failedSources is how many of a poll's sources did not answer (their state
// is an error).
func failedSources(snap fanout.Snapshot) int {
	n := 0
	for _, st := range snap.Sources {
		if st.State == view.SourceUnavailable || st.State == view.SourceError {
			n++
		}
	}
	return n
}

// mentionsRail is the screen's rail as mentions-2 draws it: the section's
// navigation with Contacts open, the way back to the list apart under it, and
// «Where to look» — «All sources» first, then every ticked source of every
// kind flat, with what the search found in it, and one that did not answer
// with its error (the frame draws seven rows: books, notebooks, calendars and
// task lists together).
// noLinksWhy is what the badge of a book that keeps no links says in its
// hint (mentions-2).
const noLinksWhy view.Text = "This server does not keep links between cards. @ mentions in its records are still searched."

func (s *Server) mentionsRail(c *collectionCtx, uid string, snap *fanout.Snapshot, task *mentionsTask) view.Rail {
	blob := s.catalogOf(nil, c.sess)
	where := view.RailSection{Account: "Where to look", State: view.CollectionOK}
	sum, answered, ticked, live := 0, false, 0, 0
	// One row a collection, whatever kinds it is ticked for: «Работа» is
	// ticked for events and tasks together, and the frame names it once.
	seen := map[string]bool{}
	for _, pick := range blob.Selected {
		conn, hasConn := blob.Connection(pick.AccountID)
		col, hasCol := blob.Collection(pick.AccountID, pick.Path)
		// The frame names the collections a mention may lie in — books,
		// notebooks, calendars and task lists — and no storage and no
		// subscription: a file's name is no mention, and a feed keeps no
		// links of its own (mentions-2 draws six rows and no «Files»).
		if !hasConn || !hasCol || col.Gone || col.Feed || col.Has(view.KindFile) || !col.Has(pick.Kind) {
			continue
		}
		id := conn.ID + ":" + col.Path
		if seen[id] {
			continue
		}
		seen[id] = true
		ticked++
		row := view.SourceRow{
			Label: text(collectionLabel(col)), Colour: catalogColour(col),
			Tick: view.TickOn, ReadOnly: col.ReadOnly, State: view.CollectionOK,
			Href: s.route(origin{conn: conn, col: col}.listPath(segmentOf(pick.Kind))),
		}
		// «Where to look» names what the search found something in, and what
		// did not answer — not every source asked: a source with nothing to
		// say is not a place to look (mentions-2 draws six of them).
		var st *fanout.SourceStatus
		for k := range snap.Sources {
			if snap.Sources[k].ID == id {
				st = &snap.Sources[k]
				break
			}
		}
		if st == nil {
			continue
		}
		noLinks := false
		for _, src := range task.sources {
			if src.collectionSource != nil && src.id == id {
				noLinks = src.noLinks.Load()
			}
		}
		switch st.State {
		case view.SourceDone:
			n := st.Count
			row.Count = &n
			live++
			sum, answered = sum+n, true
		case view.SourceError:
			row.State = view.CollectionUnavailable
			row.Detail = text(refusalDetail(st.Err))
		case view.SourceTimeout:
			row.State = view.CollectionUnavailable
			row.Detail = "The server did not answer in time."
		case view.SourceUnavailable:
			row.State = view.CollectionUnavailable
			row.Detail = "The server could not be reached."
		default:
			if !noLinks {
				continue // answered with nothing: not a place named
			}
			// A book that keeps no links is named anyway: its @-links were
			// searched, and the badge says why nothing else could be.
			zero := 0
			row.Count = &zero
		}
		if noLinks {
			row.NoLinks, row.NoLinksWhy = true, noLinksWhy
		}
		where.Rows = append(where.Rows, row)
	}
	all := view.SourceRow{Label: "All sources", Tick: view.TickPart, State: view.CollectionOK, On: true}
	if answered || live > 0 {
		if ticked == live {
			all.Tick = view.TickOn
		}
		if answered {
			all.Count = &sum
		}
	}
	where.Rows = append([]view.SourceRow{all}, where.Rows...)
	rail := view.Rail{
		Nav:      append(s.navRows(c.sess, blob, "contacts"), view.NavRow{Action: s.listBack(c)}),
		Sections: []view.RailSection{where},
		Ticks:    s.ticksForm(c.sess, "contacts", c.recordPath(uid)),
		About:    s.aboutAction(),
		Davloom:  s.davloomMark(c.sess),
	}
	return rail
}
