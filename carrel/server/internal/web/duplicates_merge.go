package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/dupes"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// A merge on the server (S-16) is one address: GET shows what will be
// written, what deleted and what the kept record gains; POST does it. The
// page and its confirmation name the group (group=), the kept member by its
// place in the group (into=), the answers to the questions (choice.<PROP>=
// the merge's option index), the values left out (drop.<PROP>=the value,
// dupes.ValueKey) and the version of every member shown (v.<place>=). A
// member that changed between the two is not merged over: the person
// confirmed what they saw. The page asks nothing (from-typecase note 117
// p. 3, s-dup-2, -4): the questions are the group card's, answered there or
// when it was linked.
//
// The order is the safety. The kept record is written with If-Match and read
// back; only a write the server kept whole lets the others go, each deleted
// with its own If-Match, and the first refusal stops the rest. Nothing is
// rolled back: undoing the write would lose what was merged into it.

// mergeMember is one member of the group as read for the merge.
type mergeMember struct {
	place int // in the group's refs
	ref   sealed.RecordRef
	c     *collectionCtx
	obj   *model.Object
}

func (m mergeMember) label() string {
	return mergeTitle(m.c, m.obj) + " · " + string(m.c.stamp())
}

func mergeTitle(c *collectionCtx, obj *model.Object) string {
	switch c.spec.kind {
	case view.KindContact:
		return contactName(obj)
	case view.KindNote:
		return noteTitle(cal.Text(obj, "SUMMARY"), cal.Description(obj))
	default:
		return titleOr(cal.Text(obj, "SUMMARY"), "Untitled "+c.spec.noun)
	}
}

// mergeRead is a group read fresh from its servers.
type mergeRead struct {
	st      dupState
	g       dupGroup
	members []mergeMember
	target  int // in members; -1 when none can be kept
	down    []view.Notice
}

// readMerge reads every member of the group named by the request. A member
// its server says is not there leaves the group silently; a server that does
// not answer is a notice, and its member is not gone (S-16).
func (s *Server) readMerge(r *http.Request, sess *session.Session) (mergeRead, *view.Notice) {
	mr := mergeRead{st: s.readDuplicates(sess, s.catalogOf(r.Context(), sess), true), target: -1}
	g, ok := mr.st.group(r.FormValue("group"))
	if !ok {
		return mr, &view.Notice{
			Role: view.NoticeAlert, Title: "This group is not among the loaded records",
			Body: "The lists it came from are no longer loaded, or a record in it changed. Nothing was written. Open the lists again, then the duplicates.",
		}
	}
	mr.g = g
	spec := recordKinds[segmentOf(g.kind)]
	var gone []sealed.RecordRef
	for i, ref := range g.refs {
		c, ok := s.collectionOf(r.Context(), sess, spec, ref.AccountID, ref.Col)
		if !ok {
			gone = append(gone, ref)
			continue
		}
		obj, err := c.find(r.Context(), ref.UID)
		switch {
		case notFoundErr(err):
			gone = append(gone, ref)
		case err != nil:
			mr.down = append(mr.down, s.unavailableNotice(c, s.mergeHref(g.id, -1, nil), err))
		default:
			mr.members = append(mr.members, mergeMember{place: i, ref: ref, c: c, obj: obj})
		}
	}
	if len(gone) > 0 {
		s.forgetMembers(sess, "", gone)
	}
	into, err := strconv.Atoi(r.FormValue("into"))
	if err != nil {
		into = -1
	}
	for i, m := range mr.members {
		if m.c.col.ReadOnly {
			continue
		}
		if mr.target < 0 || m.place == into {
			mr.target = i
		}
	}
	return mr, nil
}

// forgetMembers takes records out of every linked group, and a group left
// with one member is dissolved.
func (s *Server) forgetMembers(sess *session.Session, what string, refs []sealed.RecordRef) {
	key, _ := sess.DataKey()
	drop := map[sealed.RecordRef]bool{}
	for _, r := range refs {
		drop[r] = true
	}
	detail := ""
	if what != "" {
		detail = strconv.Itoa(len(refs))
	}
	_ = s.users.EditDuplicates(sess.AccountID(), key, what, detail, func(d *sealed.Duplicates) error {
		var linked []sealed.LinkedGroup
		for _, g := range d.Linked {
			var kept []sealed.RecordRef
			for _, m := range g.Members {
				if !drop[m] {
					kept = append(kept, m)
				}
			}
			if len(kept) >= 2 {
				g.Members = kept
				linked = append(linked, g)
			}
		}
		d.Linked = linked
		return nil
	})
}

