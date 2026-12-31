package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// The six sheets of an album (C-5.10, step 2): Edit, Move, Copy, Delete,
// Add to album and Arrange. Edit changes the name and the colour mark;
// Move and Copy write the album into another collection that holds tasks;
// Delete removes the record alone; Add appends links to the materials;
// Arrange lays the links in another order. Every sheet belongs to an album
// alone: another UID, a task without Carrel's own field, or a collection
// that holds no tasks is 404.

// albumSheet is an album read for its sheet: the session's catalog, the
// record and its links.
type albumSheet struct {
	s    *Server
	sess *session.Session
	blob sealed.Blob
	o    origin
	c    *collectionCtx
	obj  *model.Object
	alb  album
}

// openAlbum opens /app/albums/{account}/{col}/{uid}/... for an album that
// lies in a collection holding tasks; anything else is 404.
func (s *Server) openAlbum(w http.ResponseWriter, r *http.Request) (*albumSheet, bool) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return nil, false
	}
	blob := s.catalogOf(r.Context(), sess)
	o, ok := albumOrigin(blob, r.PathValue("account"), r.PathValue("col"))
	if !ok {
		s.notFound(w, r)
		return nil, false
	}
	c, ok := s.collectionOf(r.Context(), sess, recordKinds["tasks"], o.conn.ID, o.col.Path)
	if !ok {
		s.notFound(w, r)
		return nil, false
	}
	obj, err := c.find(r.Context(), r.PathValue("uid"))
	if err != nil || !isAlbum(obj) {
		s.notFound(w, r)
		return nil, false
	}
	return &albumSheet{s: s, sess: sess, blob: blob, o: o, c: c, obj: obj, alb: albumOf(obj)}, true
}

// albumLinkKey names one link: the one spelling Add and Arrange send as the
// value of a material and the album's links are compared by.
func albumLinkKey(l albumLink) string {
	switch l.Kind {
	case albumLetter:
		return l.Kind + ":" + trimMid(l.Ref)
	case albumFile:
		return l.Kind + ":" + strings.TrimSuffix(strings.TrimSpace(l.Ref), "/")
	}
	return l.Kind + ":" + strings.TrimSpace(l.Ref)
}

// albumLinkValue is the link as Add and Arrange send it.
func albumLinkValue(l albumLink) string { return albumLinkKey(l) }

// parseAlbumLinkValue reads a value of Add or Arrange back: a kind and a
// reference, no other shape is a material.
func parseAlbumLinkValue(v string) (albumLink, bool) {
	kind, ref, ok := strings.Cut(v, ":")
	if !ok {
		return albumLink{}, false
	}
	ref = strings.TrimSpace(ref)
	switch kind {
	case albumRecord, albumCard:
		if ref == "" {
			return albumLink{}, false
		}
		return albumLink{Kind: kind, Ref: ref}, true
	case albumLetter:
		ref = trimMid(ref)
		if ref == "" {
			return albumLink{}, false
		}
		return albumLink{Kind: kind, Ref: ref}, true
	case albumFile:
		ref = strings.TrimSuffix(ref, "/")
		if ref == "" {
			return albumLink{}, false
		}
		return albumLink{Kind: kind, Ref: ref}, true
	}
	return albumLink{}, false
}

// albumLinkRaw is a link as the album's record holds it: a child link, with
// VALUE=URI for the references that are URIs (a card, a letter, a file).
func albumLinkRaw(l albumLink) model.RawValue {
	params := map[string]string{"RELTYPE": "CHILD"}
	switch l.Kind {
	case albumCard:
		params["VALUE"] = "URI"
		return model.RawValue{Text: "urn:uuid:" + l.Ref, Params: params}
	case albumLetter:
		params["VALUE"] = "URI"
		return model.RawValue{Text: "mid:" + trimMid(l.Ref), Params: params}
	case albumFile:
		params["VALUE"] = "URI"
		return model.RawValue{Text: strings.TrimSuffix(l.Ref, "/"), Params: params}
	}
	return model.RawValue{Text: l.Ref, Params: params}
}

