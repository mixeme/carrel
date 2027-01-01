package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/provider/card"
	"carrel.dev/carrel/server/internal/provider/file"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Search (S-15). One query is one task in the session; its sources are the
// ticked collections (Selected); the page reads the task and never waits for
// it. A query already in the session opens from memory.

const (
	searchFilesNote = "Files are found by their names; what is inside them is not searched."
	searchNoAnswer  = "No source answered, so nothing was searched."
	searchNoTicks   = "No collections are ticked, so there is nothing to search. Tick collections in the rail of Contacts, Calendar, Tasks, Notes or Files."
	// sseKeepAlive is how often a waiting stream says it is alive, so a proxy
	// does not close it as idle.
	sseKeepAlive = 15 * time.Second
	jumpRowsMost = 8
)

// tooManySearches follows «Too many searches» (s-find-8).
var tooManySearches = fmt.Sprintf("This session already runs %d searches and lists. Stop one or wait for one to finish.", conf.MaxLiveFanouts)

func (s *Server) getSearch(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page := view.SearchPage{Shell: s.buildShell(sess, "Search")}
	// The rail without numbers until there is a search to count them from;
	// the page with one gets its rail from it below.
	page.Rail = s.searchRail(sess, s.catalogOf(r.Context(), sess), nil)
	ticked := plural(railRows(page.Rail), "collection") + " ticked"
	if q == "" {
		// An empty query searches nothing and is not written (S-15.3): the
		// page of its own, the field and the history (s-find-6); what it
		// would search, under the title.
		page.Subtitle = text(ticked)
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	page.Title = text(q + " · Search")
	page.Query = text(q)
	page.Top.Search.Query = text(q)
	key, _ := sess.DataKey()
	blob, _ := s.users.Catalog(sess.AccountID(), key)
	page.Top.Search.Jump, page.Top.Search.Whole = s.jumpRows(sess, blob, q)

	var task *fanout.Task
	if r.URL.Query().Get("again") == "" {
		task = keptSearch(sess, q)
	} else {
		dropAllWholeReads(sess, blob) // what the servers hold now (S-4.2)
	}
	if task == nil {
		sources := s.searchSources(sess, blob)
		if len(sources) == 0 {
			// Nothing ticked (s-find-7): the words of what to do, no bar.
			page.Subtitle, page.Empty = text(ticked), searchNoTicks
			s.writePage(w, r, http.StatusOK, page)
			return
		}
		stopSearches(sess)
		id, err := user.NewTaskID()
		if err != nil {
			http.Error(w, "could not start the search", http.StatusInternalServerError)
			return
		}
		task, err = fanout.Start(id, fanout.Query{Text: q}, sources, s.searchOptions(sess))
		if err != nil {
			page.Notices = append(page.Notices, view.Notice{
				Role:  view.NoticeAlert,
				Title: "Too many searches",
				Body:  text(tooManySearches),
			})
			page.Subtitle = "not searched" // s-find-8
			s.writePage(w, r, http.StatusOK, page)
			return
		}
		sess.KeepTask(task)
	}
	snap := task.Snapshot()
	s.fillResults(&page, sess, blob, snap, r)
	page.Rail = s.searchRail(sess, blob, &snap)
	page.Top.Refresh = s.searchRefresh(s.timeFor(sess), q, snap)
	s.writePage(w, r, http.StatusOK, page)
}

// railRows are the collections a rail ticks: its rows.
func railRows(rail view.Rail) int {
	n := 0
	for _, sec := range rail.Sections {
		n += len(sec.Rows)
	}
	return n
}

// searchRefresh is the door to the search again in the top (note 114 p. 12,
// s-find-1, -4): when the pass ended, «2 min ago», a press searching every
// collection again, as a list's asks its servers again; off while it runs.
// The bar has no «Search again» of its own.
func (s *Server) searchRefresh(tf timeFmt, q string, snap fanout.Snapshot) view.Refresh {
	refresh := view.Action{ID: "poll.again", Label: "Refresh", Icon: "i-refresh", Href: s.route(searchHref(q) + "&again=1"), Method: "GET", Enabled: !snap.Running}
	if snap.Running {
		refresh.Reason = "The search is still running."
		return view.Refresh{Action: refresh, Running: true}
	}
	return view.Refresh{Action: refresh, Answered: tf.formatWhen(snap.Finished, true, s.now())}
}

// getSearchSuggest is the search line's suggestions (Typecase's note 118,
// its task 227; s-find-2, -3): asked by the live layer as the line gets the
// focus and as something is typed, never by a page. Nothing typed — the
// recent searches; something — what the session holds that has it (Jump
// to, at most eight), the timeline of every person among them, and the
// recent searches that have it, the typed part bold. No server is asked.
func (s *Server) getSearchSuggest(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	// Enter goes to the result; with nothing typed, to the page of the
	// search without a query (s-find-6).
	out := view.SearchSuggest{Query: text(q), All: s.route("/app/search"), History: []view.SearchHistoryRow{}, Jump: []view.JumpRow{}, Whole: []view.TimelineHint{}}
	tf, now := s.timeFor(sess), s.now()
	for _, e := range sess.History() {
		if q != "" && !strings.Contains(strings.ToLower(e.Query), strings.ToLower(q)) {
			continue
		}
		out.History = append(out.History, view.SearchHistoryRow{
			Query:   text(e.Query),
			Marked:  markedTitle(e.Query, q),
			Outcome: text(historyOutcome(e)),
			When:    tf.historyWhen(e.At, now),
			Href:    s.route(searchHref(e.Query)),
		})
	}
	if q != "" {
		out.All = s.route(searchHref(q))
		if jump, whole := s.jumpRows(sess, s.catalogOf(r.Context(), sess), q); len(jump) > 0 {
			out.Jump, out.Whole = jump, whole
		}
	}
	s.writePage(w, r, http.StatusOK, out)
}

// keptSearch is the newest task of this session with the same query: the
// result opens from memory and no server is asked (S-15.3).
func keptSearch(sess *session.Session, q string) *fanout.Task {
	for _, t := range sess.Tasks() {
		if ft, ok := t.(*fanout.Task); ok && ft.Query().Text == q {
			return ft
		}
	}
	return nil
}

// stopSearches cancels the searches still running: a new query stops the one
// before it (S-15.1). What they found stays, marked.
func stopSearches(sess *session.Session) {
	for _, t := range sess.Tasks() {
		if ft, ok := t.(*fanout.Task); ok && ft.Running() && ft.Query().Text != "" {
			ft.Cancel()
		}
	}
}

func (s *Server) searchOptions(sess *session.Session) fanout.Options {
	return fanout.Options{
		Parallelism:   conf.FanoutParallelism,
		SourceTimeout: s.cfg.ProgressSourceTimeout,
		TotalTimeout:  s.cfg.ProgressTotalTimeout,
		Key:           searchKey(s.tz(), s.catalogOf(nil, sess)),
		Acquire:       sess.AcquireFanout,
		Release:       sess.ReleaseFanout,
		Finished:      func(snap fanout.Snapshot) { sess.AddHistory(historyEntry(snap)) },
		Now:           s.now,
	}
}

func historyEntry(snap fanout.Snapshot) session.HistoryEntry {
	e := session.HistoryEntry{Query: snap.Query.Text, Hits: len(snap.Items), At: snap.Finished}
	for _, st := range snap.Sources {
		if st.State == view.SourceDone || st.State == view.SourceEmpty {
			e.None = e.Hits == 0
			break
		}
	}
	return e
}

func historyOutcome(e session.HistoryEntry) string {
	switch {
	case e.Hits > 0:
		return fmt.Sprintf("%d found", e.Hits)
	case e.None:
		return "nothing found"
	default:
		return "no source answered"
	}
}

func searchHref(q string) string {
	return "/app/search?q=" + url.QueryEscape(q)
}

// albumKind is the segment of albums in the search (s-find-1): albums are
// tasks with Carrel's own field, and their rows stand in a group of their
// own, after the files.
const albumKind = "album"

// fillResults is the page over a snapshot. The segment and the filter cut
// what has already arrived; neither asks a server again (S-15.2).
func (s *Server) fillResults(page *view.SearchPage, sess *session.Session, blob sealed.Blob, snap fanout.Snapshot, r *http.Request) {
	tf := s.timeFor(sess)
	q := snap.Query.Text
	kind := view.Kind(r.URL.Query().Get("kind"))
	filter := strings.TrimSpace(r.URL.Query().Get("filter"))
	needle := strings.ToLower(filter)
	for _, it := range snap.Items {
		albumRow := it.Kind == view.KindTask && isAlbum(it.Object)
		switch {
		case it.Letter != nil:
			// Letters are a segment of their own: «Mail» (M-6).
			if kind != "" && kind != mailSegment {
				continue
			}
		case kind == view.Kind(albumKind):
			if !albumRow {
				continue
			}
		case kind != "" && (it.Kind != kind || albumRow):
			// Albums have a segment of their own (s-find-1): the task
			// segment names the tasks alone.
			continue
		}
		row := s.findRow(tf, blob, it)
		row.Marked = markedTitle(string(row.Title), q)
		if needle != "" && !strings.Contains(strings.ToLower(string(row.Title)+"\n"+string(row.Detail)), needle) {
			continue
		}
		page.Results = append(page.Results, row)
	}
	total := len(snap.Items)
	page.Bar = view.ListBar{Filter: text(filter), Loaded: len(page.Results), Total: &total}
	// Whether a mailbox was asked at all, and how many rows of each kind the
	// results hold: the frame with mail counts its kinds and draws only those
	// that found something (s-mailbox-14); without mail, s-find-1 draws them
	// all, counted nowhere.
	mailAsked := false
	for _, st := range snap.Sources {
		if _, _, isMail := mailFolderSourceOf(blob, st.ID); isMail {
			mailAsked = true
		}
	}
	counts := map[view.Kind]int{}
	for _, it := range snap.Items {
		if it.Letter != nil {
			counts[view.Kind(mailSegment)]++
			continue
		}
		if it.Kind == view.KindTask && isAlbum(it.Object) {
			counts[view.Kind(albumKind)]++
			continue
		}
		counts[it.Kind]++
	}
	segment := func(k view.Kind, label string, n int) view.Action {
		href := searchHref(q)
		if k != "" {
			href += "&kind=" + url.QueryEscape(string(k))
		}
		if filter != "" {
			href += "&filter=" + url.QueryEscape(filter)
		}
		// s-find-1 writes the kinds without counts; where mail is asked the
		// frame counts them all, the chosen one too (s-mailbox-14), and the
		// count is the rows of that kind in the results. The one shown now is
		// on and stays a choice (C-6.2).
		a := view.Action{ID: "search.kind", Label: text(label), Href: s.route(href), Method: "GET", Enabled: true, On: k == kind}
		if mailAsked {
			a.Tally = text(fmt.Sprint(n))
		}
		return a
	}
	kinds := []struct {
		kind  view.Kind
		label string
	}{
		{view.KindContact, "Contacts"}, {view.KindEvent, "Events"},
		{view.KindTask, "Tasks"}, {view.KindNote, "Notes"},
		{view.KindFile, "Files"}, {view.Kind(albumKind), "Albums"}, {view.Kind(mailSegment), "Mail"},
	}
	page.Bar.Segments = []view.Action{segment("", "All", len(snap.Items))}
	for _, k := range kinds {
		if k.kind == view.Kind(albumKind) && counts[k.kind] == 0 {
			continue // nothing album was found: no segment of albums (s-find-1)
		}
		if k.kind == view.Kind(mailSegment) && !mailAsked {
			continue // no mailbox was asked: no segment of letters (s-find-1)
		}
		if mailAsked && counts[k.kind] == 0 {
			continue // the frame with mail lists only the kinds that found something
		}
		page.Bar.Segments = append(page.Bar.Segments, segment(k.kind, k.label, counts[k.kind]))
	}
	page.Poll = s.pollBar(tf, blob, snap, searchOwner(q))
	page.Subtitle, page.Empty = searchSubtitle(snap, mailAsked)
	if note := mailSearchNote(blob, snap, q); note != nil {
		// The mail servers were asked: what they searched is the line
		// (s-mailbox-14) — it is the one that names a server looking less
		// than asked.
		page.Note = note
	} else {
		for _, st := range snap.Sources {
			account, path, _ := strings.Cut(st.ID, ":")
			answered := st.State == view.SourceDone || st.State == view.SourceEmpty
			if col, ok := blob.Collection(account, path); ok && col.Has(view.KindFile) && answered && !snap.Running {
				// The line for the person (note 114, s-find-1, -5): only the
				// name is searched — why is the server's business. It stands
				// under a pass that ended with a storage answering; not while
				// one runs (s-find-4), nor when none was searched (s-find-9).
				page.Note = line(searchFilesNote)
				break
			}
		}
	}
}

// markedTitle is a title in pieces, the first piece that matches the query
// strong, whatever the case of either (s-find-1, Пк13); nil — the title does
// not hold it (found by another field).
func markedTitle(title, q string) view.Runs {
	rs, needle := []rune(title), []rune(strings.ToLower(strings.TrimSpace(q)))
	if len(needle) == 0 || len(needle) > len(rs) {
		return nil
	}
	low := []rune(strings.ToLower(title))
	if len(low) != len(rs) {
		return nil // a letter whose lower case is longer: no piece is cut wrong
	}
	for i := 0; i+len(needle) <= len(low); i++ {
		if string(low[i:i+len(needle)]) != string(needle) {
			continue
		}
		var out view.Runs
		if i > 0 {
			out = append(out, plainRun(string(rs[:i])))
		}
		out = append(out, strongRun(string(rs[i:i+len(needle)])))
		if j := i + len(needle); j < len(rs) {
			out = append(out, plainRun(string(rs[j:])))
		}
		return out
	}
	return nil
}

// findRow is one result in the look of its kind, with its origin (C-10).
func (s *Server) findRow(tf timeFmt, blob sealed.Blob, it fanout.Item) view.FindRow {
	if it.Letter != nil {
		return s.letterRow(tf, blob, it.Letter)
	}
	st, colour := sourceOrigin(blob, it.AccountID, it.Col)
	row := view.FindRow{Kind: it.Kind, Colour: colour, Stamp: st}
	o := it.Object
	switch it.Kind {
	case view.KindFile:
		// A file's row (s-find-1, Пк12): its icon by type, its size, when it
		// changed in numbers, and whether it can be written.
		row.Title = text(it.FileName)
		row.Icon, row.Size = fileIcon(file.Entry{Name: it.FileName}), formatSize(it.FileSize)
		if !it.FileModified.IsZero() {
			row.Changed = text(string(tf.numStamp(it.FileModified)))
		}
		row.Access = "rw"
		if col, ok := blob.Collection(it.AccountID, it.Col); ok && col.ReadOnly {
			row.Access = "ro"
		}
		row.Href = s.route(foundFileHref(it))
		return row
	case view.KindContact:
		// A contact's row (s-find-1, Пк12): the face, the phone, the address,
		// the organisation.
		name := contactName(o)
		row.Title = text(name)
		avatar := avatarFor(card.UID(o), name)
		row.Avatar = &avatar
		row.Subtitle = text(firstValue(o, "TEL"))
		row.Detail = text(firstValue(o, "EMAIL"))
		row.Caption = text(structured(firstValue(o, "ORG")))
	case view.KindEvent:
		// The result runs through every day (note 114 p. 1): the day
		// first, the time beside the place — «15:00 · Zoom», «all day ·
		// ‹place›».
		row.Title = text(titleOr(cal.Text(o, "SUMMARY"), "Untitled event"))
		var parts []string
		if tm, err := cal.TimingOf(o, tf.tz); err == nil && !tm.Start.IsZero() {
			row.When = text(tf.shortDay(tm.Start))
			if tm.AllDay {
				parts = append(parts, "all day")
			} else {
				parts = append(parts, tf.clock(tm.Start))
			}
		}
		if place := cal.Text(o, "LOCATION"); place != "" {
			parts = append(parts, place)
		}
		row.Detail = text(strings.Join(parts, " · "))
	case view.KindTask:
		// Its tick a sign, not a button (note 114 p. 2): a task is ticked
		// in its list or on its card.
		row.Title = text(titleOr(cal.Text(o, "SUMMARY"), "Untitled task"))
		if isAlbum(o) {
			// An album is no task of the lists: its row is the album's
			// (s-find-1; Typecase's notes 296 and 297) — the word «album»
			// in its kind and no badge after the name —, how many
			// materials it holds and the day it changed, and no tick.
			row.Album = true
			row.Detail = text(plural(len(albumOf(o).Links), "material"))
			if at := changedAt(o, tf.tz); !at.IsZero() {
				row.When = text(tf.shortDay(at))
			}
			break
		}
		row.Done = taskDone(o)
		if p := percentOf(o); p != nil && *p > 0 {
			row.Progress = text(strconv.Itoa(*p) + "%")
		}
		if due, err := cal.DueOf(o, tf.tz); err == nil && !due.Start.IsZero() {
			row.When = text(tf.shortDue(due))
		}
	case view.KindNote:
		body := cal.Description(o)
		title := noteTitle(cal.Text(o, "SUMMARY"), body)
		row.Title, row.Detail = text(title), text(noteExcerpt(body, title))
		if at := noteTime(o, tf.tz); !at.IsZero() {
			row.When = text(tf.shortDay(at))
		}
	}
	row.Href = s.route("/app/" + segmentOf(it.Kind) + "/" + it.AccountID + "/" + url.PathEscape(it.Col) + "/" + url.PathEscape(it.UID))
	return row
}

// foundFileHref is the folder route of a found file: its folder with the file
// selected (S-17).
func foundFileHref(it fanout.Item) string {
	rel := strings.TrimPrefix(it.Path, strings.TrimSuffix(it.Col, "/")+"/")
	return fileHref(it.AccountID, it.Col, "", strings.Split(rel, "/"), false)
}

// searchKey orders the result by kind — contacts, events, tasks, notes, files
// — and inside a kind by its natural key: name, time, newest note first,
// file name (S-14.1); one record in several collections by the catalog's
// order of its connections, then its path — an account's ID is random, and
// ordering by it is not an order (Анна in three books, s-find-1).
func searchKey(tz *time.Location, blob sealed.Blob) func(fanout.Item) string {
	rank := map[string]int{}
	for i, c := range blob.Connections {
		rank[c.ID] = i
	}
	for i, f := range blob.Subscriptions {
		rank[f.ID] = len(blob.Connections) + i
	}
	return func(it fanout.Item) string {
		var key string
		if l := it.Letter; l != nil {
			// Letters stand after the records and files (s-mailbox-14), newest
			// first within the mailbox whose folder answered.
			return "5" + newestFirst(l.Date) + "\x00" + fmt.Sprintf("%04d", rank[l.Account]) + "\x00" + l.Folder + "\x00" + fmt.Sprintf("%010d", l.UID)
		}
		switch it.Kind {
		case view.KindContact:
			key = "0" + strings.ToLower(contactName(it.Object))
		case view.KindEvent:
			tm, _ := cal.TimingOf(it.Object, tz)
			key = "1" + timeKey(tm.Start)
		case view.KindTask:
			due, _ := cal.DueOf(it.Object, tz)
			key = "2" + timeKey(due.Start)
		case view.KindNote:
			key = "3" + newestFirst(noteTime(it.Object, tz))
		default:
			key = "4" + strings.ToLower(it.FileName)
		}
		return key + "\x00" + fmt.Sprintf("%04d", rank[it.AccountID]) + "\x00" + it.Path
	}
}

func timeKey(t time.Time) string {
	if t.IsZero() {
		return "~"
	}
	return t.UTC().Format("20060102T150405")
}

func newestFirst(t time.Time) string {
	if t.IsZero() {
		return "~"
	}
	u := t.Unix()
	if u < 0 {
		u = 0
	}
	return fmt.Sprintf("%019d", math.MaxInt64-u)
}

// pollOwner is what a poll bar says around its sources, which differs between
// a search and a combined list (S-14): the page the task answers, where asking
// again goes, and how the bar names what it collects.
type pollOwner struct {
	page       string // where a Stop or a Retry from a plain form returns
	again      string
	againLabel view.Text
	what       string
	// polled makes the bar speak of a poll, as the frames over a list and a
	// timeline do: «Polled 5 of 6 sources - 14 events», running or not. A
	// search says something else: it is asked once and answers once.
	polled bool
	found  func(n int) string
	// seen is the number found says when it is not the number of records
	// the sources brought: the rows a list shows of them, a linked record
	// one (the owner's decision of 09.10.2026). nil — the records brought.
	seen *int
	// timed: while the poll runs, the right of the bar says how long it
	// has run — «0.8 s» (states-3, states-13).
	timed bool
	// missing is the line under the rows once the poll is over and a source
	// did not answer: what is shown and what is not (states-6, states-9),
	// for that many sources; nil — no line.
	missing func(sources int) string
	// query is the query of the page the bar stands on — a list's filter,
	// window and switches —, carried by the addresses of the stream and the
	// poll: the rail the end of the poll brings is that page's (C-7.3).
	query url.Values
}

// pageQuery is a page's query as the addresses of its poll carry it: what
// chooses what the page shows, not the task, a run asked again, the panel
// or the print.
func pageQuery(q url.Values) url.Values {
	out := url.Values{}
	for k, v := range q {
		switch k {
		case "task", "again", "open", "foreign", render.PrintParam, "card":
		default:
			out[k] = v
		}
	}
	return out
}

func searchOwner(q string) pollOwner {
	return pollOwner{
		page:       searchHref(q),
		again:      searchHref(q) + "&again=1",
		againLabel: "Search again",
		what:       "search",
		found:      func(n int) string { return plural(n, "record") },
	}
}

// count is the number a bar's found says: seen, or the records brought.
func (o pollOwner) count(snap fanout.Snapshot) int {
	if o.seen != nil {
		return *o.seen
	}
	return len(snap.Items)
}

// pollBar is the fanout on the screen (C-8.1): every source with its state
// and count, a short reason and a retry of that source alone where it did not
// answer, and a summary that says whether the poll is over.
func (s *Server) pollBar(tf timeFmt, blob sealed.Blob, snap fanout.Snapshot, owner pollOwner) view.PollBar {
	now := s.now()
	bar := view.PollBar{TaskID: snap.ID, Running: snap.Running, Pass: !owner.polled}
	base := "/app/search/progress/" + snap.ID
	// Where to follow it (C-7.4): the stream, unless the instance polls
	// instead, the poll and its interval — with the page's query.
	query := ""
	if len(owner.query) > 0 {
		query = "?" + owner.query.Encode()
	}
	if s.cfg.ProgressMode != "poll" {
		bar.Stream = s.route(base + query)
	}
	bar.Poll, bar.Every = s.route(base+"/poll"+query), s.cfg.ProgressPollMillis
	var answered, refused, timedOut, unreachable, stopped, cached int
	for _, st := range snap.Sources {
		if st.FromCache {
			cached++
		}
		var origin view.Stamp
		var colour view.Colour
		var path, answerAt string
		isMailSource := false
		if m, folder, isMail := mailFolderSourceOf(blob, st.ID); isMail {
			// A folder of a mailbox names itself «home · Inbox», with the
			// mailbox's mark (s-mailbox-14); what was asked is the mailbox's
			// server, and the refusal names it: «IMAP mail.office.example → no
			// answer in 8 s».
			path = m.Name() + " · " + folderLabel(m, folder)
			origin, colour = view.Stamp(path), view.Colour(m.Colour)
			answerAt, isMailSource = "IMAP "+m.IMAP.Host, true
		} else {
			account, colPath, _ := strings.Cut(st.ID, ":")
			path = colPath
			origin, colour = sourceOrigin(blob, account, colPath)
			answerAt = path
		}
		sp := view.SourceProgress{
			Stamp:     origin,
			Colour:    colour,
			State:     st.State,
			FromCache: st.FromCache,
			Message:   text(sentence(st.Note)),
		}
		switch st.State {
		case view.SourceDone, view.SourceEmpty:
			answered++
			n := st.Count
			sp.Count = &n
		case view.SourceError:
			refused++
			sp.Message = text(refusalReason(st.Err))
		case view.SourceTimeout:
			timedOut++
			sp.Message = "No answer in time."
		case view.SourceUnavailable:
			unreachable++
			sp.Message = "The server could not be reached."
		case view.SourceCancelled:
			stopped++
			sp.Message = "Stopped before it answered."
		}
		switch st.State {
		case view.SourceError, view.SourceTimeout, view.SourceUnavailable, view.SourceCancelled:
			sp.Retry = &view.Action{
				ID: "source.retry", Label: "Retry", Method: "POST", Enabled: true,
				Href: s.route(base + "/retry?source=" + url.QueryEscape(st.ID)),
			}
		}
		sp.Answer = text(refusalAnswer(st.State, st.Err, answerAt))
		if st.State == view.SourceTimeout && (owner.what == "search" || owner.what == "timeline") {
			// How long it was given, and that the search did not wait
			// (s-find-1, Пк8; a mailbox's folder — s-mailbox-14 and -21: «IMAP
			// mail.office.example → no answer in 8 s», the rest of the sentence
			// is the rail's hint).
			if isMailSource {
				sp.Answer = text(fmt.Sprintf("%s → no answer in %s", answerAt, strconv.Itoa(int(s.cfg.ProgressSourceTimeout.Seconds()))+" s"))
			} else if owner.what == "search" {
				sp.Answer = text(fmt.Sprintf("%s → no answer in %s; the search went on without it.", answerAt, strconv.Itoa(int(s.cfg.ProgressSourceTimeout.Seconds()))+" s"))
			}
		}
		bar.Sources = append(bar.Sources, sp)
	}
	failed := refused + timedOut + unreachable
	total := len(snap.Sources)
	if total > 0 {
		bar.Percent = (answered + refused + timedOut + unreachable + stopped) * 100 / total
	}
	// One template for every run line (Typecase's note 208, Р-84; the
	// owner's decisions of 17 and 18.11.2026): the verb — «Polling»,
	// «Searching» while it runs, «Polled», «Searched» once it is over —, how
	// many of those asked answered, the records counted and named as the
	// rows are (s-find-5: «0 records»), «5 stopped» after them; on a narrow
	// bar (Short) the same without the verb and «answered». What did not
	// answer is never counted in words: the red «N failed» opens the menu
	// of refusals (the owner's decision of 02.10.2026, states-16), while the
	// run goes on too (states-13).
	verb := "Searched"
	switch {
	case owner.polled && snap.Running:
		verb = "Polling"
	case owner.polled:
		verb = "Polled"
	case snap.Running:
		verb = "Searching"
	}
	said := []string{fmt.Sprintf("%d of %d", answered, total)}
	if !(owner.polled && snap.Running && answered+failed+stopped == 0) {
		// A poll nobody has answered yet has nothing to count (states-3).
		said = append(said, owner.found(owner.count(snap)))
	}
	said = append(said, pollTroubles(0, 0, 0, stopped)...)
	bar.Summary = line(verb + " · " + said[0] + " answered" + strings.TrimPrefix(strings.Join(said, " · "), said[0]))
	bar.Short = text(strings.Join(said, " · "))
	if failed > 0 {
		bar.Failed = text(fmt.Sprintf("%d failed", failed))
	}
	if failed > 1 {
		bar.RetryAll = &view.Action{ID: "poll.retry", Label: "Retry all", Method: "POST", Enabled: true, Href: s.route(base + "/retry")}
	}
	switch {
	case snap.Running:
		// The right while it runs: how long it has run (states-3, -13); a
		// search puts Stop there instead (s-find-4).
		if owner.timed && !snap.Started.IsZero() {
			bar.Aside = text(runningFor(now.Sub(snap.Started)))
		}
	case owner.polled:
		bar.AnsweredAt = tf.formatWhen(snap.Finished, false, now)
		// The right once it is over (s-agenda-1): how long ago the answer
		// was gathered, and that it came from what the session held.
		bar.Aside = view.Text(tf.formatWhen(snap.Finished, true, now))
		if cached > 0 {
			bar.Aside = "from cache · " + bar.Aside
		}
		if down := refused + timedOut + unreachable + stopped; down > 0 && owner.missing != nil {
			bar.Note = text(owner.missing(down))
		}
	default:
		// A search over: when it answered — today the clock alone (Пк10) —,
		// and on the right how long ago, «just now» (s-find-5).
		bar.AnsweredAt = tf.formatWhen(snap.Finished, false, now)
		if tf.dayKey(snap.Finished) == tf.dayKey(now) {
			bar.AnsweredAt = view.When(tf.clock(snap.Finished))
		}
		bar.Aside = view.Text(tf.formatWhen(snap.Finished, true, now))
	}
	stop := view.Action{ID: "poll.stop", Label: "Stop", Href: s.route(base + "/cancel"), Method: "POST", Enabled: snap.Running}
	again := view.Action{ID: "poll.again", Label: owner.againLabel, Href: s.route(owner.again), Method: "GET", Enabled: !snap.Running}
	if snap.Running {
		again.Reason = text("The " + owner.what + " is still running.")
	} else {
		stop.Reason = text("The " + owner.what + " has finished.")
	}
	bar.Actions = []view.Action{stop, again}
	return bar
}

// runningFor is how long a poll has run, as the right of its bar says it:
// «0.8 s», «12.0 s»; past a minute in minutes and seconds, «1 min 20 s».
func runningFor(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
}

// pollTroubles names what went wrong, each kind of trouble once and only
// when there is any: «1 unavailable».
// searchSubtitle is what a search found, under its title, and the words
// of a result with nothing to show (note 114, the owner's decision of
// 23.10.2026): of the sources the bar and the rail speak. «7 records»,
// «5 records so far» while it runs; «nothing found» when the sources
// answered and found nothing; «nothing searched» when none answered. With
// mail among the sources letters count as finds of their own, and the
// subtitle says «7 found» (s-mailbox-14, note 114 p. 13).
func searchSubtitle(snap fanout.Snapshot, mailAsked bool) (subtitle, empty view.Text) {
	found := plural(len(snap.Items), "record")
	if mailAsked {
		found = fmt.Sprintf("%d found", len(snap.Items))
	}
	if snap.Running {
		return text(found + " so far"), ""
	}
	if len(snap.Items) > 0 {
		return text(found), ""
	}
	for _, st := range snap.Sources {
		if st.State == view.SourceDone || st.State == view.SourceEmpty {
			return "nothing found", text(fmt.Sprintf("Nothing found for «%s» in %s.", snap.Query.Text, plural(len(snap.Sources), "collection")))
		}
	}
	return "nothing searched", searchNoAnswer
}

func pollTroubles(refused, unreachable, timedOut, stopped int) []string {
	var out []string
	for _, c := range []struct {
		n    int
		what string
	}{{refused, "refused"}, {unreachable, "unavailable"}, {timedOut, "timed out"}, {stopped, "stopped"}} {
		if c.n > 0 {
			out = append(out, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	return out
}

// refusalAnswer is what a source that did not answer was asked and what it
// answered, in full, as the menu of refusals writes it (states-16): the
// request and the status — «REPORT /dav/calendars/duty/ → 503 Service
// Unavailable» —, a refused password with what to do about it; no answer —
// the collection asked and that nothing came. A source that answered, or
// was stopped by hand, has none.
func refusalAnswer(state view.SourceState, err error, path string) string {
	var se *dav.StatusError
	switch {
	case state == view.SourceError && errors.As(err, &se):
		what := path
		if se.Method != "" {
			what = se.Method + " " + se.Path
		}
		answer := fmt.Sprintf("%s → %d %s", what, se.Code, http.StatusText(se.Code))
		if se.Code == http.StatusUnauthorized {
			answer += ": the saved password was refused. Open Connections to update it."
		}
		return answer
	case state == view.SourceError:
		return path + " → " + refusalReason(err)
	case state == view.SourceTimeout:
		return path + " → no answer in time"
	case state == view.SourceUnavailable:
		if err != nil {
			return path + " → the server could not be reached: " + err.Error()
		}
		return path + " → the server could not be reached"
	}
	return ""
}

func refusalReason(err error) string {
	var se *dav.StatusError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &se):
		return fmt.Sprintf("The server answered %d %s.", se.Code, http.StatusText(se.Code))
	case errors.Is(err, card.ErrNoReporter), errors.Is(err, cal.ErrNoReporter):
		return "This connection cannot search: it offers no REPORT."
	}
	return sentence(err.Error())
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// jumpRows are the hints of the search box (S-15.3): collection names and
// records of lists this session has already loaded. No server is asked;
// nothing matching means no block. Each with its collection's mark and
// what was typed in bold, an event with its day; by kind in the order of
// the result, at most eight — the rest through «Show all results» (note
// 114 pp. 5–7). Every contact among them gives its «Timeline · name».
func (s *Server) jumpRows(sess *session.Session, blob sealed.Blob, q string) ([]view.JumpRow, []view.TimelineHint) {
	needle := strings.ToLower(q)
	tf := s.timeFor(sess)
	var out []view.JumpRow
	for _, col := range blob.Collections {
		conn, ok := blob.Connection(col.AccountID)
		if col.Gone || !ok || len(col.Kinds) == 0 {
			continue
		}
		host, label := connLabel(conn), collectionLabel(col)
		_, colour := sourceOrigin(blob, col.AccountID, col.Path)
		if strings.Contains(strings.ToLower(label), needle) {
			out = append(out, view.JumpRow{Href: s.route(collectionHref(col)), Kind: col.Kinds[0], Title: text(label),
				Marked: markedTitle(label, q), Stamp: stamp(host, label), Colour: colour})
		}
		// The collection's name stands before its records, so this is
		// a walk of collections and not eachIndexed.
		for _, e := range indexedIn(sess, col) {
			if !strings.Contains(strings.ToLower(e.Title), needle) {
				continue
			}
			row := view.JumpRow{
				Href:   s.route("/app/" + segmentOf(e.Kind) + "/" + conn.ID + "/" + url.PathEscape(col.Path) + "/" + url.PathEscape(e.UID)),
				Kind:   e.Kind,
				Title:  text(e.Title),
				Marked: markedTitle(e.Title, q),
				Stamp:  stamp(host, label),
				Colour: colour,
			}
			if e.Kind == view.KindEvent && e.At != 0 {
				row.Day = text(tf.shortDay(time.Unix(e.At, 0)))
			}
			out = append(out, row)
		}
	}
	// And what the session's searches found (note 118: «Jump to» from what
	// the session holds) — a file too, which no list keeps an index of.
	seen := map[string]bool{}
	for _, r := range out {
		seen[r.Href] = true
	}
	for _, task := range sess.Tasks() {
		ft, ok := task.(*fanout.Task)
		if !ok || ft.Query().Text == "" {
			continue
		}
		for _, it := range ft.Snapshot().Items {
			found := s.findRow(tf, blob, it)
			if seen[found.Href] || !strings.Contains(strings.ToLower(string(found.Title)), needle) {
				continue
			}
			seen[found.Href] = true
			row := view.JumpRow{Href: found.Href, Kind: found.Kind, Title: found.Title, Marked: markedTitle(string(found.Title), q),
				Stamp: found.Stamp, Colour: found.Colour}
			if found.Kind == view.KindEvent {
				row.Day = found.When
			}
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return kindRank(out[i].Kind) < kindRank(out[j].Kind) })
	if len(out) > jumpRowsMost {
		out = out[:jumpRowsMost]
	}
	var whole []view.TimelineHint
	for _, row := range out {
		if row.Kind == view.KindContact && strings.HasPrefix(row.Href, s.route("/app/contacts/")) {
			whole = append(whole, view.TimelineHint{Href: row.Href + "/timeline", Name: row.Title, Marked: row.Marked})
		}
	}
	return out, whole
}

func collectionHref(col sealed.Collection) string {
	seg := url.PathEscape(col.Path)
	if col.Has(view.KindFile) {
		return "/app/files/" + col.AccountID + "/" + seg + "/"
	}
	return "/app/" + segmentOf(col.Kinds[0]) + "/" + col.AccountID + "/" + seg
}

// collectionSource is one ticked collection in a fanout, asked for the kinds
// it is ticked for with the providers of its connection. Records a REPORT
// returned unreadable are left out of a search; the collection's own list
// names them.
type collectionSource struct {
	id         string
	conn       sealed.Connection
	col        sealed.Collection
	kinds      []view.Kind
	card       *card.Provider
	cal        *cal.Provider
	files      *file.Provider
	maxEntries int
	broken     error       // the connection could not be opened at all
	feed       *feedReader // a subscription: read whole and sifted here (S-25.2)
	root       string      // where a file collection starts on its server
	// sess, t and ttl are what a whole read needs to be kept (S-4.2,
	// wholeread.go): the session whose cache keeps it, the transport that
	// asks the collection's change tag, and the soft limit for a server with
	// none with the clock it is measured by. A nil sess reads straight through.
	sess *session.Session
	t    dav.Transport
	ttl  time.Duration
	now  func() time.Time
}

// searchRail is the rail of the search: every collection it asks, of every
// kind, in one list (s-find-1). A search that found nothing must say what
// it searched — an unticked collection is not asked, and a person looking
// for a record that is in one has to see why it was not found.
//
// snap is the search on the screen, nil without a query. Each source then
// counts its finds — a feed too: here the number is what was found in it,
// not what it holds — and one that did not answer says why, with a Retry
// of it alone, as in every rail. The numbers are those of the page's render:
// the stream of the poll moves the poll bar only (C-7.3).
//
// The rubric is «Sources a / b»: a sources asked of b ticked. A ticked
// collection that is gone is not asked (S-6.1) and stays in the list,
// marked gone. That one did not answer is the poll bar's to say, and
// s-find-1 draws «14 / 14» beside a source with no reply.
func (s *Server) searchRail(sess *session.Session, blob sealed.Blob, snap *fanout.Snapshot) view.Rail {
	rail := view.Rail{Nav: s.navRows(sess, blob, "search"), About: s.aboutAction(), Davloom: s.davloomMark(sess)}
	found := map[string]int{}
	if snap != nil {
		for _, st := range snap.Sources {
			if st.State == view.SourceDone || st.State == view.SourceEmpty {
				found[st.ID] = st.Count
			}
		}
	}
	troubles := s.troublesOf(snap)
	seen := map[string]bool{}
	sec := view.RailSection{State: view.CollectionOK}
	askedCount := 0
	// By kind, as s-find-1 lists them (Пк4): books, calendars, lists of
	// tasks, notebooks, storages; within a kind as the section's rail
	// orders them — by connection, then as the catalog holds them.
	at := map[string]int{}
	for _, conn := range blob.Connections {
		for _, col := range blob.CollectionsOf(conn.ID) {
			at[conn.ID+":"+col.Path] = len(at)
		}
	}
	// A subscription's collection is not in the catalog's lists: it comes
	// last, as its section does in the rail.
	place := func(p sealed.Selection) int {
		if v, ok := at[p.AccountID+":"+p.Path]; ok {
			return v
		}
		return len(at)
	}
	picks := slices.Clone(blob.Selected)
	slices.SortStableFunc(picks, func(a, b sealed.Selection) int {
		if d := kindRank(a.Kind) - kindRank(b.Kind); d != 0 {
			return d
		}
		return place(a) - place(b)
	})
	// The rail of search has no rubric of connections: a storage's collection
	// is said with its connection, «sftpgo · vps · Files», never «Files» alone
	// — the frame names it so even where the storage is the only one
	// (s-find-1, s-mailbox-14; Typecase's note 244).
	for _, pick := range picks {
		id := pick.AccountID + ":" + pick.Path
		col, ok := blob.Collection(pick.AccountID, pick.Path)
		conn, isConn := blob.Connection(pick.AccountID)
		if !ok || !isConn || !col.Has(pick.Kind) || seen[id] {
			continue // what tickedCollections would not ask either
		}
		seen[id] = true
		label := collectionLabel(col)
		if col.Has(view.KindFile) {
			label = connLabel(conn) + " · " + label
		}
		// A feed is said as one (s-find-1: «Праздники РФ», is-ext; Пк3).
		row := view.SourceRow{
			Label: text(label), Colour: catalogColour(col),
			Tick: view.TickOn, ReadOnly: col.ReadOnly, State: view.CollectionOK, Feed: col.Feed,
		}
		if col.Gone {
			row.State = view.CollectionGone
			sec.Rows = append(sec.Rows, row)
			continue
		}
		askedCount++
		if n, ok := found[id]; ok {
			row.Count = &n
		}
		if t, ok := troubles[id]; ok {
			row.State = view.CollectionUnavailable
			row.Detail = text(t.detail)
		}
		sec.Rows = append(sec.Rows, row)
	}
	// The folders of the mailboxes the search asks (M-6; s-mailbox-14): the
	// mailbox's label and the folder, the mailbox's mark, the state of the
	// source as any other. A folder of a role the mailbox has none of — an
	// office without a Sent — stands switched off with a dash, as the frame
	// draws it: there is no source to ask, and its absence says why a letter
	// written from there is not found. Off on the instance there are none:
	// a mailbox's row is one of the search's sources, and the search asks
	// none of them (M-2).
	for _, m := range s.mailboxesOf(sess, blob) {
		asked := map[string]bool{}
		for _, folder := range mailFolders(m) {
			asked[folder] = true
			id := mailFolderSourceID(m, folder)
			row := view.SourceRow{Label: text(m.Name() + " · " + folderLabel(m, folder)),
				Colour: view.Colour(m.Colour), Tick: view.TickOn, State: view.CollectionOK}
			askedCount++
			if n, ok := found[id]; ok {
				row.Count = &n
			}
			if t, ok := troubles[id]; ok {
				row.State = view.CollectionUnavailable
				row.Detail = text(t.detail)
				if snap != nil {
					for _, st := range snap.Sources {
						if st.ID == id && st.State == view.SourceTimeout {
							// A mailbox that did not answer in time says so in
							// the frame's words, with how long it was given
							// (s-mailbox-14).
							row.Detail = text(fmt.Sprintf("The mail server did not answer in %d s. Everything else is already in the list.",
								int(s.cfg.ProgressSourceTimeout.Seconds())))
						}
					}
				}
			}
			sec.Rows = append(sec.Rows, row)
		}
		for _, role := range []string{"sent", "archive"} {
			sp, _ := specialOf(role)
			if mailFolderOf(m, role) != "" || asked[role] {
				continue
			}
			sec.Rows = append(sec.Rows, view.SourceRow{
				Label: text(m.Name() + " · " + sp.label), Colour: view.Colour(m.Colour),
				Tick: view.TickOff, State: view.CollectionOK,
			})
		}
	}
	if len(sec.Rows) == 0 {
		return rail
	}
	// The count apart, monospaced (s-find-1; Пк2).
	sec.Account, sec.Tally = "Sources", text(fmt.Sprintf("%d / %d", askedCount, len(sec.Rows)))
	rail.Sections = []view.RailSection{sec}
	return rail
}

// kindRank is the place of a kind in a list of every kind (s-find-1).
func kindRank(k view.Kind) int {
	switch k {
	case view.KindContact:
		return 0
	case view.KindEvent:
		return 1
	case view.KindTask:
		return 2
	case view.KindNote:
		return 3
	}
	return 4
}

// sourceOrigin is the stamp and colour of a source's rows and of its line in
// the poll bar (C-10): the one place that turns a source's account and path
// into how it is shown, so a source of another kind is named here too.
func sourceOrigin(blob sealed.Blob, account, path string) (view.Stamp, view.Colour) {
	col, found := blob.Collection(account, path)
	if !found {
		col = sealed.Collection{AccountID: account, Path: path}
	}
	conn, _ := blob.Connection(account)
	return stamp(connLabel(conn), collectionLabel(col)), catalogColour(col)
}

// searchSources are the sources a search asks: the ticked collections today.
// A source of another kind (a mailbox's folder, carrel-mailbox.md M-6) joins
// here, beside them; code that needs a DAV collection asks tickedCollections
// and never asserts a source's type.
func (s *Server) searchSources(sess *session.Session, blob sealed.Blob) []fanout.Source {
	var out []fanout.Source
	for _, c := range s.tickedCollections(sess, blob) {
		out = append(out, c)
	}
	return append(out, s.mailSearchSources(sess, blob)...)
}

// tickedCollections opens one source per ticked collection, with the kinds it
// is ticked for.
func (s *Server) tickedCollections(sess *session.Session, blob sealed.Blob) []*collectionSource {
	var out []*collectionSource
	byID := map[string]*collectionSource{}
	for _, pick := range blob.Selected {
		conn, hasConn := blob.Connection(pick.AccountID)
		col, hasCol := blob.Collection(pick.AccountID, pick.Path)
		if !hasConn || !hasCol || col.Gone || !col.Has(pick.Kind) {
			continue
		}
		id := conn.ID + ":" + col.Path
		src := byID[id]
		if src == nil {
			src = s.openSource(sess, id, conn, col)
			byID[id] = src
			out = append(out, src)
		}
		if !slices.Contains(src.kinds, pick.Kind) {
			src.kinds = append(src.kinds, pick.Kind)
		}
	}
	return out
}

func (s *Server) openSource(sess *session.Session, id string, conn sealed.Connection, col sealed.Collection) *collectionSource {
	src := &collectionSource{id: id, conn: conn, col: col, maxEntries: s.cfg.FilesMaxEntries, sess: sess, ttl: s.cfg.CacheCollectionTTL, now: s.now}
	src.root = fileRoot(conn, col)
	if conn.Feed && !col.Has(view.KindFile) {
		src.feed = s.newFeedReader(sess, conn)
		return src
	}
	client, err := dav.NewClient(s.guard, conn.Server, conn.Login, conn.Password, conn.CertFingerprint)
	if err != nil {
		src.broken = err
		return src
	}
	src.t = client
	if src.card, err = card.New(client); err != nil {
		src.broken = err
	} else if src.cal, err = cal.New(client); err != nil {
		src.broken = err
	} else if src.files, err = file.New(client); err != nil {
		src.broken = err
	}
	if src.cal != nil {
		src.cal.ReadWhole = src.readWhole
		src.cal.SetClock(s.now)
	}
	if src.card != nil {
		src.card.ReadWhole = src.readBook
		src.card.SetClock(s.now)
	}
	return src
}

func (c *collectionSource) ID() string { return c.id }

// readBook is the whole read a card search checks an empty answer against
// (SV-51), kept like any other (S-4.2).
func (c *collectionSource) readBook(ctx context.Context, collection string) ([]*model.Object, error) {
	return cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, collection, "", c.ttl, c.now(), cardCodec,
		func() ([]*model.Object, bool, error) {
			got, err := c.card.Query(ctx, collection)
			return got, true, err
		})
}

// readWhole is the whole read a calendar search checks an empty answer
// against (SV-47), kept like any other (S-4.2): the next search of the
// unchanged calendar is sifted from it.
func (c *collectionSource) readWhole(ctx context.Context, collection, component string) ([]*model.Object, error) {
	return cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, collection, component, c.ttl, c.now(), calCodec,
		func() ([]*model.Object, bool, error) {
			got, unreadable, err := c.cal.Query(ctx, collection, component, nil, nil)
			if err == nil && component == "VEVENT" {
				putCount(c.sess, c.conn.ID, collection, component, len(got)+len(unreadable))
			}
			return got, len(unreadable) == 0, err
		})
}

// Asks is one far request per kind the collection holds: Run walks them
// one after another. A calendar of events, tasks and notes asks three
// times, an address book once, and the budget follows the work
// (fanout.Asks).
func (c *collectionSource) Asks() int {
	if len(c.kinds) < 1 {
		return 1
	}
	return len(c.kinds)
}

// Run asks the collection for each of its kinds. The kinds go side by
// side, each taking a slot of the fanout's ceiling around its own request
// (fanout.Slot): a calendar of events, tasks and notes used to cost three
// waits where an address book cost one, and the ceiling stood idle
// meanwhile. The server is asked no harder — the same number of requests
// may be in flight as before — and the person waits for the slowest kind
// rather than for all of them in a row.
func (c *collectionSource) Run(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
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
				return c.askKind(ctx, k, q)
			})
		}(i, k)
	}
	wg.Wait()

	var items []fanout.Item
	var note error
	for i := range c.kinds {
		items = append(items, found[i]...)
		if err := errs[i]; err != nil {
			// A note on one kind does not stop the others of the collection.
			if errors.Is(err, fanout.ErrIncomplete) {
				note = err
				continue
			}
			return nil, err
		}
	}
	return items, note
}

