package web

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The selection of records in the lists of the four kinds (Typecase's notes
// 293 and 294; frames s-contacts-39, s-agenda-38, s-tasks-22, s-notes-37):
// the list address with ?select= (or ?item=, as a folder's) names the records
// ticked, and the page answers with the same list, its selection bar — the
// count, the operations, Select all and Clear selection — and the rows ticked.
// The bar's operations post the form of the selection to the list's op.

// selectedUIDs are the names ticked in a list's selection form.
func selectedUIDs(q url.Values) map[string]bool {
	out := map[string]bool{}
	for _, uid := range append(slices.Clone(q["select"]), q["item"]...) {
		if uid = strings.TrimSpace(uid); uid != "" {
			out[uid] = true
		}
	}
	return out
}

// selectQuery is the list's query without the selection and without the open
// row: the address the selection form asks again.
func selectQuery(q url.Values) url.Values {
	out := cloneValues(q)
	out.Del("select")
	out.Del("item")
	out.Del("open")
	return out
}

// markContacts ticks the rows of contacts chosen and answers how many and
// the names of every row shown.
func markContacts(groups []view.ContactGroup, chosen map[string]bool) (int, []string) {
	n, uids := 0, []string{}
	for i := range groups {
		for j := range groups[i].Rows {
			r := &groups[i].Rows[j]
			uids = appendUnique(uids, r.UID)
			if chosen[r.UID] {
				r.Selected, n = true, n+1
			}
		}
	}
	return n, uids
}

// markAgenda ticks the rows of events chosen; a series with several showings
// counts once, as its name is one.
func markAgenda(days []view.AgendaDay, chosen map[string]bool) (int, []string) {
	n, uids := 0, []string{}
	seen := map[string]bool{}
	for i := range days {
		for j := range days[i].Rows {
			r := &days[i].Rows[j]
			uids = appendUnique(uids, r.UID)
			if chosen[r.UID] {
				r.Selected = true
				if !seen[r.UID] {
					seen[r.UID], n = true, n+1
				}
			}
		}
	}
	return n, uids
}

// markTasks ticks the rows of tasks chosen.
func markTasks(groups []view.TaskGroup, chosen map[string]bool) (int, []string) {
	n, uids := 0, []string{}
	for i := range groups {
		for j := range groups[i].Rows {
			r := &groups[i].Rows[j]
			uids = appendUnique(uids, r.UID)
			if chosen[r.UID] {
				r.Selected, n = true, n+1
			}
		}
	}
	return n, uids
}

// markNotes ticks the rows of notes chosen.
func markNotes(groups []view.NoteGroup, chosen map[string]bool) (int, []string) {
	n, uids := 0, []string{}
	for i := range groups {
		for j := range groups[i].Rows {
			r := &groups[i].Rows[j]
			uids = appendUnique(uids, r.UID)
			if chosen[r.UID] {
				r.Selected, n = true, n+1
			}
		}
	}
	return n, uids
}

func appendUnique(all []string, uid string) []string {
	if uid == "" || slices.Contains(all, uid) {
		return all
	}
	return append(all, uid)
}

// recordSelectForm is the selection form of a record list: a POST of the
// list's op with the token — its ticks are the fields «item» —, answering
// into main; Select is the list's own address without the selection, which
// the live layer asks again on a tick. While something is ticked the form
// holds Select all — the list with every row shown selected — and Clear
// selection — the list with nothing selected; both say Pick for the live
// layer and keep their address for a page without a script.
func (s *Server) recordSelectForm(segment, base, op string, sess *session.Session, q url.Values, uids []string, selected int) (*view.Form, string) {
	f := s.plainForm(op, "POST", csrfField(sess))
	f.Target = render.TargetMain
	keep := selectQuery(q)
	f.Select = s.route(base + querySuffix(keep))
	if selected > 0 {
		all := selectQuery(q)
		for _, uid := range uids {
			all.Add("select", uid)
		}
		f.Actions = []view.Action{
			{ID: segment + ".select.all", Label: "Select all", Icon: "i-selectall", Href: s.route(base + querySuffix(all)), Method: "GET", Enabled: true, Pick: "all"},
			{ID: segment + ".select.clear", Label: "Clear selection", Icon: "i-close", Href: s.route(base + querySuffix(keep)), Method: "GET", Enabled: true, Pick: "none"},
		}
	}
	return &f, "item"
}

// recordReadOnly says whether the list takes no writes and why: a read-only
// collection, or a subscription, someone else's.
func recordReadOnly(c *collectionCtx) (bool, string) {
	switch {
	case c.conn.Feed:
		return true, "This subscription is read-only."
	case c.col.ReadOnly:
		return true, "This collection is read-only."
	}
	return false, ""
}

// combinedReadOnly is recordReadOnly for a combined list: it takes writes
// while any of its ticked collections does.
func combinedReadOnly(blob sealed.Blob, spec kindSpec) (bool, string) {
	for _, col := range ticked(blob, spec.kind) {
		if col.Gone {
			continue
		}
		if conn, ok := blob.Connection(col.AccountID); ok && !conn.Feed && !col.ReadOnly {
			return false, ""
		}
	}
	return true, "The ticked collections are read-only."
}

// recordBarActions are the operations of a list's selection bar, in the
// frame's order (s-contacts-39, s-tasks-22): tasks first Done with its arrow
// — Mark as done and Mark as not done, op done and undone —, then Move,
// Copy, Add to album, Export, Publish a link and Delete. Each is a button of
// the selection form: what is ticked goes with the one pressed, so it names
// no item itself (Submits, Name «op», Value — the operation; Plain: its
// answer is a redirect to the list). Move, Copy, Add to album and Publish
// come with their sheets: off here with their reasons — as an album's Export
// does. A read-only list turns every writing operation off with the reason;
// Export stays on.
func (s *Server) recordBarActions(kind view.Kind, segment string, readOnly bool, reason string) []view.Action {
	op := func(id, label, icon, value string, danger bool) view.Action {
		a := view.Action{ID: segment + "." + id, Label: text(label), Icon: icon, Method: "POST", Enabled: true,
			Name: "op", Value: value, Submits: true, Plain: true, Danger: danger}
		if readOnly {
			a.Enabled, a.Reason = false, text(reason)
		}
		return a
	}
	next := func(a view.Action, why string) view.Action {
		a.Enabled, a.Reason = false, text(why)
		return a
	}
	var out []view.Action
	if kind == view.KindTask {
		yes := view.Action{ID: "tasks.done.yes", Label: "Mark as done", Icon: "i-task", Method: "POST", Enabled: true, Name: "op", Value: "done", Submits: true, Plain: true}
		no := view.Action{ID: "tasks.done.no", Label: "Mark as not done", Icon: "i-taskopen", Method: "POST", Enabled: true, Name: "op", Value: "undone", Submits: true, Plain: true}
		done := view.Action{ID: "tasks.done", Label: "Done", Icon: "i-task", Method: "POST", Enabled: true, Hint: "Mark as done or not done"}
		if readOnly {
			yes.Enabled, yes.Reason = false, text(reason)
			no.Enabled, no.Reason = false, text(reason)
			done.Enabled, done.Reason = false, text(reason)
		}
		done.Arrow = []view.MenuItem{{Action: yes}, {Action: no}}
		out = append(out, done)
	}
	out = append(out,
		next(op("move", "Move", "i-move", "move", false), "Moving several records comes in the next step."),
		next(op("copy", "Copy", "i-dup", "copy", false), "Copying several records comes in the next step."),
		next(op("album", "Add to album", "i-grid", "album", false), "Adding records to an album comes in the next step."),
	)
	exp := op("export", "Export "+exportFormats[kind].ext, "i-export", "export", false)
	exp.Enabled, exp.Reason = true, "" // Export reads: it works on a read-only list too
	out = append(out, exp)
	out = append(out,
		next(op("publish", "Publish a link", "i-link", "publish", false), "Publishing several records comes in the next step."),
		op("delete", "Delete", "i-trash", "delete", true),
	)
	return out
}

// recordOpTarget is one record an operation of the bar acts on, with the
// collection it was found in.
type recordOpTarget struct {
	c   *collectionCtx
	obj *model.Object
}

// postRecordOp does an operation of a list's selection bar (C-5.4): the
// combined list (/app/{kind}/op) is asked over its ticked collections, one
// collection (/app/{kind}/{account}/{col}/op) over itself; the records are
// named by item, any number. done and undone (tasks) tick the Done box of
// each chosen task; export hands the records over as one file of their
// kind's format (.vcf, .ics, .md); delete removes each chosen record with
// the version read. After a write the list again: a redirect (303) to the
// list's root. The operations whose sheets come in the next step do nothing
// and lead back to the list.
func (s *Server) postRecordOp(w http.ResponseWriter, r *http.Request, segment string, combined bool) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	spec, known := recordKinds[segment]
	if !known {
		s.notFound(w, r)
		return
	}
	var single *collectionCtx
	back := "/app/" + segment
	if !combined {
		c, ok := s.openCollection(w, r, segment, true)
		if !ok {
			return
		}
		single, back = c, c.listPath()
	}
	blob := s.catalogOf(r.Context(), sess)
	op := strings.TrimSpace(r.FormValue("op"))
	items := append([]string{}, r.Form["item"]...)
	items = append(items, r.Form["select"]...)
	found := s.recordOpTargets(r.Context(), sess, blob, spec, single, items)
	var notice *view.Notice
	switch op {
	case "done", "undone":
		if spec.kind == view.KindTask {
			for _, t := range found {
				if ro, why := recordReadOnly(t.c); ro {
					notice = &view.Notice{Role: view.NoticeAlert, Title: "Nothing was changed", Body: text(why)}
					break
				}
				if _, _, err := s.setTaskDone(r.Context(), t.c, t.obj, op == "done"); err != nil {
					notice = s.recordOpFailed(t.c, t.obj, err)
					break
				}
			}
		}
	case "delete":
		for _, t := range found {
			if ro, why := recordReadOnly(t.c); ro {
				notice = &view.Notice{Role: view.NoticeAlert, Title: "Nothing was deleted", Body: text(why)}
				break
			}
			if err := t.c.remove(r.Context(), t.obj.Path, t.obj.ETag); err != nil {
				notice = s.recordOpFailed(t.c, t.obj, err)
				break
			}
			t.c.noteWrite(t.obj.Path, nil)
			s.linksGone(t.c.sess, placeOf(t.c, cal.UID(t.obj)))
		}
	case "export":
		if len(found) == 0 {
			break
		}
		f := exportFormats[spec.kind]
		name := exportFileName(found[0].c, f.ext)
		if combined && len(ticked(blob, spec.kind)) > 1 {
			name = collectionSlug(sectionTitles[spec.kind]) + f.ext
		}
		h := w.Header()
		h.Set("Content-Type", f.media)
		if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
			h.Set("Content-Disposition", v)
		} else {
			h.Set("Content-Disposition", "attachment")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		h.Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusOK)
		if spec.kind == view.KindNote {
			// Each note as Markdown, one after another: the selection's
			// Export is .md, not the notebook's archive.
			cutStream(r, "export", writeNotesMarkdown(w, found))
		} else {
			objs := make([]*model.Object, 0, len(found))
			for _, t := range found {
				objs = append(objs, t.obj)
			}
			cutStream(r, "export", writeExport(w, found[0].c, objs, nil))
		}
		return
	}
	if notice != nil {
		if page := s.recordListAgain(r, sess, blob, spec, single, back, *notice); page != nil {
			s.writePage(w, r, http.StatusOK, page)
			return
		}
	}
	s.redirect(w, r, back)
}

