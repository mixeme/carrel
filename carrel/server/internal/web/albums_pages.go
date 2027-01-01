package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The albums section (C-5.10): the combined list of albums of the ticked
// places and the list of one place, the New album sheet and the rail's ticks.
// An album is a task with Carrel's own field wherever it lies (albums.go);
// the places of albums are the collections that hold tasks.

// placeKey names one place of the catalog inside the reads of the page.
func placeKey(accountID, path string) string { return accountID + "\x00" + path }

// albumPlaceHref is the list address of a place of albums, un-routed.
func albumPlaceHref(o origin) string {
	return "/app/albums/" + o.conn.ID + "/" + url.PathEscape(o.col.Path)
}

// albumRecordHref is a record address of the albums section, un-routed.
func albumRecordHref(o origin, uid string) string {
	return albumPlaceHref(o) + "/" + url.PathEscape(uid)
}

// albumsRead is what reading the places of a list gave.
type albumsRead struct {
	places []origin
	albums map[string][]album
	down   map[string]string // placeKey -> why it did not answer
}

// readAlbums reads the albums of every collection that holds tasks: the
// rail holds the collections where albums lie, so each is read whole as a
// list of tasks is, and the read is kept by the session (S-4.2); the index
// of its tasks is put down too, so the rail and the nav count the albums of
// the place without asking again.
func (s *Server) readAlbums(ctx context.Context, sess *session.Session, blob sealed.Blob) albumsRead {
	tf := s.timeFor(sess)
	out := albumsRead{albums: map[string][]album{}, down: map[string]string{}, places: albumPlaces(blob)}
	spec := recordKinds["tasks"]
	for _, o := range out.places {
		c, err := s.newCollectionCtx(sess, spec, o.conn, o.col)
		if err != nil {
			out.down[placeKey(o.conn.ID, o.col.Path)] = refusalDetail(err)
			continue
		}
		objs, _, err := c.calQuery(ctx, spec.component, nil, nil)
		if err != nil {
			out.down[placeKey(o.conn.ID, o.col.Path)] = refusalDetail(err)
			continue
		}
		items := c.listed(objs)
		putIndex(sess, o.conn.ID, o.col.Path, spec.component, indexOf(tf, view.KindTask, items))
		noteRead(sess, o.conn.ID, o.col.Path, s.now(), items, true)
		var list []album
		for _, obj := range objs {
			if !isAlbum(obj) {
				continue
			}
			a := albumOf(obj)
			a.Changed = changedAt(obj, tf.tz)
			list = append(list, a)
		}
		out.albums[placeKey(o.conn.ID, o.col.Path)] = list
	}
	return out
}