func (s *Server) mergeHref(group string, into int, extra url.Values) string {
	q := url.Values{"group": {group}}
	if into >= 0 {
		q.Set("into", strconv.Itoa(into))
	}
	for k, v := range extra {
		q[k] = v
	}
	return s.postQuery("/app/duplicates/merge", q)
}

// picksOf are the values chosen on the card a merge came from: each
// property's member by its place in the group (pick.<PROP>=; Дб9).
func picksOf(r *http.Request, mr mergeRead) map[string]sealed.RecordRef {
	out := map[string]sealed.RecordRef{}
	_ = readForm(r)
	for k, v := range r.Form {
		prop, ok := strings.CutPrefix(k, "pick.")
		if !ok || len(v) == 0 {
			continue
		}
		if n, err := strconv.Atoi(v[0]); err == nil && n >= 0 && n < len(mr.g.refs) {
			out[strings.ToUpper(prop)] = mr.g.refs[n]
		}
	}
	return out
}

func choicesOf(r *http.Request) map[string]int {
	out := map[string]int{}
	_ = readForm(r)
	for k, v := range r.Form {
		prop, ok := strings.CutPrefix(k, "choice.")
		if !ok || len(v) == 0 {
			continue
		}
		if n, err := strconv.Atoi(v[0]); err == nil {
			out[strings.ToUpper(prop)] = n
		}
	}
	return out
}

// dropsOf are the values the card unticked (drop.<PROP>=the value): not
// carried into the merged record.
func dropsOf(r *http.Request) map[string][]string {
	out := map[string][]string{}
	_ = readForm(r)
	for k, v := range r.Form {
		if prop, ok := strings.CutPrefix(k, "drop."); ok {
			out[strings.ToUpper(prop)] = v
		}
	}
	return out
}

// keptAnswers are what the card answered, as the address of the merge with
// another member kept carries them: each value by its member's place
// (pick.<PROP>=) — a merge's own option index depends on the member kept —
// and the values unticked.
func keptAnswers(refs []sealed.RecordRef, picks map[string]sealed.RecordRef, drops map[string][]string) url.Values {
	q := url.Values{}
	for p, ref := range picks {
		if at := slices.Index(refs, ref); at >= 0 {
			q.Set("pick."+p, strconv.Itoa(at))
		}
	}
	for p, keys := range drops {
		for _, k := range keys {
			q.Add("drop."+p, k)
		}
	}
	return q
}

func (mr mergeRead) others() []mergeMember {
	var out []mergeMember
	for i, m := range mr.members {
		if i != mr.target {
			out = append(out, m)
		}
	}
	return out
}

// mergeBlocked is why this merge cannot be written now, or "".
func (mr mergeRead) mergeBlocked() string {
	switch {
	case len(mr.down) > 0:
		return "A server holding a member did not answer. Nothing is merged while a member cannot be read."
	case len(mr.members) < 2:
		return "Fewer than two of these records are still there, so there is nothing to merge."
	case mr.target < 0:
		return "Every member is in a read-only collection."
	}
	refs := make([]sealed.RecordRef, len(mr.members))
	for i, m := range mr.members {
		refs[i] = m.ref
	}
	return mergeBlock(mr.st.blob, refs)
}

var calUnescape = strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)

// valueText is a value as the page names it: a photo or anything long by
// where it comes from, the rest as written.
func valueText(calendar bool, prop string, v model.RawValue, from mergeMember) string {
	t := v.Text
	if calendar {
		t = calUnescape.Replace(t)
	}
	if prop == "PHOTO" || prop == "ATTACH" || len(t) > 120 {
		return prop + " (from " + string(from.c.stamp()) + ")"
	}
	return t
}

func gainLine(calendar bool, g dupes.Gain, from mergeMember) string {
	v := valueText(calendar, g.Prop, g.Value, from)
	if strings.HasPrefix(v, g.Prop+" (") {
		return v
	}
	name := g.Prop
	keys := make([]string, 0, len(g.Value.Params))
	for k := range g.Value.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "VALUE" || k == "ENCODING" {
			continue
		}
		name += ";" + k + "=" + g.Value.Params[k]
	}
	// The value says itself; only what shows no value (a photo) is told by
	// where it comes from (s-dup-2, Дб15).
	return name + ": " + v
}

