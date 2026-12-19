package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Which copy of a linked record (from-typecase note 57, Typecase's Р-58; the
// owner's decisions of 11 and 13.10.2026). A record linked by the duplicates
// screen stands in several collections, and a change goes to one copy, or
// to the copies chosen: Edit of such a record opens «Which copy to edit?»
// first (s-contacts-32, one sheet for every kind), and the tick of a linked
// task in the combined list «Which copy to mark done?» (s-tasks-16). The
// form of the copy chosen says, before its fields, that it saves that copy
// only (s-contacts-31). A record in no group has no sheet: its Edit opens
// the form, its tick marks it.

// copyField is the name the sheets post a copy under.
const copyField = "copy"

// copyValue is how a sheet names a copy: its connection and its collection,
// «a-…/%2F…%2F», the segments of its address.
func copyValue(ref sealed.RecordRef) string {
	return ref.AccountID + "/" + url.PathEscape(ref.Col)
}

// copyHolders are what holds a record, by kind, for the line under a
// sheet's head: «This person stands in three books.»
var copyHolders = map[view.Kind][2]string{
	view.KindContact: {"person", "books"}, view.KindEvent: {"event", "calendars"},
	view.KindTask: {"task", "lists"}, view.KindNote: {"note", "notebooks"},
}

// copiesSheet is the sheet of the copies of the record opened in c: the
// form of Edit (done false) or of Mark done. False when the record is in no
// linked group, or none of its other copies is there any more.
func (s *Server) copiesSheet(ctx context.Context, c *collectionCtx, uid string, obj *model.Object, done bool, from string) (view.CopiesSheet, bool) {
	lc, ok := s.linkedOf(ctx, c, uid)
	if !ok {
		return view.CopiesSheet{}, false
	}
	n := len(lc.others) + 1
	sheet := view.CopiesSheet{Kind: c.spec.kind, Subject: text(recordTitle(c.spec.kind, obj) + " · " + strconv.Itoa(n) + " copies")}
	self := view.Option{Value: copyValue(lc.self), Label: text(string(c.stamp())), Colour: catalogColour(c.col), Selected: true, Meta: "the copy you opened"}
	row := view.FormRow{Name: copyField, Label: "Copy", Kind: view.InputRadio}
	if !done {
		// Which copy to edit names what each copy holds otherwise than the
		// linked record shows (from-typecase note 117 p. 4, s-contacts-32:
		// «the copy you opened · Phone differs», «Phone, email differ»), a
		// copy that cannot be chosen last, with why.
		lr, _ := linkedRecordFrom(c, lc, obj)
		shown := func(q question) []recValue { return q.shownValues() }
		if d := differing(lr.qs, shown, lr.valuesAt(lc.self)); d != "" {
			self.Meta = text("the copy you opened · " + d)
		}
		row.Options = []view.Option{self}
		var readOnly []view.Option
		for _, m := range lc.others {
			opt := view.Option{Value: copyValue(m.ref), Label: text(string(m.c.stamp())), Colour: catalogColour(m.c.col)}
			switch d := differing(lr.qs, shown, lr.valuesAt(m.ref)); {
			case m.obj == nil:
				opt.Meta, opt.Disabled = "The server did not answer; the record stays linked", true
			case d != "":
				opt.Meta = text(d)
			default:
				opt.Meta = "Holds the same"
			}
			if m.obj != nil && (m.c.col.ReadOnly || m.c.feed != nil) {
				opt.Disabled, opt.Reason = true, "read-only: it cannot be edited"
				readOnly = append(readOnly, opt)
				continue
			}
			row.Options = append(row.Options, opt)
		}
		row.Options = append(row.Options, readOnly...)
		sheet.Title = "Which copy to edit?"
		sheet.Note = "Saving changes one copy only; the others stay as they are."
		sheet.Form = view.Form{Action: s.route(c.recordPath(uid) + "/edit"), Method: "GET", Sets: []view.FieldSet{{Rows: []view.FormRow{row}}}}
		sheet.Actions = []view.Action{
			{ID: "copies.edit", Label: "Edit this copy", Method: "GET", Primary: true, Enabled: true, Submits: true},
			{ID: "copies.cancel", Label: "Cancel", Href: s.route(c.recordPath(uid)), Method: "GET", Enabled: true},
		}
		return sheet, true
	}
	// Which copy to mark done names what each holds otherwise than the copy
	// ticked, and what it holds of the first such thing (s-tasks-16: «Due
	// differ · due 13 Aug»).
	differ := differs(differTable(c.spec.kind))
	opened := ""
	for _, m := range lc.others {
		if d := differ(obj, m.obj); m.obj != nil && len(d) > 0 {
			opened = copyHolds(c, obj, m.obj, d[0])
			break
		}
	}
	row.Kind = view.InputCheck
	why := "read-only: it cannot be marked done"
	if opened != "" {
		self.Meta = text(opened)
	}
	row.Options = []view.Option{self}
	for _, m := range lc.others {
		opt := view.Option{Value: copyValue(m.ref), Label: text(string(m.c.stamp())), Colour: catalogColour(m.c.col)}
		if m.obj != nil && (m.c.col.ReadOnly || m.c.feed != nil) {
			opt.Disabled, opt.Reason = true, text(why)
		}
		d := differ(obj, m.obj)
		switch {
		case m.obj == nil:
			opt.Meta, opt.Disabled = "The server did not answer; the record stays linked", true
		case len(d) == 0:
			opt.Meta = "Holds the same"
		default:
			// A copy that cannot be chosen says why after «·» instead
			// (s-contacts-32: «Phone differ · read-only: …»).
			opt.Meta = text(strings.Join(d, ", ") + " differ")
			if v := copyHolds(m.c, m.obj, obj, d[0]); v != "" && !opt.Disabled {
				opt.Meta += text(" · " + v)
			}
		}
		row.Options = append(row.Options, opt)
	}
	sheet.Title = "Which copy to mark done?"
	// One sentence, as the owner shortened it (Typecase's note 73): how
	// many copies there are, the head already says.
	sheet.Note = "A copy that is not ticked stays as it is."
	sheet.Form = view.Form{Action: s.route(c.recordPath(uid) + "/done"), Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{
		csrfField(c.sess), {Name: "from", Kind: view.InputHidden, Value: text(from)},
		// The sheet's own post, told from the tick's: nothing ticked here
		// is said, not taken for the tick again (Лс34).
		{Name: "sheet", Kind: view.InputHidden, Value: "1"}, row,
	}}}}
	sheet.Actions = []view.Action{
		{ID: "copies.done", Label: "Mark done", Method: "POST", Primary: true, Enabled: true, Submits: true},
		{ID: "copies.cancel", Label: "Cancel", Href: s.route(doneBack(c, uid, from)), Method: "GET", Enabled: true},
	}
	return sheet, true
}