// albumsPage is the list of albums: the combined one, or the one place's.
func (s *Server) albumsPage(r *http.Request, sess *session.Session, blob sealed.Blob, only *origin) view.AlbumsPage {
	tf, now := s.timeFor(sess), s.now()
	rd := s.readAlbums(r.Context(), sess, blob)
	// The list shows the albums of the ticked places, or of the one place.
	ticked := map[string]bool{}
	for _, p := range albumsTicked(sess, blob) {
		ticked[placeKey(p.AccountID, p.Path)] = true
	}
	var shown []origin
	rows := 0
	for _, o := range rd.places {
		key := placeKey(o.conn.ID, o.col.Path)
		if only != nil && key != placeKey(only.conn.ID, only.col.Path) {
			continue
		}
		if only == nil && !ticked[key] {
			continue
		}
		shown = append(shown, o)
		rows += len(rd.albums[key])
	}
	title := "Combined album"
	openPlace := ""
	base := "/app/albums"
	subtitle := ""
	if only != nil {
		title = collectionLabel(only.col)
		openPlace = albumPlaceHref(*only)
		base = albumPlaceHref(*only)
		subtitle = fmt.Sprintf("%s · %s", string(only.stamp()), plural(rows, "album"))
	} else {
		// The head names the places of the list; while no album lies
		// anywhere it names the collections that could hold them.
		accounts := map[string]bool{}
		cols := 0
		for _, o := range shown {
			if len(rd.albums[placeKey(o.conn.ID, o.col.Path)]) > 0 {
				cols++
				accounts[o.conn.ID] = true
			}
		}
		if rows == 0 {
			cols, accounts = 0, map[string]bool{}
			for _, o := range rd.places {
				cols++
				accounts[o.conn.ID] = true
			}
		}
		subtitle = fmt.Sprintf("%s · %s · %s", plural(len(accounts), "account"), plural(cols, "collection"), plural(rows, "album"))
	}
	sh := s.buildShell(sess, title)
	sh.Rail = s.albumsRailWith(sess, blob, openPlace, rd.down)
	page := view.AlbumsPage{Shell: sh, Subtitle: text(subtitle)}
	for _, o := range shown {
		list := rd.albums[placeKey(o.conn.ID, o.col.Path)]
		if len(list) == 0 {
			continue
		}
		g := view.AlbumGroup{Rubric: text(string(o.stamp())), Count: len(list)}
		for _, a := range list {
			g.Rows = append(g.Rows, view.AlbumRow{
				Href:      s.route(albumRecordHref(o, a.UID)),
				UID:       a.UID,
				Colour:    view.Colour(a.Colour),
				Title:     text(titleOr(a.Title, "Untitled album")),
				Materials: text(plural(len(a.Links), "material")),
				Changed:   text(string(tf.formatWhen(a.Changed, true, now))),
				Stamp:     o.stamp(),
				Menu:      s.albumMenu(o, a.UID, albumRecordHref(o, a.UID)),
				PaperLine: text(albumPaperLine(a)),
			})
		}
		page.Groups = append(page.Groups, g)
	}
	page.Print = view.Print{Title: sh.Title, Taken: tf.taken(now)}
	// The paper of the list (print-9; notes 296, 302): the heading, the
	// places it was read from, the foot saying how many albums the snapshot
	// holds and how many are shown. One place's list is the same paper, its
	// own albums alone.
	if rows > 0 {
		stamps := make([]string, 0, len(shown))
		for _, o := range shown {
			stamps = append(stamps, string(o.stamp()))
		}
		page.Print.Heading = text("Albums · " + title)
		page.Print.Sources = text(strings.Join(stamps, " · "))
		page.Print.Foot = printRange("Carrel", "albums", plural(rows, "album"), "captured "+string(tf.numStamp(now)),
			fmt.Sprintf("%d of %d shown", rows, rows))
	}
	// A list with albums carries New album and Print, and one place's list
	// the collection's «⋯» too (s-album-28, note 302).
	if rows > 0 {
		page.Actions = []view.Action{
			{ID: "album.new", Label: "New album", Icon: "i-plus", Href: s.route("/app/albums/new"), Method: "GET", Primary: true, Enabled: true},
			s.printAction(base),
		}
		if only != nil {
			page.Menu = s.albumPlaceMenu(blob, *only, base)
		}
	} else if len(rd.down) == 0 {
		// First run: no album anywhere yet (s-album-16). The head has no
		// actions; the invitation stands in the empty state with the same
		// items its arrow has in the top bar.
		newAlbum := view.Action{ID: "album.new", Label: "New album", Icon: "i-plus", Href: s.route("/app/albums/new"), Method: "GET", Primary: true, Enabled: true, Arrow: s.newAction(sess).Arrow}
		page.Empty = &view.Notice{
			Role:    view.NoticeInfo,
			Body:    text("No albums yet. New album gathers people, events, tasks, notes, folders and letters from your collections into one theme — the materials stay in their collections."),
			Actions: []view.Action{newAlbum},
		}
	}
	// The paper of the list is the page itself: ?print=1 is answered by the
	// same model, with Print.Paper saying it (U-10).
	return page
}

