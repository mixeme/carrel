package web

import (
	"context"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// An album is a task that carries Carrel's own field — the colour of its
// theme mark — and its links are its material (docs/plan/server.md, «Альбомы»;
// the owner's decisions of 27.12.2026, note 288, and 28.12.2026). Album-ness
// is the task's own, not a mark on a collection: an album lies in any
// collection that holds tasks. A link leads from the album down to the
// material, so nothing in the material changes.

// album is one album of a list marked as albums.
type album struct {
	UID    string
	Title  string
	Colour string
	Tags   []string
	Links  []albumLink
	// Changed is when the album's record last changed, as the read said it.
	Changed time.Time
}

// What a link of an album points at.
const (
	albumRecord = "record" // a calendar record, by its UID
	albumCard   = "card"   // a contact, urn:uuid:<UID>
	albumLetter = "letter" // a letter, mid:<Message-ID> (RFC 2392)
	albumFile   = "file"   // a folder or a file, by its address
)

// albumLink is one material of an album: what it is, the reference within
// that kind, and the label the album's link carries, when it has one.
type albumLink struct {
	Kind  string
	Ref   string
	Label string
}

// albumColourProp is the album's own colour. Carrel writes it; the server
// keeps it as any other property of the record (S-7).
const albumColourProp = "X-CARREL-ALBUM-COLOR"

// isAlbum says whether a task is an album: it carries Carrel's own field,
// the colour of its theme mark. A task that only has the standard's links is
// not an album — another client writes RELATED-TO;RELTYPE=CHILD on a parent
// task with subtasks, and that task stays a task.
func isAlbum(obj *model.Object) bool {
	return strings.TrimSpace(firstValue(obj, albumColourProp)) != ""
}

// albumBadge is the mark after an album's name in the lists of other kinds
// (s-agenda-1, s-contacts-7, s-find-1; Typecase's note 296): its word comes
// from the server.
func albumBadge() *view.Badge {
	return &view.Badge{Label: "project", Role: view.BadgeNeutral}
}

// albumMark is albumBadge for a record that may be an album: nil otherwise.
func albumMark(album bool) *view.Badge {
	if !album {
		return nil
	}
	return albumBadge()
}

// albumOf reads a task as an album: its title, its colour
// and its links. A link that does not lead to material is not material: a
// RELATED-TO that is not a child, and a LINK whose relation is not
// «related».
func albumOf(obj *model.Object) album {
	a := album{UID: cal.UID(obj), Title: cal.Text(obj, "SUMMARY"), Colour: strings.TrimSpace(firstValue(obj, albumColourProp)),
		Tags: listItems(firstValue(obj, "CATEGORIES"))}
	for _, v := range obj.Prop("RELATED-TO") {
		if !strings.EqualFold(paramOf(v, "RELTYPE"), "CHILD") {
			continue
		}
		ref := strings.TrimSpace(v.Text)
		if ref == "" {
			continue
		}
		kind := albumRecord
		if strings.EqualFold(paramOf(v, "VALUE"), "URI") {
			kind, ref = albumTarget(ref)
		}
		a.Links = append(a.Links, albumLink{Kind: kind, Ref: ref})
	}
	for _, v := range obj.Prop("LINK") {
		if !strings.EqualFold(paramOf(v, "LINKREL"), "related") {
			continue
		}
		ref := strings.TrimSpace(v.Text)
		if ref == "" {
			continue
		}
		kind, ref := albumTarget(ref)
		a.Links = append(a.Links, albumLink{Kind: kind, Ref: ref, Label: paramOf(v, "LABEL")})
	}
	return a
}

// albumPaperLine is the line under an album's name on paper (print-9): its
// kind in a word («album») and the words of its theme, its tags (C-10).
func albumPaperLine(a album) string {
	return strings.Join(append([]string{"album"}, a.Tags...), " · ")
}

// albumTarget says what a URI link points at, and the reference within it.
func albumTarget(uri string) (kind, ref string) {
	lower := strings.ToLower(uri)
	switch {
	case strings.HasPrefix(lower, "urn:uuid:"):
		return albumCard, uri[len("urn:uuid:"):]
	case strings.HasPrefix(lower, "mid:"):
		return albumLetter, uri[len("mid:"):]
	}
	return albumFile, uri
}

// paramOf is a parameter of a value, whatever case its name came in; a
// server that rewrote the quotes around a value leaves none here.
func paramOf(v model.RawValue, name string) string {
	for k, val := range v.Params {
		if strings.EqualFold(k, name) {
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

// albumCollections are the collections albums are read from: every live
// collection that holds tasks, each with its connection, in catalog order. No
// mark says which: a task with links is an album wherever it lies.
func albumCollections(blob sealed.Blob) []origin {
	var out []origin
	for _, col := range blob.Collections {
		if col.Gone || !col.Has(view.KindTask) {
			continue
		}
		if conn, ok := blob.Connection(col.AccountID); ok && !conn.Feed {
			out = append(out, origin{conn: conn, col: col})
		}
	}
	return out
}

// albumsOf reads the albums of one collection: the tasks that carry Carrel's
// own field, in the order the server gave them. It is the whole read of the
// list's tasks, kept by the session as any other (S-4.2).
func (c *collectionCtx) albumsOf(ctx context.Context) ([]album, []cal.Unreadable, error) {
	objs, bad, err := c.calQuery(ctx, recordKinds["tasks"].component, nil, nil)
	if err != nil {
		return nil, bad, err
	}
	out := make([]album, 0, len(objs))
	for _, o := range objs {
		if isAlbum(o) {
			out = append(out, albumOf(o))
		}
	}
	return out, bad, nil
}