// differTable is what the copies of a kind are compared by, on a sheet and
// in the card's rows: a task's time is its due date (s-tasks-16, s-tasks-2:
// «Due differ»).
func differTable(k view.Kind) []differProp {
	switch k {
	case view.KindContact:
		return contactDiffers
	case view.KindTask:
		return taskDiffers
	}
	return calendarDiffers
}

// taskDiffers are calendarDiffers with the time called by a task's name.
var taskDiffers = func() []differProp {
	out := slices.Clone(calendarDiffers)
	for i := range out {
		if out[i].label == "time" {
			out[i].label = "due"
		}
	}
	return out
}()

// copyHolds is what a copy holds of a thing it is compared by, as a sheet
// names it after «·»: the address, the number, the place, the due date
// («due 13 Aug»); of a phone or an address, the first one than — the copy
// it is compared with — does not hold; "" for what has no short words — a
// photo, a text.
func copyHolds(c *collectionCtx, obj, than *model.Object, label string) string {
	first := func(prop string) string { return strings.TrimSpace(firstValue(obj, prop)) }
	// own is the first value of a property of several that than does not
	// hold: the one the copies differ by (s-contacts-32: «Email differ ·
	// v.lebedeva@example.org», the address the other copy has not).
	own := func(prop string) string {
		held := map[string]bool{}
		if than != nil {
			for _, v := range than.PropText(prop) {
				held[strings.TrimSpace(v)] = true
			}
		}
		for _, v := range obj.PropText(prop) {
			if v = strings.TrimSpace(v); v != "" && !held[v] {
				return v
			}
		}
		return first(prop)
	}
	switch strings.ToLower(label) {
	case "name":
		return first("FN")
	case "phone":
		return own("TEL")
	case "email":
		return own("EMAIL")
	case "organisation":
		return structured(first("ORG"))
	case "title":
		return first("SUMMARY")
	case "where":
		return first("LOCATION")
	case "priority":
		if p := priorityOf(obj); p <= 9 {
			return "priority " + strconv.Itoa(p)
		}
	case "tags":
		return strings.Join(categoriesOf(c.spec.kind, obj), ", ")
	case "due":
		if due, err := cal.DueOf(obj, c.tf.tz); err == nil && !due.Start.IsZero() {
			return "due " + c.tf.shortDue(due)
		}
	case "time":
		if tm, err := cal.TimingOf(obj, c.tf.tz); err == nil && !tm.Start.IsZero() {
			return c.tf.when(tm)
		}
	}
	return ""
}

