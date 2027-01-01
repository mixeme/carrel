package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/dupes"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/provider/card"
	"carrel.dev/carrel/server/internal/publish"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// kindSpec ties a C-5.4 {kind} segment to the records it holds.
type kindSpec struct {
	segment   string
	kind      view.Kind
	component string // iCalendar main component; empty for contacts
	ext       string
	noun      string
}

var recordKinds = map[string]kindSpec{
	"contacts": {segment: "contacts", kind: view.KindContact, ext: ".vcf", noun: "contact"},
	"calendar": {segment: "calendar", kind: view.KindEvent, component: "VEVENT", ext: ".ics", noun: "event"},
	"tasks":    {segment: "tasks", kind: view.KindTask, component: "VTODO", ext: ".ics", noun: "task"},
	"notes":    {segment: "notes", kind: view.KindNote, component: "VJOURNAL", ext: ".ics", noun: "note"},
}

func segmentOf(k view.Kind) string {
	for seg, spec := range recordKinds {
		if spec.kind == k {
			return seg
		}
	}
	return ""
}

// origin is where a listed record lives: one catalog entry of one connection.
type origin struct {
	conn sealed.Connection
	col  sealed.Collection
}

func (o origin) listPath(segment string) string {
	return "/app/" + segment + "/" + o.conn.ID + "/" + url.PathEscape(o.col.Path)
}

func (o origin) recordPath(segment, uid string) string {
	return o.listPath(segment) + "/" + url.PathEscape(uid)
}

func (o origin) stamp() view.Stamp {
	return stamp(connLabel(o.conn), collectionLabel(o.col))
}

// listed is one record of a list with its origin. The rows of a combined view
// carry the origin (S-14); the rows of a single collection do not repeat it.
type listed struct {
	obj  *model.Object
	from origin
	// also are the other members of a linked group shown in this row (S-16).
	also []listed
	// elsewhere are the stamps of the members of the row's linked group that
	// live in other collections than the one list on the screen, which reads
	// only its own (linkedElsewhere; s-tasks-15, s-notes-31).
	elsewhere []view.Stamp
	// prefer names, by property, the member whose value the linked row shows:
	// the answer the person gave when linking.
	prefer map[string]*model.Object
}

// pick is the record whose prop the row shows: the chosen member of a linked
// group, else the row's own record.
func (it listed) pick(prop string) *model.Object {
	if o := it.prefer[prop]; o != nil {
		return o
	}
	return it.obj
}

// listedUID is the identity of a listed record of kind k.
func listedUID(k view.Kind, it listed) string {
	if k == view.KindContact {
		return card.UID(it.obj)
	}
	return cal.UID(it.obj)
}

// collectionCtx is one owned collection opened for a request: the catalog
// entry, its connection, and a provider over a guarded client. A single
// collection is not a fanout (S-11): nothing here polls.
type collectionCtx struct {
	sess *session.Session
	spec kindSpec
	conn sealed.Connection
	col  sealed.Collection
	t    dav.Transport // for MOVE between collections of this connection (S-18)
	card *card.Provider
	cal  *cal.Provider
	tf   timeFmt
	// feed reads a subscription (S-25.2); nil for a collection of a server.
	feed *feedReader
	// refused is what the read of this collection's list failed with, when
	// it did (unavailableNotice): the rail's row of the list says it.
	refused error
	// read are the records the list on the screen read, for the tags of its
	// rail (sectionTags).
	read []listed
	// ttl is the soft limit on a kept whole read where the server gives no
	// change tag (S-4.2, wholeread.go), and the clock it is measured by.
	ttl time.Duration
	now func() time.Time
	// ctx is the request's while it is answered, for a read it makes from
	// the page's data alone: a photo of a card is dropped with the request,
	// not read to the end after the person left (review 15.12.2026,
	// finding 12). openCollection sets it; a context built for a press
	// without a page has none.
	ctx context.Context
}

// openCollection checks ownership and looks the collection up in the
// catalog. A collection that does not hold records of this kind answers 404,
// the same as a foreign one.
func (s *Server) openCollection(w http.ResponseWriter, r *http.Request, segment string, withUID bool) (*collectionCtx, bool) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return nil, false
	}
	spec, known := recordKinds[segment]
	if !known {
		s.notFound(w, r)
		return nil, false
	}
	account, col := r.PathValue("account"), r.PathValue("col")
	uid := ""
	if withUID {
		uid = r.PathValue("uid")
	}
	if !s.checkOwnership(w, r, sess, account, col, uid) {
		return nil, false
	}
	c, ok := s.collectionOf(r.Context(), sess, spec, account, col)
	if !ok || (c.feed != nil && !feedRoute(r)) {
		s.notFound(w, r)
		return nil, false
	}
	c.ctx = r.Context()
	return c, true
}

// collectionOf opens a collection of the person's catalog that holds records
// of the kind, or reports that there is none: a foreign, gone-from-catalog or
// other-kind collection is the same "no".
func (s *Server) collectionOf(ctx context.Context, sess *session.Session, spec kindSpec, account, col string) (*collectionCtx, bool) {
	_, live := sess.DataKey()
	blob := s.catalogOf(ctx, sess)
	conn, hasConn := blob.Connection(account)
	entry, hasCol := blob.Collection(account, col)
	if !live || !hasConn || !hasCol || entry.Gone || !entry.Has(spec.kind) {
		return nil, false
	}
	c, err := s.newCollectionCtx(sess, spec, conn, entry)
	return c, err == nil
}

// newCollectionCtx wires providers for a collection, in the catalog or not
// yet: a collection being made by a move joins the catalog last (S-12.3).
func (s *Server) newCollectionCtx(sess *session.Session, spec kindSpec, conn sealed.Connection, col sealed.Collection) (*collectionCtx, error) {
	endpoint := conn.Server
	if conn.Feed {
		// The providers of a feed only encode and parse; its records come
		// from the feed reader. Their client needs an address it can hold.
		endpoint, _ = publish.FeedURL(conn.Server)
	}
	client, err := dav.NewClient(s.guard, endpoint, conn.Login, conn.Password, conn.CertFingerprint)
	if err != nil {
		return nil, err
	}
	c := &collectionCtx{sess: sess, spec: spec, conn: conn, col: col, t: client, tf: s.timeFor(sess), ttl: s.cfg.CacheCollectionTTL, now: s.now}
	if conn.Feed {
		c.feed = s.newFeedReader(sess, conn)
	}
	if spec.kind == view.KindContact {
		if c.card, err = card.New(client); err == nil {
			c.card.SetClock(s.now)
		}
	} else if c.cal, err = cal.New(client); err == nil {
		c.cal.SetClock(s.now)
	}
	if err != nil {
		return nil, err
	}
	if c.cal != nil && sess != nil && !conn.Feed {
		// A server that will not filter by UID is asked once per session
		// (docs/servers.md, SV-54), and the record is then found in a read
		// the session keeps (S-4.2).
		c.cal.Refusals = sessionRefusals{sess: sess, connID: conn.ID}
		c.cal.ReadWhole = c.readWhole
	}
	return c, nil
}

// sessionRefusals is cal.Refusals kept by the session, per connection.
type sessionRefusals struct {
	sess   *session.Session
	connID string
}

func (r sessionRefusals) Refused(collection, what string) bool {
	return r.sess.Refused(r.connID, collection, what)
}

func (r sessionRefusals) NoteRefused(collection, what string) {
	r.sess.NoteRefusal(r.connID, collection, what)
}

// readWhole is a component read whole, kept like any whole read (S-4.2): what
// a lookup the server would not filter by UID looks in (SV-54).
func (c *collectionCtx) readWhole(ctx context.Context, collection, component string) ([]*model.Object, error) {
	return cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, collection, component, c.ttl, c.now(), calCodec,
		func() ([]*model.Object, bool, error) {
			got, bad, err := c.cal.Query(ctx, collection, component, nil, nil)
			return got, len(bad) == 0, err
		})
}

func (c *collectionCtx) origin() origin { return origin{conn: c.conn, col: c.col} }

func (c *collectionCtx) listPath() string { return c.origin().listPath(c.spec.segment) }

func (c *collectionCtx) recordPath(uid string) string {
	return c.origin().recordPath(c.spec.segment, uid)
}

// kindRecordPath is a record of another kind in the same calendar collection.
func (c *collectionCtx) kindRecordPath(k view.Kind, uid string) string {
	return c.origin().recordPath(segmentOf(k), uid)
}

func (c *collectionCtx) stamp() view.Stamp { return c.origin().stamp() }

// listed pairs the objects of this collection with it.
func (c *collectionCtx) listed(objs []*model.Object) []listed {
	out := make([]listed, len(objs))
	for i, o := range objs {
		out[i] = listed{obj: o, from: c.origin()}
	}
	return out
}

func (c *collectionCtx) source() view.SourceBlock {
	b := view.SourceBlock{Stamp: c.stamp(), Colour: catalogColour(c.col), ReadOnly: c.col.ReadOnly}
	b.LastRead, b.Changed = readingOf(c.sess, c.tf, c.conn.ID, c.col.Path)
	return b
}

// noteRead keeps when this list was read and, for a whole read, the newest
// change among its records (S-22). An agenda reads a week: it tells when, not
// what changed in the collection — the same rule as its count.
func (c *collectionCtx) noteRead(items []listed, whole bool) {
	noteRead(c.sess, c.conn.ID, c.col.Path, c.tf.now, items, whole)
}

func noteRead(sess *session.Session, accountID, path string, at time.Time, items []listed, whole bool) {
	r := session.Reading{At: at}
	if whole {
		for _, it := range items {
			if it.obj != nil && it.obj.Modified.After(r.Changed) {
				r.Changed = it.obj.Modified
			}
		}
	}
	sess.NoteReading(accountID, path, r)
}

// readingOf is LastRead and Changed of a collection (S-22), from what this
// session read; both empty when it has read no list of it.
func readingOf(sess *session.Session, tf timeFmt, accountID, path string) (lastRead, changed view.When) {
	r, ok := sess.ReadingOf(accountID, path)
	if !ok || r.At.IsZero() {
		// A feed fetched outside a list (a record, search) is measured,
		// not read as a list.
		return "", ""
	}
	lastRead = tf.formatWhen(r.At, true, tf.now)
	if !r.Changed.IsZero() {
		changed = view.When(tf.date(r.Changed) + ", " + tf.clock(r.Changed))
	}
	return lastRead, changed
}

func (c *collectionCtx) find(ctx context.Context, uid string) (*model.Object, error) {
	if c.feed != nil {
		return c.feed.find(ctx, c.spec.kind, uid)
	}
	if c.card != nil {
		return c.card.FindUID(ctx, c.col.Path, uid)
	}
	return c.cal.FindUID(ctx, c.col.Path, c.spec.component, uid)
}

// fetch reads one record by its address, whatever identity it holds: the way
// to a record a server named itself (S-7.1).
func (c *collectionCtx) fetch(ctx context.Context, path string) (*model.Object, error) {
	if c.feed != nil {
		return c.feed.find(ctx, c.spec.kind, strings.TrimPrefix(path, "feed/"))
	}
	if c.card != nil {
		return c.card.Get(ctx, path)
	}
	return c.cal.Get(ctx, path)
}

func (c *collectionCtx) update(ctx context.Context, obj *model.Object) error {
	_, err := c.updated(ctx, obj)
	return err
}

// updated is update with the version the server gave the record — "" when
// it gave none.
func (c *collectionCtx) updated(ctx context.Context, obj *model.Object) (string, error) {
	if c.card != nil {
		return c.card.Update(ctx, obj)
	}
	return c.cal.Update(ctx, obj)
}

func (c *collectionCtx) create(ctx context.Context, path string, obj *model.Object) error {
	var err error
	if c.card != nil {
		_, err = c.card.Create(ctx, path, obj)
	} else {
		_, err = c.cal.Create(ctx, path, obj)
	}
	return err
}