// askKind is one kind of the collection, under one slot of the ceiling.
// The slot is taken around the request and given back at once: a holder
// that waited for another slot while holding one would be a deadlock, and
// nothing here holds while waiting.
func (c *collectionSource) askKind(ctx context.Context, k view.Kind, q fanout.Query) ([]fanout.Item, error) {
	release, err := fanout.Slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	switch k {
	case view.KindContact:
		return c.contacts(ctx, q)
	case view.KindFile:
		return c.findFiles(ctx, q)
	default:
		return c.records(ctx, k, q)
	}
}

func (c *collectionSource) contacts(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
	var objs []*model.Object
	var err error
	switch {
	case c.feed != nil && q.Text == "":
		objs, err = c.feed.records(ctx, view.KindContact)
	case c.feed != nil:
		objs, err = c.feed.search(ctx, view.KindContact, q.Text)
	case q.Text == "":
		// A whole read: kept by the session and read again only when the
		// book changed (S-4.2, wholeread.go).
		objs, err = cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, c.col.Path, "", c.ttl, c.now(), cardCodec,
			func() ([]*model.Object, bool, error) {
				got, err := c.card.Query(ctx, c.col.Path)
				return got, true, err
			})
	default:
		if kept, ok := keptWholeRead(ctx, c.sess, c.t, c.conn.ID, c.col.Path, "", c.ttl, c.now(), cardCodec); ok {
			objs = card.Sift(kept, q.Text) // the book is read and unchanged (S-4.2)
			break
		}
		objs, err = c.card.Search(ctx, c.col.Path, q.Text)
	}
	var note error
	var partial *card.PartialRead
	if errors.As(err, &partial) {
		note = fmt.Errorf("%w: %s", fanout.ErrIncomplete, partial.Error())
		err = nil
	}
	if errors.Is(err, card.ErrServerDoesNotQuery) {
		// The book was listed and fetched because this server has no
		// addressbook-query at all (docs/servers.md, SV-23). The records are
		// good and the searching was ours, which is what the source says.
		note = fmt.Errorf("%w: this server does not search its address books, so Carrel sifted its answer", fanout.ErrIncomplete)
		err = nil
	}
	if errors.Is(err, card.ErrServerMissed) {
		note = fmt.Errorf("%w: the server's search found nothing here, so Carrel sifted the address book itself", fanout.ErrIncomplete)
		err = nil
	}
	if err != nil {
		return nil, err
	}
	items := make([]fanout.Item, 0, len(objs))
	for _, o := range objs {
		items = append(items, c.item(view.KindContact, card.UID(o), o))
	}
	return items, note
}