// chosenCopy is the copy of the record in c a sheet named: the record
// itself, or another member of its group; false when the name is no copy.
func (s *Server) chosenCopy(ctx context.Context, c *collectionCtx, uid, value string, lc linkedCard) (*collectionCtx, string, bool) {
	if value == copyValue(lc.self) {
		return c, uid, true
	}
	for _, m := range lc.others {
		if value == copyValue(m.ref) {
			return m.c, m.ref.UID, true
		}
	}
	return nil, "", false
}

// copyEditTo is where Edit this copy goes: the form of another copy the
// sheet chose, naming that copy as the sheet did — the form says it then
// (copyNotice); "" — the form of the record opened (s-contacts-32).
func (s *Server) copyEditTo(r *http.Request, c *collectionCtx, uid string) string {
	value := r.URL.Query().Get(copyField)
	if value == "" {
		return ""
	}
	lc, ok := s.linkedOf(r.Context(), c, uid)
	if !ok {
		return ""
	}
	mc, muid, ok := s.chosenCopy(r.Context(), c, uid, value, lc)
	if !ok || mc == c {
		return ""
	}
	return mc.recordPath(muid) + "/edit?" + url.Values{copyField: {value}}.Encode()
}

// getKindCopies is «Which copy to edit?» (s-contacts-32). A record in no
// group goes to its form.
// getLinkedCopies is «Which copy to edit?» of a linked group named by the
// UID of a record of it (s-contacts-35, Typecase's note 73: over the combined
// book, /app/contacts/linked/{uid}/copies): the sheet of the first copy that
// carries the UID, as that copy's own address answers it. A UID in no group
// of the kind is not found.
func (s *Server) getLinkedCopies(w http.ResponseWriter, r *http.Request, kind string) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	spec, ok := recordKinds[kind]
	if !ok {
		s.notFound(w, r)
		return
	}
	uid := r.PathValue("uid")
	for _, g := range s.catalogOf(r.Context(), sess).Duplicates.Linked {
		if g.Kind != spec.kind {
			continue
		}
		for _, m := range g.Members {
			if m.UID == uid {
				r.SetPathValue("account", m.AccountID)
				r.SetPathValue("col", m.Col)
				s.getKindCopies(w, r, kind)
				return
			}
		}
	}
	s.notFound(w, r)
}

func (s *Server) getKindCopies(w http.ResponseWriter, r *http.Request, kind string) {
	c, ok := s.openCollection(w, r, kind, true)
	if !ok {
		return
	}
	if c.col.ReadOnly {
		s.notFound(w, r)
		return
	}
	uid := r.PathValue("uid")
	obj, err := c.find(r.Context(), uid)
	switch {
	case notFoundErr(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, s.unavailableNotice(c, c.recordPath(uid)+"/copies", err)))
		return
	}
	sheet, ok := s.copiesSheet(r.Context(), c, uid, obj, false, "")
	if !ok {
		s.redirect(w, r, c.recordPath(uid)+"/edit")
		return
	}
	back := s.sheetBack(r, r.URL.Query().Get("back"), true)
	sheet.Under = s.underOf(r, back, c.recordPath(uid))
	s.cancelTo(r, back, sheet.Actions, "copies.cancel")
	s.writeCopies(w, r, sheet)
}