// matAlbumLink is the link of a material found by a source, the way the
// album's record holds it.
func matAlbumLink(m albumMat) albumLink {
	switch {
	case m.letter != nil:
		return albumLink{Kind: albumLetter, Ref: trimMid(m.letter.MessageID)}
	case m.kind == view.KindFile:
		return albumLink{Kind: albumFile, Ref: strings.TrimSuffix(m.ent.Path, "/")}
	case m.kind == view.KindContact:
		return albumLink{Kind: albumCard, Ref: m.uid}
	}
	return albumLink{Kind: albumRecord, Ref: m.uid}
}

// albumSubject is «connection · collection / name» under the sheet's title.
func (a *albumSheet) albumSubject() string {
	return string(a.o.stamp()) + " / " + titleOr(a.alb.Title, "Untitled album")
}

// ---- Edit album (s-album-5) ----

// editSheet is the Edit album sheet: the name, the colour mark, Save and
// Cancel.
func (a *albumSheet) editSheet() view.AlbumEditSheet {
	address := albumRecordHref(a.o, a.alb.UID) + "/edit"
	colour := strings.ToLower(strings.TrimSpace(a.alb.Colour))
	if !inPalette(colour) {
		colour = string(collectionPalette[0])
	}
	rows := []view.FormRow{
		csrfField(a.sess),
		{Name: "name", Label: "Name", Kind: view.InputText, Value: text(a.alb.Title), Required: true},
		paletteRow(colour, "", "The mark goes on the album's row in the rail and its name line."),
	}
	return view.AlbumEditSheet{
		Title:   "Edit album",
		Subject: text(a.albumSubject()),
		Form:    focused(a.s.plainForm(address, "POST", rows...), "name"),
		Actions: []view.Action{
			{ID: "album.edit.save", Label: "Save", Method: "POST", Primary: true, Enabled: true, Submits: true},
			{ID: "album.edit.cancel", Label: "Cancel", Href: a.s.route(albumRecordHref(a.o, a.alb.UID)), Method: "GET", Enabled: true},
		},
	}
}

// getAlbumEdit is GET /app/albums/{account}/{col}/{uid}/edit.
func (s *Server) getAlbumEdit(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	s.writePage(w, r, http.StatusOK, a.editSheet())
}

// postAlbumEdit saves the name and the colour mark; every link and every
// other property stays. A refused or empty answer is the album's page with
// what happened.
func (s *Server) postAlbumEdit(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	refuse := func(body string) {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj,
			view.Notice{Role: view.NoticeAlert, Title: "The album was not changed", Body: text(body)}))
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		refuse("Type a name for the album.")
		return
	}
	colour := strings.ToLower(strings.TrimSpace(r.FormValue("colour")))
	switch {
	case inPalette(r.FormValue("colour")):
	case inPalette(a.alb.Colour):
		colour = strings.ToLower(strings.TrimSpace(a.alb.Colour))
	default:
		colour = string(collectionPalette[0])
	}
	doc, err := a.c.body(a.obj)
	var sent *model.Object
	if err == nil {
		sent, err = a.c.parse(a.obj.Path, a.obj.ETag, doc)
	}
	var patch *model.Patch
	if err == nil {
		patch, err = model.NewPatch(
			model.SetText{Prop: "SUMMARY", Value: cal.EscapeText(name)},
			model.SetText{Prop: albumColourProp, Value: colour},
		)
	}
	if err == nil {
		err = patch.Apply(sent)
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	etag, err := a.c.updated(r.Context(), sent)
	if err != nil {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, s.writeFailure(a.c, "PUT", a.obj.Path, err)))
		return
	}
	sent.ETag = etag
	a.c.noteWrite(sent.Path, sent)
	s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
}

// ---- Move and Copy album (s-album-18, -8) ----

