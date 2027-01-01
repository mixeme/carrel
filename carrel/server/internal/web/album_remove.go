package web

import (
	"net/http"
	"net/url"
	"strings"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Remove from album (C-5.10, s-album-10): the selection of the album's list
// by date and the POST that takes the ticked links out of the album's
// record. The values are those of the Add sheet — record:<uid>, card:<uid>,
// letter:<Message-ID>, file:<address> — the links go from RELATED-TO (the
// child links) and from LINK (the related links), the rest keep their order
// and nothing in the materials changes.

// albumRemoveAction is the operation of the selection bar (s-album-10): a
// button of the selection form that sends the ticked values to the album's
// remove address.
func albumRemoveAction() view.Action {
	return view.Action{ID: "album.remove", Label: "Remove from album", Method: "POST", Enabled: true, Submits: true, Plain: true}
}

// albumSelected are the link keys the page's address names as ticked.
func albumSelected(q url.Values) map[string]bool {
	out := map[string]bool{}
	for _, v := range append(append([]string(nil), q["select"]...), q["item"]...) {
		l, ok := parseAlbumLinkValue(strings.TrimSpace(v))
		if !ok {
			continue
		}
		out[albumLinkKey(l)] = true
	}
	return out
}

// albumSelectForm is the selection form of the album's list by date
// (s-album-10): a POST to the album's remove address with the token — its
// ticks are the fields «item» —, answering into main; Select is the page's
// own address without the selection, which the live layer asks again on a
// tick. While something is ticked the form holds Select all and Clear
// selection: both pick the ticks with the live layer and carry no address
// of their own — the selection of the album is the script's, so the frame
// draws neither a link beside them nor a bar without a script.
func (s *Server) albumSelectForm(sess *session.Session, base, op string, q url.Values, selected int) (*view.Form, string) {
	f := s.plainForm(op, "POST", csrfField(sess))
	f.Target = render.TargetMain
	f.Select = s.route(base + querySuffix(selectQuery(q)))
	if selected > 0 {
		f.Actions = []view.Action{
			{ID: "album.select.all", Label: "Select all", Icon: "i-selectall", Enabled: true, Pick: "all"},
			{ID: "album.select.clear", Label: "Clear selection", Icon: "i-close", Enabled: true, Pick: "none"},
		}
	}
	return &f, "item"
}

// postAlbumRemove removes the ticked links from the album's record: a value
// that names no material or that the album does not hold is skipped, the
// other links keep their order, and nothing in the materials changes. After
// a write the album's page again: a redirect (303) to it; a refused write
// answers with the page and its notice.
func (s *Server) postAlbumRemove(w http.ResponseWriter, r *http.Request) {
	a, ok := s.openAlbum(w, r)
	if !ok {
		return
	}
	if readForm(r) != nil {
		s.notFound(w, r)
		return
	}
	drop := map[string]bool{}
	for _, field := range []string{"item", "select"} {
		for _, v := range r.PostForm[field] {
			if l, ok := parseAlbumLinkValue(strings.TrimSpace(v)); ok {
				drop[albumLinkKey(l)] = true
			}
		}
	}
	if len(drop) == 0 {
		s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
		return
	}
	rel, relGone := albumLinksOut(a.obj.Prop("RELATED-TO"), drop, true)
	link, linkGone := albumLinksOut(a.obj.Prop("LINK"), drop, false)
	if !relGone && !linkGone {
		s.redirect(w, r, albumRecordHref(a.o, a.alb.UID))
		return
	}
	ops := []model.PatchOp{model.SetRaw{Prop: "RELATED-TO", Values: rel}}
	if linkGone {
		ops = append(ops, model.SetRaw{Prop: "LINK", Values: link})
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

// albumLinksOut drops from the values of a property the material links whose
// key is in drop: the child links of RELATED-TO or the related links of
// LINK. Every other value — a relation that leads to no material, a value
// that is no link — stays as it was, in its order.
func albumLinksOut(vals []model.RawValue, drop map[string]bool, child bool) ([]model.RawValue, bool) {
	kept := make([]model.RawValue, 0, len(vals))
	gone := false
	for _, v := range vals {
		if child {
			if !strings.EqualFold(paramOf(v, "RELTYPE"), "CHILD") {
				kept = append(kept, v)
				continue
			}
		} else if !strings.EqualFold(paramOf(v, "LINKREL"), "related") {
			kept = append(kept, v)
			continue
		}
		ref := strings.TrimSpace(v.Text)
		if ref == "" {
			kept = append(kept, v)
			continue
		}
		l := albumLink{Kind: albumRecord, Ref: ref}
		if !child || strings.EqualFold(paramOf(v, "VALUE"), "URI") {
			l.Kind, l.Ref = albumTarget(ref)
		}
		if drop[albumLinkKey(l)] {
			gone = true
			continue
		}
		kept = append(kept, v)
	}
	return kept, gone
}