// albumPlaceMenu is the «⋯» of one place's list (s-album-28, note 302): the
// collection's own operations as the row in Connections has them
// (collectionRowMenu) — Rename and colour, Move and Copy to another server,
// and under a line Delete on the server… Every sheet leads back to the
// place's list; the export and the link belong to the record lists and are
// not here (note 273).
func (s *Server) albumPlaceMenu(blob sealed.Blob, o origin, back string) []view.MenuItem {
	col := o.col
	if col.Gone || len(col.Kinds) == 0 {
		return nil
	}
	rename := view.Action{ID: "collection.rename", Label: "Rename and colour", Icon: "i-pencil",
		Href: s.postQuery("/app/collections/rename", url.Values{"a": {o.conn.ID}, "c": {col.Path}, "back": {back}}), Method: "GET", Enabled: true}
	menu := []view.MenuItem{{Action: rename}}
	menu = append(menu, s.collectionMoveItems(blob, o.conn, col, back)...)
	if item, ok := s.collectionDeleteItem(o.conn, col, back); ok {
		menu = append(menu, item)
	}
	return menu
}

// albumsRailWith is the rail of the albums section: the nav with the open
// section, the combined row, one section per connection with the places
// where albums lie, the ticks, the foot, the about line and davloom. down
// names the places that did not answer the page's read; open is the list
// address of the place on the screen (empty — the combined row).
func (s *Server) albumsRailWith(sess *session.Session, blob sealed.Blob, open string, down map[string]string) view.Rail {
	rail := view.Rail{About: s.aboutAction(), Davloom: s.davloomMark(sess), Nav: s.navRows(sess, blob, albumSpec.segment)}
	spots, ticked := map[string]bool{}, map[string]bool{}
	for _, o := range albumSpots(sess, blob) {
		spots[placeKey(o.conn.ID, o.col.Path)] = true
	}
	for _, p := range albumsTicked(sess, blob) {
		ticked[placeKey(p.AccountID, p.Path)] = true
	}
	var sections []view.RailSection
	live, on := 0, 0
	for _, conn := range blob.Connections {
		if conn.Feed {
			continue
		}
		sec := view.RailSection{Account: text(connLabel(conn)), AccountID: conn.ID, State: view.CollectionOK}
		for _, col := range blob.CollectionsOf(conn.ID) {
			key := placeKey(conn.ID, col.Path)
			if col.Gone || !col.Has(view.KindTask) || !spots[key] {
				continue
			}
			o := origin{conn: conn, col: col}
			row := view.SourceRow{
				Href: s.route(albumPlaceHref(o)), Label: text(collectionLabel(col)), Colour: catalogColour(col),
				ReadOnly: col.ReadOnly, Tick: view.TickOff, State: view.CollectionOK,
				Count: placeAlbumCount(sess, conn.ID, col),
			}
			if ticked[key] {
				row.Tick = view.TickOn
				on++
			}
			if why, bad := down[key]; bad {
				row.State = view.CollectionUnavailable
				row.Detail = text(why)
			}
			live++
			sec.Rows = append(sec.Rows, row)
		}
		if len(sec.Rows) == 0 {
			continue
		}
		sections = append(sections, sec)
	}
	combined := view.SourceRow{
		Href: s.route("/app/albums"), Label: "Combined album", Tick: view.TickPart, State: view.CollectionOK,
		Count: albumsTickedCount(sess, blob),
	}
	switch {
	case live == 0:
		// No place to choose from: the row stands whole, as the first run
		// draws it (s-album-16).
		combined.Tick = view.TickOn
	case on == 0:
		combined.Tick, combined.Count = view.TickOff, nil
	case on == live:
		combined.Tick = view.TickOn
	}
	rail.Sections = append([]view.RailSection{{State: view.CollectionOK, Rows: []view.SourceRow{combined}}}, sections...)
	if open != "" {
		markOpen(rail.Sections, s.route(open))
	} else {
		markOpen(rail.Sections, s.route("/app/albums"))
	}
	back := "/app/albums"
	if open != "" {
		back = open
	}
	rail.Ticks = s.ticksForm(sess, albumSpec.segment, back)
	rail.Foot = []view.Action{
		{ID: "album.new", Label: "New album", Icon: "i-plus", Href: s.route("/app/albums/new"), Method: "GET", Target: render.TargetSheet, Enabled: true},
		s.connectAction(),
		{ID: "feed.subscribe", Label: "Subscribe to a feed", Icon: "i-link", Href: s.postQuery("/app/settings/connections", url.Values{"op": {"feed"}}), Method: "GET", Enabled: true},
	}
	rail.Note = text(fmt.Sprintf("%d of %s ticked", on, plural(live, "collection")))
	return rail
}

