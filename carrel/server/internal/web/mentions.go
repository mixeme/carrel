package web

// Mentions (mockup 7.23, mentions-1…9): a person named by a record.
//
// A mention is an explicit link to a person, never a coincidence of a name:
// RELATED and MEMBER of a card, and an @-link in a record's text. The reading
// of the value that names a record by UID is splitUIDRef (uidref.go). This
// file is the text's @-links: where a record's text names a card by
// urn:uuid:<uid>, and whether that is the person's own card.
//
// The screen of the mentions is not built yet (docs/plan/server.md,
// «Упоминания»): the core here is what it and the card's inset will read.

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// mentionRefs returns the UIDs a text names by urn:uuid:, in the order they
// stand, each once. The links are read as written (cal.LinkRefs), because a
// urn:uuid: link opens nowhere and so is not in the note's drawn blocks; a
// link of another kind is not a mention, and plain text is not read at all.
func mentionRefs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, href := range cal.LinkRefs(text) {
		prefix, uid := splitUIDRef(href)
		if prefix == "" || uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		out = append(out, uid)
	}
	return out
}

// namesPerson says whether the text names the person's card: a urn:uuid:
// link whose UID is the card's. The comparison is the UID as a string
// (RFC 5545 §3.8.4.7), and splitUIDRef keeps its case.
func namesPerson(text, cardUID string) bool {
	if cardUID == "" {
		return false
	}
	for _, uid := range mentionRefs(text) {
		if uid == cardUID {
			return true
		}
	}
	return false
}

// settleMentions walks the blocks of a text and settles every mention: the
// card it names is looked for in the address books the session has ticked
// and loaded; found, the block leads to the card's own address, not found
// it stays without one — the name of the text, not a link (mentions-4).
// Nothing is asked of a server: the books' lists are what the session holds.
func (s *Server) settleMentions(sess *session.Session, blob sealed.Blob, blocks []view.Block) []view.Block {
	refs := map[string]bool{}
	var look func([]view.Block)
	look = func(bs []view.Block) {
		for _, b := range bs {
			if b.Mention && b.Ref != "" {
				refs[b.Ref] = true
			}
			look(b.Children)
		}
	}
	look(blocks)
	if len(refs) == 0 {
		return blocks
	}
	ticked := map[string]bool{}
	for _, pick := range blob.Selected {
		if pick.Kind == view.KindContact {
			ticked[pick.AccountID+"\x00"+pick.Path] = true
		}
	}
	found := map[string]string{}
	eachIndexed(sess, blob, func(col sealed.Collection, e indexEntry) {
		if e.Kind != view.KindContact || !refs[e.UID] || !ticked[col.AccountID+"\x00"+col.Path] {
			return
		}
		if _, seen := found[e.UID]; seen {
			return
		}
		conn, ok := blob.Connection(col.AccountID)
		if !ok {
			return
		}
		found[e.UID] = s.route(origin{conn: conn, col: col}.recordPath(segmentOf(view.KindContact), e.UID))
	})
	var settle func([]view.Block)
	settle = func(bs []view.Block) {
		for i := range bs {
			if bs[i].Mention {
				bs[i].Href = found[bs[i].Ref]
				bs[i].Ref = ""
			}
			settle(bs[i].Children)
		}
	}
	settle(blocks)
	return blocks
}

// namedRef is one person a record names, and how: the UID of the card named,
// the label the record puts on the link («spouse», «colleague»), empty when it
// says nothing, and where it stands: a card's link, or the @-link of a text,
// with the excerpt of the text around it.
type namedRef struct {
	UID   string `json:"uid"`
	Label string `json:"label,omitempty"`
	// Via is "card" for a card's link property, "text" for an @-link.
	Via string `json:"via,omitempty"`
	// Member is set when a card names the person as a member of a group
	// (MEMBER, X-ADDRESSBOOKSERVER-MEMBER): the row says «lists her as a
	// member», not «related to».
	Member bool `json:"member,omitempty"`
	// Excerpt is the text around an @-link, for the row: «…пишет @Анна
	// Ковалёва к вторнику…». Empty for a card's link.
	Excerpt string `json:"excerpt,omitempty"`
}

