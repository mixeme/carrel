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
	"strings"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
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

// cardRefs returns the UIDs a card names in its own link properties, in the// order they stand, each once: RELATED (a person related to this one), MEMBER
// (of a group), and Apple's X-ADDRESSBOOKSERVER-MEMBER (a group written the
// Apple way) — the same properties import_links.go's linkProps names. The
// values are read by splitUIDRef, so a bare UID and urn:uuid: are one thing,
// and a value that names nothing is no mention.
func cardRefs(obj *model.Object) []string {
	if obj == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, prop := range []string{"RELATED", "MEMBER", "X-ADDRESSBOOKSERVER-MEMBER"} {
		for _, v := range obj.PropText(prop) {
			_, uid := splitUIDRef(strings.TrimSpace(v))
			if uid == "" || seen[uid] {
				continue
			}
			seen[uid] = true
			out = append(out, uid)
		}
	}
	return out
}

// mentionsOf is every UID a record names as Mentions counts it: the @-links
// of its text (mentionRefs), read from DESCRIPTION, where a note, an event, a
// task and a card's note keep their text (C-6.9). Each once, in order of
// appearance.
func mentionsOf(obj *model.Object) []string {
	if obj == nil {
		return nil
	}
	return mentionRefs(cal.Description(obj))
}