// placeSheet is the Move or the Copy sheet: the places of the albums rail
// (collections that hold tasks and hold an album), the current one closed
// as «already there»; for a copy a place already holding an album of this
// name is closed the same way.
func (a *albumSheet) placeSheet(r *http.Request, copying bool, to string) view.AlbumPlaceSheet {
	address := albumRecordHref(a.o, a.alb.UID) + "/move"
	verb := "Move"
	if copying {
		address = albumRecordHref(a.o, a.alb.UID) + "/copy"
		verb = "Copy"
	}
	title := titleOr(a.alb.Title, "Untitled album")
	sheet := view.AlbumPlaceSheet{
		Copy:    copying,
		Title:   text(verb + " album"),
		Subject: text(title + " · from " + string(a.o.stamp())),
		Rubric:  "Write into",
	}
	rd := a.s.readAlbums(r.Context(), a.sess, a.blob)
	picker := view.TargetPicker{Field: "to"}
	chosen := ""
	for _, spot := range albumSpots(a.sess, a.blob) {
		value := moveValue(spot.conn.ID, spot.col.Path)
		opt := view.TargetOption{
			ID:     a.s.postQuery(address, url.Values{"to": {value}}),
			Label:  text(connLabel(spot.conn) + " · " + collectionLabel(spot.col)),
			Stamp:  view.Stamp(connLabel(spot.conn)),
			Colour: catalogColour(spot.col),
			Value:  value,
		}
		taken := false
		if copying {
			for _, al := range rd.albums[placeKey(spot.conn.ID, spot.col.Path)] {
				if titleOr(al.Title, "Untitled album") == title {
					taken = true
					break
				}
			}
		}
		switch {
		case spot.conn.ID == a.o.conn.ID && spot.col.Path == a.o.col.Path:
			opt.ReadOnly, opt.Reason, opt.Here = true, "already there", true
		case taken:
			opt.ReadOnly, opt.Reason, opt.Here = true, "already there", true
		case spot.col.ReadOnly:
			opt.ReadOnly, opt.Reason = true, "read-only"
		default:
			opt.Href = opt.ID
		}
		if to != "" && value == to && !opt.ReadOnly {
			chosen = value
		}
		picker.Options = append(picker.Options, opt)
	}
	if chosen == "" {
		for _, opt := range picker.Options {
			if !opt.ReadOnly {
				chosen = opt.Value
				break
			}
		}
	}
	confirm := view.Action{ID: "album.move.confirm", Label: "Move", Method: "POST", Primary: true, Enabled: true, Submits: true}
	if copying {
		confirm.ID, confirm.Label = "album.copy.confirm", "Copy"
	}
	if chosen == "" {
		reason := "There is nowhere to move the album."
		if copying {
			reason = "There is nowhere to copy the album."
		}
		confirm.Enabled, confirm.Reason = false, text(reason)
	} else {
		picker.Chosen = a.s.postQuery(address, url.Values{"to": {chosen}})
		confirm.Href = picker.Chosen
	}
	sheet.Target = picker
	sheet.Form = view.Form{Action: a.s.route(address), Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(a.sess)}}}}
	cancel := view.Action{ID: "album.move.cancel", Label: "Cancel", Href: a.s.route(albumRecordHref(a.o, a.alb.UID)), Method: "GET", Enabled: true}
	if copying {
		cancel.ID = "album.copy.cancel"
	}
	sheet.Actions = []view.Action{confirm, cancel}
	return sheet
}

// getAlbumMove is GET /app/albums/{account}/{col}/{uid}/move.
func (s *Server) getAlbumMove(w http.ResponseWriter, r *http.Request) {
	s.getAlbumPlaceSheet(w, r, false)
}

// getAlbumCopy is GET /app/albums/{account}/{col}/{uid}/copy.
func (s *Server) getAlbumCopy(w http.ResponseWriter, r *http.Request) {
	s.getAlbumPlaceSheet(w, r, true)
}

func (s *Server) getAlbumPlaceSheet(w http.ResponseWriter, r *http.Request, copying bool) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if !copying && a.c.col.ReadOnly {
		s.notFound(w, r)
		return
	}
	s.writePage(w, r, http.StatusOK, a.placeSheet(r, copying, strings.TrimSpace(r.URL.Query().Get("to"))))
}