func (c *collectionSource) records(ctx context.Context, k view.Kind, q fanout.Query) ([]fanout.Item, error) {
	component := recordKinds[segmentOf(k)].component
	var objs []*model.Object
	var err error
	switch {
	case c.feed != nil && q.Text == "":
		objs, err = c.feed.records(ctx, k)
		if err == nil && component == "VEVENT" {
			// What the feed's row counts in the rail (C-6.3; calQuery).
			putCount(c.sess, c.conn.ID, c.col.Path, component, len(objs))
		}
	case c.feed != nil:
		objs, err = c.feed.search(ctx, k, q.Text)
	case q.Text == "":
		from, to := q.From, q.To
		if k != view.KindEvent {
			// A task is placed by DUE and a note by its DTSTART; a server's
			// time-range filter answers for neither reliably, so the whole
			// component is read and the window is applied where the rows are
			// placed (review Р-12).
			from, to = nil, nil
		}
		if from == nil && to == nil {
			// A whole read: kept by the session and read again only when the
			// collection changed (S-4.2, wholeread.go).
			objs, err = cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, c.col.Path, component, c.ttl, c.now(), calCodec,
				func() ([]*model.Object, bool, error) {
					got, unreadable, err := c.cal.Query(ctx, c.col.Path, component, nil, nil)
					if err == nil && component == "VEVENT" {
						putCount(c.sess, c.conn.ID, c.col.Path, component, len(got)+len(unreadable))
					}
					return got, len(unreadable) == 0, err
				})
			break
		}
		// A read by window, kept under the window (S-4.2).
		objs, err = cachedWholeRead(ctx, c.sess, c.t, c.conn.ID, c.col.Path, windowKey(component, from, to), c.ttl, c.now(), calCodec,
			func() ([]*model.Object, bool, error) {
				got, unreadable, err := c.cal.Query(ctx, c.col.Path, component, from, to)
				if err == nil && component == "VEVENT" {
					countEvents(ctx, c.sess, c.cal, c.conn.ID, c.col.Path) // the rail's number (C-6.3)
				}
				return got, len(unreadable) == 0, err
			})
	default:
		if kept, ok := keptWholeRead(ctx, c.sess, c.t, c.conn.ID, c.col.Path, component, c.ttl, c.now(), calCodec); ok {
			objs = cal.Sift(kept, component, q.Text) // the calendar is read and unchanged (S-4.2)
			break
		}
		objs, _, err = c.cal.Search(ctx, c.col.Path, component, q.Text)
	}
	var note error
	switch {
	case errors.Is(err, cal.ErrLatinCaseOnly):
		note = fmt.Errorf("%w: the server ignores letter case in Latin script only", fanout.ErrIncomplete)
		err = nil
	case errors.Is(err, cal.ErrServerDoesNotFilter):
		note = fmt.Errorf("%w: this server does not search its calendars, so Carrel sifted its answer", fanout.ErrIncomplete)
		err = nil
	}
	if err != nil {
		return nil, err
	}
	items := make([]fanout.Item, 0, len(objs))
	for _, o := range objs {
		items = append(items, c.item(k, cal.UID(o), o))
	}
	return items, note
}

