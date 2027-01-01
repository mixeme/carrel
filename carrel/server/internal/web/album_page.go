package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/provider/file"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The album's page (C-5.10; s-album-1, -2, -3, -20): the album's links lead
// down to their materials, and nothing in the materials changes. The materials
// are gathered by a fanout over the ticked collections, the mailboxes'
// folders and the file storages, and are shown as a board of kinds, a mosaic,
// or a list by date.

// albumTask is the fanout of one album's materials.
type albumTask struct {
	*fanout.Task
	account, col, uid string
	// page is the album's address; place is the album's place in the albums
	// rail (empty — the combined row).
	page, place string
	// linksKey names the album's links the fanout was started for: a kept
	// fanout of another set of links is no answer for this album.
	linksKey string
}

func albumOwner(at *albumTask) pollOwner {
	return pollOwner{
		page:       at.page,
		again:      withQuery(at.page, "again", "1"),
		againLabel: "Look again",
		what:       "album",
		polled:     true,
		found:      func(n int) string { return plural(n, "record") },
	}
}

// keptAlbumTask is this session's newest fanout of the album with these
// links: a fanout started before the links changed is not this album's answer.
func keptAlbumTask(sess *session.Session, account, col, uid, linksKey string) *albumTask {
	for _, t := range sess.Tasks() {
		if at, ok := t.(*albumTask); ok && at.account == account && at.col == col && at.uid == uid && at.linksKey == linksKey {
			return at
		}
	}
	return nil
}

// albumLinksKey names the set of an album's links, in their order: what a
// kept fanout is matched against (keptAlbumTask).
func albumLinksKey(links []albumLink) string {
	var b strings.Builder
	for _, l := range links {
		b.WriteString(albumLinkKey(l))
		b.WriteByte(0)
	}
	return b.String()
}

// albumKey names one found material in the fanout: a record by its place and
// UID, a letter by its folder and UID, a file by its server path.
func albumKey(it fanout.Item) string {
	switch {
	case it.Letter != nil:
		return "m:" + it.Letter.Account + ":" + it.Letter.Folder + ":" + strconv.FormatUint(uint64(it.Letter.UID), 10)
	case it.Kind == view.KindFile:
		return "f:" + it.AccountID + ":" + it.Col + ":" + it.Path
	}
	return "r:" + string(it.Kind) + ":" + it.AccountID + ":" + it.Col + ":" + it.UID
}

// trimMid compares Message-IDs with their angle brackets aside: a link may
// carry them and so may the letter's own header.
func trimMid(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "<")
	return strings.TrimSuffix(s, ">")
}

// albumFileAddr is a file link read against the file collections: the
// collection it lies in, its server path and the path under the collection.
type albumFileAddr struct {
	account, colPath string
	path             string // server path, without a trailing slash
	segs             []string
}

func albumFileAddrOf(blob sealed.Blob, ref string) (albumFileAddr, bool) {
	u, err := url.Parse(ref)
	if err != nil || u.Path == "" || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
		return albumFileAddr{}, false
	}
	p := strings.TrimSuffix(u.Path, "/")
	if p == "" {
		return albumFileAddr{}, false
	}
	for _, col := range blob.Collections {
		if col.Gone || !col.Has(view.KindFile) {
			continue
		}
		conn, ok := blob.Connection(col.AccountID)
		if !ok || conn.Feed {
			continue
		}
		if u.Host != "" {
			cu, err := url.Parse(conn.Server)
			if err != nil || !strings.EqualFold(cu.Host, u.Host) {
				continue
			}
		}
		root := strings.TrimSuffix(fileRoot(conn, col), "/")
		if root != "" && p != root && !strings.HasPrefix(p, root+"/") {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		var segs []string
		if rel != "" {
			segs = strings.Split(rel, "/")
		}
		return albumFileAddr{account: conn.ID, colPath: col.Path, path: p, segs: segs}, true
	}
	return albumFileAddr{}, false
}

// albumSource asks one collection for the materials of the album that lie in
// it: the records by their UIDs among all kinds the collection holds, the
// cards by their UIDs, the files by the addresses the links name.
type albumSource struct {
	*collectionSource
	records map[string]bool
	cards   map[string]bool
	files   map[string]bool // server paths under this collection
}