// writeNotesMarkdown writes the chosen notes as Markdown, one after another.
func writeNotesMarkdown(w io.Writer, found []recordOpTarget) error {
	for _, t := range found {
		if err := cal.NoteMarkdown(w, t.obj); err != nil {
			return err
		}
	}
	return nil
}

// recordOpFailed is the notice of an operation that could not write a
// record: what was refused and besides what was left.
func (s *Server) recordOpFailed(c *collectionCtx, obj *model.Object, err error) *view.Notice {
	n := s.writeFailure(c, "WRITE", obj.Path, err)
	return &n
}

// recordOpTargets finds the chosen records: in the one collection, or in
// every ticked collection of the kind, in the order the items came. A row of
// an album in the agenda is a task's record (agendaAlbums): the operations of
// a calendar's bar look for the rest of the chosen records among the albums
// of the collections that hold tasks, so a ticked album is found the same way
// its own list finds it.
func (s *Server) recordOpTargets(ctx context.Context, sess *session.Session, blob sealed.Blob, spec kindSpec, single *collectionCtx, items []string) []recordOpTarget {
	var out []recordOpTarget
	seen := map[string]bool{}
	if single != nil {
		for _, uid := range items {
			if uid == "" || seen[uid] {
				continue
			}
			seen[uid] = true
			if obj, err := single.find(ctx, uid); err == nil {
				out = append(out, recordOpTarget{c: single, obj: obj})
			}
		}
	} else {
		cols := ticked(blob, spec.kind)
		for _, uid := range items {
			if uid == "" || seen[uid] {
				continue
			}
			for _, col := range cols {
				if col.Gone {
					continue
				}
				c, ok := s.collectionOf(ctx, sess, spec, col.AccountID, col.Path)
				if !ok {
					continue
				}
				if obj, err := c.find(ctx, uid); err == nil {
					seen[uid] = true
					out = append(out, recordOpTarget{c: c, obj: obj})
					break
				}
			}
		}
	}
	if spec.kind != view.KindEvent {
		return out
	}
	var only *origin
	if single != nil {
		o := single.origin()
		only = &o
	}
	taken := map[string]bool{}
	for _, t := range out {
		taken[cal.UID(t.obj)] = true
	}
	return append(out, s.albumOpTargets(ctx, sess, blob, only, items, taken)...)
}