// postAlbumMove is POST /app/albums/{account}/{col}/{uid}/move.
func (s *Server) postAlbumMove(w http.ResponseWriter, r *http.Request) {
	s.postAlbumPlace(w, r, false)
}

// postAlbumCopy is POST /app/albums/{account}/{col}/{uid}/copy.
func (s *Server) postAlbumCopy(w http.ResponseWriter, r *http.Request) {
	s.postAlbumPlace(w, r, true)
}

// postAlbumPlace writes the album into the chosen collection: a move puts
// the same UID there and deletes the original once the copy is there; a
// copy gets a UID of its own and leaves the original alone.
func (s *Server) postAlbumPlace(w http.ResponseWriter, r *http.Request, copying bool) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	if !copying && a.c.col.ReadOnly {
		s.notFound(w, r)
		return
	}
	nothing := "The album was not moved"
	if copying {
		nothing = "The album was not copied"
	}
	refuse := func(body string) {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj,
			view.Notice{Role: view.NoticeAlert, Title: text(nothing), Body: text(body)}))
	}
	to := strings.TrimSpace(r.FormValue("to"))
	account, colPath, ok := parseAlbumInto(to)
	if !ok {
		refuse("Choose a collection for the album.")
		return
	}
	conn, hasConn := a.blob.Connection(account)
	col, hasCol := a.blob.Collection(account, colPath)
	if !hasConn || !hasCol || conn.Feed || col.Gone {
		refuse("Choose a collection for the album.")
		return
	}
	if !col.Has(view.KindTask) {
		refuse("That collection no longer holds tasks.")
		return
	}
	if account == a.o.conn.ID && colPath == a.o.col.Path {
		refuse("The album is already here.")
		return
	}
	if col.ReadOnly {
		refuse("The server granted no write access to that collection.")
		return
	}
	ctx := r.Context()
	destO := origin{conn: conn, col: col}
	if copying {
		rd := s.readAlbums(ctx, a.sess, a.blob)
		title := titleOr(a.alb.Title, "Untitled album")
		for _, al := range rd.albums[placeKey(account, colPath)] {
			if titleOr(al.Title, "Untitled album") == title {
				refuse("That collection already holds an album with this name.")
				return
			}
		}
	}
	dest, ok := s.collectionOf(ctx, a.sess, recordKinds["tasks"], account, colPath)
	if !ok {
		s.notFound(w, r)
		return
	}
	uid := a.alb.UID
	if !copying {
		if _, err := dest.find(ctx, uid); err == nil {
			refuse(collectionLabel(dest.col) + " already holds a record with this UID: the same record, or a copy made earlier.")
			return
		}
	}
	doc, err := a.c.body(a.obj)
	var sent *model.Object
	if err == nil {
		sent, err = a.c.parse(a.obj.Path, "", doc)
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if copying {
		fresh, uerr := model.NewUID()
		if uerr == nil {
			sent, uerr = cal.SetUID(sent, fresh)
		}
		if uerr != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		dst := strings.TrimSuffix(dest.col.Path, "/") + "/" + fresh + dest.spec.ext
		sent.Path, sent.ETag = dst, ""
		if err := dest.create(ctx, dst, sent); err != nil {
			s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, s.writeFailure(dest, "PUT", dst, err)))
			return
		}
		if got, gerr := dest.find(ctx, fresh); gerr == nil {
			dest.noteWrite(got.Path, got)
		} else {
			dest.noteWrite(dst, sent)
		}
		s.redirect(w, r, albumRecordHref(destO, fresh))
		return
	}
	dst := strings.TrimSuffix(dest.col.Path, "/") + "/" + path.Base(a.obj.Path)
	sent.Path, sent.ETag = dst, ""
	if err := dest.place(ctx, dst, sent); err != nil {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, s.writeFailure(dest, "PUT", dst, err)))
		return
	}
	if got, gerr := dest.find(ctx, uid); gerr == nil {
		dest.noteWrite(got.Path, got)
	} else {
		dest.noteWrite(dst, sent)
	}
	if err := a.c.remove(ctx, a.obj.Path, a.obj.ETag); err != nil {
		n := view.Notice{
			Role:  view.NoticeAlert,
			Title: "Moved, but the original could not be deleted",
			Body:  text("The album is in " + collectionLabel(dest.col) + " now. Delete the original yourself once the server lets you."),
			Actions: []view.Action{{
				ID: "album.open", Label: "Open it there", Href: s.route(albumRecordHref(destO, uid)), Method: "GET", Enabled: true,
			}},
		}
		n.Details = s.writeFailure(a.c, "DELETE", a.obj.Path, err).Details
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, n))
		return
	}
	a.c.noteWrite(a.obj.Path, nil)
	s.redirect(w, r, albumRecordHref(destO, uid))
}