// writeCopies answers a sheet of copies: the zone of the sheet to a fragment request
// for it, else the page (C-7.2).
func (s *Server) writeCopies(w http.ResponseWriter, r *http.Request, sheet view.CopiesSheet) {
	if render.WantsFragment(r) && render.FragmentTarget(r) == render.TargetSheet {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// getTaskDone is «Which copy to mark done?» by its address (s-tasks-16). A
// task in no group goes to its card.
func (s *Server) getTaskDone(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openCollection(w, r, "tasks", true)
	if !ok {
		return
	}
	uid := r.PathValue("uid")
	obj, err := c.find(r.Context(), uid)
	switch {
	case notFoundErr(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, s.unavailableNotice(c, c.recordPath(uid)+"/done", err)))
		return
	}
	from := r.URL.Query().Get("from")
	sheet, ok := s.copiesSheet(r.Context(), c, uid, obj, true, from)
	if !ok {
		s.redirect(w, r, c.recordPath(uid))
		return
	}
	back := s.sheetBack(r, r.URL.Query().Get("back"), true)
	sheet.Under = s.underOf(r, back, doneBack(c, uid, from))
	s.cancelTo(r, back, sheet.Actions, "copies.cancel")
	s.writeCopies(w, r, sheet)
}

// postTaskDone is the tick of a linked task and the sheet it opens
// (s-tasks-16): without a copy named, the sheet, the copy the row opens
// ticked; with copies, each marked done as Mark done marks it — a copy not
// ticked stays as it is —, and the list again. A task in no group is marked
// at once.
func (s *Server) postTaskDone(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openCollection(w, r, "tasks", true)
	if !ok {
		return
	}
	uid := r.PathValue("uid")
	from := r.FormValue("from")
	if from == "" {
		from = r.URL.Query().Get("from")
	}
	obj, err := c.find(r.Context(), uid)
	switch {
	case notFoundErr(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, s.unavailableNotice(c, c.recordPath(uid)+"/done", err)))
		return
	}
	r.FormValue(copyField) // parses the form
	chosen := r.Form[copyField]
	lc, linked := s.linkedOf(r.Context(), c, uid)
	if len(chosen) == 0 {
		if linked {
			sheet, _ := s.copiesSheet(r.Context(), c, uid, obj, true, from)
			if r.FormValue("sheet") != "" {
				// Mark done with no copy ticked (Лс34): the sheet again, as
				// sent — nothing ticked — and why nothing was written.
				for i := range sheet.Form.Sets {
					for j := range sheet.Form.Sets[i].Rows {
						if row := &sheet.Form.Sets[i].Rows[j]; row.Name == copyField {
							for k := range row.Options {
								row.Options[k].Selected = false
							}
						}
					}
				}
				sheet.Form.Errors = []view.FieldError{{Name: copyField, Message: "Tick the copy that is done."}} // under the rows (197 p. 4)
			}
			sheet.Under = s.underOf(r, "", doneBack(c, uid, from))
			s.writeCopies(w, r, sheet)
			return
		}
		chosen = []string{copyValue(sealed.RecordRef{AccountID: c.conn.ID, Col: c.col.Path, UID: uid})}
		lc.self = sealed.RecordRef{AccountID: c.conn.ID, Col: c.col.Path, UID: uid}
	}
	for _, value := range chosen {
		mc, muid, ok := s.chosenCopy(r.Context(), c, uid, value, lc)
		if !ok || mc.col.ReadOnly || mc.feed != nil {
			continue
		}
		got := obj
		if mc != c {
			if got, err = mc.find(r.Context(), muid); err != nil {
				s.writePage(w, r, http.StatusOK, s.cardAnswer(r, mc, muid, nil, s.unavailableNotice(mc, mc.recordPath(muid), err)))
				return
			}
		}
		if _, err := s.markTaskDone(r.Context(), mc, got); err != nil {
			s.writePage(w, r, http.StatusOK, s.cardAnswer(r, mc, muid, got, s.writeFailure(mc, "PUT", got.Path, err)))
			return
		}
		if left := s.closeSubtasks(r.Context(), mc, muid); left != nil {
			s.writePage(w, r, http.StatusOK, s.cardAnswer(r, mc, muid, nil, *left))
			return
		}
	}
	s.redirect(w, r, doneBack(c, uid, from))
}

