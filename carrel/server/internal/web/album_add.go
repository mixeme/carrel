package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/file"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Add to album (C-5.10, s-album-9): the materials of the ticked collections,
// the file storages and the mailbox folders that the album does not hold
// yet, gathered now rather than by a fanout, with a word and a source to
// narrow them. The ticked rows travel under add= and the POST puts them
// last in the album's links; nothing in the materials changes.

// albumAddMost is how many materials the sheet lists at most: the newest
// first.
const albumAddMost = 100

// albumAddColCode is a collection as the Add sheet's address names it.
func albumAddColCode(connID, path string) string { return "col:" + connID + ":" + path }

// albumAddMailCode is a folder of a mailbox as the Add sheet's address
// names it.
func albumAddMailCode(mailboxID, folder string) string { return "mail:" + mailboxID + ":" + folder }

// albumAddQueryString is the query of the Add sheet for a source and a word.
func albumAddQueryString(sel, word string) string {
	q := url.Values{}
	if sel != "" {
		q.Set("c", sel)
	}
	if word != "" {
		q.Set("q", word)
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// albumAddHref is the sheet's address with a source and a word.
func (s *Server) albumAddHref(address, sel, word string) string {
	return s.route(address) + albumAddQueryString(sel, word)
}

// albumAddSource is one source in the Add sheet's tree.
type albumAddSource struct {
	code   string
	label  string
	colour view.Colour
	src    fanout.Source
}

// albumAddGroup is one head of the tree — a connection or a mailbox — with
// its sources: the collections, the file storage, the folders.
type albumAddGroup struct {
	head    view.AlbumSourceRow
	sources []albumAddSource
}

// albumAddTrees is the sources of the Add sheet in the catalog's order: the
// ticked collections and every live file storage of each connection, and
// the folders of each mailbox.
func (s *Server) albumAddTrees(a *albumSheet) []albumAddGroup {
	ticked := map[string]*collectionSource{}
	for _, cs := range s.tickedCollections(a.sess, a.blob) {
		ticked[cs.id] = cs
	}
	var tree []albumAddGroup
	for _, conn := range a.blob.Connections {
		if conn.Feed {
			continue
		}
		grp := albumAddGroup{head: view.AlbumSourceRow{Label: text(connLabel(conn)), Head: true, Icon: "i-server"}}
		for _, col := range a.blob.CollectionsOf(conn.ID) {
			if col.Gone {
				continue
			}
			id := conn.ID + ":" + col.Path
			cs := ticked[id]
			if cs == nil {
				if !col.Has(view.KindFile) {
					continue
				}
				cs = s.openSource(a.sess, id, conn, col)
				cs.kinds = []view.Kind{view.KindFile}
			}
			grp.sources = append(grp.sources, albumAddSource{
				code:   albumAddColCode(conn.ID, col.Path),
				label:  collectionLabel(col),
				colour: catalogColour(col),
				src:    cs,
			})
		}
		if len(grp.sources) > 0 {
			tree = append(tree, grp)
		}
	}
	for _, m := range s.mailboxesOf(a.sess, a.blob) {
		grp := albumAddGroup{head: view.AlbumSourceRow{Label: text(m.Name()), Head: true, Icon: "i-mail"}}
		for _, folder := range mailFolders(m) {
			grp.sources = append(grp.sources, albumAddSource{
				code:   albumAddMailCode(m.ID, folder),
				label:  folderLabel(m, folder),
				colour: view.Colour(m.Colour),
				src:    &mailFolderSource{s: s, sess: a.sess, m: m, folder: folder, recent: true},
			})
		}
		if len(grp.sources) > 0 {
			tree = append(tree, grp)
		}
	}
	return tree
}

// albumMatOf reads one found item as a material of the sheet: what lies in
// an album alone and cannot be added to it (another album) is left out.
func (s *Server) albumMatOf(tf timeFmt, blob sealed.Blob, it fanout.Item) (albumMat, bool) {
	switch {
	case it.Letter != nil:
		mb, ok := blob.Mailbox(it.Letter.Account)
		if !ok || trimMid(it.Letter.MessageID) == "" {
			return albumMat{}, false
		}
		return albumMat{letter: it.Letter, mb: mb, at: it.Letter.Date}, true
	case it.Kind == view.KindFile:
		if it.Path == "" {
			return albumMat{}, false
		}
		e := file.Entry{Path: it.Path, Name: it.FileName, Dir: it.FileDir, Size: it.FileSize,
			Modified: it.FileModified, Items: it.FileItems}
		var segs []string
		if addr, ok := albumFileAddrOf(blob, it.Path); ok {
			segs = addr.segs
		}
		return albumMat{kind: view.KindFile, ent: e, from: originOf(blob, it), segs: segs, at: e.Modified}, true
	case it.Object == nil:
		return albumMat{}, false
	case it.Kind == view.KindContact:
		return albumMat{kind: view.KindContact, obj: it.Object, uid: it.UID, from: originOf(blob, it),
			at: changedAt(it.Object, tf.tz)}, true
	case it.Kind == view.KindTask && isAlbum(it.Object):
		return albumMat{}, false
	case it.Kind == view.KindEvent || it.Kind == view.KindTask || it.Kind == view.KindNote:
		return albumMat{kind: it.Kind, obj: it.Object, uid: it.UID, from: originOf(blob, it),
			at: timelineWhen(it.Kind, it.Object, tf.tz)}, true
	}
	return albumMat{}, false
}

// addSheet is the Add to album sheet as its address asks it.
func (s *Server) addSheet(r *http.Request, a *albumSheet) view.AlbumAddSheet {
	address := albumRecordHref(a.o, a.alb.UID) + "/add"
	q := r.URL.Query()
	word := strings.TrimSpace(q.Get("q"))
	sel := q.Get("c")
	tickedSet := map[string]bool{}
	for _, v := range q["add"] {
		if l, ok := parseAlbumLinkValue(v); ok {
			tickedSet[albumLinkKey(l)] = true
		}
	}
	tree := s.albumAddTrees(a)
	known := map[string]bool{}
	for _, grp := range tree {
		for _, src := range grp.sources {
			known[src.code] = true
		}
	}
	allOn := sel == "" || !known[sel]
	rail := []view.AlbumSourceRow{{Label: "All", Href: s.albumAddHref(address, "", word), On: allOn}}
	var ask []fanout.Source
	for _, grp := range tree {
		rail = append(rail, grp.head)
		for _, src := range grp.sources {
			rail = append(rail, view.AlbumSourceRow{
				Label: text(src.label), Href: s.albumAddHref(address, src.code, word),
				On: src.code == sel, Colour: src.colour, Depth: 1,
			})
			if sel != "" && known[sel] && src.code != sel {
				continue
			}
			ask = append(ask, src.src)
		}
	}
	results := make([][]fanout.Item, len(ask))
	var wg sync.WaitGroup
	for i, src := range ask {
		wg.Add(1)
		go func(i int, src fanout.Source) {
			defer wg.Done()
			found, err := fanout.AskingKind(src.ID(), func() ([]fanout.Item, error) {
				return src.Run(r.Context(), fanout.Query{Text: word})
			})
			if err != nil && !errors.Is(err, fanout.ErrIncomplete) {
				return
			}
			results[i] = found
		}(i, src)
	}
	wg.Wait()

	tf := s.timeFor(a.sess)
	have := map[string]bool{}
	for _, l := range a.alb.Links {
		have[albumLinkKey(l)] = true
	}
	var mats []albumMat
	for _, items := range results {
		for _, it := range items {
			m, ok := s.albumMatOf(tf, a.blob, it)
			if !ok {
				continue
			}
			k := albumLinkKey(matAlbumLink(m))
			if have[k] {
				continue
			}
			have[k] = true
			mats = append(mats, m)
		}
	}
	albumNewestFirst(mats)
	if len(mats) > albumAddMost {
		mats = mats[:albumAddMost]
	}
	rows := make([]view.AlbumAddRow, 0, len(mats))
	ticked := 0
	for _, m := range mats {
		v := albumLinkValue(matAlbumLink(m))
		on := tickedSet[v]
		if on {
			ticked++
		}
		rows = append(rows, view.AlbumAddRow{Item: s.matItem(tf, m), Value: v, Ticked: on})
	}
	var filterRows []view.FormRow
	if sel != "" {
		filterRows = append(filterRows, view.FormRow{Name: "c", Kind: view.InputHidden, Value: text(sel)})
	}
	filterRows = append(filterRows, view.FormRow{Name: "q", Label: "Filter by word", Kind: view.InputText, Value: text(word)})
	filter := s.filterForm(address, word, filterRows...)

	confirm := view.Action{ID: "album.add.confirm", Label: "Add", Method: "POST", Primary: true, Enabled: ticked > 0, Submits: true}
	if ticked > 0 {
		confirm.Label = text("Add " + strconv.Itoa(ticked))
	} else {
		confirm.Reason = text("Tick the materials to add.")
	}
	cancel := view.Action{ID: "album.add.cancel", Label: "Cancel", Href: s.route(albumRecordHref(a.o, a.alb.UID)), Method: "GET", Enabled: true}
	return view.AlbumAddSheet{
		Title:   "Add to album",
		Filter:  *filter,
		Rail:    rail,
		Groups:  []view.AlbumAddGroup{{Rubric: "Found", Count: len(rows), Rows: rows}},
		Form:    s.plainForm(address+albumAddQueryString(sel, word), "POST", csrfField(a.sess)),
		Actions: []view.Action{confirm, cancel},
	}
}

// getAlbumAdd is GET /app/albums/{account}/{col}/{uid}/add.
func (s *Server) getAlbumAdd(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	s.writePage(w, r, http.StatusOK, s.addSheet(r, a))
}

// postAlbumAdd appends the ticked materials to the album's links, in the
// order they were sent; a value that names no material, a duplicate and a
// material the album holds already are skipped.
func (s *Server) postAlbumAdd(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	have := map[string]bool{}
	for _, l := range a.alb.Links {
		have[albumLinkKey(l)] = true
	}
	var added []albumLink
	for _, v := range r.PostForm["add"] {
		l, ok := parseAlbumLinkValue(v)
		if !ok {
			continue
		}
		k := albumLinkKey(l)
		if have[k] {
			continue
		}
		have[k] = true
		added = append(added, l)
	}
	if len(added) == 0 {
		s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
		return
	}
	rel := append([]model.RawValue(nil), a.obj.Prop("RELATED-TO")...)
	for _, l := range added {
		rel = append(rel, albumLinkRaw(l))
	}
	doc, err := a.c.body(a.obj)
	var sent *model.Object
	if err == nil {
		sent, err = a.c.parse(a.obj.Path, a.obj.ETag, doc)
	}
	var patch *model.Patch
	if err == nil {
		patch, err = model.NewPatch(model.SetRaw{Prop: "RELATED-TO", Values: rel})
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