func (c *collectionSource) item(k view.Kind, uid string, o *model.Object) fanout.Item {
	return fanout.Item{AccountID: c.conn.ID, Col: c.col.Path, Path: o.Path, UID: uid, ETag: o.ETag, Kind: k, Object: o}
}

// findFiles walks the folders of a file collection, one PROPFIND a folder,
// and keeps the files whose name holds the query (S-15.2). No body is read.
// The walk stops at CARREL_FILES_MAX_ENTRIES entries and says so. Without a
// query it keeps every file of the storage, folders and all: the Add to album
// sheet lists files of the whole storage (s-album-9, note 300).
func (c *collectionSource) findFiles(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
	needle := strings.ToLower(q.Text)
	var items []fanout.Item
	queue := []string{c.root}
	seen := 0
	for len(queue) > 0 {
		folder := queue[0]
		queue = queue[1:]
		entries, err := c.files.List(ctx, folder)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			seen++
			if seen > c.maxEntries {
				return items, fmt.Errorf("%w: stopped after %d entries", fanout.ErrIncomplete, c.maxEntries)
			}
			if e.Dir {
				queue = append(queue, e.Path)
				continue
			}
			if needle == "" || strings.Contains(strings.ToLower(e.Name), needle) {
				items = append(items, fanout.Item{
					AccountID: c.conn.ID, Col: c.col.Path, Path: e.Path, ETag: e.ETag,
					Kind: view.KindFile, FileName: e.Name, FileSize: e.Size, FileModified: e.Modified,
				})
			}
		}
	}
	return items, nil
}