// place is create for a record made elsewhere — moved, copied, imported: its
// time of change is not touched (cal.Provider.Place).
func (c *collectionCtx) place(ctx context.Context, path string, obj *model.Object) error {
	var err error
	if c.card != nil {
		_, err = c.card.Place(ctx, path, obj)
	} else {
		_, err = c.cal.Place(ctx, path, obj)
	}
	return err
}

func (c *collectionCtx) remove(ctx context.Context, path, etag string) error {
	if c.card != nil {
		return c.card.Delete(ctx, path, etag)
	}
	return c.cal.Delete(ctx, path, etag)
}

// text is a property value for display and for the form: vCard values arrive
// unescaped, iCalendar TEXT is unescaped here.
func (c *collectionCtx) text(obj *model.Object, prop string) string {
	if c.card != nil {
		return firstValue(obj, prop)
	}
	return cal.Text(obj, prop)
}

func (c *collectionCtx) body(obj *model.Object) ([]byte, error) {
	if c.card != nil {
		var buf bytes.Buffer
		if err := card.Encode(&buf, obj); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return obj.CalendarDoc(), nil
}

func (c *collectionCtx) parse(path, etag string, body []byte) (*model.Object, error) {
	if c.card != nil {
		return card.Parse(path, etag, bytes.NewReader(body))
	}
	return cal.Parse(path, etag, bytes.NewReader(body))
}

func notFoundErr(err error) bool {
	return errors.Is(err, card.ErrNotFound) || errors.Is(err, cal.ErrNotFound)
}

// indexEntry is one record of a list this session loaded. RELATED-TO resolves
// against these entries and nothing else: no second REPORT, no other
// collection (S-11).
//
// Duplicates are found among these entries too, and only these (S-16): Keys
// are what the record is compared by and Detail the line that tells two
// members apart on the duplicates screen, both taken when the list was read.
type indexEntry struct {
	UID     string    `json:"uid"`
	Path    string    `json:"path"`
	ETag    string    `json:"etag"`
	Kind    view.Kind `json:"kind"`
	Title   string    `json:"title"`
	Related []string  `json:"related,omitempty"`
	// Mentions are the people this record names in a way Mentions counts (mockup
	// 7.23): the @-links of its text, and a card's RELATED, MEMBER and Apple's
	// group property, with the label a card puts on a link. Each once, in the
	// order they stand. Read with the list, so the screen of the mentions asks
	// no server (mentions.go).
	Mentions []namedRef `json:"mentions,omitempty"`
	Detail   string     `json:"detail,omitempty"`
	// At is the record's day, Unix seconds: when an event starts, when a
	// task is due, when a note was written. A note's is the order of the
	// notebook's list, which its neighbours follow (s-notes-20); every
	// kind's orders the list of Related to and names its day (s-tasks-10).
	At   int64      `json:"at,omitempty"`
	Keys dupes.Keys `json:"keys,omitzero"`
	// Done and Day are a task's: whether it is done, and whether it is due
	// on a day, without a time — what tells an overdue task without reading
	// it again (the section's number, navRows).
	Done bool `json:"done,omitempty"`
	Day  bool `json:"day,omitempty"`
	// Album marks a task that is an album: a VTODO carrying Carrel's own
	// field (isAlbum). The list of tasks neither shows nor counts it.
	Album bool `json:"album,omitempty"`
	// Values are what the duplicates screen asks about when members
	// disagree (valuesOf), without reading a record again.
	Values recValues `json:"values,omitempty"`
	// Row is the rest of the record's row beside the others of its group
	// (rowCells).
	Row rowCells `json:"row,omitzero"`
}

// rowCells are the cells of a record's row on the duplicates screen: its
// kind's list row (s-dup-1; from-typecase note 117) — a contact's first
// phone, address and organisation and whether it has a photo; an event's
// time and place and its repetition; a task's progress; a note's excerpt.
// A task's due, a note's day and the done of a task are the entry's.
type rowCells struct {
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Org      string `json:"org,omitempty"`
	Photo    bool   `json:"photo,omitempty"`
	Lead     string `json:"lead,omitempty"`
	Place    string `json:"place,omitempty"`
	Repeats  string `json:"repeats,omitempty"`
	Progress *int   `json:"progress,omitempty"`
	Excerpt  string `json:"excerpt,omitempty"`
}

// indexOf is the index of listed records of kind k; days are read in the
// zone of tf.
func indexOf(tf timeFmt, k view.Kind, items []listed) []indexEntry {
	out := make([]indexEntry, 0, len(items))
	for _, it := range items {
		o := it.obj
		e := indexEntry{Path: o.Path, ETag: o.ETag, Kind: k, Keys: dupes.KeysOf(k, o, tf.tz), Values: valuesOf(tf, k, o)}
		switch k {
		case view.KindContact:
			e.UID, e.Title = card.UID(o), contactName(o)
			e.Mentions = mentionsOf(o)
			e.Detail = strings.Join(nonEmpty(firstValue(o, "TEL"), firstValue(o, "EMAIL")), " · ")
			e.Row = rowCells{Phone: firstValue(o, "TEL"), Email: firstValue(o, "EMAIL"), Org: structured(firstValue(o, "ORG")), Photo: photoOf(o) != noPhoto}
		case view.KindEvent:
			e.UID, e.Title, e.Related = cal.UID(o), titleOr(cal.Text(o, "SUMMARY"), "Untitled event"), cal.RelatedTo(o)
			e.Mentions = mentionsOf(o)
			if tm, err := cal.TimingOf(o, tf.tz); err == nil && !tm.Start.IsZero() {
				e.Detail, e.At = tf.shortDue(tm), tm.Start.Unix()
				e.Row.Lead = tf.timeLabel(tm.Start, tm.AllDay)
			}
			e.Row.Place = cal.Text(o, "LOCATION")
			if cal.HasRecurrence(o) {
				e.Row.Repeats = repeatsWord(cal.RawRRULE(o))
			}
		case view.KindTask:
			e.UID, e.Title, e.Related = cal.UID(o), titleOr(cal.Text(o, "SUMMARY"), "Untitled task"), cal.RelatedTo(o)
			e.Mentions = mentionsOf(o)
			e.Done, e.Row.Progress, e.Album = taskDone(o), percentOf(o), isAlbum(o)
			if due, err := cal.DueOf(o, tf.tz); err == nil && !due.Start.IsZero() {
				e.Detail, e.At, e.Day = tf.shortDue(due), due.Start.Unix(), due.AllDay
			}
		default:
			e.UID, e.Title, e.Related = cal.UID(o), noteTitle(cal.Text(o, "SUMMARY"), cal.Description(o)), cal.RelatedTo(o)
			e.Mentions = mentionsOf(o)
			e.Row.Excerpt = noteExcerpt(cal.Description(o), e.Title)
			if at := noteTime(o, tf.tz); !at.IsZero() {
				e.Detail, e.At = tf.shortDay(at), at.Unix()
			}
		}
		out = append(out, e)
	}
	return out
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func putIndex(sess *session.Session, accountID, path, component string, entries []indexEntry) {
	data, err := json.Marshal(entries)
	if err != nil {
		return
	}
	// The number of entries leads the bytes, a newline apart (indexFrom,
	// indexCountFrom): the rail counts a list on every screen and takes the
	// number without decoding it (review 30.11.2026).
	data = append([]byte(strconv.Itoa(len(entries))+"\n"), data...)
	sess.Cache().PutETagMap(accountID, path+"\x00"+component, data)
}

// indexFrom is the index putIndex wrote: the number of entries, a newline,
// and the entries as JSON.
func indexFrom(data []byte) ([]indexEntry, bool) {
	i := bytes.IndexByte(data, '\n')
	if i < 0 {
		return nil, false
	}
	var entries []indexEntry
	if json.Unmarshal(data[i+1:], &entries) != nil {
		return nil, false
	}
	return entries, true
}

// indexCountFrom is how many entries an index holds, without decoding them.
func indexCountFrom(data []byte) (int, bool) {
	i := bytes.IndexByte(data, '\n')
	if i < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(string(data[:i]))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func (c *collectionCtx) indexKey(component string) string {
	return c.col.Path + "\x00" + component
}

// components are the index slots of the collection: one per record kind a
// calendar collection can hold, one for an address book.
func (c *collectionCtx) components() []string {
	if c.card != nil {
		return []string{""}
	}
	return []string{"VEVENT", "VTODO", "VJOURNAL"}
}

func (c *collectionCtx) putIndex(entries []indexEntry) {
	putIndex(c.sess, c.conn.ID, c.col.Path, c.spec.component, entries)
}

// sessionIndex is every list this session has loaded, of every collection
// of the catalog. A RELATED-TO whose target is not in this collection still
// has a title when the target's own list was opened (review Р-12); the
// link, though, stays inside the collection — the address of a record is
// its collection's (S-11).
func (s *Server) sessionIndex(sess *session.Session, blob sealed.Blob) map[string]indexEntry {
	out := map[string]indexEntry{}
	eachIndexed(sess, blob, func(_ sealed.Collection, e indexEntry) {
		if _, seen := out[e.UID]; !seen {
			out[e.UID] = e
		}
	})
	return out
}

// indexSlots are the slots a collection's loaded lists are kept under: an
// address book's, then a calendar's events, tasks and notes. A collection
// fills either the first or the other three.
var indexSlots = []string{"", "VEVENT", "VTODO", "VJOURNAL"}

// eachIndexed walks every record of the lists this session has loaded, of
// every collection of the catalog that is not gone, in the catalog's order
// and then the order of indexSlots; no server is asked. Whoever needs
// records Carrel has already seen anywhere — the hints of the search box,
// the titles of links, the list of Related to, and later the people a note
// names (Mentions) — reads them here.
func eachIndexed(sess *session.Session, blob sealed.Blob, fn func(col sealed.Collection, e indexEntry)) {
	for _, col := range blob.Collections {
		if col.Gone {
			continue
		}
		for _, e := range indexedIn(sess, col) {
			fn(col, e)
		}
	}
}

// indexedIn is what this session has loaded of one collection: the entries
// of its lists in the order of indexSlots. A slot never loaded, or one that
// does not decode, gives nothing.
func indexedIn(sess *session.Session, col sealed.Collection) []indexEntry {
	var out []indexEntry
	for _, comp := range indexSlots {
		data, ok := sess.Cache().PeekETagMap(col.AccountID, col.Path+"\x00"+comp)
		if !ok {
			continue
		}
		part, ok := indexFrom(data)
		if !ok {
			continue
		}
		out = append(out, part...)
	}
	return out
}

func (c *collectionCtx) index() []indexEntry {
	var out []indexEntry
	for _, comp := range c.components() {
		data, ok := c.sess.Cache().PeekETagMap(c.conn.ID, c.indexKey(comp))
		if !ok {
			continue
		}
		if part, ok := indexFrom(data); ok {
			out = append(out, part...)
		}
	}
	return out
}

// noteWrite keeps the loaded list of this kind in step with a write the
// server accepted: the record at path is replaced by obj, or leaves when obj
// is nil. A count once shown stays until the list is read again (C-6.3); the
// other entries are as that read left them. Nothing loaded, nothing kept.
func (c *collectionCtx) noteWrite(path string, obj *model.Object) {
	// Carrel wrote here: a whole read kept of this collection is not what the
	// server holds now. A server with a change tag would say so on the next
	// read anyway; one without would not until the soft limit, and this
	// session must never show itself a list older than its own write (S-4.2).
	dropWholeReads(c.sess, c.conn.ID, c.col.Path)
	key := c.indexKey(c.spec.component)
	data, ok := c.sess.Cache().PeekETagMap(c.conn.ID, key)
	if !ok {
		return
	}
	entries, ok := indexFrom(data)
	if !ok {
		c.sess.Cache().InvalidatePath(c.conn.ID, key)
		return
	}
	kept := entries[:0]
	for _, e := range entries {
		if e.Path != path {
			kept = append(kept, e)
		}
	}
	if obj != nil {
		kept = append(kept, indexOf(c.tf, c.spec.kind, c.listed([]*model.Object{obj}))...)
	}
	c.putIndex(kept)
}

// rememberBody keeps the version an edit form was read at, so a rejected
// write can tell what the person changed from what the server changed (S-8).
func (s *Server) rememberBody(c *collectionCtx, obj *model.Object) {
	if body, err := c.body(obj); err == nil {
		c.sess.Cache().PutBody(c.conn.ID, obj.Path, obj.ETag, body)
	}
}

func (s *Server) readVersion(c *collectionCtx, path, etag string) (*model.Object, bool) {
	body, ok := c.sess.Cache().GetBody(c.conn.ID, path, etag)
	if !ok {
		return nil, false
	}
	obj, err := c.parse(path, etag, body)
	return obj, err == nil
}

// unavailableNotice is a source failure on the screen (C-9.1, S-21): what
// failed, the server's answer, and a retry of this source only.
// unavailableBody follows «… is unavailable.» on a list, a card or a folder
// whose server did not answer (s-conflict-10, states-11, -22, -29, -33).
const unavailableBody = "The server did not answer as expected."

func (s *Server) unavailableNotice(c *collectionCtx, retry string, err error) view.Notice {
	c.refused = err // the rail's row of this list says it too (states-11, -22, -29)
	return view.Notice{
		Role:  view.NoticeAlert,
		Title: text(collectionLabel(c.col) + " is unavailable"),
		Body:  text(unavailableBody),
		Details: &view.Diagnostic{
			Summary: text("REPORT " + c.col.Path),
			Lines:   []view.Text{text(connLabel(c.conn)), text(err.Error())},
		},
		Actions: []view.Action{{ID: "source.retry", Label: "Try again", Href: s.route(retry), Method: "GET", Enabled: true}},
	}
}

// unreadable is a record that could not be read, with the stamp of its
// collection when the list is combined.
type unreadable struct {
	cal.Unreadable
	stamp view.Stamp
}

func unreadableOf(bad []cal.Unreadable) []unreadable {
	out := make([]unreadable, len(bad))
	for i, b := range bad {
		out[i] = unreadable{Unreadable: b}
	}
	return out
}

// appendUnreadable adds the notice of calendar records the server returned
// and Carrel could not read, in the words of a card's (unreadableCardsNotice).
func appendUnreadable(notices []view.Notice, bad []unreadable) []view.Notice {
	if len(bad) == 0 {
		return notices
	}
	n := view.Notice{
		Role:    view.NoticeAlert,
		Title:   text(plural(len(bad), "record") + " not shown: invalid iCalendar."),
		Body:    "Unchanged on the server.",
		Details: &view.Diagnostic{Summary: "Not shown"},
	}
	for _, b := range bad {
		line := b.Path + " · " + b.Err.Error()
		if b.stamp != "" {
			line = string(b.stamp) + " · " + line
		}
		n.Details.Lines = append(n.Details.Lines, text(line))
	}
	return append(notices, n)
}

// writeFailure is a refused write: nothing saved, the form keeps its values.
// A 403 says what it means (C-9.1).
func (s *Server) writeFailure(c *collectionCtx, method, path string, err error) view.Notice {
	n := view.Notice{
		Role:  view.NoticeAlert,
		Title: text("The server refused the change"),
		Body:  text("Nothing was saved. The form keeps what you entered."),
		Details: &view.Diagnostic{
			Summary: text(method + " " + path),
			Lines:   []view.Text{text(connLabel(c.conn) + " " + path), text(err.Error())},
		},
	}
	if dav.IsStatus(err, http.StatusForbidden) {
		n.Title = text("This account can read here but not write")
	}
	return n
}

func (s *Server) newRecordAction(c *collectionCtx) view.Action {
	a := view.Action{
		ID: "record.new", Label: text("New " + c.spec.noun), Icon: "i-plus",
		Href: s.route(c.listPath() + "/new"), Method: "GET", Primary: true, Enabled: !c.col.ReadOnly,
	}
	if c.col.ReadOnly {
		a.Reason = "This collection is read-only."
	}
	return a
}

// listActions are the operations of one collection's list (S-19): a new
// record, the wizard that brings a file in, and the file it hands over. A
// read-only collection is offered nothing that writes — neither the new
// record nor the wizard (the owner's decision of 07.10.2026, Р-38: states-4,
// -23, -30 draw Export and Print alone) — and is handed over like any
// other: reading is what it allows. The
// collection is published from its menu in Connections, not from here
// (owner's decision, to-typecase task 12; s-contacts-1, s-agenda-1).
func (s *Server) listActions(c *collectionCtx, export url.Values) []view.Action {
	var out []view.Action
	if !c.col.ReadOnly {
		out = append(out, s.newRecordAction(c), s.importAction(c))
	}
	return append(out, s.exportAction(c, export))
}

// listRefresh is the top bar's refresh of one collection's list
// (s-agenda-1; the client's scan of the calendar, А2): the circle reads the
// list again — its address as it stands —, and the words say when this
// session last read the collection.
func (s *Server) listRefresh(c *collectionCtx, r *http.Request) view.Refresh {
	last, _ := readingOf(c.sess, c.tf, c.conn.ID, c.col.Path)
	return view.Refresh{
		Action:   view.Action{ID: "list.refresh", Label: "Refresh", Icon: "i-refresh", Href: s.route(retryPath(c, r)), Method: "GET", Enabled: true},
		Answered: last,
	}
}

func retryPath(c *collectionCtx, r *http.Request) string {
	if r.URL.RawQuery != "" {
		return c.listPath() + "?" + r.URL.RawQuery
	}
	return c.listPath()
}

func (s *Server) getKindList(w http.ResponseWriter, r *http.Request, kind string) {
	c, ok := s.openCollection(w, r, kind, false)
	if !ok {
		return
	}
	if page, ok := s.kindListPage(w, r, c); ok {
		s.writePage(w, r, http.StatusOK, page)
	}
}

// kindListPage is one collection's list, drawn: its rail and notices, its
// refresh. False — the answer is written already (a choice of compact rows,
// a list that could not be read).
func (s *Server) kindListPage(w http.ResponseWriter, r *http.Request, c *collectionCtx) (any, bool) {
	if c.spec.kind == view.KindContact || c.spec.kind == view.KindEvent {
		// «Compact rows» of the contacts and of the agenda (S-9.6).
		if s.compactChoice(w, r, c.spec.segment, c.listPath()) {
			return nil, false
		}
	}
	// ?open= of every list: the panel's row is no query the list keeps.
	r = withoutOpen(r)
	// The rail is built after the list: the list is what fills its counts.
	// The list leaves the tags of what it read in the shell's rail.
	rail := func(tags []view.Tag) view.Rail {
		rl := s.kindRail(c.sess, s.catalogOf(c.ctx, c.sess), c.spec, nil, c.listPath())
		rl.Tags = tags
		if c.spec.kind != view.KindFile {
			rl.Tags = s.sectionTags(c, r)
		}
		if c.refused != nil {
			// The list on the screen did not answer: its row has the sign
			// with the reason, not a dash (states-11, -22, -29; from-typecase
			// note 36) — whatever the last poll of the section knew of it. A
			// count once shown stays in the model (C-6.3).
			for i := range rl.Sections {
				for j := range rl.Sections[i].Rows {
					if row := &rl.Sections[i].Rows[j]; row.On && row.Colour != "" {
						row.State, row.Detail = view.CollectionUnavailable, text(refusalDetail(c.refused))
					}
				}
			}
		}
		return rl
	}
	// A calendar the server made without some of what was asked says so on
	// its lists (docs/servers.md, SV-52); a list put back in its default
	// order because its column went says that (note 25, s-tasks-13).
	sorted := unsortedNotice(r, c.spec.segment)
	notices := func(own []view.Notice) []view.Notice {
		if sorted != nil {
			own = append(own, *sorted)
		}
		if n := s.droppedNotice(c.sess, c.conn.ID, c.col); n != nil {
			return append([]view.Notice{*n}, own...)
		}
		return own
	}
	var page any
	switch c.spec.kind {
	case view.KindContact:
		p := s.contactsList(r, c)
		p.Rail = rail(p.Rail.Tags)
		p.Notices = notices(p.Notices)
		p.Top.Refresh = s.listRefresh(c, r)
		page = p
	case view.KindEvent:
		p := s.agenda(r, c)
		p.Rail = rail(p.Rail.Tags)
		p.Notices = notices(p.Notices)
		p.Top.Refresh = s.listRefresh(c, r)
		page = p
	case view.KindTask:
		p := s.tasksList(r, c)
		p.Rail = rail(p.Rail.Tags)
		p.Notices = notices(p.Notices)
		p.Top.Refresh = s.listRefresh(c, r)
		page = p
	default:
		p := s.notesList(r, c)
		p.Rail = rail(p.Rail.Tags)
		p.Notices = notices(p.Notices)
		p.Top.Refresh = s.listRefresh(c, r)
		page = p
	}
	return page, true
}

// sectionTags are the tags of the rail of one collection's list: the
// section's, not the list's (the owner's decision of 08.10.2026; s-tasks-15,
// s-notes-31, states-4, -10, -11, -15, -22, -29) — the categories of what
// the list just read and of what the last poll of the section read in the
// other ticked collections, and in this one when it did not answer now. Each
// leads to the open list filtered by it: a tag no record of the list has
// gives an empty list. A calendar's list reads one window, so what the poll
// read of this calendar in another counts too, each record once. A session
// that has polled nothing knows the list's own alone.
func (s *Server) sectionTags(c *collectionCtx, r *http.Request) []view.Tag {
	items := append([]listed{}, c.read...)
	have := map[string]bool{}
	for _, it := range c.read {
		have[listedUID(c.spec.kind, it)] = true
	}
	blob := s.catalogOf(c.ctx, c.sess)
	for _, it := range listedOfKind(blob, lastPoll(c.sess, c.spec.kind), c.spec.kind) {
		own := it.from.conn.ID == c.conn.ID && it.from.col.Path == c.col.Path
		switch {
		case !isTicked(blob, c.spec.kind, it.from.conn.ID, it.from.col.Path):
			continue
		case own && c.refused == nil && (c.spec.kind != view.KindEvent || have[listedUID(c.spec.kind, it)]):
			continue
		}
		items = append(items, it)
	}
	return s.tagFilter(c.listPath(), r.URL.Query()).rail(c.spec.kind, items)
}

// listSort is the order a list is shown in (review Р-12, s-contacts-1,
// s-tasks-1, s-notes-1, s-files-1): the server sorts and groups, the client
// neither sorts nor reckons (C-3.1). The first of each kind is its default.
// column is the column of the Columns menu the order sorts by: choosing the
// order shows it, and taking it away puts the list back in its default
// order (note 25, s-tasks-13).
type listSort struct{ id, label, value, column string }

var listSorts = map[view.Kind][]listSort{
	view.KindContact: {{"sort.az", "A–Z", "az", "name"}, {"sort.changed", "Recently changed", "changed", "changed"}},
	// Every kind sorts by when it changed, as its columns show it (the rule
	// of 12.10.2026 «kinds are equal»; Р11 of scans/kinds-parity.md). A task
	// has no order by title: its date matters (the owner, note 69, task
	// 167 — Р12 undone).
	view.KindNote: {{"sort.newest", "Newest", "newest", "date"}, {"sort.oldest", "Oldest", "oldest", "date"},
		{"sort.title", "Title", "title", "title"}, {"sort.changed", "Recently changed", "changed", "changed"}},
	view.KindTask: {{"sort.due", "By due", "due", "due"}, {"sort.priority", "By priority", "priority", "priority"},
		{"sort.changed", "Recently changed", "changed", "changed"}},
	view.KindFile: {{"files.sort.name", "Name", "name", "name"}, {"files.sort.size", "Size", "size", "size"},
		{"files.sort.changed", "Changed", "changed", "changed"}},
}

// sortOf is the order the address asks for, or the kind's default.
func sortOf(r *http.Request, k view.Kind) string {
	want := strings.TrimSpace(r.FormValue("sort"))
	for _, o := range listSorts[k] {
		if o.value == want {
			return want
		}
	}
	return listSorts[k][0].value
}

// sortSegments are the orders of the kind, the current one on. They keep
// the category filter and the task segment of the address.
func (s *Server) sortSegments(base string, k view.Kind, current string, keep url.Values) []view.Action {
	var out []view.Action
	for _, o := range listSorts[k] {
		q := keptQuery(keep)
		q.Set("sort", o.value)
		f := tagFilter{base: base, query: q, route: s.route}
		out = append(out, view.Action{ID: o.id, Label: text(o.label), Href: f.href(keep.Get("tag")),
			Method: "GET", Enabled: true, On: o.value == current})
	}
	return out
}

// changedAt is when the server last said the record changed, for the
// "Recently changed" order; zero when it never said.
func changedAt(obj *model.Object, tz *time.Location) time.Time {
	if t, err := time.Parse("20060102T150405Z", strings.TrimSpace(firstValue(obj, "REV"))); err == nil {
		return t
	}
	for _, prop := range []string{"LAST-MODIFIED", "DTSTAMP"} {
		if t, ok := cal.TimeOf(obj, prop, tz); ok {
			return t
		}
	}
	return time.Time{}
}

func (s *Server) contactsList(r *http.Request, c *collectionCtx) view.ContactsListPage {
	page := view.ContactsListPage{Shell: s.buildShell(c.sess, collectionLabel(c.col)), ReadOnly: c.col.ReadOnly}
	page.Bar.Drop = s.importDrop(c) // s-io-1 (Им3)
	page.Bar.Actions = append(s.listActions(c, nil), s.printAction(c.listPath()))
	page.Bar.Columns = s.columnsMenu(r, csrfField(c.sess), c.spec.segment, c.listPath()+"/columns", r.URL.Query(), true)
	sift := strings.TrimSpace(r.URL.Query().Get("filter"))
	page.Bar.Filter, page.Bar.FilterForm = text(sift), s.listFilter(c.listPath(), r.URL.Query(), sift)
	page.Bar.Compact = s.compactForm(r, c.spec.segment, c.listPath())
	filter := s.tagFilter(c.listPath(), r.URL.Query())
	objs, err := c.contactsAll(r.Context())
	var partial *card.PartialRead
	if errors.As(err, &partial) {
		page.Notices = append(page.Notices, unreadableCardsNotice(partial))
		err = nil
	}
	if err != nil {
		page.Subtitle = text(bookSubtitle(c, 0, false))
		page.Notices = append(page.Notices, s.unavailableNotice(c, retryPath(c, r), err))
		return page
	}
	total := len(objs)
	if partial != nil {
		total += len(partial.Records)
	}
	page.Subtitle = text(bookSubtitle(c, total, true))
	items := c.listed(objs)
	shown := filterContacts(s.foldLinked(s.catalogOf(c.ctx, c.sess), view.KindContact, filter.keep(view.KindContact, items)), sift)
	by := sortOf(r, view.KindContact)
	page.Groups = s.contactGroups(r.Context(), c.sess, c.tf, shown, c.spec.segment, false, by, filter)
	countGroups(page.Groups)
	page.Details = s.openInPanel(r, c.sess, c.listPath(), shown, page.Groups)
	if total == 0 {
		page.Empty = listEmpty(c, page.Bar.Actions)
	}
	page.Bar.Segments = s.sortSegments(c.listPath(), view.KindContact, by, r.URL.Query())
	c.read = items
	page.Rail.Tags = filter.rail(view.KindContact, items)
	if partial == nil {
		c.putIndex(indexOf(c.tf, view.KindContact, items))
	}
	c.noteRead(items, partial == nil)
	page.Bar.Loaded, page.Bar.Total = len(shown), &total
	page.Print = view.Print{Title: page.Title, Range: printRange(plural(len(shown), "card"), filter.tag), Taken: c.tf.taken(c.tf.now)}
	q := r.URL.Query()
	ro, why := recordReadOnly(c)
	sel, uids := markContacts(page.Groups, selectedUIDs(q))
	page.Selected = sel
	page.Actions = s.recordBarActions(view.KindContact, c.spec.segment, ro, why)
	page.Select, page.SelectField = s.recordSelectForm(c.spec.segment, c.listPath(), c.listPath()+"/op", c.sess, q, uids, page.Selected)
	return page
}

// contactGroups sorts contacts by name under letter rubrics; "#" gathers
// everything that does not start with a letter, last. mark puts the origin on
// every row. A row's avatar is its photo's thumbnail when there is one to show.
// A row carries every column the Columns menu offers (s-contacts-23, -24):
// its tags lead to the list filtered by them.
func (s *Server) contactGroups(ctx context.Context, sess *session.Session, tf timeFmt, items []listed, segment string, mark bool, by string, filter tagFilter) []view.ContactGroup {
	avatars := s.listAvatars(ctx, sess, items)
	names := make([]string, len(items))
	changed := make([]time.Time, len(items))
	order := make([]int, len(items))
	for i, it := range items {
		names[i], order[i] = contactName(it.pick("FN")), i
		changed[i] = changedAt(it.obj, tf.tz)
	}
	sort.SliceStable(order, func(a, b int) bool {
		i, j := order[a], order[b]
		if by == "changed" {
			if !changed[i].Equal(changed[j]) {
				return changed[i].After(changed[j])
			}
			return strings.ToLower(names[i]) < strings.ToLower(names[j])
		}
		ri, rj := rubricOf(names[i]), rubricOf(names[j])
		if ri != rj {
			return rj == "#" || (ri != "#" && ri < rj)
		}
		if x, y := strings.ToLower(names[i]), strings.ToLower(names[j]); x != y {
			return x < y
		}
		if x, y := card.UID(items[i].obj), card.UID(items[j].obj); x != y {
			return x < y
		}
		return items[i].from.listPath(segment) < items[j].from.listPath(segment)
	})
	var groups []view.ContactGroup
	for _, i := range order {
		it, name := items[i], names[i]
		uid := card.UID(it.obj)
		row := view.ContactRow{
			Href:   s.route(it.from.recordPath(segment, uid)),
			Target: render.TargetDetails, // the row opens in the panel (C-7.2)
			UID:    uid,
			Avatar: avatarFor(uid, name),
			Name:   text(name),
			Phone:  text(firstValue(it.obj, "TEL")),
			Email:  text(firstValue(it.obj, "EMAIL")),
			Org:    text(structured(firstValue(it.pick("ORG"), "ORG"))),
			Tags:   filter.rowTags(categoriesOf(view.KindContact, it.obj)),
			State:  linkedState(it),
		}
		if bday := it.pick("BDAY").Prop("BDAY"); len(bday) > 0 {
			row.Birthday = text(birthdayTyped(bday[0].Text, bday[0].Params))
		}
		if day := changed[i]; !day.IsZero() {
			row.Changed = text(tf.shortDay(day))
		}
		// A linked row shows the fields of the whole group: what the row
		// lacks comes from the others (S-16).
		for _, o := range it.also {
			if row.Phone == "" {
				row.Phone = text(firstValue(o.obj, "TEL"))
			}
			if row.Email == "" {
				row.Email = text(firstValue(o.obj, "EMAIL"))
			}
			if row.Org == "" {
				row.Org = text(structured(firstValue(o.obj, "ORG")))
			}
			if bday := o.obj.Prop("BDAY"); row.Birthday == "" && len(bday) > 0 {
				row.Birthday = text(birthdayTyped(bday[0].Text, bday[0].Params))
			}
		}
		row.Badges, row.Sources = linkedBadge(it), linkedSources(it)
		row.Menu = s.recordOps(it.from, recordKinds[segment], uid, it.obj.ETag).rowMenu()
		row.Avatar.Href = avatars[i]
		if mark {
			row.Stamp, row.Colour = it.from.stamp(), catalogColour(it.from.col)
		}
		rubric := rubricOf(name)
		if by == "changed" {
			// One list: the letters say nothing about when a card changed.
			rubric = ""
		}
		if n := len(groups); n == 0 || string(groups[n-1].Rubric) != rubric {
			groups = append(groups, view.ContactGroup{Rubric: text(rubric)})
		}
		g := &groups[len(groups)-1]
		g.Rows = append(g.Rows, row)
	}
	return groups
}

// weekWindow is the agenda week in the instance zone: the week of today, or
// the one starting at from.
func weekWindow(tf timeFmt, from string) (time.Time, time.Time) {
	start := tf.weekStart(tf.now.In(tf.tz))
	if from != "" {
		if d, ok := parsedBarDay(from, tf.tz); ok {
			start = d
		}
	}
	return start, start.AddDate(0, 0, 7)
}

// The windows of the agenda (review Р-12, s-agenda-1). It stays a list in
// every one of them: Day, Week and Month are how much of it is shown, not a
// grid (U-6).
const (
	agendaDay   = "day"
	agendaWeek  = "week"
	agendaMonth = "month"
	agendaRange = "range"
)

// agendaWindow is the window the address asks for: its kind, its first day
// and the day after its last. An unreadable date, or a range that ends
// before it starts, is the week — the address is never half-obeyed.
func agendaWindow(tf timeFmt, q url.Values) (kind string, from, to time.Time) {
	day := func(name string) (time.Time, bool) {
		// The typed «10.08.2026» the frame draws, and YYYY-MM-DD of an
		// older link or a form posted before (Typecase ca67dc2, task 322).
		return parsedBarDay(q.Get(name), tf.tz)
	}
	today := dayOf(tf.now, tf.tz)
	switch q.Get("view") {
	case agendaDay:
		from = today
		if d, ok := day("from"); ok {
			from = d
		}
		return agendaDay, from, from.AddDate(0, 0, 1)
	case agendaMonth:
		from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, tf.tz)
		if d, ok := day("from"); ok {
			from = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, tf.tz)
		}
		return agendaMonth, from, from.AddDate(0, 1, 0)
	case agendaRange:
		f, okFrom := day("from")
		t, okTo := day("to")
		if okFrom && okTo && !t.Before(f) {
			return agendaRange, f, t.AddDate(0, 0, 1)
		}
	}
	from, to = weekWindow(tf, q.Get("from"))
	return agendaWeek, from, to
}

// keptQuery is the address's parameters a segment or a window keeps: not
// the window itself, not the category, and not the poll — another list is
// another poll (S-15.1).
func keptQuery(keep url.Values, drop ...string) url.Values {
	out := url.Values{}
	for name, v := range keep {
		switch name {
		case "tag", "task", "again":
			continue
		}
		if slices.Contains(drop, name) {
			continue
		}
		out[name] = v
	}
	return out
}

// todayQuery is the window of today: the week is the address without a view
// at all, so the plainest address stays the plainest.
func todayQuery(kind string) url.Values {
	if kind == agendaWeek {
		return url.Values{}
	}
	return url.Values{"view": {kind}}
}

// agendaRange is the window on the screen: Day, Week and Month to switch
// between, the one before and the one after, and a range of one's own. It
// keeps the category filter and the segment of the address.
func (s *Server) agendaRange(tf timeFmt, base, tag, kind string, from, to time.Time, keep url.Values) *view.Range {
	href := func(set url.Values) string {
		q := keptQuery(keep, "view", "from", "to")
		for name, v := range set {
			q[name] = v
		}
		return tagFilter{base: base, query: q, route: s.route}.href(tag)
	}
	window := func(k string, day time.Time) string {
		set := url.Values{"view": {k}, "from": {day.Format("2006-01-02")}}
		if k == agendaWeek {
			delete(set, "view") // the week is the address without a view
		}
		return href(set)
	}
	back, ahead := from, to
	switch kind {
	case agendaDay:
		back, ahead = from.AddDate(0, 0, -1), to
	case agendaMonth:
		back, ahead = from.AddDate(0, -1, 0), to
	case agendaRange:
		span := to.Sub(from)
		back, ahead = from.Add(-span), to
	default:
		back, ahead = from.AddDate(0, 0, -7), to
	}
	rng := &view.Range{From: text(tf.date(from)), To: text(tf.date(to.AddDate(0, 0, -1)))}
	if kind != agendaRange {
		// Previous · Today · Next lead the bar (s-agenda-1, task 77): the
		// steps are icons named by the step — «Previous week».
		step := map[string]string{agendaDay: "day", agendaMonth: "month"}[kind]
		if step == "" {
			step = "week"
		}
		rng.Presets = []view.Action{
			{ID: "range.previous", Label: text("Previous " + step), Icon: "i-back", Href: window(kind, back), Method: "GET", Enabled: true},
			{ID: "range.current", Label: "Today", Href: href(todayQuery(kind)), Method: "GET", Enabled: true},
			{ID: "range.next", Label: text("Next " + step), Icon: "i-next", Href: window(kind, ahead), Method: "GET", Enabled: true},
		}
	}
	// Switching the window keeps where the person is: today when today is in
	// it, else its first day.
	anchor := from
	if today := dayOf(tf.now, tf.tz); !today.Before(from) && today.Before(to) {
		anchor = today
	}
	for _, w := range []struct{ id, label, kind string }{
		{"range.day", "Day", agendaDay}, {"range.week", "Week", agendaWeek}, {"range.month", "Month", agendaMonth},
	} {
		rng.Presets = append(rng.Presets, view.Action{ID: w.id, Label: text(w.label), Method: "GET", Enabled: true,
			On: w.kind == kind, Href: window(w.kind, anchor)})
	}
	// Range — the window on the screen as a range of its own, its days in
	// the form below (s-agenda-1).
	rng.Presets = append(rng.Presets, view.Action{ID: "range.range", Label: "Range", Method: "GET", Enabled: true, On: kind == agendaRange,
		Href: href(url.Values{"view": {agendaRange}, "from": {from.Format("2006-01-02")}, "to": {to.AddDate(0, 0, -1).Format("2006-01-02")}})})
	// A GET form puts its fields in the address: no _csrf here (C-11, the
	// client's scan Б6). To has no hint: the frame draws none (s-agenda-1).
	form := s.plainForm(base, "GET",
		view.FormRow{Name: "view", Kind: view.InputHidden, Value: agendaRange},
		// Typed days, as the frame draws the range (Typecase ca67dc2, task
		// 322): «10.08.2026», inputmode="numeric", not input[type=date].
		view.FormRow{Name: "from", Label: "From", Kind: view.InputText, Value: text(tf.barDay(from)), Mono: true, Numeric: true},
		view.FormRow{Name: "to", Label: "To", Kind: view.InputText, Value: text(tf.barDay(to.AddDate(0, 0, -1))), Mono: true, Numeric: true},
	)
	form.Actions = []view.Action{{ID: "range.show", Label: "Show", Href: s.route(base), Method: "GET", Enabled: true}}
	rng.Form = &form
	return rng
}

// openInAgenda answers ?open={a row's href} on an agenda without scripts
// (s-agenda-1): every row of that record is on, and the record stands in the
// panel, read; Close is the agenda without it. With scripts the panel is a
// fragment at the record's address (C-7.2).
func (s *Server) openInAgenda(r *http.Request, sess *session.Session, base string, items []kinded, days []view.AgendaDay) *view.Details {
	open, _ := r.Context().Value(openKey{}).(string)
	if open == "" {
		return nil
	}
	for _, it := range items {
		uid := cal.UID(it.obj)
		segment := segmentOf(it.kind)
		if s.route(it.from.recordPath(segment, uid)) != open {
			continue
		}
		c, ok := s.collectionOf(r.Context(), sess, recordKinds[segment], it.from.conn.ID, it.from.col.Path)
		if !ok {
			return nil
		}
		for di := range days {
			for ri := range days[di].Rows {
				if days[di].Rows[ri].Href == open {
					days[di].Rows[ri].On = true
				}
			}
		}
		d := s.recordDetails(c, uid, it.obj)
		d.Close = s.route(base)
		if r.URL.RawQuery != "" {
			d.Close += "?" + r.URL.RawQuery
		}
		// A linked row of the combined calendar opens the linked record, as
		// every kind's (note 123 p. 10).
		if combinedBase(base) && linkedState(it.listed) == view.RecordLinked {
			d = s.linkedDetails(r.Context(), sess, recordKinds[segmentOf(view.KindEvent)], it.listed, d)
		}
		return &d
	}
	return nil
}

// agendaSubtitle is the line under an agenda's title: where it looks — «5
// of 7 calendars · 3 accounts» of the combined calendar (s-agenda-1), the
// connection of one (s-agenda-17, states-15) —, the days of the window, the
// instance zone, monospaced, and how many events are in the window: «… ·
// 10 – 16 August 2026 · Europe/Moscow · 6 events». The count is there once
// it is known: not while the poll runs (states-13), nor when the calendar
// did not answer.
func agendaSubtitle(tf timeFmt, where string, from, to time.Time, events *int) view.Runs {
	line := view.Runs{{Text: text(where + " · " + tf.window(from, to) + " · ")}, {Text: text(tf.tz.String()), Mark: view.RunMono}}
	if events != nil {
		line = append(line, view.Run{Text: text(" · " + plural(*events, "event"))})
	}
	return line
}

// eventsIn counts the events of an agenda's days: the tasks due and the
// notes the bar may put among them are not events, and an event of several
// days counts once (AgendaRow.Continues; Typecase's note 182).
func eventsIn(days []view.AgendaDay) int {
	n := 0
	for _, d := range days {
		for _, r := range d.Rows {
			if r.Kind == view.KindEvent && !r.Continues {
				n++
			}
		}
	}
	return n
}

// windowEmpty is what an agenda says when its window holds nothing (the
// owner's decision of 02.10.2026, states-15): one line for the window, not
// a rubric for each of its days — «No events this week», «Nothing in
// Личный from 2 to 8 November.»; where is the calendar, or the ticked ones.
func windowEmpty(tf timeFmt, kind, where string, from, to time.Time) *view.Notice {
	title := map[string]string{agendaDay: "No events this day", agendaMonth: "No events this month",
		agendaRange: "No events in this range"}[kind]
	if title == "" {
		title = "No events this week"
	}
	a, b := from.In(tf.tz), to.In(tf.tz).AddDate(0, 0, -1)
	var when string
	switch {
	case tf.dayKey(a) == tf.dayKey(b) || b.Before(a):
		when = "on " + a.Format("2 January")
	case a.Year() != b.Year():
		when = "from " + a.Format("2 January 2006") + " to " + b.Format("2 January 2006")
	case a.Month() != b.Month():
		when = "from " + a.Format("2 January") + " to " + b.Format("2 January")
	default:
		when = "from " + a.Format("2") + " to " + b.Format("2 January")
	}
	return &view.Notice{Role: view.NoticeInfo, Title: text(title), Body: text("Nothing in " + where + " " + when + "."), Actions: []view.Action{}}
}

// agendaPrintAction is Print of an agenda's head (U-10): the same address,
// its window and ticks, with print=1.
func (s *Server) agendaPrintAction(base string, q url.Values) view.Action {
	a := s.printAction(base)
	q = keptQuery(q, render.PrintParam, "compact")
	q.Set(render.PrintParam, render.PrintValue)
	a.Href = s.route(base) + "?" + q.Encode()
	return a
}

// agendaPrint is the week of an agenda in its print header.
func agendaPrint(tf timeFmt, from, to time.Time) string {
	return tf.date(from) + " – " + tf.date(to.AddDate(0, 0, -1))
}

// agenda is one week of one calendar in the instance zone. Without a window
// the calendar is never read whole (S-11); the window goes to the server as
// the REPORT time-range.
func (s *Server) agenda(r *http.Request, c *collectionCtx) view.AgendaPage {
	tf := c.tf
	kind, from, to := agendaWindow(tf, r.URL.Query())
	page := view.AgendaPage{Shell: s.buildShell(c.sess, collectionLabel(c.col)), Days: []view.AgendaDay{}}
	page.Subtitle = agendaSubtitle(tf, connLabel(c.conn), from, to, nil)
	// The export of a calendar takes the week the screen shows: that is where
	// the range is (S-19). Every other list is handed over whole.
	page.Bar.Actions = append(s.listActions(c, url.Values{
		"from": {from.Format("2006-01-02")}, "to": {to.AddDate(0, 0, -1).Format("2006-01-02")},
	}), s.agendaPrintAction(c.listPath(), r.URL.Query()))
	page.Bar.Drop = s.importDrop(c) // s-io-1 (Им3)
	filter := s.tagFilter(c.listPath(), r.URL.Query())
	page.Bar.Range = s.agendaRange(tf, c.listPath(), filter.tag, kind, from, to, r.URL.Query())
	page.Bar.Segments = []view.Action{}
	page.Bar.Compact = s.compactForm(r, c.spec.segment, c.listPath())
	page.Bar.Columns = s.columnsMenu(r, csrfField(c.sess), c.spec.segment, c.listPath()+"/columns", r.URL.Query(), true)

	// «Filter by word» first in the bar (s-agenda-17): a word narrows what
	// the week shows, and the week stays the week (s-agenda-31; the owner,
	// 07.11, Typecase's note 185).
	sift := strings.TrimSpace(r.URL.Query().Get("filter"))
	page.Bar.Filter, page.Bar.FilterForm = text(sift), s.calendarFilter(c.listPath(), sift)
	objs, bad, err := c.calQuery(r.Context(), c.spec.component, &from, &to)
	if err != nil {
		page.Notices = append(page.Notices, s.unavailableNotice(c, retryPath(c, r), err))
		return page
	}
	items := c.listed(objs)
	// The calendar shows events and nothing else (Typecase Р-56, note 45):
	// tasks and notes live in their own sections.
	shown := kindedAll(s.foldLinked(s.catalogOf(c.ctx, c.sess), view.KindEvent, filter.keep(view.KindEvent, items)), view.KindEvent)
	// The albums that lie in this collection stand among the week's events
	// (Typecase's note 296): an album is no event, it is shown as the album's
	// row.
	only := c.origin()
	albums, albumItems := s.agendaAlbums(r.Context(), c.sess, tf, s.catalogOf(c.ctx, c.sess), from, to, false, &only, filter)
	var more []unreadable
	page.Days, page.Bar.Loaded, more = s.agendaDays(tf, shown, albums, from, to, c.spec.segment, false, filter.rowTags)
	events := eventsIn(page.Days)
	page.Subtitle = agendaSubtitle(tf, connLabel(c.conn), from, to, &events)
	if sift != "" {
		page.Days = siftDays(page.Days, sift)
		page.Bar.Loaded = eventsIn(page.Days)
		page.Subtitle = siftedSubtitle(tf, connLabel(c.conn), from, to, page.Bar.Loaded, events)
	}
	if len(page.Days) == 0 && len(page.Notices) == 0 {
		page.Empty = windowEmpty(tf, kind, collectionLabel(c.col), from, to)
		if sift != "" {
			page.Empty = siftedEmpty(kind, sift)
		}
	}
	page.Details = s.openInAgenda(r, c.sess, c.listPath(), append(slices.Clone(shown), albumItems...), page.Days)
	page.Notices = appendUnreadable(page.Notices, append(unreadableOf(bad), more...))
	c.read = items
	page.Rail.Tags = filter.rail(view.KindEvent, items)
	c.putIndex(indexOf(c.tf, view.KindEvent, items))
	c.noteRead(items, false)
	page.Print = view.Print{
		Title: page.Title, Range: printRange(agendaPrint(tf, from, to), plural(page.Bar.Loaded, "event"), filter.tag),
		Taken: tf.taken(tf.now),
		// On paper (print-7; Typecase's note 132): the calendar and its
		// days in the heading, where it lives once under it, the foot with
		// the days in numbers and when it was read.
		Heading: text(collectionLabel(c.col) + " · " + tf.window(from, to)),
		Sources: text(string(c.stamp())),
		Foot: printRange("Carrel", "agenda", collectionLabel(c.col),
			from.Format("2006-01-02")+" – "+to.AddDate(0, 0, -1).Format("2006-01-02"), filter.tag, "captured "+string(tf.numStamp(tf.now))),
	}
	q := r.URL.Query()
	ro, why := recordReadOnly(c)
	sel, uids := markAgenda(page.Days, selectedUIDs(q))
	page.Selected = sel
	page.Actions = s.recordBarActions(view.KindEvent, c.spec.segment, ro, why)
	page.Select, page.SelectField = s.recordSelectForm(c.spec.segment, c.listPath(), c.listPath()+"/op", c.sess, q, uids, page.Selected)
	return page
}

// calendarFilter is «Filter by word» of a calendar without scripts
// (s-agenda-1, -17): a GET to the calendar, the word under filter (note 129).
func (s *Server) calendarFilter(base, q string) *view.Form {
	return s.filterForm(base, q, view.FormRow{Name: "filter", Label: "Filter by word", Kind: view.InputText, Value: text(q)})
}

// siftedSubtitle is the line under a calendar a word narrows: where, the
// window, the zone, and how many of the window's events are left — «nextcloud
// · 10 – 16 August 2026 · Europe/Moscow · 1 of 3 events» (s-agenda-31).
func siftedSubtitle(tf timeFmt, where string, from, to time.Time, kept, all int) view.Runs {
	line := agendaSubtitle(tf, where, from, to, nil)
	return append(line, view.Run{Text: text(" · " + strconv.Itoa(kept) + " of " + plural(all, "event"))})
}

// siftedEmpty is a window where nothing holds the word: «Nothing with «синк»
// this week.» (s-agenda-31's caption), this day, this month, in this range.
func siftedEmpty(kind, q string) *view.Notice {
	when := map[string]string{agendaDay: "this day", agendaMonth: "this month", agendaRange: "in this range"}[kind]
	if when == "" {
		when = "this week"
	}
	return &view.Notice{Role: view.NoticeInfo, Title: text("Nothing with «" + q + "» " + when + "."), Actions: []view.Action{}}
}

// siftDays keeps of an agenda's days the rows that hold the word, without
// regard to case, in what they show — the title, the place, the badges
// (s-agenda-31, s-publish-39; Typecase's note 185) —, and the days that keep
// any; each day counts what it keeps.
func siftDays(days []view.AgendaDay, q string) []view.AgendaDay {
	needle := strings.ToLower(strings.TrimSpace(q))
	out := []view.AgendaDay{}
	for _, d := range days {
		var rows []view.AgendaRow
		for _, r := range d.Rows {
			shown := []string{string(r.Summary), string(r.Location)}
			for _, b := range r.Badges {
				shown = append(shown, string(b.Label))
			}
			if strings.Contains(strings.ToLower(strings.Join(shown, "\n")), needle) {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			out = append(out, view.AgendaDay{Rubric: d.Rubric, Count: len(rows), Rows: rows})
		}
	}
	return out
}

// agendaDays expands series into the window and lays an instance another
// client rewrote (RECURRENCE-ID) over the instant it replaces; the rows go
// under day rubrics, all-day first, then by time.
// kinded is a record of the agenda with the kind it is shown as: an event,
// a task by its due date, a note by its date.
type kinded struct {
	listed
	kind view.Kind
}

func kindedAll(items []listed, k view.Kind) []kinded {
	out := make([]kinded, 0, len(items))
	for _, it := range items {
		out = append(out, kinded{listed: it, kind: k})
	}
	return out
}

func (s *Server) agendaDays(tf timeFmt, items []kinded, albums []occurrence, from, to time.Time, segment string, mark bool, tags func([]string) []view.Tag) ([]view.AgendaDay, int, []unreadable) {
	tz := tf.tz
	var occs []occurrence
	var bad []unreadable
	for _, it := range items {
		o := it.obj
		uid := cal.UID(o)
		summary := titleOr(cal.Text(o, "SUMMARY"), "Untitled event")
		tm, err := cal.TimingOf(o, tz)
		// An occurrence lasts as long as the first: one that began before
		// the window and goes on into it stands in the window's days too.
		var last time.Duration
		if err == nil && tm.End.After(tm.Start) {
			last = tm.End.Sub(tm.Start)
		}
		var instants []time.Time
		if err == nil {
			instants, err = cal.Expand(o, from.Add(-last), to, tz)
		}
		var overrides []cal.Override
		if err == nil {
			overrides, err = cal.Overrides(o, tz)
		}
		if err != nil {
			u := unreadable{Unreadable: cal.Unreadable{Path: o.Path, UID: uid, Err: err}}
			if mark {
				u.stamp = it.from.stamp()
			}
			bad = append(bad, u)
			continue
		}
		// Every occurrence is the one record: the series is edited and
		// deleted whole.
		menu := s.recordOps(it.from, recordKinds[segment], uid, o.ETag).rowMenu()
		// What the Columns menu adds to the line (s-agenda-18): the event's
		// categories and when it last changed.
		var rowTags []view.Tag
		if tags != nil {
			rowTags = tags(categoriesOf(view.KindEvent, o))
		}
		var changed view.Text
		if at := changedAt(o, tf.tz); !at.IsZero() {
			changed = text(tf.shortStamp(at))
		}
		for _, at := range instants {
			if !at.Before(to) || !at.Add(last).After(from) && at.Before(from) {
				continue
			}
			occ := occurrence{at: at, allDay: tm.AllDay, order: string(it.from.stamp()) + "\x00" + it.from.listPath(segment), row: view.AgendaRow{
				Kind:     view.KindEvent,
				Href:     s.route(it.from.recordPath(segment, uid)),
				Target:   render.TargetDetails,
				UID:      uid,
				Time:     text(tf.timeLabel(at, tm.AllDay)),
				Summary:  text(titleOr(cal.Text(it.pick("SUMMARY"), "SUMMARY"), summary)),
				Location: text(cal.Text(it.pick("LOCATION"), "LOCATION")),
				State:    linkedState(it.listed),
				Badges:   agendaBadges(o, it.listed),
				Sources:  linkedSources(it.listed),
				Tags:     rowTags,
				Changed:  changed,
				Menu:     menu,
			}}
			if mark {
				occ.row.Stamp, occ.row.Colour = it.from.stamp(), catalogColour(it.from.col)
			}
			for _, ov := range overrides {
				if !ov.RecurrenceID.Equal(at) {
					continue
				}
				if !ov.Timing.Start.IsZero() {
					occ.at, occ.allDay = ov.Timing.Start, ov.Timing.AllDay
					occ.row.Time = text(tf.timeLabel(ov.Timing.Start, ov.Timing.AllDay))
				}
				if ov.Summary != "" {
					occ.row.Summary = text(ov.Summary)
				}
				if ov.Location != "" {
					occ.row.Location = text(ov.Location)
				}
				if ov.Cancelled {
					occ.row.Badges = append([]view.Badge{{Label: "Cancelled", Role: view.BadgeAlert}}, occ.row.Badges...)
				}
			}
			occs = append(occs, spanDays(tf, occ, last, from, to)...)
		}
	}

	// The albums of the window stand after the events of their day
	// (s-agenda-1, Tuesday: the events of the morning and the evening, the
	// album last), each a whole day of its own.
	occs = append(occs, albums...)
	sort.SliceStable(occs, func(i, j int) bool {
		if di, dj := tf.dayKey(occs[i].at), tf.dayKey(occs[j].at); di != dj {
			return di < dj
		}
		if occs[i].album != occs[j].album {
			return !occs[i].album
		}
		if occs[i].allDay != occs[j].allDay {
			return occs[i].allDay
		}
		if !occs[i].at.Equal(occs[j].at) {
			return occs[i].at.Before(occs[j].at)
		}
		if occs[i].row.Summary != occs[j].row.Summary {
			return occs[i].row.Summary < occs[j].row.Summary
		}
		return occs[i].order < occs[j].order
	})
	// A day without events is not printed (the owner's decision of
	// 02.10.2026, task 77): a week with events has no empty rubric
	// (s-agenda-1), and a window without any is one line, the page's Empty
	// (states-15; windowEmpty).
	byDay := map[string][]view.AgendaRow{}
	for _, o := range occs {
		k := tf.dayKey(o.at)
		byDay[k] = append(byDay[k], o.row)
	}
	days := []view.AgendaDay{}
	events := 0
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		if rows := byDay[tf.dayKey(day)]; len(rows) > 0 {
			days = append(days, view.AgendaDay{Rubric: text(tf.dayRubric(day)), Count: len(rows), Rows: rows})
		}
	}
	for _, o := range occs {
		if !o.album && !o.row.Continues {
			events++
		}
	}
	return days, events, bad
}

// occurrence is one time an event stands in an agenda: when, whether all
// day, the order of its sources, and its row. album marks the row of an
// album: it is no event — the count of events leaves it out and it stands
// after the day's events.
type occurrence struct {
	at     time.Time
	allDay bool
	album  bool
	order  string
	row    view.AgendaRow
}

// spanDays lays an occurrence that lasts into further days in each day of
// the window it takes (Typecase's note 182, task 257: «Поездка в Казань»,
// all day 12–14 August, on Wednesday, Thursday and Friday): the first of
// them at its own time, the others at the start of their day, each with its
// badge «day k of n»; the rows after the list's first continue it
// (AgendaRow.Continues). A day ends where the next begins: an all-day event
// to 15 August takes the 12th to the 14th.
func spanDays(tf timeFmt, occ occurrence, last time.Duration, from, to time.Time) []occurrence {
	start := occ.at.In(tf.tz)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, tf.tz)
	n := 1
	if last > 0 {
		end := start.Add(last - time.Nanosecond)
		for d := day.AddDate(0, 0, 1); !d.After(end); d = d.AddDate(0, 0, 1) {
			n++
		}
	}
	if n == 1 {
		return []occurrence{occ}
	}
	var out []occurrence
	for k := range n {
		d := day.AddDate(0, 0, k)
		if !d.Before(to) || !d.AddDate(0, 0, 1).After(from) {
			continue
		}
		one := occ
		one.row.Badges = append(slices.Clone(occ.row.Badges), view.Badge{Label: text("day " + strconv.Itoa(k+1) + " of " + strconv.Itoa(n)), Role: view.BadgeNeutral})
		one.row.Continues = len(out) > 0
		if k > 0 {
			one.at = d
		}
		out = append(out, one)
	}
	return out
}