// albumOpTargets finds chosen albums among the places albums lie in
// (albumPlaces), reading each place as the albums section does: calQuery of
// its tasks, kept by the session (S-4.2). only narrows the search to one
// collection — a calendar's own list holds the albums it shows. taken are the
// UIDs the earlier searches have found, so a record is acted on once, and
// the targets come in the order the items came.
func (s *Server) albumOpTargets(ctx context.Context, sess *session.Session, blob sealed.Blob, only *origin, items []string, taken map[string]bool) []recordOpTarget {
	want := map[string]bool{}
	for _, uid := range items {
		if uid != "" && !taken[uid] {
			want[uid] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	spec := recordKinds["tasks"]
	byUID := map[string]recordOpTarget{}
	for _, o := range albumPlaces(blob) {
		if only != nil && (o.conn.ID != only.conn.ID || o.col.Path != only.col.Path) {
			continue
		}
		if len(byUID) == len(want) {
			break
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
			uid := cal.UID(obj)
			if !want[uid] || byUID[uid].obj != nil {
				continue
			}
			byUID[uid] = recordOpTarget{c: c, obj: obj}
		}
	}
	var out []recordOpTarget
	for _, uid := range items {
		if t, ok := byUID[uid]; ok && !taken[uid] {
			taken[uid] = true
			out = append(out, t)
		}
	}
	return out
}

// recordListAgain draws the list again with a notice over it, after an
// operation that did something but not all it meant to.
func (s *Server) recordListAgain(r *http.Request, sess *session.Session, blob sealed.Blob, spec kindSpec, c *collectionCtx, back string, n view.Notice) any {
	get := r.Clone(r.Context())
	get.Method, get.Form, get.PostForm = http.MethodGet, nil, nil
	u, err := url.Parse(back)
	if err != nil {
		return nil
	}
	if p, err := url.PathUnescape(u.EscapedPath()); err == nil {
		u.Path = p
	}
	get.URL = u
	if c == nil {
		page, err := s.combinedPage(get, sess, blob, spec)
		if err != nil {
			return nil
		}
		switch p := page.(type) {
		case view.ContactsListPage:
			p.Notices = append(p.Notices, n)
			return p
		case view.AgendaPage:
			p.Notices = append(p.Notices, n)
			return p
		case view.TasksPage:
			p.Notices = append(p.Notices, n)
			return p
		case view.NotesPage:
			p.Notices = append(p.Notices, n)
			return p
		}
		return page
	}
	page, err := s.collectionListPage(get, c)
	if err != nil {
		return nil
	}
	switch p := page.(type) {
	case view.ContactsListPage:
		p.Notices = append(p.Notices, n)
		return p
	case view.AgendaPage:
		p.Notices = append(p.Notices, n)
		return p
	case view.TasksPage:
		p.Notices = append(p.Notices, n)
		return p
	case view.NotesPage:
		p.Notices = append(p.Notices, n)
		return p
	}
	return page
}

// collectionListPage is one collection's list drawn afresh from an address.
func (s *Server) collectionListPage(r *http.Request, c *collectionCtx) (any, error) {
	switch c.spec.kind {
	case view.KindContact:
		return s.contactsList(r, c), nil
	case view.KindEvent:
		return s.agenda(r, c), nil
	case view.KindTask:
		return s.tasksList(r, c), nil
	default:
		return s.notesList(r, c), nil
	}
}