// mergePlan is the merged record and the page that shows it.
func (s *Server) mergePlan(sess *session.Session, mr mergeRead, choices map[string]int, picks map[string]sealed.RecordRef, drops map[string][]string) (*model.Object, view.DuplicatesMergePage) {
	page := view.DuplicatesMergePage{Shell: s.buildShell(sess, "Merge on the server"), GroupID: mr.g.id}
	// The circle of the top bar is the screen's it came from (s-dup-2, -4,
	// -5): the records compared, how fresh.
	page.Top.Refresh = s.duplicatesRefresh(sess, "")
	page.Rail = view.Rail{Nav: s.navRows(sess, mr.st.blob, "duplicates"), About: s.aboutAction(), Davloom: s.davloomMark(sess)}
	// The merge stands on the same ground as the screen it came from: every
	// collection compared (s-dup-2, -4, -5: «12 / 12»; Дб20).
	page.Rail.Sections = dupSources(mr.st, "")
	page.Notices = append(page.Notices, mr.down...)
	back := view.Action{ID: "duplicates.merge.cancel", Label: "Cancel", Href: s.route("/app/duplicates"), Method: "GET", Enabled: true}
	confirm := view.Action{ID: "duplicates.merge.confirm", Label: "Write the merge and delete the rest", Method: "POST", Danger: true}
	if mr.target >= 0 {
		t := mr.members[mr.target]
		page.Target = s.member(mr.st, mr.g.kind, t.ref)
		page.Target.Title = text(mergeTitle(t.c, t.obj))
		// Whom the merge is of, and how many records (s-dup-2, Дб13).
		page.Subtitle = page.Target.Title + text(" · "+plural(len(mr.members), "record"))
	}
	if reason := mr.mergeBlocked(); reason != "" {
		confirm.Reason = text(reason)
		page.Warning = view.Notice{Role: view.NoticeAlert, Title: "Nothing can be merged now", Body: text(reason)}
		page.Actions = []view.Action{confirm, back}
		return nil, page
	}

	target, others := mr.members[mr.target], mr.others()
	objs := make([]*model.Object, len(others))
	for i, o := range others {
		objs[i] = o.obj
	}
	// A linked group's answers are the merge's defaults: asked once (S-16);
	// what was chosen on the card the merge came from goes over them (Дб9).
	// A question is named as the card asks it; the merge names a time —
	// when or due — When and a note's text DESCRIPTION.
	linked := mr.st.linked(mr.g.id)
	prefs := map[string]sealed.RecordRef{}
	for p, ref := range linked.Prefs {
		prefs[mergeProp(p)] = ref
	}
	for p, ref := range picks {
		prefs[mergeProp(p)] = ref
	}
	gone := map[string][]string{}
	for p, keys := range linked.Dropped {
		gone[p] = keys
	}
	for p, keys := range drops {
		gone[p] = keys
	}
	if len(prefs) > 0 {
		if _, probe, err := dupes.Merge(target.obj, objs, nil); err == nil {
			all := append([]mergeMember{target}, others...)
			// The member chosen holds no value: the property is left out
			// (Дб7).
			for p, ref := range prefs {
				if _, answered := choices[p]; answered {
					continue
				}
				for _, m := range all {
					if p != dupes.When && m.ref == ref && len(m.obj.PropText(p)) == 0 {
						choices[p] = dupes.Leave
					}
				}
			}
			for _, qn := range probe.Questions {
				ref, ok := prefs[qn.Prop]
				if _, answered := choices[qn.Prop]; answered || !ok {
					continue
				}
				for i, o := range qn.Options {
					if all[o.From].ref == ref {
						choices[qn.Prop] = i
					}
				}
			}
		}
	}
	merged, plan, err := dupes.MergeKeeping(target.obj, objs, choices, gone)
	if err != nil {
		confirm.Reason = text("These records could not be put together: " + err.Error())
		page.Warning = view.Notice{Role: view.NoticeAlert, Title: "Nothing can be merged", Body: confirm.Reason}
		page.Actions = []view.Action{confirm, back}
		return nil, page
	}
	calendar := target.obj.IsCalendar()
	from := func(i int) mergeMember {
		if i == 0 {
			return target
		}
		return others[i-1]
	}

	// The answers go with the confirmation, as the page used them: the
	// merge is written as it was shown.
	q := url.Values{}
	for _, qn := range plan.Questions {
		if n, ok := choices[qn.Prop]; ok && n >= 0 && n < len(qn.Options) {
			q.Set("choice."+qn.Prop, strconv.Itoa(n))
		}
	}
	// A property left out goes with the confirmation too (Дб7).
	for p, n := range choices {
		if n == dupes.Leave {
			q.Set("choice."+p, strconv.Itoa(n))
		}
	}
	for p, keys := range gone {
		for _, k := range keys {
			q.Add("drop."+p, k)
		}
	}
	for _, m := range mr.members {
		q.Set("v."+strconv.Itoa(m.place), m.obj.ETag)
	}

	// The plan, each part under its rubric (s-dup-2, -4; Дб14, Дб15).
	page.StaysNote = text(mergeTitle(target.c, target.obj) + " there is rewritten with the values you chose.")
	for _, o := range others {
		d := s.member(mr.st, mr.g.kind, o.ref)
		d.Title = text(mergeTitle(o.c, o.obj))
		page.Deleted = append(page.Deleted, d)
	}
	for _, g := range plan.Gains {
		page.Gains = append(page.Gains, text(gainLine(calendar, g, from(g.From))))
	}
	if plan.Time > 0 {
		// What the time is made of, from whom (the owner's words of
		// 03.11.2026), as «2 reminders from the others» beside it.
		page.Gains = append(page.Gains, text("the time from "+from(plan.Time).label()+": start, end, repetition, added and skipped days, rewritten occurrences"))
	}
	if plan.Alarms > 0 {
		page.Gains = append(page.Gains, text(plural(plan.Alarms, "reminder")+" from the others"))
	}
	for _, l := range plan.Left {
		page.NotCarried = append(page.NotCarried, text(gainLine(calendar, dupes.Gain{Prop: l.Prop, Value: l.Value}, target)+" — left out, as you chose"))
	}
	if plan.Dropped > 0 {
		// The kept record's own, by its name, as s-dup-4 says those of a
		// deleted series (the owner's words of 03.11.2026).
		page.NotCarried = append(page.NotCarried, text(fmt.Sprintf("%s of %s, which %s to its old time and %s with it",
			plural(plan.Dropped, "rewritten occurrence"), target.label(), verbs(plan.Dropped, "belongs", "belong"), verbs(plan.Dropped, "goes", "go"))))
	}
	for i := 1; i <= len(others); i++ {
		if n := plan.Instances[i]; n > 0 {
			// The verb agrees with the count (s-dup-4, Дб18): «1 rewritten
			// occurrence …, which belongs to its series and goes with it».
			page.NotCarried = append(page.NotCarried, text(fmt.Sprintf("%s of %s, which %s to its series and %s with it",
				plural(n, "rewritten occurrence"), others[i-1].label(), verbs(n, "belongs", "belong"), verbs(n, "goes", "go"))))
		}
	}
	// The plan is said, not alarmed (s-dup-2, -4; Дб16): the button that
	// deletes is the alarm.
	said := "The other record is deleted."
	if len(others) > 1 {
		said = fmt.Sprintf("The other %d records are deleted.", len(others))
	}
	page.Warning = view.Notice{Role: view.NoticeInfo, Body: text(said + " This cannot be undone.")}
	confirm.Enabled, confirm.Href = true, s.mergeHref(mr.g.id, target.place, q)
	page.Actions = []view.Action{confirm, back}
	// Where it stays: a segment of the sources (s-dup-2), the kept one on,
	// another the same page with it kept. A group with a read-only member
	// is not merged at all (mergeBlocked), so every source can be chosen.
	for _, m := range mr.members {
		a := view.Action{ID: "duplicates.merge.into", Label: text(string(m.c.stamp())), Method: "GET", Enabled: true, On: m.place == target.place,
			Href: s.mergeHref(mr.g.id, m.place, keptAnswers(mr.g.refs, picks, drops))}
		page.Stays = append(page.Stays, a)
	}
	return merged, page
}