// agendaBadges are the badges of an event's row, the first of them the one
// the row of the frame draws (s-agenda-1): a status that is not plain —
// «tentative» or «cancelled», as an alarm —, the linked group, how many
// people take part, and the repeat.
func agendaBadges(o *model.Object, it listed) []view.Badge {
	var out []view.Badge
	switch strings.ToUpper(strings.TrimSpace(cal.Text(o, "STATUS"))) {
	case "TENTATIVE":
		out = append(out, view.Badge{Label: "tentative", Role: view.BadgeAlert})
	case "CANCELLED":
		out = append(out, view.Badge{Label: "cancelled", Role: view.BadgeAlert})
	}
	out = append(out, linkedBadge(it)...)
	if n := len(recordPeople(o, nil)); n > 0 {
		out = append(out, view.Badge{Label: text(plural(n, "attendee")), Role: view.BadgeNeutral})
	}
	if cal.HasRecurrence(o) {
		out = append(out, view.Badge{Label: text(repeatsWord(cal.RawRRULE(o))), Role: view.BadgeNeutral})
	}
	return out
}

// repeatsWord is the badge of a series in the agenda: «repeats weekly»,
// «repeats every 2 weeks», and «repeats» for a rule the words do not cover
// or extra dates alone.
func repeatsWord(raw string) string {
	r := parseRule(raw)
	words := map[string][2]string{"DAILY": {"daily", "day"}, "WEEKLY": {"weekly", "week"},
		"MONTHLY": {"monthly", "month"}, "YEARLY": {"yearly", "year"}}
	w, ok := words[strings.ToUpper(r.get("FREQ"))]
	if !ok {
		return "repeats"
	}
	if n, err := strconv.Atoi(r.get("INTERVAL")); err == nil && n > 1 {
		return "repeats every " + plural(n, w[1])
	}
	return "repeats " + w[0]
}