// postTaskTick is the tick of a task's row in a list (s-tasks-1, s-tasks-15;
// Р-42): the Done box alone, at the version the row shows, and the list the
// tick came from — as the zone main, so that with the live layer the row
// stays where it stood, marked, and no page is loaded again. Without the
// layer, and for a linked task whose copies the sheet asks about, it goes
// the plain way: a redirect to that list. done=off takes the mark off.
func (s *Server) postTaskTick(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openCollection(w, r, "tasks", true)
	if !ok {
		return
	}
	if c.col.ReadOnly || c.feed != nil {
		s.notFound(w, r)
		return
	}
	uid := r.PathValue("uid")
	from := r.FormValue("from")
	if from == "" {
		from = r.URL.Query().Get("from")
	}
	etag := r.FormValue("etag")
	done := r.FormValue("done") != "off" && r.FormValue("done") != ""
	obj, err := c.find(r.Context(), uid)
	switch {
	case notFoundErr(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, s.unavailableNotice(c, c.recordPath(uid)+"/tick", err)))
		return
	}
	// One row for every copy: which copy is done is the sheet's question, and
	// the sheet is a page of its own (s-tasks-16) — not a tick on the spot.
	if lc, linked := s.linkedOf(r.Context(), c, uid); linked && len(lc.others) > 0 && done {
		s.redirect(w, r, c.recordPath(uid)+"/done?"+url.Values{"from": {from}}.Encode())
		return
	}
	if etag == "" {
		etag = obj.ETag
	}
	obj.ETag = etag
	sent, wrote, err := s.setTaskDone(r.Context(), c, obj, done)
	if err != nil {
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, obj, s.writeFailure(c, "PUT", obj.Path, err)))
		return
	}
	// The mark the list holds until its collection is read again (Р-42): the
	// version the mark wrote, so the full tick takes the mark off again.
	if done && !taskDone(sent) {
		// A repeating task done goes on to its next time and stays open: the
		// row it stood in holds no mark (А2).
		c.sess.ForgetTicked(c.conn.ID, c.col.Path, uid)
	} else if done {
		c.sess.NoteTicked(c.conn.ID, c.col.Path, uid, wrote, s.now())
	} else {
		c.sess.ForgetTicked(c.conn.ID, c.col.Path, uid)
	}
	if left := s.closeSubtasks(r.Context(), c, uid); left != nil && done {
		s.writePage(w, r, http.StatusOK, s.cardAnswer(r, c, uid, nil, *left))
		return
	}
	// Without the live layer the tick moves to the list the row stood in
	// (C-5): with it, the answer is that list, the zone main.
	back := r.FormValue("back")
	if back == "" {
		back = r.URL.Query().Get("back")
	}
	if back = tickBack(back, from, c); back == "" {
		back = doneBack(c, uid, from)
	}
	if !render.WantsFragment(r) {
		s.redirect(w, r, back)
		return
	}
	s.writePage(w, r, http.StatusOK, s.taskTickAnswer(w, r, c, back))
}

// tickBack is the list a tick came back to: the address it carries when it
// is one of this Carrel's tasks lists, else the one from says.
func tickBack(back, from string, c *collectionCtx) string {
	if back == "" {
		return ""
	}
	u, err := url.Parse(back)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Fragment != "" {
		return ""
	}
	p := u.EscapedPath()
	if p != "/app/tasks" && !strings.HasPrefix(p, "/app/tasks/"+url.PathEscape(c.conn.ID)+"/") {
		return ""
	}
	if strings.Contains(p, "..") || strings.Contains(p, "//") {
		return ""
	}
	if u.RawQuery != "" {
		return p + "?" + u.RawQuery
	}
	return p
}