// ---- Delete album (s-album-7) ----

// deleteSheet is the Delete album sheet: what goes with the record and
// what stays in the collections.
func (a *albumSheet) deleteSheet() view.AlbumDeleteSheet {
	address := albumRecordHref(a.o, a.alb.UID) + "/delete"
	return view.AlbumDeleteSheet{
		Title:   "Delete album",
		Subject: text(a.albumSubject()),
		Warning: text(fmt.Sprintf("The album goes with its %s. Carrel keeps no copy: this cannot be undone.", plural(len(a.alb.Links), "link"))),
		Note:    "The materials stay in their collections.",
		Form:    a.s.plainForm(address, "POST", csrfField(a.sess)),
		Actions: []view.Action{
			{ID: "album.delete.confirm", Label: "Delete", Method: "POST", Danger: true, Enabled: true, Submits: true},
			{ID: "album.delete.cancel", Label: "Cancel", Href: a.s.route(albumRecordHref(a.o, a.alb.UID)), Method: "GET", Enabled: true},
		},
	}
}

// getAlbumDelete is GET /app/albums/{account}/{col}/{uid}/delete.
func (s *Server) getAlbumDelete(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	s.writePage(w, r, http.StatusOK, a.deleteSheet())
}

// postAlbumDelete removes the album's record; the materials stay in their
// collections, and the section says what left.
func (s *Server) postAlbumDelete(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	if err := a.c.remove(r.Context(), a.obj.Path, a.obj.ETag); err != nil {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, s.writeFailure(a.c, "DELETE", a.obj.Path, err)))
		return
	}
	title := titleOr(a.alb.Title, "Untitled album")
	a.c.noteWrite(a.obj.Path, nil)
	s.linksGone(a.sess, placeOf(a.c, a.alb.UID))
	sayOnNextPage(a.sess, "Album “"+title+"” deleted.")
	s.redirect(w, r, "/app/albums")
}

// ---- Arrange album (s-album-19) ----