// peopleCount is the column «Attendees» of a task's and a note's row, as
// the agenda's badge counts an event's people (after Р3 of
// scans/kinds-parity.md): «2 attendees», the organiser one of them; ""
// without people.
func peopleCount(o *model.Object) view.Text {
	if n := len(recordPeople(o, nil)); n > 0 {
		return text(plural(n, "attendee"))
	}
	return ""
}

// recordPeople are the people of an event as its card lists them
// (s-agenda-1, s-agenda-2), and of a task and a note as theirs do (Р3 of
// scans/kinds-parity.md): the organiser first, as one of them («4
// attendees» of three ATTENDEE and the ORGANIZER), then the attendees. An
// organiser who is an attendee too is listed once, as the organiser.
func recordPeople(o *model.Object, known map[string]knownPerson) []view.AttendeeRow {
	var out []view.AttendeeRow
	row := func(name, email, status string) view.AttendeeRow {
		p, ok := known[dupes.NormEmail(email)]
		if name == "" {
			name = p.name
		}
		if name == "" {
			name = email
		}
		r := view.AttendeeRow{Name: text(name), Email: text(email), Status: text(status)}
		if ok {
			r.Href, r.Colour = p.href, p.colour
		}
		return r
	}
	organiser := ""
	for _, v := range o.Props()["ORGANIZER"] {
		organiser = cal.CalAddress(v.Text)
		out = append(out, row(v.Params["CN"], organiser, "organiser"))
		break
	}
	for _, a := range cal.Attendees(o) {
		if organiser != "" && strings.EqualFold(a.Email, organiser) {
			continue
		}
		out = append(out, row(a.Name, a.Email, partstatLabel(a.Status)))
	}
	return out
}