// openSearchTask finds a task of this session: a search or the list of a
// combined view, which share the progress routes (C-5.3). Another session's
// task, or an ID never issued, is not found (C-4).
func (s *Server) openSearchTask(w http.ResponseWriter, r *http.Request) (*session.Session, *fanout.Task, pollOwner, bool) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return nil, nil, pollOwner{}, false
	}
	t, _ := sess.Task(r.PathValue("task"))
	switch v := t.(type) {
	case *fanout.Task:
		return sess, v, searchOwner(v.Query().Text), true
	case *listTask:
		owner := listOwner(v)
		owner.query = pageQuery(r.URL.Query())
		return sess, v.Task, owner, true
	case *timelineTask:
		return sess, v.Task, timelineOwner(v), true
	case *albumTask:
		return sess, v.Task, albumOwner(v), true
	case *mentionsTask:
		return sess, v.Task, mentionsOwner(v), true
	}
	s.notFound(w, r)
	return nil, nil, pollOwner{}, false
}

// catalogKey holds the request's catalog cache in its context (finding 5:
// the catalog is opened once per request, not once per item of a page).
type catalogKey struct{}

// catalogCache is the person's sealed catalog as it was opened during one
// request. The request's own writes are the only ones a page must not miss:
// the state's revision grows with every saved change, and an opening whose
// revision differs from the held one re-opens the blob. The data key is
// not held here: it lives in the session, and a rotated one goes through
// Mutate, which moves the revision.
type catalogCache struct {
	accountID string
	revision  int64
	blob      sealed.Blob
}