func (s *Server) getDuplicatesMerge(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	mr, missing := s.readMerge(r, sess)
	if missing != nil {
		s.writePage(w, r, http.StatusOK, s.lostGroupPage(sess, mr, *missing))
		return
	}
	_, page := s.mergePlan(sess, mr, choicesOf(r), picksOf(r, mr), dropsOf(r))
	s.writePage(w, r, http.StatusOK, page)
}

func (s *Server) lostGroupPage(sess *session.Session, mr mergeRead, n view.Notice) view.DuplicatesMergePage {
	page := view.DuplicatesMergePage{Shell: s.buildShell(sess, "Merge on the server"), Warning: n}
	// The circle of the top bar is the screen's it came from (s-dup-2, -4,
	// -5): the records compared, how fresh.
	page.Top.Refresh = s.duplicatesRefresh(sess, "")
	page.Rail = view.Rail{Nav: s.navRows(sess, mr.st.blob, "duplicates"), About: s.aboutAction(), Davloom: s.davloomMark(sess),
		Sections: dupSources(mr.st, "")}
	page.Actions = []view.Action{{ID: "duplicates.back", Label: "Back to duplicates", Href: s.route("/app/duplicates"), Method: "GET", Enabled: true}}
	return page
}

// postDuplicatesMerge writes a confirmed merge in the order of S-16.
func (s *Server) postDuplicatesMerge(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	mr, missing := s.readMerge(r, sess)
	if missing != nil {
		s.writePage(w, r, http.StatusOK, s.lostGroupPage(sess, mr, *missing))
		return
	}
	merged, page := s.mergePlan(sess, mr, choicesOf(r), nil, dropsOf(r))
	if merged == nil {
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	shown := func(n view.Notice) {
		page.Notices = append(page.Notices, n)
		s.writePage(w, r, http.StatusOK, page)
	}
	for _, m := range mr.members {
		if v := r.FormValue("v." + strconv.Itoa(m.place)); v != m.obj.ETag {
			shown(view.Notice{
				Role: view.NoticeAlert, Title: "A record changed since it was shown",
				Body: text(m.label() + " is not the version this page showed. Nothing was written and nothing deleted; look at the merge again."),
			})
			return
		}
	}

	ctx := r.Context()
	target, others := mr.members[mr.target], mr.others()
	kept := target.c
	uid := target.ref.UID
	if err := kept.update(ctx, merged); err != nil {
		n := s.writeFailure(kept, "PUT", target.obj.Path, err)
		n.Body = "Nothing was written and nothing deleted."
		if dav.IsStatus(err, http.StatusPreconditionFailed) {
			n.Title, n.Body = "The kept record changed on its server", "It changed after this page read it. Nothing was written and nothing deleted; look at the merge again."
		}
		shown(n)
		return
	}
	got, err := kept.find(ctx, uid)
	if err != nil {
		merged.ETag = ""
		kept.noteWrite(merged.Path, merged)
		s.mergeResult(w, r, sess, mr, nil, others, view.Notice{
			Role: view.NoticeAlert, Title: "Written, but nothing was deleted",
			Body: "The merged record could not be read back to check it, so the others were kept. Look at it, then delete them yourself if it holds everything.",
		})
		return
	}
	kept.noteWrite(got.Path, got)
	if loss := writeLoss(kept.conn.ID, merged, got, sess.Losses(), false); loss != nil {
		s.mergeResult(w, r, sess, mr, nil, others, view.Notice{
			Role: view.NoticeAlert, Title: "Written, but nothing was deleted",
			Body: text("The server of " + collectionLabel(kept.col) + " did not keep " + lossSaid(loss) +
				". The others stay, so nothing is lost; delete them yourself if the kept record is enough."),
		})
		return
	}
	// Before anything is deleted, what pointed at the others is made to point
	// at the kept record: a task or a note made from a person's timeline is
	// tied to the card by its UID alone, and a deleted card's UID names
	// nothing (relink.go). Done first so that a delete refused halfway still
	// leaves every link on a record that exists.
	gone := make([]string, 0, len(others))
	for _, o := range others {
		gone = append(gone, o.ref.UID)
	}
	rep := s.relink(ctx, sess, s.catalogOf(r.Context(), sess), gone, uid)
	var deleted []mergeMember
	for i, o := range others {
		if err := o.c.remove(ctx, o.obj.Path, o.obj.ETag); err != nil {
			title, done := "Merged, but nothing was deleted:", ""
			if len(deleted) > 0 {
				title, done = "Merged, but not everything was deleted:", plural(len(deleted), "record")+" deleted; "
			}
			n := moveFailure(o.c, title, "DELETE", o.obj.Path, err)
			n.Body = text(done + mergeTitle(o.c, o.obj) + " refused, the rest were not tried.")
			if dav.IsStatus(err, http.StatusPreconditionFailed) {
				n.Body = text(done + o.label() + " changed after it was read and was kept, the rest were not tried.")
			}
			if n.Details != nil {
				n.Details.Lines = append(n.Details.Lines, rep.lines()...)
			}
			s.mergeResult(w, r, sess, mr, deleted, others[i:], n)
			return
		}
		o.c.noteWrite(o.obj.Path, nil)
		// A link to a record merged away opens the kept one (Б41).
		s.followLinks(sess, placeOf(o.c, o.ref.UID), kept, uid)
		deleted = append(deleted, o)
	}
	s.forgetDeleted(sess, mr.g.kind, deleted)
	if rep.nothing() {
		s.redirect(w, r, kept.recordPath(uid))
		return
	}
	// Something pointed at the records that are gone: what became of it is
	// said here, on the kept record, rather than lost behind a redirect.
	role := view.NoticeInfo
	if len(rep.skipped) > 0 || len(rep.unread) > 0 {
		role = view.NoticeAlert
	}
	// The card that stays, whole (s-dup-8, note 123 p. 16): the records
	// pointed at it anew are in its timeline; only what could not be
	// pointed is listed under the notice.
	n := view.Notice{Role: role, Title: "Merged.", Body: text("The others were deleted." + rep.sentence())}
	if len(rep.skipped) > 0 || len(rep.unread) > 0 {
		n.Details = &view.Diagnostic{Summary: "Linked records", Lines: rep.lines()}
	}
	card := s.recordPage(kept, uid, got, n)
	// The card that stays keeps the head of its kind's frame (s-dup-8: the
	// titles and the actions, no way back in the head): it is opened from
	// the duplicates screen, not from a list.
	if cp, ok := card.(view.ContactPage); ok {
		cp.Back = nil
		card = cp
	}
	if cp, ok := card.(view.ContactPage); ok && len(rep.rows) > 0 {
		rows := append(rep.rows, cp.Timeline...)
		count := len(rows)
		if cp.TimelineCount != nil {
			count = *cp.TimelineCount + len(rep.rows)
		}
		if len(rows) > 3 {
			rows = rows[:3]
		}
		cp.Timeline, cp.TimelineCount = rows, &count
		card = cp
	}
	s.writePage(w, r, http.StatusOK, card)
}

func (s *Server) forgetDeleted(sess *session.Session, kind view.Kind, deleted []mergeMember) {
	if len(deleted) == 0 {
		return
	}
	refs := make([]sealed.RecordRef, len(deleted))
	for i, d := range deleted {
		refs[i] = d.ref
	}
	s.forgetMembers(sess, "duplicates.merge", refs)
}

// mergeResult is a merge that did not end in one record: what was deleted and
// what was kept, said plainly, and the kept record one link away.
func (s *Server) mergeResult(w http.ResponseWriter, r *http.Request, sess *session.Session, mr mergeRead, deleted, left []mergeMember, n view.Notice) {
	s.forgetDeleted(sess, mr.g.kind, deleted)
	target := mr.members[mr.target]
	// What happened, under its rubric (s-dup-5, Дб19): the kept record, what
	// went, what is still there; what the server answered stays in Details.
	page := view.DuplicatesMergePage{Shell: s.buildShell(sess, "Merge on the server"), GroupID: mr.g.id, Warning: n}
	// The circle of the top bar is the screen's it came from (s-dup-2, -4,
	// -5): the records compared, how fresh.
	page.Top.Refresh = s.duplicatesRefresh(sess, "")
	page.Happened = append(page.Happened, text("Kept and rewritten: "+target.label()))
	for _, d := range deleted {
		page.Happened = append(page.Happened, text("Deleted: "+d.label()))
	}
	for _, l := range left {
		page.Happened = append(page.Happened, text("Still there: "+l.label()))
	}
	page.Subtitle = text(mergeTitle(target.c, target.obj) + " · " + plural(len(mr.members), "record"))
	page.Rail = view.Rail{Nav: s.navRows(sess, s.catalogOf(r.Context(), sess), "duplicates"), About: s.aboutAction(), Davloom: s.davloomMark(sess),
		Sections: dupSources(mr.st, "")}
	page.Target = s.member(mr.st, mr.g.kind, target.ref)
	kept := s.openThere(target.c, target.ref.UID, "Open the kept record")
	kept.Primary = true // s-dup-5
	page.Actions = []view.Action{
		kept,
		{ID: "duplicates.back", Label: "Back to duplicates", Href: s.route("/app/duplicates"), Method: "GET", Enabled: true},
	}
	s.writePage(w, r, http.StatusOK, page)
}