// getAlbums is GET /app/albums: the combined list of albums of the ticked
// places.
func (s *Server) getAlbums(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	page := s.albumsPage(r, sess, s.catalogOf(r.Context(), sess), nil)
	s.writePage(w, r, http.StatusOK, page)
}

// getAlbumPlace is GET /app/albums/{account}/{col}: the albums of one place
// that holds tasks; anything else is 404.
func (s *Server) getAlbumPlace(w http.ResponseWriter, r *http.Request) {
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
	page := s.albumsPage(r, sess, blob, &o)
	s.writePage(w, r, http.StatusOK, page)
}

// albumsTickAnswer answers a tick of the albums rail as a fragment: the rail,
// and the list when the combined list is on the screen (the places ticked
// are what it shows); a place's page and an album's keep their list, and
// only their rail is replaced.
func (s *Server) albumsTickAnswer(w http.ResponseWriter, r *http.Request, sess *session.Session, blob sealed.Blob) {
	if back, ok := pageReturn(r.FormValue("back"), albumSpec.segment); ok && back != "/app/albums" {
		if rest, found := strings.CutPrefix(back, "/app/albums/"); found {
			if parts := strings.Split(rest, "/"); len(parts) >= 2 {
				rail := s.albumsRailWith(sess, blob, "/app/albums/"+parts[0]+"/"+parts[1], nil)
				_ = s.render.Fragment(w, r, http.StatusOK, render.TargetRail, rail, nil)
				return
			}
		}
	}
	page := s.albumsPage(r, sess, blob, nil)
	_ = s.render.Fragment(w, r, http.StatusOK, render.TargetRail, page.Rail, []render.OOB{{Target: render.TargetMain, Body: page}})
}

// albumNewForm is what the New album sheet keeps between its answers.
type albumNewForm struct {
	account string // the connection the sheet stands over (?on=)
	into    string // «connection/collection» of the chosen collection
	name    string
	colour  string
}

// parseAlbumInto reads «connection/collection» back: the collection's path
// is one escaped segment, as the catalog's lists name it.
func parseAlbumInto(v string) (account, path string, ok bool) {
	account, rest, found := strings.Cut(v, "/")
	if !found || account == "" || rest == "" {
		return "", "", false
	}
	p, err := url.PathUnescape(rest)
	if err != nil || p == "" {
		return "", "", false
	}
	return account, p, true
}

// albumFailure is a refusal under the sheet's name field: the sheet again
// with what was typed and the reason (C-6.10 AlbumNewSheet.Failure).
func albumFailure(body string) *view.Notice {
	return &view.Notice{Role: view.NoticeAlert, Title: text("The album was not made"), Body: text(body)}
}