// catalogOf returns the viewer's catalog, held for this request (finding 5,
// owner's decision of 19.12.2026: the cache for a request now, the goal
// later is one for a session with an explicit reset). A nil ctx — a press
// built from a page, a background task — reads it fresh, as before.
func (s *Server) catalogOf(ctx context.Context, sess *session.Session) sealed.Blob {
	key, _ := sess.DataKey()
	var cache *catalogCache
	if ctx != nil {
		cache, _ = ctx.Value(catalogKey{}).(*catalogCache)
	}
	if cache != nil && cache.accountID == sess.AccountID() && cache.revision == s.store.Revision() {
		return cache.blob
	}
	blob, _ := s.users.Catalog(sess.AccountID(), key)
	if cache != nil {
		*cache = catalogCache{accountID: sess.AccountID(), revision: s.store.Revision(), blob: blob}
	}
	return blob
}

// getSearchProgressSSE streams the poll bar while the task runs (C-5.3): a
// comment before anything is waited for, an event per change, poll-finished
// at the end. The stream closing while the task runs is the page being left,
// and cancels the task (S-15.1).
func (s *Server) getSearchProgressSSE(w http.ResponseWriter, r *http.Request) {
	sess, task, owner, ok := s.openSearchTask(w, r)
	if !ok {
		return
	}
	t, _ := sess.Task(r.PathValue("task"))
	if s.cfg.ProgressMode == "poll" {
		s.notFound(w, r)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
		return
	}
	_ = rc.Flush()

	blob, tf, token := s.catalogOf(r.Context(), sess), s.timeFor(sess), sess.CSRFToken()
	ping := time.NewTicker(sseKeepAlive)
	defer ping.Stop()
	for {
		changed := task.Changed()
		snap := task.Snapshot()
		// An event is no page and goes past the stamping renderer: its
		// POSTs get the session's token and every action its target here.
		bar := stampView(s.pollBar(tf, blob, snap, owner), token, s.basePath)
		if err := s.render.Event(w, render.EventPoll, render.TargetPoll, bar, nil); err != nil {
			return
		}
		if !snap.Running {
			// The end is the bar as it ended, with the page's rail out of
			// band: its counts and the states of its rows are the poll's
			// (C-7.3, C-7.4). A page that is gone has no rail to bring.
			var extra []render.OOB
			if rail := s.railAtTheEnd(sess, t, snap, r.URL.Query()); rail != nil {
				extra = []render.OOB{{Target: render.TargetRail, Body: stampView(*rail, token, s.basePath)}}
			}
			if page, ok := s.pageAtTheEnd(r, t, r.URL.Query()); ok {
				stamped := stampView(page, token, s.basePath)
				// The top bar with it: drawn while the poll ran, its Refresh
				// was off (the owner, 24.11.2026: «Refresh не активен»).
				extra = append(extra, render.OOB{Target: render.TargetMain, Body: stamped},
					render.OOB{Target: render.TargetTopbar, Body: stamped})
			}
			_ = s.render.Event(w, render.EventPollFinished, render.TargetPoll, bar, extra)
			_ = rc.Flush()
			return
		}
		_ = rc.Flush()
		for waiting := true; waiting; {
			select {
			case <-changed:
				waiting = false
			case <-ping.C:
				if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
					return
				}
				_ = rc.Flush()
			case <-r.Context().Done():
				task.Cancel()
				return
			case <-s.stopped:
				// The server shuts down: the stream leaves instead of
				// holding Shutdown for the whole timeout (finding 51). The
				// task is not cancelled: a restart may find it in the store.
				return
			}
		}
	}
}