// knownPerson is a card an address of an event is found in: who, where it
// is read, and the colour of its book.
type knownPerson struct {
	name, href string
	colour     view.Colour
}

// knownPeople (attendees.go) are the people of the ticked address books
// whose lists the session has read, by their addresses (task 77: an attendee
// is an address, the books say who it is — s-agenda-1, -2). No server is
// asked: as Related, what is not loaded is not known.

func taskShow(r *http.Request) string {
	show := r.URL.Query().Get("show")
	if show != "done" && show != "all" {
		show = "open"
	}
	return show
}

func (s *Server) tasksList(r *http.Request, c *collectionCtx) view.TasksPage {
	show := taskShow(r)
	page := view.TasksPage{Shell: s.buildShell(c.sess, collectionLabel(c.col)), ReadOnly: c.col.ReadOnly}
	// New task, Import, Export and Print (s-tasks-1): Print is the list
	// with print=1 (U-10).
	page.Bar.Drop = s.importDrop(c) // s-io-1 (Им3)
	page.Bar.Actions = append(s.listActions(c, nil), s.printAction(c.listPath()))
	page.Bar.Columns = s.columnsMenu(r, csrfField(c.sess), c.spec.segment, c.listPath()+"/columns", r.URL.Query(), true)
	filter := s.tagFilter(c.listPath(), r.URL.Query())
	objs, bad, err := c.calQuery(r.Context(), c.spec.component, nil, nil)
	if err != nil {
		page.Subtitle = text(bookSubtitle(c, 0, false))
		page.Notices = append(page.Notices, s.unavailableNotice(c, retryPath(c, r), err))
		return page
	}
	items := c.listed(objs)
	var open, done int
	var more []unreadable
	by := sortOf(r, view.KindTask)
	// «Filter by word», as the notes' (s-tasks-15; note 69, task 167).
	sift := strings.TrimSpace(r.URL.Query().Get("filter"))
	page.Bar.Filter, page.Bar.FilterForm = text(sift), s.listFilter(c.listPath(), r.URL.Query(), sift)
	shown := filterByWord(linkedElsewhere(s.catalogOf(c.ctx, c.sess), view.KindTask, s.foldLinked(s.catalogOf(c.ctx, c.sess), view.KindTask, filter.keep(view.KindTask, items))), sift)
	page.Groups, open, done, page.Bar.Loaded, more = s.taskGroups(c.sess, c.tf, show, shown, c.spec.segment, false, filter, c.tf.now, by, retryPath(c, r))
	plain := 0
	for _, o := range objs {
		if !isAlbum(o) {
			plain++
		}
	}
	page.Subtitle = text(bookSubtitle(c, plain, true))
	if plain == 0 && len(bad) == 0 {
		page.Empty = listEmpty(c, page.Bar.Actions) // states-21
	}
	page.Details = s.openRow(r, c.sess, c.listPath(), c.spec, shown, taskRowsOn(page.Groups))
	page.Bar.Segments = append(s.taskSegments(c.listPath(), filter.tag, show, open, done),
		s.sortSegments(c.listPath(), view.KindTask, by, r.URL.Query())...)
	page.Notices = appendUnreadable(page.Notices, append(unreadableOf(bad), more...))
	c.read = items
	page.Rail.Tags = filter.rail(view.KindTask, items)
	c.putIndex(indexOf(c.tf, view.KindTask, items))
	c.noteRead(items, true)
	page.Print = view.Print{
		Title: page.Title, Range: printRange(showLabels[show], plural(page.Bar.Loaded, "task"), filter.tag),
		Taken: c.tf.taken(c.tf.now),
	}
	q := r.URL.Query()
	ro, why := recordReadOnly(c)
	sel, uids := markTasks(page.Groups, selectedUIDs(q))
	page.Selected = sel
	page.Actions = s.recordBarActions(view.KindTask, c.spec.segment, ro, why)
	page.Select, page.SelectField = s.recordSelectForm(c.spec.segment, c.listPath(), c.listPath()+"/op", c.sess, q, uids, page.Selected)
	return page
}