// taskTickAnswer is the list a tick came from, drawn again from its own
// address: the list of one collection as kindListPage draws it, the combined
// one as combinedPage does.
func (s *Server) taskTickAnswer(w http.ResponseWriter, r *http.Request, c *collectionCtx, back string) any {
	get := r.Clone(r.Context())
	get.Method, get.Form, get.PostForm = http.MethodGet, nil, nil
	if u, err := url.Parse(back); err == nil {
		if p, err := url.PathUnescape(u.EscapedPath()); err == nil {
			u.Path = p
		}
		get.URL = u
	}
	if get.URL.Path == "/app/tasks" {
		if page, err := s.combinedPage(get, c.sess, s.catalogOf(c.ctx, c.sess), recordKinds["tasks"]); err == nil {
			return page
		}
		return s.tasksList(get, c)
	}
	page, ok := s.kindListPage(w, get, c)
	if !ok {
		return s.tasksList(get, c)
	}
	return page
}

// markTaskDone marks a task done as Mark done does — the Done box alone, the
// rest as the server holds it, with the version read — and says whether it
// is done now: one that repeats goes on to its next time and stays open
// (А2).
func (s *Server) markTaskDone(ctx context.Context, c *collectionCtx, obj *model.Object) (bool, error) {
	if taskDone(obj) {
		return true, nil
	}
	sent, _, err := s.setTaskDone(ctx, c, obj, true)
	if err != nil {
		return false, err
	}
	return taskDone(sent), nil
}

// setTaskDone writes the Done box of a task — done or open, the rest of the
// record as the server holds it (Р-10, Р-42) — and answers the record the
// write left and the version it wrote. A repeating task set done goes on to
// its next time and stays open (А2).
func (s *Server) setTaskDone(ctx context.Context, c *collectionCtx, obj *model.Object, done bool) (*model.Object, string, error) {
	have, alarms, err := s.currentValues(c, obj)
	if err != nil {
		return nil, "", err
	}
	want := formValues{}
	for k, v := range have {
		want[k] = append([]string(nil), v...)
	}
	want["done"] = []string{""}
	if done {
		want["done"] = []string{"on"}
	}
	ch := s.buildChange(c, obj, alarms, have, want, time.Now())
	if len(ch.errors) > 0 {
		return nil, "", errMarkDone
	}
	if len(ch.ops) == 0 && !ch.alarmsChanged {
		return obj, obj.ETag, nil
	}
	etag := obj.ETag
	sent, fault, err := s.applyChecked(c, obj, ch, have, want)
	switch {
	case err != nil:
		return nil, "", err
	case fault != nil:
		return nil, "", errMarkDone
	}
	sent.ETag = etag
	wrote, err := c.updated(ctx, sent)
	if err != nil {
		return nil, "", err
	}
	sent.ETag = ""
	c.noteWrite(sent.Path, sent)
	return sent, wrote, nil
}

// errMarkDone is a task the Done box could not be written to as it is.
var errMarkDone = markDoneError("the task could not be marked done as it is")

type markDoneError string

func (e markDoneError) Error() string { return string(e) }

// linkedTick is the tick of a linked task's row in the combined list: the
// sheet of its copies (s-tasks-16), by the POST the tick already makes.
func (s *Server) linkedTick(from origin, segment, uid string) view.Action {
	return view.Action{ID: "task.done", Label: "Mark done", Method: "POST", Enabled: true,
		Href: s.postQuery(from.recordPath(segment, uid)+"/done", url.Values{"from": {"all"}})}
}

// editViaCopies sends Edit of a linked record's page to «Which copy to
// edit?» (s-contacts-32) instead of its form. (From v0.2.249 to v0.2.255
// the pages led past the sheets, which the client did not draw yet — the
// owner's decision of 15.10.2026; the client draws them since v0.4.42 and
// v0.4.43.)
func (s *Server) editViaCopies(c *collectionCtx, uid string, actions []view.Action) {
	for i := range actions {
		if actions[i].ID == "record.edit" {
			actions[i].Href = s.route(c.recordPath(uid) + "/copies")
		}
	}
}