// getSearchProgressPoll is the fallback of the stream (CARREL_PROGRESS_MODE).
func (s *Server) getSearchProgressPoll(w http.ResponseWriter, r *http.Request) {
	sess, task, owner, ok := s.openSearchTask(w, r)
	if !ok {
		return
	}
	if !render.WantsFragment(r) {
		s.notFound(w, r)
		return
	}
	snap := task.Snapshot()
	var extra []render.OOB
	if !snap.Running {
		// Finished: the page's rail with it, as the stream's end brings it.
		t, _ := sess.Task(r.PathValue("task"))
		if rail := s.railAtTheEnd(sess, t, snap, r.URL.Query()); rail != nil {
			extra = append(extra, render.OOB{Target: render.TargetRail, Body: *rail})
		}
		if page, ok := s.pageAtTheEnd(r, t, r.URL.Query()); ok {
			extra = append(extra, render.OOB{Target: render.TargetMain, Body: page},
				render.OOB{Target: render.TargetTopbar, Body: page})
		}
	}
	_ = s.render.Fragment(w, r, http.StatusOK, render.TargetPoll, s.pollBar(s.timeFor(sess), s.catalogOf(r.Context(), sess), snap, owner), extra)
}

// railAtTheEnd is the rail of the page a finished poll stands on, as that
// page draws it now: the counts of its rows and the nav, and the states of
// the rows that did not answer, are the poll's (C-7.3). query is the page's
// (PollBar.Stream carries it). nil — the page is not there any more.
func (s *Server) railAtTheEnd(sess *session.Session, t any, snap fanout.Snapshot, query url.Values) *view.Rail {
	blob := s.catalogOf(nil, sess)
	var rail view.Rail
	switch v := t.(type) {
	case *fanout.Task:
		rail = s.searchRail(sess, blob, &snap)
	case *albumTask:
		rail = s.albumsRailWith(sess, blob, v.place, nil)
	case *timelineTask:
		c, ok := s.collectionOf(nil, sess, recordKinds["contacts"], v.account, v.col)
		if !ok {
			return nil
		}
		rail = s.timelineRail(c, &snap, c.recordPath(v.uid)+"/timeline")
	case *listTask:
		spec, ok := recordKinds[segmentOf(v.kind)]
		if !ok {
			return nil
		}
		// What the page does when it is read after the poll: the counts are
		// the kept index of what answered.
		s.indexAnswered(sess, blob, spec, snap)
		base := "/app/" + spec.segment
		rail = s.kindRail(sess, blob, spec, &snap, base)
		q := pageQuery(query)
		q.Set("task", v.ID())
		rail.Tags = s.tagFilter(base, q).rail(v.kind, listedOf(blob, snap.Items))
	default:
		return nil
	}
	return &rail
}