// Run asks the collection for each of its kinds, side by side and each under
// a slot of the fanout's ceiling, as the timeline's source does.
func (as *albumSource) Run(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
	c := as.collectionSource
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
				return as.askKind(ctx, k, q)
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

// askKind is one kind under one slot. A kind the album has no link for asks
// nobody.
func (as *albumSource) askKind(ctx context.Context, k view.Kind, q fanout.Query) ([]fanout.Item, error) {
	c := as.collectionSource
	switch k {
	case view.KindContact:
		if len(as.cards) == 0 {
			return nil, nil
		}
	case view.KindFile:
		if len(as.files) == 0 {
			return nil, nil
		}
	default:
		if len(as.records) == 0 {
			return nil, nil
		}
	}
	release, err := fanout.Slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	switch k {
	case view.KindContact:
		found, err := c.contacts(ctx, fanout.Query{})
		for i := range found {
			if !as.cards[found[i].UID] {
				found[i] = fanout.Item{}
			}
		}
		return found, err
	case view.KindFile:
		if c.files == nil {
			return nil, nil
		}
		paths := make([]string, 0, len(as.files))
		for p := range as.files {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		var out []fanout.Item
		for _, p := range paths {
			e, err := c.files.Stat(ctx, p)
			if err != nil {
				if file.NotFound(err) {
					continue // the material is gone: it does not enter the album
				}
				return nil, err
			}
			out = append(out, fanout.Item{AccountID: c.conn.ID, Col: c.col.Path, Path: e.Path, ETag: e.ETag,
				Kind: view.KindFile, FileName: e.Name, FileSize: e.Size, FileModified: e.Modified,
				FileDir: e.Dir, FileItems: e.Items})
		}
		return out, nil
	default:
		found, err := c.records(ctx, k, fanout.Query{})
		for i := range found {
			if !as.records[found[i].UID] {
				found[i] = fanout.Item{}
			}
		}
		return found, err
	}
}

// albumKindsOf are the kinds of records a collection may be asked for: all
// kinds it holds (C-5.10: every kind of the ticked collections).
func albumKindsOf(col sealed.Collection) []view.Kind {
	var out []view.Kind
	for _, k := range col.Kinds {
		switch k {
		case view.KindContact, view.KindEvent, view.KindTask, view.KindNote, view.KindFile:
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// albumMailSources are the folders of the mailboxes asked for the letters of
// the album's mid: links (M-6).
func (s *Server) albumMailSources(sess *session.Session, blob sealed.Blob, mids []string) []fanout.Source {
	var out []fanout.Source
	for _, m := range s.mailboxesOf(sess, blob) {
		for _, folder := range mailFolders(m) {
			out = append(out, &mailFolderSource{s: s, sess: sess, m: m, folder: folder, mids: mids})
		}
	}
	return out
}

// albumSources are the sources an album asks: the ticked collections (all
// their kinds), the file storages the links name, and the mailboxes' folders
// when the album links to letters.
func (s *Server) albumSources(sess *session.Session, blob sealed.Blob, links []albumLink) []fanout.Source {
	recs, cards := map[string]bool{}, map[string]bool{}
	var mids []string
	filesByPlace := map[string]map[string]bool{}
	for _, l := range links {
		switch l.Kind {
		case albumRecord:
			recs[l.Ref] = true
		case albumCard:
			cards[l.Ref] = true
		case albumLetter:
			mids = append(mids, trimMid(l.Ref))
		case albumFile:
			a, ok := albumFileAddrOf(blob, l.Ref)
			if !ok {
				continue
			}
			key := placeKey(a.account, a.colPath)
			if filesByPlace[key] == nil {
				filesByPlace[key] = map[string]bool{}
			}
			filesByPlace[key][a.path] = true
		}
	}
	var sources []fanout.Source
	inSources := map[string]bool{}
	for _, cs := range s.tickedCollections(sess, blob) {
		key := placeKey(cs.conn.ID, cs.col.Path)
		src := &albumSource{collectionSource: cs, records: recs, cards: cards, files: filesByPlace[key]}
		src.kinds = albumKindsOf(cs.col)
		if len(src.kinds) == 0 {
			continue
		}
		inSources[key] = true
		sources = append(sources, src)
	}
	// A file storage the album links into is asked even when no list of files
	// is ticked: the link itself names the storage.
	for _, col := range blob.Collections {
		if col.Gone || !col.Has(view.KindFile) {
			continue
		}
		key := placeKey(col.AccountID, col.Path)
		if inSources[key] || len(filesByPlace[key]) == 0 {
			continue
		}
		conn, ok := blob.Connection(col.AccountID)
		if !ok || conn.Feed {
			continue
		}
		cs := s.openSource(sess, conn.ID+":"+col.Path, conn, col)
		src := &albumSource{collectionSource: cs, records: recs, cards: cards, files: filesByPlace[key]}
		src.kinds = []view.Kind{view.KindFile}
		sources = append(sources, src)
	}
	if len(mids) > 0 {
		sources = append(sources, s.albumMailSources(sess, blob, mids)...)
	}
	return sources
}

// startAlbum starts the fanout of an album over its sources.
func (s *Server) startAlbum(sess *session.Session, blob sealed.Blob, links []albumLink) (*albumTask, error) {
	id, err := user.NewTaskID()
	if err != nil {
		return nil, err
	}
	opts := s.searchOptions(sess)
	opts.Finished = nil // an album's fanout is not a query of the history
	opts.Key = albumKey
	ft, err := fanout.Start(id, fanout.Query{}, s.albumSources(sess, blob, links), opts)
	if err != nil {
		return nil, err
	}
	return &albumTask{Task: ft}, nil
}

// albumMat is one material of an album as the poll found it: the record, the
// file or the letter itself, the place it lies in, and the day it stands by.
type albumMat struct {
	kind   view.Kind // empty for a letter
	letter *fanout.Letter
	mb     sealed.Mailbox
	obj    *model.Object
	ent    file.Entry
	uid    string
	from   origin
	segs   []string
	at     time.Time
}

// originOf is where a found item lies.
func originOf(blob sealed.Blob, it fanout.Item) origin {
	o := origin{}
	o.conn, _ = blob.Connection(it.AccountID)
	o.col, _ = blob.Collection(it.AccountID, it.Col)
	o.conn.ID, o.col.Path = it.AccountID, it.Col
	return o
}

// albumMats resolves the album's links in their order against what the poll
// found: a material that was not found does not enter the album.
func (s *Server) albumMats(tf timeFmt, blob sealed.Blob, links []albumLink, items []fanout.Item) []albumMat {
	var out []albumMat
	for _, l := range links {
		switch l.Kind {
		case albumRecord:
			for _, it := range items {
				if it.Object == nil || it.UID != l.Ref ||
					(it.Kind != view.KindEvent && it.Kind != view.KindTask && it.Kind != view.KindNote) {
					continue
				}
				out = append(out, albumMat{kind: it.Kind, obj: it.Object, uid: it.UID, from: originOf(blob, it),
					at: timelineWhen(it.Kind, it.Object, tf.tz)})
				break
			}
		case albumCard:
			for _, it := range items {
				if it.Object == nil || it.UID != l.Ref || it.Kind != view.KindContact {
					continue
				}
				out = append(out, albumMat{kind: view.KindContact, obj: it.Object, uid: it.UID, from: originOf(blob, it),
					at: changedAt(it.Object, tf.tz)})
				break
			}
		case albumLetter:
			want := trimMid(l.Ref)
			for _, it := range items {
				if it.Letter == nil || trimMid(it.Letter.MessageID) != want {
					continue
				}
				mb, ok := blob.Mailbox(it.Letter.Account)
				if !ok {
					continue
				}
				out = append(out, albumMat{letter: it.Letter, mb: mb, at: it.Letter.Date})
				break
			}
		case albumFile:
			a, ok := albumFileAddrOf(blob, l.Ref)
			if !ok {
				continue
			}
			for _, it := range items {
				if it.Kind != view.KindFile || it.AccountID != a.account || it.Col != a.colPath ||
					strings.TrimSuffix(it.Path, "/") != a.path {
					continue
				}
				e := file.Entry{Path: it.Path, Name: it.FileName, Dir: it.FileDir, Size: it.FileSize,
					Modified: it.FileModified, Items: it.FileItems}
				out = append(out, albumMat{kind: view.KindFile, ent: e, from: originOf(blob, it), segs: a.segs, at: e.Modified})
				break
			}
		}
	}
	return out
}

// albumMatsNow asks the album's sources right away and resolves its links
// against what they found: the sheets that need the materials now (Arrange)
// cannot wait for a fanout.
func (s *Server) albumMatsNow(ctx context.Context, sess *session.Session, blob sealed.Blob, tf timeFmt, links []albumLink) []albumMat {
	var items []fanout.Item
	for _, src := range s.albumSources(sess, blob, links) {
		found, err := fanout.AskingKind(src.ID(), func() ([]fanout.Item, error) {
			return src.Run(ctx, fanout.Query{})
		})
		if err != nil && !errors.Is(err, fanout.ErrIncomplete) {
			continue
		}
		items = append(items, found...)
	}
	return s.albumMats(tf, blob, links, items)
}

// joinDots joins the non-empty parts of a line with « · ».
func joinDots(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func matColour(m albumMat) view.Colour {
	if m.letter != nil {
		return view.Colour(m.mb.Colour)
	}
	return catalogColour(m.from.col)
}

func matStamp(m albumMat) view.Stamp {
	if m.letter != nil {
		return view.Stamp(m.mb.Name() + " · " + folderLabel(m.mb, m.letter.Folder))
	}
	return m.from.stamp()
}

// albumPaperSources are the album's sources as its paper names them
// (s-album-14): each connection with its collections, each mailbox with its
// folders — «nextcloud · Личный, Контакты · home · Inbox · files · Files».
func albumPaperSources(blob sealed.Blob, sources []fanout.SourceStatus) string {
	var order []string
	names := map[string][]string{}
	for _, st := range sources {
		if st.State != view.SourceDone && st.State != view.SourceEmpty {
			continue
		}
		var host, name string
		if rest, ok := strings.CutPrefix(st.ID, "mail:"); ok {
			mid, folder, _ := strings.Cut(rest, ":")
			if mb, ok := blob.Mailbox(mid); ok {
				host, name = mb.Name(), folderLabel(mb, folder)
			}
		} else {
			account, path, _ := strings.Cut(st.ID, ":")
			if conn, ok := blob.Connection(account); ok {
				if col, ok := blob.Collection(account, path); ok {
					host, name = connLabel(conn), collectionLabel(col)
				}
			}
		}
		if host == "" {
			continue
		}
		if _, seen := names[host]; !seen {
			order = append(order, host)
		}
		names[host] = append(names[host], name)
	}
	parts := make([]string, 0, len(order))
	for _, host := range order {
		parts = append(parts, host+" · "+strings.Join(names[host], ", "))
	}
	return strings.Join(parts, " · ")
}

func (s *Server) matHref(m albumMat) string {
	switch {
	case m.letter != nil:
		return s.route(s.letterHref(m.mb, m.letter.Folder, imap.UID(m.letter.UID)))
	case m.kind == view.KindFile:
		return s.route(fileHref(m.from.conn.ID, m.from.col.Path, "", m.segs, m.ent.Dir))
	}
	return s.route(m.from.recordPath(segmentOf(m.kind), m.uid))
}

func matContactDetail(o *model.Object) string {
	return joinDots(firstValue(o, "TEL"), structured(firstValue(o, "ORG")))
}

func matEventDetail(tf timeFmt, o *model.Object) string {
	var parts []string
	if tm, err := cal.TimingOf(o, tf.tz); err == nil && !tm.Start.IsZero() {
		if tm.AllDay {
			parts = append(parts, "all day")
		} else {
			parts = append(parts, tf.clock(tm.Start))
		}
	}
	if place := cal.Text(o, "LOCATION"); place != "" {
		parts = append(parts, place)
	}
	if n := peopleCount(o); n != "" {
		parts = append(parts, string(n))
	}
	return strings.Join(parts, " · ")
}

func matNoteParts(o *model.Object) (title, excerpt string) {
	body := cal.Description(o)
	title = noteTitle(cal.Text(o, "SUMMARY"), body)
	return title, noteExcerpt(body, title)
}

func matTitle(m albumMat) string {
	switch {
	case m.letter != nil:
		return titleOr(m.letter.Topic, "(no topic)")
	case m.kind == view.KindContact:
		return contactName(m.obj)
	case m.kind == view.KindEvent:
		return titleOr(cal.Text(m.obj, "SUMMARY"), "Untitled event")
	case m.kind == view.KindTask:
		return titleOr(cal.Text(m.obj, "SUMMARY"), "Untitled task")
	case m.kind == view.KindNote:
		title, _ := matNoteParts(m.obj)
		return title
	case m.kind == view.KindFile:
		return m.ent.Name
	}
	return ""
}

// matFolder is the name of the folder a file lies in: the last folder of its
// path, else the collection itself.
func matFolder(m albumMat) string {
	if n := len(m.segs); n > 1 {
		return m.segs[n-2]
	}
	return collectionLabel(m.from.col)
}

func matFileSize(m albumMat) string {
	if m.ent.Dir || m.ent.Size <= 0 {
		return ""
	}
	return string(formatSize(m.ent.Size))
}

func matFileItems(m albumMat) string {
	if m.ent.Items != nil {
		return plural(*m.ent.Items, "item")
	}
	return ""
}

func matLetterFrom(l *fanout.Letter) string {
	if name := headerName(l.From); name != "" {
		return name
	}
	return strings.TrimSpace(l.From)
}

// matFace is the material in the face of its kind (Board, Mosaic).
func (s *Server) matFace(tf timeFmt, sess *session.Session, m albumMat) view.AlbumMaterial {
	mat := view.AlbumMaterial{Kind: m.kind, Href: s.matHref(m), Colour: matColour(m)}
	switch {
	case m.letter != nil:
		mat.Letter, mat.Kind = true, ""
		mat.From = text(matLetterFrom(m.letter))
		if !m.letter.Date.IsZero() {
			mat.Date = text(tf.numDate(m.letter.Date))
		}
		mat.Topic = text(titleOr(m.letter.Topic, "(no topic)"))
	case m.kind == view.KindContact:
		name := contactName(m.obj)
		av := avatarFor(m.uid, name)
		mat.Title = text(name)
		mat.Detail = text(matContactDetail(m.obj))
		mat.Avatar = &av
	case m.kind == view.KindEvent:
		mat.Title = text(matTitle(m))
		if tm, err := cal.TimingOf(m.obj, tf.tz); err == nil && !tm.Start.IsZero() {
			local := tm.Start.In(tf.tz)
			mat.Day = text(strconv.Itoa(local.Day()))
			mat.Month = text(local.Format("Jan"))
		}
		mat.Detail = text(matEventDetail(tf, m.obj))
	case m.kind == view.KindTask:
		mat.Title = text(matTitle(m))
		parts := []string{}
		if due, err := cal.DueOf(m.obj, tf.tz); err == nil && !due.Start.IsZero() {
			parts = append(parts, tf.shortDue(due))
		}
		parts = append(parts, collectionLabel(m.from.col))
		mat.Detail = text(strings.Join(parts, " · "))
	case m.kind == view.KindNote:
		title, excerpt := matNoteParts(m.obj)
		mat.Title, mat.Text = text(title), text(excerpt)
	case m.kind == view.KindFile:
		img := !m.ent.Dir && strings.HasPrefix(fileType(m.ent.Name, ""), "image/")
		th := view.Thumb{Icon: fileIcon(m.ent)}
		if img {
			if fc, ok := s.fileCollection(sess, m.from.conn.ID, m.from.col.Path); ok {
				th.Href = s.thumbHref(fc, m.segs, m.ent)
			}
		}
		mat.Thumb, mat.Fill = &th, img
		mat.Title = text(m.ent.Name)
		if m.ent.Dir {
			mat.Detail = text(titleOr(matFileItems(m), "folder"))
		} else {
			mat.Detail = text(joinDots(matFileSize(m), matFolder(m)))
		}
	}
	return mat
}

// matItem is the material as a row of the list by date (AlbumItem).
func (s *Server) matItem(tf timeFmt, m albumMat) view.AlbumItem {
	it := view.AlbumItem{Href: s.matHref(m), Kind: m.kind, Colour: matColour(m), Stamp: matStamp(m),
		Title: text(matTitle(m))}
	if !m.at.IsZero() {
		it.When = text(tf.shortDay(m.at))
	}
	switch {
	case m.letter != nil:
		it.Letter, it.Kind = true, ""
		who, word := m.letter.From, "from "
		if own := strings.ToLower(strings.TrimSpace(m.mb.Address)); own != "" && fromOwnAddresses(m.letter.From, own) {
			who, word = m.letter.To, "to "
			if who == "" {
				who = m.letter.CC
			}
		}
		name := headerName(who)
		if name == "" {
			name = strings.TrimSpace(who)
		}
		if name != "" {
			it.Detail = text(word + name)
		}
	case m.kind == view.KindContact:
		it.Detail = text(matContactDetail(m.obj))
	case m.kind == view.KindEvent:
		it.Detail = text(matEventDetail(tf, m.obj))
	case m.kind == view.KindTask:
		it.Done = taskDone(m.obj)
		if it.Done {
			it.Detail = "done"
		} else {
			it.Detail = "not done"
		}
	case m.kind == view.KindNote:
		_, excerpt := matNoteParts(m.obj)
		it.Detail = text(excerpt)
	case m.kind == view.KindFile:
		if m.ent.Dir {
			it.Detail = text(joinDots("folder", matFileItems(m)))
		} else {
			it.Detail = text(joinDots(matFileSize(m), matFolder(m)))
		}
	}
	return it
}

// albumShowOf is the kind's value in the address (?kind=) and the segments of
// the date view.
func albumShowOf(m albumMat) string {
	if m.letter != nil {
		return mailSegment
	}
	switch m.kind {
	case view.KindContact:
		return "contacts"
	case view.KindEvent:
		return "events"
	case view.KindTask:
		return "tasks"
	case view.KindNote:
		return "notes"
	case view.KindFile:
		return "files"
	}
	return ""
}

// albumShows are the kinds the list by date is filtered by, ?kind= as the
// bar's segments write it; All is the list without it.
var albumShows = []struct {
	label, value string
}{
	{"All", ""}, {"Contacts", "contacts"}, {"Events", "events"}, {"Tasks", "tasks"},
	{"Notes", "notes"}, {"Files", "files"}, {"Mail", mailSegment},
}

// albumBoardKinds are the cards of the board in the frame's order (s-album-1).
var albumBoardKinds = []struct {
	title, icon, value string
}{
	{"People", "i-con", "contacts"}, {"Events", "i-cal", "events"}, {"Tasks", "i-task", "tasks"},
	{"Notes", "i-note", "notes"}, {"Files", "i-file", "files"}, {"Mail", "i-mail", mailSegment},
}

// albumNewestFirst orders materials the newest first; undated go last and
// keep the album's order.
func albumNewestFirst(mats []albumMat) {
	sort.SliceStable(mats, func(i, j int) bool {
		a, b := mats[i].at, mats[j].at
		if a.IsZero() != b.IsZero() {
			return !a.IsZero()
		}
		return a.After(b)
	})
}

// matHolds tells whether the material's words hold the filter's word.
func matHolds(m albumMat, needle string) bool {
	hay := []string{matTitle(m), string(matStamp(m))}
	if m.letter != nil {
		hay = append(hay, m.letter.Topic, m.letter.From, m.letter.To, m.letter.CC)
	} else {
		hay = append(hay, cal.Description(m.obj))
	}
	for _, h := range hay {
		if strings.Contains(strings.ToLower(h), needle) {
			return true
		}
	}
	return false
}

// albumBoard is the board: one card per kind that has materials, up to three
// newest in its face, the full count, and Show all when more stand behind it.
func (s *Server) albumBoard(tf timeFmt, sess *session.Session, mats []albumMat, pagePath string) *view.AlbumBoard {
	board := &view.AlbumBoard{}
	for _, k := range albumBoardKinds {
		var group []albumMat
		for _, m := range mats {
			if albumShowOf(m) == k.value {
				group = append(group, m)
			}
		}
		if len(group) == 0 {
			continue
		}
		albumNewestFirst(group)
		card := view.AlbumBoardCard{Icon: k.icon, Title: text(k.title), Count: len(group)}
		n := len(group)
		if n > 3 {
			n = 3
		}
		for _, m := range group[:n] {
			card.Items = append(card.Items, s.matFace(tf, sess, m))
		}
		if len(group) > 3 {
			href := withQuery(withQuery(pagePath, "view", "date"), "kind", k.value)
			card.More = &view.Action{ID: "album.more." + k.value, Label: "Show all", Href: s.route(href), Method: "GET", Enabled: true}
		}
		board.Cards = append(board.Cards, card)
	}
	return board
}

// albumMosaic is the mosaic: a tile for every material in the album's order,
// the kind's sign in the corner; a material without a large preview (not a
// picture) stands in half a tile.
func (s *Server) albumMosaic(tf timeFmt, sess *session.Session, mats []albumMat) *view.AlbumMosaic {
	mosaic := &view.AlbumMosaic{}
	for _, m := range mats {
		face := s.matFace(tf, sess, m)
		icon := "i-file"
		switch {
		case m.letter != nil:
			icon = "i-mail"
		case m.kind == view.KindContact:
			icon = "i-user"
		case m.kind == view.KindEvent:
			icon = "i-cal"
		case m.kind == view.KindTask:
			icon = "i-task"
		case m.kind == view.KindNote:
			icon = "i-note"
		}
		// Half a tile: a file without a large preview (not a picture), the
		// way the frame's mosaic pairs a document and a folder (s-album-2).
		half := m.kind == view.KindFile && !face.Fill
		mosaic.Tiles = append(mosaic.Tiles, view.AlbumMosaicTile{Icon: icon, Half: half, Item: face})
	}
	return mosaic
}

// albumDate is the list by date: the bar as the timeline's (a word, a range,
// the kinds with their counts, columns), the rows by months. It answers the
// count of rows shown and the count of the album's materials.
func (s *Server) albumDate(r *http.Request, tf timeFmt, sess *session.Session, mats []albumMat, pagePath, kind, sift string) (view.AlbumDate, int, int) {
	now, tz := tf.now, tf.tz
	from, last := timelineWindow(r, tz, now)
	rows := make([]albumMat, 0, len(mats))
	for _, m := range mats {
		if !m.at.IsZero() {
			day := dayOf(m.at, tz)
			if day.Before(from) || day.After(last) {
				continue
			}
		}
		rows = append(rows, m)
	}
	if sift != "" {
		needle := strings.ToLower(sift)
		rows = slices.DeleteFunc(rows, func(m albumMat) bool { return !matHolds(m, needle) })
	}
	// newest first, undated last, and the name among equals
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].at, rows[j].at
		if a.IsZero() != b.IsZero() {
			return !a.IsZero()
		}
		if !a.Equal(b) {
			return a.After(b)
		}
		return matTitle(rows[i]) < matTitle(rows[j])
	})
	counts := map[string]int{}
	for _, m := range rows {
		counts[albumShowOf(m)]++
	}
	shown := rows
	if kind != "" {
		shown = nil
		for _, m := range rows {
			if albumShowOf(m) == kind {
				shown = append(shown, m)
			}
		}
	}
	date := view.AlbumDate{}
	date.Bar.Filter = text(sift)
	here := withQuery(pagePath, "view", "date")
	if !from.Equal(dayOf(now, tz).AddDate(0, -timelineBack, 0)) {
		here = withQuery(here, "from", from.Format("2006-01-02"))
	}
	if !last.Equal(dayOf(now, tz).AddDate(0, timelineAhead, 0)) {
		here = withQuery(here, "to", last.Format("2006-01-02"))
	}
	if sift != "" {
		here = withQuery(here, "filter", sift)
	}
	var keep []view.FormRow
	keep = append(keep, view.FormRow{Name: "view", Kind: view.InputHidden, Value: "date"})
	if v := r.URL.Query().Get("from"); v != "" {
		keep = append(keep, view.FormRow{Name: "from", Kind: view.InputHidden, Value: text(v)})
	}
	if v := r.URL.Query().Get("to"); v != "" {
		keep = append(keep, view.FormRow{Name: "to", Kind: view.InputHidden, Value: text(v)})
	}
	if kind != "" {
		keep = append(keep, view.FormRow{Name: "kind", Kind: view.InputHidden, Value: text(kind)})
	}
	date.Bar.FilterForm = s.filterForm(pagePath, sift,
		append(keep, view.FormRow{Name: "filter", Label: "Filter by word", Kind: view.InputText, Value: text(sift)})...)
	fields := []view.FormRow{
		{Name: "from", Label: "From", Kind: view.InputText, Value: text(tf.barDay(from)), Mono: true, Numeric: true},
		{Name: "to", Label: "To", Kind: view.InputText, Value: text(tf.barDay(last)), Mono: true, Numeric: true},
		{Name: "view", Kind: view.InputHidden, Value: "date"},
	}
	if kind != "" {
		fields = append(fields, view.FormRow{Name: "kind", Kind: view.InputHidden, Value: text(kind)})
	}
	if sift != "" {
		fields = append(fields, view.FormRow{Name: "filter", Kind: view.InputHidden, Value: text(sift)})
	}
	form := s.plainForm(pagePath, "GET", fields...)
	form.Actions = []view.Action{{ID: "range.show", Label: "Show", Href: s.route(pagePath), Method: "GET", Enabled: true}}
	date.Range = view.Range{From: text(tf.date(from)), To: text(tf.date(last)), Presets: []view.Action{}, Form: &form}
	for _, sh := range albumShows {
		n, id, href := len(rows), "album.kind.all", here
		if sh.value != "" {
			n, id, href = counts[sh.value], "album.kind."+sh.value, withQuery(here, "kind", sh.value)
		}
		date.Bar.Segments = append(date.Bar.Segments, view.Action{ID: id, Label: text(sh.label), Tally: text(strconv.Itoa(n)),
			Href: s.route(href), Method: "GET", Enabled: true, On: sh.value == kind})
	}
	// The selection of the list by date (s-album-10): the address with
	// ?select= (or ?item=) names the ticked materials by their link values;
	// every row then says its value and the ticked ones are marked. Nothing
	// the list shows is ticked — the plain list by date (s-album-3).
	chosen := albumSelected(r.URL.Query())
	selected := 0
	for _, m := range shown {
		rubric := timelineUndated
		if !m.at.IsZero() {
			rubric = m.at.In(tz).Format("January 2006")
		}
		if n := len(date.Groups); n == 0 || string(date.Groups[n-1].Rubric) != rubric {
			date.Groups = append(date.Groups, view.AlbumDateGroup{Rubric: text(rubric)})
		}
		g := &date.Groups[len(date.Groups)-1]
		it := s.matItem(tf, m)
		if len(chosen) > 0 {
			v := albumLinkValue(matAlbumLink(m))
			it.Value = v
			if chosen[v] {
				it.Selected, selected = true, selected+1
			}
		}
		g.Rows = append(g.Rows, it)
		g.Count = len(g.Rows)
	}
	if selected > 0 {
		date.Selected = selected
		date.Select, date.SelectField = s.albumSelectForm(sess, pagePath, pagePath+"/remove", r.URL.Query(), selected)
	} else {
		for i := range date.Groups {
			for j := range date.Groups[i].Rows {
				date.Groups[i].Rows[j].Value = ""
			}
		}
	}
	// The operation of the selection bar (s-album-10) stands in the model of
	// the list like the operations of the record lists (Bar.Actions).
	date.Bar.Actions = []view.Action{albumRemoveAction()}
	total := len(mats)
	date.Bar.Loaded, date.Bar.Total = len(shown), &total
	// Columns (s-album-3): Title, Date, Kind, Source; what a material is
	// busy with stands after its title always and is not a column.
	date.Bar.Columns = s.columnsMenu(r, csrfField(sess), "albums", pagePath+"/columns", r.URL.Query(), false)
	return date, len(shown), total
}

// albumAddArrow is the arrow of Add: what else can be made into the album
// (s-album-13). The materials are made in the next step, so every item is
// off with its reason.
func (s *Server) albumAddArrow() []view.MenuItem {
	reason := text("Creating material from an album comes in the next step.")
	item := func(id, label, icon string) view.Action {
		return view.Action{ID: "album.add." + id, Label: text(label), Icon: icon, Method: "GET", Enabled: false, Reason: reason}
	}
	return []view.MenuItem{
		{Action: item("contact", "Contact", "i-con")},
		{Action: item("event", "Event", "i-cal")},
		{Action: item("task", "Task", "i-task")},
		{Action: item("note", "Note", "i-note")},
		{Separator: true, Action: item("upload", "Upload file", "i-upload")},
		{Separator: true, Action: item("letter", "Letter", "i-mail")},
	}
}

// albumMenu is «⋯» of an album (s-album-6): Arrange, Move, Copy, Export .ics,
// Publish a link, a line, Delete album. The export and the publishing come
// in the next steps: those two items are off with their reasons.
func (s *Server) albumMenu(o origin, uid, pagePath string) []view.MenuItem {
	on := func(id, label, icon, sub string, danger bool) view.MenuItem {
		a := view.Action{ID: "album." + id, Label: text(label), Icon: icon, Method: "GET", Enabled: true}
		if sub != "" {
			a.Href = s.route(pagePath + "/" + sub)
			a.Target = render.TargetSheet
		}
		a.Danger = danger
		return view.MenuItem{Action: a}
	}
	export := view.MenuItem{Action: view.Action{ID: "album.export", Label: "Export", Icon: "i-export",
		Method: "GET", Enabled: false, Reason: text("Exporting an album comes in the next step.")}, Aside: ".ics"}
	pub := view.MenuItem{Action: s.publishActionAt(o, albumSpec.segment, uid)}
	pub.Label, pub.Icon = "Publish a link", "i-link"
	pub.Target = render.TargetSheet
	pub.Enabled, pub.Reason = false, text("Publishing an album comes in the next step.")
	del := on("delete", "Delete album", "i-trash", "delete", true)
	del.Separator = true
	return []view.MenuItem{
		on("arrange", "Arrange", "i-drag", "arrange", false),
		on("move", "Move", "i-move", "move", false),
		on("copy", "Copy", "i-dup", "copy", false),
		export,
		pub,
		del,
	}
}

// albumPage builds the album's page as its address asks it. extra notices
// stand on the page over its content: what a refused write or a save said.
func (s *Server) albumPage(r *http.Request, sess *session.Session, blob sealed.Blob, o origin, obj *model.Object, extra ...view.Notice) view.AlbumPage {
	tf, now := s.timeFor(sess), s.now()
	alb := albumOf(obj)
	alb.Changed = changedAt(obj, tf.tz)
	uid := alb.UID
	title := titleOr(alb.Title, "Untitled album")
	pagePath := albumRecordHref(o, uid)
	viewName := r.URL.Query().Get("view")
	if viewName != "mosaic" && viewName != "date" {
		viewName = "board"
	}
	if r.URL.Query().Get(render.PrintParam) == render.PrintValue {
		viewName = "date" // the paper of an album is its list by date (s-album-14)
	}

	linksKey := albumLinksKey(alb.Links)
	var task *albumTask
	if r.URL.Query().Get("again") == "" {
		task = keptAlbumTask(sess, o.conn.ID, o.col.Path, uid, linksKey)
	} else {
		dropAllWholeReads(sess, blob) // what the servers hold now (S-4.2)
	}
	var notices []view.Notice
	if task == nil && len(alb.Links) > 0 {
		t, err := s.startAlbum(sess, blob, alb.Links)
		switch {
		case err == nil:
			t.account, t.col, t.uid, t.page, t.place = o.conn.ID, o.col.Path, uid, pagePath, albumPlaceHref(o)
			t.linksKey = linksKey
			sess.KeepTask(t)
			task = t
		case errors.Is(err, fanout.ErrBusy):
			notices = append(notices, view.Notice{Role: view.NoticeAlert, Title: "Too many searches",
				Body: text(fmt.Sprintf("This session already runs %d searches and lists. Stop one or wait for one to finish, then open the album again.", conf.MaxLiveFanouts))})
		default:
			notices = append(notices, view.Notice{Role: view.NoticeAlert, Title: "The album could not be gathered",
				Body: text("The materials could not be asked for.")})
		}
	}

	// The rail holds the collections where albums lie: the lists of tasks
	// are read, and the session keeps the read (S-4.2).
	rd := s.readAlbums(r.Context(), sess, blob)
	sh := s.buildShell(sess, title)
	sh.Rail = s.albumsRailWith(sess, blob, albumPlaceHref(o), rd.down)
	sh.Notices = append(sh.Notices, notices...)
	sh.Notices = append(sh.Notices, extra...)
	page := view.AlbumPage{Shell: sh, Place: o.stamp(), Colour: view.Colour(alb.Colour)}

	var mats []albumMat
	var snap fanout.Snapshot
	running := false
	if task != nil {
		snap = task.Snapshot()
		running = snap.Running
		owner := albumOwner(task)
		bar := s.pollBar(tf, blob, snap, owner)
		page.Poll = &bar
		page.Top.Refresh = s.pollRefresh(tf, snap, owner.again, now)
		mats = s.albumMats(tf, blob, alb.Links, snap.Items)
	}
	total := len(mats)
	page.Subtitle = text("album · " + plural(total, "material"))

	// The head: Add (primary, with its arrow), Edit, Print. The arrow's own
	// items — making material from an album — come in the next step: they
	// are off with their reasons; Print is on.
	add := view.Action{ID: "album.add", Label: "Add", Icon: "i-plus", Href: s.route(pagePath + "/add"), Method: "GET",
		Target: render.TargetSheet, Primary: true, Enabled: true, Arrow: s.albumAddArrow()}
	edit := view.Action{ID: "album.edit", Label: "Edit", Icon: "i-pencil", Href: s.route(pagePath + "/edit"), Method: "GET",
		Target: render.TargetSheet, Enabled: true}
	print := s.printAction(pagePath)
	print.ID = "album.print"
	empty := total == 0 && !running
	if empty {
		// An empty album: the head holds Edit, Print and «⋯»; the action in
		// the empty state is the same Add split (s-album-20).
		page.Actions = []view.Action{edit, print}
		addInEmpty := add
		page.Empty = &view.Notice{Role: view.NoticeInfo, Body: text("No materials in this album yet."), Actions: []view.Action{addInEmpty}}
	} else {
		page.Actions = []view.Action{add, edit, print}
	}
	page.Menu = s.albumMenu(o, uid, pagePath)
	for _, v := range []struct{ label, value string }{{"Board", "board"}, {"Mosaic", "mosaic"}, {"By date", "date"}} {
		page.View = append(page.View, view.Action{ID: "album.view." + v.value, Label: text(v.label),
			Href: s.route(withQuery(pagePath, "view", v.value)), Method: "GET", Enabled: true, On: viewName == v.value})
	}

	switch viewName {
	case "mosaic":
		page.Mosaic = s.albumMosaic(tf, sess, mats)
	case "date":
		kind := r.URL.Query().Get("kind")
		sift := strings.TrimSpace(r.URL.Query().Get("filter"))
		d, shown, all := s.albumDate(r, tf, sess, mats, pagePath, kind, sift)
		page.Date = &d
		page.Print = view.Print{Title: text(title), Taken: tf.taken(now)}
		page.Print.Heading = text(fmt.Sprintf("%s · %s", title, plural(total, "material")))
		if task != nil {
			page.Print.Sources = text(albumPaperSources(blob, snap.Sources))
		}
		page.Print.Foot = printRange("Carrel", "album", title, "captured "+string(tf.numStamp(now)),
			fmt.Sprintf("%d of %d shown", shown, all))
	default:
		page.Board = s.albumBoard(tf, sess, mats, pagePath)
		page.Print = view.Print{Title: text(title), Taken: tf.taken(now)}
	}
	return page
}

// getAlbum is GET /app/albums/{account}/{col}/{uid}: the album of a
// collection that holds tasks; anything else is 404.
func (s *Server) getAlbum(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	o, ok := albumOrigin(blob, r.PathValue("account"), r.PathValue("col"))
	if !ok {
		s.notFound(w, r)
		return
	}
	c, ok := s.collectionOf(r.Context(), sess, recordKinds["tasks"], o.conn.ID, o.col.Path)
	if !ok {
		s.notFound(w, r)
		return
	}
	obj, err := c.find(r.Context(), r.PathValue("uid"))
	if err != nil || !isAlbum(obj) {
		s.notFound(w, r)
		return
	}
	s.writePage(w, r, http.StatusOK, s.albumPage(r, sess, blob, o, obj))
}

// postAlbumColumns takes the Columns menu of an album's list by date
// (s-album-3) and answers with the album's page, its query kept (S-9.6).
func (s *Server) postAlbumColumns(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireLogin(w, r); !ok {
		return
	}
	s.saveColumns(w, r, "albums", "/app/albums/"+url.PathEscape(r.PathValue("account"))+"/"+url.PathEscape(r.PathValue("col"))+
		"/"+url.PathEscape(r.PathValue("uid")), false)
}