// albumNewSheet is the New album sheet (s-album-4, -22): the connections
// that hold tasks in its head, where to keep it, the collections of the
// chosen connection, the name, the colour of the mark and the buttons.
func (s *Server) albumNewSheet(sess *session.Session, blob sealed.Blob, f albumNewForm, failure *view.Notice) view.AlbumNewSheet {
	sheet := view.AlbumNewSheet{Title: "New album", ID: "new-album-sheet", Failure: failure}
	address := "/app/albums/new"
	sheetURL := func(account, into string) string {
		q := url.Values{}
		if account != "" {
			q.Set("on", account)
		}
		if into != "" {
			q.Set("into", into)
		}
		if len(q) == 0 {
			return s.route(address)
		}
		return s.route(address) + "?" + q.Encode()
	}
	type taskConn struct {
		conn sealed.Connection
		cols []sealed.Collection
	}
	var havers []taskConn
	for _, conn := range blob.Connections {
		if conn.Feed {
			continue
		}
		var cols []sealed.Collection
		for _, col := range blob.CollectionsOf(conn.ID) {
			if col.Gone || !col.Has(view.KindTask) {
				continue
			}
			cols = append(cols, col)
		}
		if len(cols) > 0 {
			havers = append(havers, taskConn{conn, cols})
		}
	}
	cancel := view.Action{ID: "album.cancel", Label: "Cancel", Href: s.route("/app/albums"), Method: "GET", Enabled: true}
	if len(havers) == 0 {
		// Nowhere to keep an album (s-album-22): the way on is to connect an
		// account that holds tasks or files.
		sheet.Empty = &view.Notice{Role: view.NoticeInfo,
			Body: text("There is nowhere to keep albums: connect an account that holds tasks or files first.")}
		sheet.Actions = []view.Action{
			{ID: "album.connect", Label: "Connect account", Icon: "i-server", Href: s.route("/app/settings/connections/new"), Method: "GET", Primary: true, Enabled: true},
			cancel,
		}
		return sheet
	}
	chosen := 0
	for i, hc := range havers {
		if hc.conn.ID == f.account {
			chosen = i
			break
		}
	}
	for i, hc := range havers {
		sheet.Servers = append(sheet.Servers, view.FileServer{
			Label: text(connLabel(hc.conn)), Href: sheetURL(hc.conn.ID, ""), On: i == chosen,
		})
	}
	conn := havers[chosen].conn
	sheet.Rubric = "In which collection"
	sheet.Where = []view.Action{
		{ID: "album.where.caldav", Label: "In a CalDAV collection", Href: sheetURL(conn.ID, f.into), Method: "GET", Enabled: true, On: true},
		{ID: "album.where.webdav", Label: "In a folder on WebDAV", Href: sheetURL(conn.ID, f.into), Method: "GET", Enabled: false,
			Reason: text("Keeping an album in a WebDAV folder comes in the next step.")},
	}
	// Where the album goes: the collection the sheet was told (into), else
	// the first collection of the connection where albums already lie
	// (s-album-4), else the first one that can be written to.
	chosenValue := ""
	if f.into != "" {
		for _, col := range havers[chosen].cols {
			if !col.ReadOnly && f.into == conn.ID+"/"+url.PathEscape(col.Path) {
				chosenValue = f.into
			}
		}
	}
	if chosenValue == "" {
		for _, col := range havers[chosen].cols {
			if col.ReadOnly {
				continue
			}
			value := conn.ID + "/" + url.PathEscape(col.Path)
			if chosenValue == "" {
				chosenValue = value
			}
			if n := placeAlbumCount(sess, conn.ID, col); n != nil && *n > 0 {
				chosenValue = value
				break
			}
		}
	}
	picker := view.TargetPicker{Field: "into"}
	for _, col := range havers[chosen].cols {
		value := conn.ID + "/" + url.PathEscape(col.Path)
		opt := view.TargetOption{
			ID: sheetURL(conn.ID, value), Label: text(collectionLabel(col)),
			Stamp: view.Stamp(connLabel(conn)), Colour: catalogColour(col), Value: value,
		}
		if col.ReadOnly {
			opt.ReadOnly, opt.Reason = true, "Read-only"
		} else {
			opt.Href = opt.ID
		}
		picker.Options = append(picker.Options, opt)
	}
	if chosenValue != "" {
		picker.Chosen = sheetURL(conn.ID, chosenValue)
	}
	sheet.Into = &picker
	colour := strings.ToLower(f.colour)
	if !inPalette(colour) {
		colour = string(collectionPalette[0])
	}
	rows := []view.FormRow{
		csrfField(sess),
		{Name: "name", Label: "Name", Kind: view.InputText, Value: text(f.name), Required: true},
		paletteRow(colour, "", "The mark goes on the album's row in the rail and its name line."),
	}
	sheet.Form = focused(s.plainForm(address, "POST", rows...), "name")
	create := view.Action{ID: "album.create", Label: "Create", Method: "POST", Primary: true, Enabled: chosenValue != "", Href: sheetURL(conn.ID, chosenValue)}
	if !create.Enabled {
		create.Reason = text("Choose a collection that can be written to keep the album in.")
	}
	sheet.Actions = []view.Action{create, cancel}
	return sheet
}