// taskGroups shows open, done or all tasks: open first, then by due date,
// undated last. A row's categories link to the list filtered to each. A task
// open in what the session read and marked done since (Р-42; the owner's
// word of 09.10.2026) stays where it stood, counted as it was read, crossed
// with its tick full — the tick takes the mark off again — until its
// collection is read anew; the list of one collection, which a write sends
// back to the server, holds it in the first read after the mark.
func (s *Server) taskGroups(sess *session.Session, tf timeFmt, show string, items []listed, segment string, mark bool, filter tagFilter, now time.Time, by, back string) (groups []view.TaskGroup, open, done, loaded int, bad []unreadable) {
	type item struct {
		row      view.TaskRow
		done     bool // as read: a task ticked since stands where it stood
		due      time.Time
		priority int
		changed  time.Time
		order    string
	}
	var rows []item
	for _, it := range items {
		o := it.obj
		if isAlbum(o) {
			continue // an album is no task of the list
		}
		uid := cal.UID(o)
		isDone := taskDone(o)
		var ticked bool
		etag := o.ETag
		if sess != nil {
			// The list of one collection asks the server anew after the
			// tick and finds the task done: the first such list holds it
			// open as it was read all the same (the owner's word of
			// 27.10.2026, s-tasks-15).
			if wrote, ok := sess.TickedSinceRead(it.from.conn.ID, it.from.col.Path, uid); ok {
				ticked, etag, isDone = true, wrote, false
			}
		}
		if isDone {
			done++
		} else {
			open++
		}
		if (show == "open" && isDone) || (show == "done" && !isDone) {
			continue
		}
		due, err := cal.DueOf(o, tf.tz)
		if err != nil {
			u := unreadable{Unreadable: cal.Unreadable{Path: o.Path, UID: uid, Err: err}}
			if mark {
				u.stamp = it.from.stamp()
			}
			bad = append(bad, u)
			continue
		}
		row := view.TaskRow{
			Href: s.route(it.from.recordPath(segment, uid)), Target: render.TargetDetails, UID: uid, Done: isDone || ticked,
			Summary: text(titleOr(cal.Text(it.pick("SUMMARY"), "SUMMARY"), "Untitled task")),
			Percent: percentOf(o), Tags: filter.rowTags(categoriesOf(view.KindTask, o)), State: linkedState(it),
			Badges: linkedBadge(it), Sources: linkedSources(it),
		}
		if cal.HasRecurrence(o) {
			// A repeating task says so, as an event's row in the agenda
			// does (s-tasks-21; Typecase's note 206): its tick does not
			// take it to the done ones (TaskRow.Tick.Hint).
			row.Badges = append(row.Badges, view.Badge{Label: text(repeatsWord(cal.RawRRULE(o))), Role: view.BadgeNeutral})
		}
		if mark {
			row.Stamp, row.Colour = it.from.stamp(), catalogColour(it.from.col)
			if len(it.also) > 0 {
				// A linked row says how many sources it has; the stamps
				// are its hint (s-tasks-1).
				row.Stamp = sourcesCount(it)
			}
		}
		row.Menu = s.recordOps(it.from, recordKinds[segment], uid, etag).rowMenu()
		if !it.from.col.ReadOnly && !it.from.conn.Feed {
			// The box of the row is its own control, not an item of the
			// menu (components-3).
			from := "list"
			if mark {
				from = "all"
			}
			tick := s.tickAction(it.from.recordPath(segment, uid), etag, isDone || ticked, from, back)
			if len(it.also) > 0 && !isDone && !ticked {
				// One row for every copy: its tick asks which copy is done
				// (s-tasks-16).
				tick = s.linkedTick(it.from, segment, uid)
			}
			if !isDone && !ticked {
				// What the tick does to a repeating task, as the form says
				// it under Done (А2 of the audit of 11.10.2026); the row's
				// frame of it is Typecase's task 264.
				tick.Hint = s.doneHint(tf, o)
			}
			row.Tick = &tick
		}
		if !due.Start.IsZero() {
			row.Due = text(tf.shortDue(due))
			row.Overdue = !isDone && due.Start.Before(now)
		}
		row.PaperDue, row.PaperLine = taskPaper(tf, it, due, row.Percent, isDone || ticked)
		// The columns the menu adds (s-tasks-12, -13): the priority by its
		// number, the status by the word of its list — a task without one
		// needs action — and the last change with its time.
		if p := priorityOf(o); p <= 9 {
			row.Priority = text(strconv.Itoa(p))
		}
		row.Status = text(statusLabel(firstValue(o, "STATUS")))
		if strings.TrimSpace(firstValue(o, "STATUS")) == "" {
			row.Status = text(taskStatuses[0].label)
		}
		changed := changedAt(o, tf.tz)
		if !changed.IsZero() {
			row.Changed = text(tf.shortStamp(changed))
		}
		row.Where = text(strings.TrimSpace(firstValue(o, "LOCATION")))
		row.Attendees = peopleCount(o)
		rows = append(rows, item{row: row, done: isDone, due: due.Start, priority: priorityOf(o), changed: changed, order: it.from.listPath(segment)})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.done != b.done {
			return !a.done
		}
		switch by {
		case "priority":
			// 1 is the highest and 0 is none (RFC 5545 §3.8.1.9): none last.
			if a.priority != b.priority {
				return a.priority < b.priority
			}
		case "changed":
			if !a.changed.Equal(b.changed) {
				return a.changed.After(b.changed)
			}
		case "title":
			if x, y := strings.ToLower(string(a.row.Summary)), strings.ToLower(string(b.row.Summary)); x != y {
				return x < y
			}
		default:
			if a.due.IsZero() != b.due.IsZero() {
				return !a.due.IsZero()
			}
			if !a.due.Equal(b.due) {
				return a.due.Before(b.due)
			}
		}
		if a.row.Summary != b.row.Summary {
			return a.row.Summary < b.row.Summary
		}
		return a.order < b.order
	})
	for _, it := range rows {
		rubric := ""
		if by == "due" {
			rubric = dueRubric(it.due, it.done, now)
		}
		if n := len(groups); n == 0 || string(groups[n-1].Rubric) != rubric {
			groups = append(groups, view.TaskGroup{Rubric: text(rubric)})
		}
		g := &groups[len(groups)-1]
		g.Rows = append(g.Rows, it.row)
	}
	countTaskGroups(groups)
	return groups, open, done, len(rows), bad
}