// cardRefs returns the people a card names in its own link properties, in
// the order they stand, each once: RELATED (a person related to this one),
// MEMBER (of a group), and Apple's X-ADDRESSBOOKSERVER-MEMBER (a group
// written the Apple way) — the same properties import_links.go's linkProps
// names. The values are read by splitUIDRef, so a bare UID and urn:uuid: are
// one thing, and a value that names nothing is no mention.
//
// The label comes from TYPE, where vCard 4.0 writes it
// (RELATED;TYPE=colleague:urn:uuid:…), and from Apple's X-ABLABEL, which
// ties a label to its value by the vCard group (item1.RELATED with
// item1.X-ABLABEL:spouse), as contact_dates.go reads the dates' labels. The
// Apple one wins: it is what a person typed, and TYPE may also carry a role.
func cardRefs(obj *model.Object) []namedRef {
	if obj == nil {
		return nil
	}
	labels := map[string]string{}
	for _, l := range obj.Prop(abLabel) {
		if l.Group != "" && l.Text != "" {
			labels[l.Group] = strings.TrimSpace(l.Text)
		}
	}
	var out []namedRef
	seen := map[string]bool{}
	for _, prop := range []string{"RELATED", "MEMBER", "X-ADDRESSBOOKSERVER-MEMBER"} {
		for _, v := range obj.Prop(prop) {
			_, uid := splitUIDRef(strings.TrimSpace(v.Text))
			if uid == "" || seen[uid] {
				continue
			}
			seen[uid] = true
			label := labels[v.Group]
			if label == "" {
				label = strings.TrimSpace(v.Params["TYPE"])
			}
			out = append(out, namedRef{
				UID: uid, Label: label, Via: "card",
				Member: prop != "RELATED",
			})
		}
	}
	return out
}

// mentionsOf is every person a record names as Mentions counts it, and how:
// the @-links of its text — DESCRIPTION of a calendar's record, NOTE of a
// card, where each keeps its text (C-6.9) — then a card's links with their
// labels (cardRefs). Each once, in order of appearance; what a second naming
// adds (a label, an excerpt) is kept when the first had none.
func mentionsOf(obj *model.Object) []namedRef {
	if obj == nil {
		return nil
	}
	var out []namedRef
	seen := map[string]int{}
	add := func(ref namedRef) {
		if i, ok := seen[ref.UID]; ok {
			if out[i].Label == "" {
				out[i].Label = ref.Label
			}
			if out[i].Excerpt == "" {
				out[i].Excerpt = ref.Excerpt
			}
			return
		}
		seen[ref.UID] = len(out)
		out = append(out, ref)
	}
	for _, text := range []string{cal.Description(obj), firstValue(obj, "NOTE")} {
		for _, uid := range mentionRefs(text) {
			add(namedRef{UID: uid, Via: "text", Excerpt: excerptAround(text, uid)})
		}
	}
	for _, ref := range cardRefs(obj) {
		add(ref)
	}
	return out
}

// excerptAround is the text around the first @-link to uid, short: «…пишет
// @Анна Ковалёва к вторнику…». The link stands as a person sees it — its
// words, named with @ — not as its Markdown is written (mentions-2 draws the
// words); a text without the link gives nothing. Cut by runes: the set is
// Cyrillic, and a byte cut would break a letter.
func excerptAround(text, uid string) string {
	const before, after, width = 20, 40, 160
	if text == "" || uid == "" {
		return ""
	}
	for _, m := range mentionLink.FindAllStringSubmatchIndex(text, -1) {
		_, target := splitUIDRef(text[m[4]:m[5]])
		if target != uid {
			continue
		}
		words := strings.Join(strings.Fields(text[m[2]:m[3]]), " ")
		plain := text[:m[0]] + "@" + words + text[m[1]:]
		r := []rune(plain)
		pos, n := utf8.RuneCountInString(plain[:m[0]]), utf8.RuneCountInString("@"+words)
		start, end := max(pos-before, 0), min(pos+n+after, len(r))
		cut := strings.Join(strings.Fields(string(r[start:end])), " ")
		if start > 0 {
			cut = "…" + cut
		}
		if end < len(r) {
			cut += "…"
		}
		if c := []rune(cut); len(c) > width {
			cut = string(c[:width]) + "…"
		}
		return cut
	}
	return ""
}

// mentionLink is a Markdown link of a text: its words in 1, its destination in
// 2 (the whole match, the words and the destination as its groups). It reads
// what LinkRefs reads, without goldmark: an @-link is written [words](urn:uuid:…).
var mentionLink = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]*)\)`)