// getAlbumNew is GET /app/albums/new: the New album sheet.
func (s *Server) getAlbumNew(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := albumNewForm{account: q.Get("on"), into: q.Get("into"), name: q.Get("name"), colour: q.Get("colour")}
	blob := s.catalogOf(r.Context(), sess)
	// Where albums lie is the place a new one goes to (s-album-4): the
	// lists of tasks are read, and the session keeps the read (S-4.2).
	s.readAlbums(r.Context(), sess, blob)
	s.writePage(w, r, http.StatusOK, s.albumNewSheet(sess, blob, f, nil))
}

// postAlbumNew is POST /app/albums/new: makes the VTODO of the album in the
// chosen collection and leads to its page; a refusal is the sheet again with
// what was typed and the reason under the name.
func (s *Server) postAlbumNew(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	f := albumNewForm{account: r.FormValue("on"), into: r.FormValue("into"), name: strings.TrimSpace(r.FormValue("name")), colour: r.FormValue("colour")}
	refuse := func(body string) {
		s.writePage(w, r, http.StatusOK, s.albumNewSheet(sess, blob, f, albumFailure(body)))
	}
	if f.name == "" {
		refuse("Type a name for the album.")
		return
	}
	account, path, ok := parseAlbumInto(f.into)
	if !ok {
		refuse("Choose a collection to keep the album in.")
		return
	}
	if f.account == "" {
		f.account = account
	}
	conn, hasConn := blob.Connection(account)
	col, hasCol := blob.Collection(account, path)
	if !hasConn || !hasCol || conn.Feed || col.Gone || !col.Has(view.KindTask) {
		refuse("That collection no longer holds tasks.")
		return
	}
	if col.ReadOnly {
		refuse("The server granted no write access to that collection.")
		return
	}
	if !inPalette(f.colour) {
		f.colour = string(collectionPalette[0])
	}
	f.colour = strings.ToLower(f.colour)
	c, ok := s.collectionOf(r.Context(), sess, recordKinds["tasks"], account, path)
	if !ok {
		s.notFound(w, r)
		return
	}
	uid, err := model.NewUID()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	obj, err := cal.NewObject(c.spec.component, uid, s.now())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	patch, err := model.NewPatch(
		model.SetText{Prop: "SUMMARY", Value: f.name},
		model.SetText{Prop: albumColourProp, Value: f.colour},
	)
	if err == nil {
		err = patch.Apply(obj)
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	p := strings.TrimSuffix(col.Path, "/") + "/" + uid + c.spec.ext
	obj.Path = p
	if err := c.create(r.Context(), p, obj); err != nil {
		s.writePage(w, r, http.StatusOK, s.albumNewSheet(sess, blob, f, ptrNotice(s.writeFailure(c, "PUT", p, err))))
		return
	}
	s.redirect(w, r, albumRecordHref(origin{conn: conn, col: col}, uid))
}

// ptrNotice is the address of a notice a sheet carries.
func ptrNotice(n view.Notice) *view.Notice { return &n }