// priorityOf is PRIORITY as a number to sort by; 0 — none — sorts last, so
// it answers 10 (RFC 5545 §3.8.1.9: 1 is the highest, 9 the lowest).
func priorityOf(obj *model.Object) int {
	n, err := strconv.Atoi(strings.TrimSpace(firstValue(obj, "PRIORITY")))
	if err != nil || n < 1 || n > 9 {
		return 10
	}
	return n
}

// dueRubric groups tasks by their due date the way the frame does
// (s-tasks-1): what is late, what is due this week, what is dated later,
// and what has no date at all. A task already done is not late.
func dueRubric(due time.Time, done bool, now time.Time) string {
	switch {
	case due.IsZero():
		return "No due date"
	case !done && due.Before(now):
		return "Overdue"
	case due.Before(now.AddDate(0, 0, 7)):
		// The seven days ahead, not the calendar week: on a Sunday evening
		// "this week" would otherwise be empty and tomorrow would be "later".
		return "This week"
	}
	return "Later"
}

// taskSegments switch between open, done and all, and keep the category
// filter: «Open 12», «Done 48», «All 60», as s-tasks-1 writes them — the
// label and its count apart (C-6.2). The one shown now is on and stays a
// choice.
func (s *Server) taskSegments(base, tag, show string, open, done int) []view.Action {
	segment := func(id, label, value string, n int) view.Action {
		f := tagFilter{base: base, query: url.Values{"show": {value}}, route: s.route}
		return view.Action{ID: id, Label: text(label), Tally: text(strconv.Itoa(n)), Href: f.href(tag), Method: "GET", Enabled: true, On: show == value}
	}
	return []view.Action{
		segment("tasks.open", "Open", "open", open),
		segment("tasks.done", "Done", "done", done),
		segment("tasks.all", "All", "all", open+done),
	}
}

