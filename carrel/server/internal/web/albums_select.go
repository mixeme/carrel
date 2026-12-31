package web

import (
	"strings"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// albumSpec is the albums pseudo-kind of the rail's ticks and of the section:
// albums are no kind of records (view.Kind has none), and they are read from
// every collection that holds tasks (albumCollections, C-5.10).
var albumSpec = kindSpec{segment: "albums", kind: sealed.KindAlbum, ext: ".ics", noun: "album"}

// albumPlaces are the collections albums are read from: the live collections
// of connections that hold tasks (nothing from a feed).
func albumPlaces(blob sealed.Blob) []origin { return albumCollections(blob) }

// albumOrigin is one place of albums from the catalog: a live collection of a
// connection (not a feed) that holds tasks.
func albumOrigin(blob sealed.Blob, accountID, path string) (origin, bool) {
	conn, ok := blob.Connection(accountID)
	col, has := blob.Collection(accountID, path)
	if !ok || !has || conn.Feed || col.Gone || !col.Has(view.KindTask) {
		return origin{}, false
	}
	return origin{conn: conn, col: col}, true
}

// placeAlbums is what the session's index of a place's tasks knows of its
// albums: how many there are, and whether the place's list was read at all.
func placeAlbums(sess *session.Session, accountID, path string) (n int, read bool) {
	entries, ok := peekIndex(sess, accountID, path, recordKinds["tasks"].component)
	if !ok {
		return 0, false
	}
	for _, e := range entries {
		if e.Album {
			n++
		}
	}
	return n, true
}

// albumSpots are the places of the albums rail: the collections that hold
// tasks in which the session knows an album. A collection that holds tasks
// but no album is no place of the rail (s-album-15; the owner's decision of
// 19.12.2026), and while no album is known anywhere the rail holds the
// combined row alone (the owner's decision of 31.12.2026).
func albumSpots(sess *session.Session, blob sealed.Blob) []origin {
	var out []origin
	for _, o := range albumPlaces(blob) {
		if n, read := placeAlbums(sess, o.conn.ID, o.col.Path); read && n > 0 {
			out = append(out, o)
		}
	}
	return out
}

// albumsTicked are the places the albums rail ticks, in catalog order: the
// selection kept for the albums pseudo-kind, and every place of the rail
// while the selection names none of them (the rail's default: all of them).
func albumsTicked(sess *session.Session, blob sealed.Blob) []sealed.Selection {
	kept := map[string]bool{}
	for _, p := range blob.Selected {
		if p.Kind == sealed.KindAlbum {
			kept[placeKey(p.AccountID, p.Path)] = true
		}
	}
	var out []sealed.Selection
	for _, o := range albumSpots(sess, blob) {
		if len(kept) > 0 && !kept[placeKey(o.conn.ID, o.col.Path)] {
			continue
		}
		out = append(out, sealed.Selection{Kind: sealed.KindAlbum, AccountID: o.conn.ID, Path: o.col.Path})
	}
	return out
}

// albumsTickedCount is the number of albums of the ticked places, as the
// session last read them: the count of the albums rail's combined row.
func albumsTickedCount(sess *session.Session, blob sealed.Blob) *int {
	n := 0
	for _, p := range albumsTicked(sess, blob) {
		if c := placeAlbumCount(sess, p.AccountID, sealed.Collection{AccountID: p.AccountID, Path: p.Path}); c != nil {
			n += *c
		}
	}
	return &n
}

// placeAlbumCount is how many albums of a place the session last read: nil
// while the place's list of tasks has not been read.
func placeAlbumCount(sess *session.Session, accountID string, col sealed.Collection) *int {
	n, read := placeAlbums(sess, accountID, col.Path)
	if !read {
		return nil
	}
	return &n
}

// albumCount is the number of the Albums section of the nav: the albums of
// the collections that hold tasks as this session last read them. A session
// that has read no list of tasks has no number, as its other sections have
// none (s-dup-6); once the lists are read and hold no album the number is 0
// (s-album-16).
func albumCount(sess *session.Session, blob sealed.Blob) *int {
	places := albumPlaces(blob)
	if len(places) == 0 {
		return nil
	}
	n := 0
	for _, o := range places {
		c := placeAlbumCount(sess, o.conn.ID, o.col)
		if c == nil {
			return nil // a dash while any of the places has none, as the other sections
		}
		n += *c
	}
	return &n
}

// albumToggled is toggled for the albums rail's pseudo-kind: the combined
// row tries to tick every place of the rail or take them all off; a place
// flips; and as an empty selection is not kept, the last ticked place
// stays ticked (nil means the selection is left as it was).
func (s *Server) albumToggled(sess *session.Session, blob sealed.Blob, href string) []sealed.Selection {
	now := albumsTicked(sess, blob)
	h, _, _ := strings.Cut(href, "?")
	all := albumSpots(sess, blob)
	if strings.TrimSuffix(h, "/") == s.route("/app/albums") {
		if len(now) >= len(all) {
			return nil // an empty selection is not stored; the previous stands
		}
		allPicks := make([]sealed.Selection, 0, len(all))
		for _, o := range all {
			allPicks = append(allPicks, sealed.Selection{Kind: sealed.KindAlbum, AccountID: o.conn.ID, Path: o.col.Path})
		}
		return allPicks
	}
	one := s.tickPicks(albumSpec, []string{href})
	if len(one) != 1 {
		return now
	}
	var out []sealed.Selection
	flipped := false
	for _, p := range now {
		if p.AccountID == one[0].AccountID && p.Path == one[0].Path {
			flipped = true
			continue
		}
		out = append(out, p)
	}
	if !flipped {
		out = append(out, one[0])
	}
	if len(out) == 0 {
		return now // the last ticked place stays ticked
	}
	return out
}