// pageAtTheEnd is the page a finished poll stands on, as its address
// answers it now (C-7.3): a combined list, a search or a person's timeline
// is drawn when it is opened, before the servers answer, and its rows are
// what the poll brought — the end brings them, as main. query is the page's
// (PollBar.Stream carries it); the list is read from this poll, the search
// and the timeline from the one their page keeps. false — the page is not
// there any more.
func (s *Server) pageAtTheEnd(r *http.Request, t any, query url.Values) (any, bool) {
	var at string
	switch v := t.(type) {
	case *fanout.Task:
		at = searchHref(v.Snapshot().Query.Text)
	case *timelineTask:
		at = v.page
	case *albumTask:
		at = withQuery(v.page, "task", v.ID())
	case *mentionsTask:
		at = v.page
	case *listTask:
		at = withQuery(v.page, "task", v.ID())
	default:
		return nil, false
	}
	u, err := url.Parse(at)
	if err != nil {
		return nil, false
	}
	q := u.Query()
	for k, vs := range pageQuery(query) {
		if _, own := q[k]; !own {
			q[k] = vs
		}
	}
	u.RawQuery = q.Encode()
	page, ok := s.pageAt(r, u)
	if !ok {
		return nil, false
	}
	// Drawn as the browser's own page would be: its Look — the source
	// column of a combined list, the density — and its rows opening in the
	// panel of the list at its own address (stampPanel reads the address
	// from the request), as the stamping renderer does for a page.
	look := lookOf(r)
	at2 := r.Clone(r.Context())
	at2.URL = u
	return stampPanel(at2, stampLook(page, look), look, s.basePath), true
}

// postSearchProgressRetry asks one source again and nobody else (S-15.1);
// without ?source=, every source that did not answer.
func (s *Server) postSearchProgressRetry(w http.ResponseWriter, r *http.Request) {
	sess, task, owner, ok := s.openSearchTask(w, r)
	if !ok {
		return
	}
	// Without a source it is «Retry all» of the menu of refusals: every
	// source that did not answer (states-16).
	source := r.FormValue("source")
	var err error
	if _, named := r.Form["source"]; named {
		err = task.Retry(source)
	} else {
		err = task.RetryFailed()
	}
	if errors.Is(err, fanout.ErrUnknownSource) {
		s.notFound(w, r)
		return
	}
	s.answerPollAction(w, r, sess, task, owner, source, err)
}

// postSearchProgressCancel stops the task; what arrived stays, marked.
func (s *Server) postSearchProgressCancel(w http.ResponseWriter, r *http.Request) {
	sess, task, owner, ok := s.openSearchTask(w, r)
	if !ok {
		return
	}
	task.Cancel()
	s.answerPollAction(w, r, sess, task, owner, "", nil)
}

// answerPollAction answers a button of the poll bar: the bar as a fragment,
// or the page of the task again for a plain form.
func (s *Server) answerPollAction(w http.ResponseWriter, r *http.Request, sess *session.Session, task *fanout.Task, owner pollOwner, source string, err error) {
	if !render.WantsFragment(r) {
		s.redirect(w, r, owner.page)
		return
	}
	snap := task.Snapshot()
	bar := s.pollBar(s.timeFor(sess), s.catalogOf(r.Context(), sess), snap, owner)
	if errors.Is(err, fanout.ErrBusy) {
		for i, st := range snap.Sources {
			if st.ID == source {
				bar.Sources[i].Message = text(fmt.Sprintf("This session already runs %d searches and lists. Stop one, then retry.", conf.MaxLiveFanouts))
			}
		}
	}
	_ = s.render.Fragment(w, r, http.StatusOK, render.TargetPoll, bar, nil)
}