func (s *Server) notesList(r *http.Request, c *collectionCtx) view.NotesPage {
	page := view.NotesPage{Shell: s.buildShell(c.sess, collectionLabel(c.col)), ReadOnly: c.col.ReadOnly}
	page.Bar.Drop = s.importDrop(c) // s-io-1 (Им3)
	// Print after Export, as every list has it (s-notes-31; Typecase's note
	// 154, Р-63).
	page.Bar.Actions = append(s.listActions(c, nil), s.printAction(c.listPath()))
	page.Bar.Columns = s.columnsMenu(r, csrfField(c.sess), c.spec.segment, c.listPath()+"/columns", r.URL.Query(), true)
	// «Filter by word» without scripts (s-notes-1): a GET to the list.
	sift := strings.TrimSpace(r.URL.Query().Get("filter"))
	page.Bar.Filter, page.Bar.FilterForm = text(sift), s.listFilter(c.listPath(), r.URL.Query(), sift)
	filter := s.tagFilter(c.listPath(), r.URL.Query())
	objs, bad, err := c.calQuery(r.Context(), c.spec.component, nil, nil)
	if err != nil {
		page.Subtitle = text(oneNotebookSubtitle(c, 0, false))
		page.Notices = append(page.Notices, s.unavailableNotice(c, retryPath(c, r), err))
		return page
	}
	items := c.listed(objs)
	var more []unreadable
	by := sortOf(r, view.KindNote)
	shown := filterByWord(linkedElsewhere(s.catalogOf(c.ctx, c.sess), view.KindNote, s.foldLinked(s.catalogOf(c.ctx, c.sess), view.KindNote, filter.keep(view.KindNote, items))), sift)
	page.Groups, page.Bar.Loaded, more = s.noteGroups(c.tf, shown, c.spec.segment, false, filter, by)
	page.Subtitle = text(oneNotebookSubtitle(c, len(objs), true))
	if len(objs) == 0 && len(bad) == 0 {
		page.Empty = listEmpty(c, page.Bar.Actions) // states-28
	}
	page.Details = s.openRow(r, c.sess, c.listPath(), c.spec, shown, noteRowsOn(page.Groups))
	page.Bar.Segments = s.sortSegments(c.listPath(), view.KindNote, by, r.URL.Query())
	page.Notices = appendUnreadable(page.Notices, append(unreadableOf(bad), more...))
	c.read = items
	page.Rail.Tags = filter.rail(view.KindNote, items)
	c.putIndex(indexOf(c.tf, view.KindNote, items))
	c.noteRead(items, true)
	page.Print = view.Print{Title: page.Title, Range: printRange(plural(page.Bar.Loaded, "note"), filter.tag), Taken: c.tf.taken(c.tf.now)}
	q := r.URL.Query()
	ro, why := recordReadOnly(c)
	sel, uids := markNotes(page.Groups, selectedUIDs(q))
	page.Selected = sel
	page.Actions = s.recordBarActions(view.KindNote, c.spec.segment, ro, why)
	page.Select, page.SelectField = s.recordSelectForm(c.spec.segment, c.listPath(), c.listPath()+"/op", c.sess, q, uids, page.Selected)
	return page
}

// noteGroups lists notes newest first. A row's categories link to the list
// filtered to each.
func (s *Server) noteGroups(tf timeFmt, items []listed, segment string, mark bool, filter tagFilter, by string) ([]view.NoteGroup, int, []unreadable) {
	type item struct {
		row     view.NoteRow
		at      time.Time
		changed time.Time
		order   string
	}
	rows := make([]item, 0, len(items))
	for _, it := range items {
		o := it.obj
		uid, body := cal.UID(o), cal.Description(o)
		title := noteTitle(cal.Text(it.pick("SUMMARY"), "SUMMARY"), body)
		at := noteTime(o, tf.tz)
		row := view.NoteRow{
			Href: s.route(it.from.recordPath(segment, uid)), Target: render.TargetDetails, UID: uid, Title: text(title), Excerpt: text(noteExcerpt(body, title)),
			Tags: filter.rowTags(categoriesOf(view.KindNote, o)), State: linkedState(it),
			Badges: linkedBadge(it), Sources: linkedSources(it),
			Menu: s.recordOps(it.from, recordKinds[segment], uid, o.ETag).rowMenu(),
		}
		if mark {
			row.Stamp, row.Colour = it.from.stamp(), catalogColour(it.from.col)
			if len(it.also) > 0 {
				// A linked row says how many sources it has; the stamps
				// are its hint (s-notes-1).
				row.Stamp = sourcesCount(it)
			}
		}
		if !at.IsZero() {
			row.Date = text(tf.shortDay(at))
		}
		if changed := changedAt(o, tf.tz); !changed.IsZero() {
			row.Changed = text(tf.shortStamp(changed))
		}
		rows = append(rows, item{row: row, at: at, changed: changedAt(o, tf.tz), order: it.from.listPath(segment)})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		switch {
		case by == "title":
			if x, y := strings.ToLower(string(rows[i].row.Title)), strings.ToLower(string(rows[j].row.Title)); x != y {
				return x < y
			}
		case by == "changed":
			if !rows[i].changed.Equal(rows[j].changed) {
				return rows[i].changed.After(rows[j].changed)
			}
		case !rows[i].at.Equal(rows[j].at):
			if by == "oldest" {
				return rows[i].at.Before(rows[j].at)
			}
			return rows[i].at.After(rows[j].at)
		}
		if rows[i].row.Title != rows[j].row.Title {
			return rows[i].row.Title < rows[j].row.Title
		}
		return rows[i].order < rows[j].order
	})
	// Under the month of their date, newest or oldest first (s-notes-1:
	// «August 2026» and its count); without a date last; by title and by
	// change one list.
	var groups []view.NoteGroup
	for _, it := range rows {
		rubric := ""
		if by != "title" && by != "changed" {
			rubric = "No date"
			if !it.at.IsZero() {
				rubric = it.at.In(tf.tz).Format("January 2006")
			}
		}
		if n := len(groups); n == 0 || string(groups[n-1].Rubric) != rubric {
			groups = append(groups, view.NoteGroup{Rubric: text(rubric)})
		}
		g := &groups[len(groups)-1]
		g.Rows = append(g.Rows, it.row)
		g.Count = len(g.Rows)
	}
	return groups, len(rows), nil
}

func firstValue(obj *model.Object, prop string) string {
	if v := obj.PropText(prop); len(v) > 0 {
		return v[0]
	}
	return ""
}

// structured shows a vCard structured value (ADR, ORG, N) as its non-empty
// parts.
func structured(v string) string {
	var parts []string
	for _, p := range strings.Split(v, ";") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

func contactName(obj *model.Object) string {
	if v := strings.TrimSpace(firstValue(obj, "FN")); v != "" {
		return v
	}
	if n := strings.Split(firstValue(obj, "N"), ";"); len(n) > 1 {
		if v := strings.TrimSpace(strings.TrimSpace(n[1]) + " " + strings.TrimSpace(n[0])); v != "" {
			return v
		}
	}
	if v := firstValue(obj, "EMAIL"); v != "" {
		return v
	}
	return card.UID(obj)
}

func rubricOf(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	return "#"
}

func initials(name string) string {
	words := strings.Fields(name)
	var out []rune
	for i, w := range words {
		if i != 0 && i != len(words)-1 {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(w); unicode.IsLetter(r) {
			out = append(out, unicode.ToUpper(r))
		}
	}
	return string(out)
}

// avatarFor is the placeholder: initials on a colour derived from the UID.
func avatarFor(uid, name string) view.Avatar {
	return view.Avatar{Initials: text(initials(name)), Colour: collectionColour(uid)}
}

func titleOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func taskDone(obj *model.Object) bool {
	return strings.EqualFold(cal.Text(obj, "STATUS"), "COMPLETED") || len(obj.PropText("COMPLETED")) > 0
}

func percentOf(obj *model.Object) *int {
	n, err := strconv.Atoi(strings.TrimSpace(firstValue(obj, "PERCENT-COMPLETE")))
	if err != nil {
		return nil
	}
	return &n
}

// noteTitle is SUMMARY, else the first line of the body without its heading
// marks.
func noteTitle(summary, body string) string {
	if strings.TrimSpace(summary) != "" {
		return summary
	}
	for _, line := range strings.Split(body, "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "# ")); line != "" {
			return line
		}
	}
	return "Untitled note"
}

// noteExcerpt is the first line of the body that is not the title. The
// widget shortens it (C-10); the server does not.
func noteExcerpt(body, title string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "# "))
		if line != "" && line != title {
			return line
		}
	}
	return ""
}

func noteTime(obj *model.Object, tz *time.Location) time.Time {
	for _, prop := range []string{"DTSTART", "LAST-MODIFIED", "DTSTAMP"} {
		if t, ok := cal.TimeOf(obj, prop, tz); ok {
			return t
		}
	}
	return time.Time{}
}

// landedOnTheFirstTry reports whether a refusal means the write Carrel sent
// had already arrived. The guard re-sends a write whose answer a closed
// connection ate (SV-9), and a server that already holds the thing refuses
// the second copy: 405 to MKCOL of a collection that exists, 412 to a PUT
// with If-None-Match (S-8). Both readings were «the server would not make
// it», and the full live run of 21.09.2026 caught the lie twice on one
// Nextcloud — a record and an address book were made and the person was
// told they were not.
//
// Only the guard can set the mark, and what follows a true answer here
// reads the address back, so this can shorten a wrong guess into a check,
// never into a record that is not there.
func landedOnTheFirstTry(err error) bool {
	return dav.WasResent(err) &&
		(dav.IsStatus(err, http.StatusMethodNotAllowed) || dav.IsStatus(err, http.StatusPreconditionFailed))
}