// arrangeSheet is the Arrange sheet: the materials in the album's own
// order, the links that name none of them left out and the rest untouched.
func (s *Server) getAlbumArrange(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	address := albumRecordHref(a.o, a.alb.UID) + "/arrange"
	tf := s.timeFor(a.sess)
	sheet := view.AlbumArrangeSheet{
		Title:   "Arrange album",
		Subject: text(a.albumSubject()),
		Rubric:  "In this order",
		Form:    s.plainForm(address, "POST", csrfField(a.sess)),
		Actions: []view.Action{
			{ID: "album.arrange.apply", Label: "Apply", Method: "POST", Primary: true, Enabled: true, Submits: true},
			{ID: "album.arrange.cancel", Label: "Cancel", Href: s.route(albumRecordHref(a.o, a.alb.UID)), Method: "GET", Enabled: true},
		},
	}
	for _, m := range s.albumMatsNow(r.Context(), a.sess, a.blob, tf, a.alb.Links) {
		sheet.Rows = append(sheet.Rows, view.AlbumArrangeRow{Item: s.matItem(tf, m), Value: albumLinkValue(matAlbumLink(m))})
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// arrangedLink is one material link of the record while the album is laid
// in another order: its key and the value it came from.
type arrangedLink struct {
	key      string
	link     albumLink
	fromLink bool // held by a LINK; it becomes a child link once the order is applied
	raw      model.RawValue
}

// postAlbumArrange lays the materials the request names first, in its
// order, and keeps the rest in the album's order. A material held by a LINK
// becomes a child link; relations that name no material stay where they
// are, after the materials.
func (s *Server) postAlbumArrange(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	var want []string
	seenWant := map[string]bool{}
	for _, v := range r.PostForm["m"] {
		l, ok := parseAlbumLinkValue(v)
		if !ok {
			continue
		}
		k := albumLinkKey(l)
		if seenWant[k] {
			continue
		}
		seenWant[k] = true
		want = append(want, k)
	}
	if len(want) == 0 {
		s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
		return
	}
	var mats []arrangedLink
	var relOther, linkOther []model.RawValue
	for _, v := range a.obj.Prop("RELATED-TO") {
		if !strings.EqualFold(paramOf(v, "RELTYPE"), "CHILD") {
			relOther = append(relOther, v)
			continue
		}
		ref := strings.TrimSpace(v.Text)
		if ref == "" {
			relOther = append(relOther, v)
			continue
		}
		kind := albumRecord
		if strings.EqualFold(paramOf(v, "VALUE"), "URI") {
			kind, ref = albumTarget(ref)
		}
		l := albumLink{Kind: kind, Ref: ref}
		mats = append(mats, arrangedLink{key: albumLinkKey(l), link: l, raw: v})
	}
	hasLinkMats := false
	for _, v := range a.obj.Prop("LINK") {
		if !strings.EqualFold(paramOf(v, "LINKREL"), "related") {
			linkOther = append(linkOther, v)
			continue
		}
		ref := strings.TrimSpace(v.Text)
		if ref == "" {
			linkOther = append(linkOther, v)
			continue
		}
		kind, ref := albumTarget(ref)
		l := albumLink{Kind: kind, Ref: ref}
		hasLinkMats = true
		mats = append(mats, arrangedLink{key: albumLinkKey(l), link: l, fromLink: true, raw: v})
	}
	used := make([]bool, len(mats))
	order := make([]arrangedLink, 0, len(mats))
	for _, k := range want {
		for i, m := range mats {
			if used[i] || m.key != k {
				continue
			}
			used[i] = true
			order = append(order, m)
			break
		}
	}
	for i, m := range mats {
		if !used[i] {
			order = append(order, m)
		}
	}
	changed := false
	for i := range order {
		if order[i].key != mats[i].key || order[i].fromLink != mats[i].fromLink {
			changed = true
			break
		}
	}
	if !changed && !hasLinkMats {
		s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
		return
	}
	rel := make([]model.RawValue, 0, len(order)+len(relOther))
	for _, m := range order {
		if m.fromLink {
			rel = append(rel, albumLinkRaw(m.link))
		} else {
			rel = append(rel, m.raw)
		}
	}
	rel = append(rel, relOther...)
	ops := []model.PatchOp{model.SetRaw{Prop: "RELATED-TO", Values: rel}}
	if hasLinkMats {
		ops = append(ops, model.SetRaw{Prop: "LINK", Values: linkOther})
	}
	doc, err := a.c.body(a.obj)
	var sent *model.Object
	if err == nil {
		sent, err = a.c.parse(a.obj.Path, a.obj.ETag, doc)
	}
	var patch *model.Patch
	if err == nil {
		patch, err = model.NewPatch(ops...)
	}
	if err == nil {
		err = patch.Apply(sent)
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	etag, err := a.c.updated(r.Context(), sent)
	if err != nil {
		s.writePage(w, r, http.StatusOK, s.albumPage(r, a.sess, a.blob, a.o, a.obj, s.writeFailure(a.c, "PUT", a.obj.Path, err)))
		return
	}
	sent.ETag = etag
	a.c.noteWrite(sent.Path, sent)
	s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
}
