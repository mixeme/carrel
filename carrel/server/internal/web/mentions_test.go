package web

import (
	"strings"
	"testing"
	"unicode/utf8"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/view"
)

// An @-link names a card by urn:uuid:, and only a link does: the same words
// written plainly are no mention (mockup 7.23: a coincidence of a name is
// never a mention).
func TestMentionRefsReadLinksOfUIDs(t *testing.T) {
	text := "Asked [Анна](urn:uuid:c1) about it, and see [the site](https://example.org/).\n\n" +
		"An address: anna@example.org, and the UID c2 plainly.\n\n" +
		"- [ ] Reply to [Пётр](URN:UUID:C2)\n\n" +
		"Again [her](urn:uuid:c1), once."
	got := mentionRefs(text)
	want := []string{"c1", "C2"}
	if len(got) != len(want) {
		t.Fatalf("mentionRefs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref %d = %q, want %q", i, got[i], want[i])
		}
	}

	// The person is named by their own card's UID, as a string: the case is
	// kept (splitUIDRef), so C2 is not c2.
	if !namesPerson(text, "c1") || !namesPerson(text, "C2") {
		t.Error("a person named by a link is not found")
	}
	if namesPerson(text, "c2") || namesPerson(text, "") {
		t.Error("a plain UID, or an empty one, is a mention")
	}
}

// A card names people in its own properties: RELATED, MEMBER, and Apple's
// group property. Bare UID and urn:uuid: are one thing there, each is counted
// once, and other properties are not links to a person. Apple's label rides
// with its value by the vCard group.
func TestCardRefsReadTheCardsLinkProperties(t *testing.T) {
	obj := model.NewObject("/c/g.vcf", "1", map[string][]model.RawValue{
		"VERSION":                    {{Text: "4.0"}},
		"UID":                        {{Text: "g1"}},
		"FN":                         {{Text: "Team"}},
		"KIND":                       {{Text: "group"}},
		"MEMBER":                     {{Text: "urn:uuid:m1"}, {Text: "m2"}, {Text: "urn:uuid:m1"}},
		"RELATED":                    {{Text: "URN:UUID:R1", Group: "item1"}, {Text: "urn:uuid:R2", Params: map[string]string{"TYPE": "colleague"}}},
		"X-ABLABEL":                  {{Text: "spouse", Group: "item1"}},
		"X-ADDRESSBOOKSERVER-MEMBER": {{Text: "a1"}},
		"EMAIL":                      {{Text: "team@example.org"}},
		"NOTE":                       {{Text: "not a link to m3"}},
	})
	got := cardRefs(obj)
	// In the order of the properties, as linkProps names them: RELATED,
	// MEMBER, then Apple's group property.
	want := []namedRef{
		{UID: "R1", Label: "spouse", Via: "card"}, {UID: "R2", Label: "colleague", Via: "card"}, {UID: "m1", Via: "card", Member: true},
		{UID: "m2", Via: "card", Member: true}, {UID: "a1", Via: "card", Member: true},
	}
	if len(got) != len(want) {
		t.Fatalf("cardRefs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if cardRefs(nil) != nil {
		t.Error("a nil card named something")
	}
}

// The index a list leaves in the session holds the mentions of its records:
// a card's links and the @-links of any record's text, so the screen of the
// mentions asks no server.
func TestMentionsAreKeptWithTheList(t *testing.T) {
	card := model.NewObject("/c/anna.vcf", "1", map[string][]model.RawValue{
		"VERSION": {{Text: "4.0"}},
		"UID":     {{Text: "anna"}},
		"FN":      {{Text: "Анна"}},
		"RELATED": {{Text: "urn:uuid:petr"}},
	})
	note := model.NewObject("/c/n.ics", "1", map[string][]model.RawValue{
		"UID":         {{Text: "n1"}},
		"SUMMARY":     {{Text: "Sync-up"}},
		"DESCRIPTION": {{Text: "Ask [Анна](urn:uuid:anna) about it."}},
	})
	got := map[string][]namedRef{}
	for _, e := range indexOf(timeFmt{}, view.KindContact, []listed{{obj: card}}) {
		got["card"] = e.Mentions
	}
	for _, e := range indexOf(timeFmt{}, view.KindNote, []listed{{obj: note}}) {
		got["note"] = e.Mentions
	}
	if len(got["card"]) != 1 || got["card"][0].UID != "petr" {
		t.Errorf("the card's mentions = %v, want [petr]", got["card"])
	}
	if len(got["note"]) != 1 || got["note"][0].UID != "anna" {
		t.Errorf("the note's mentions = %v, want [anna]", got["note"])
	}
}

// The row's excerpt names the person the way a reader does — the link's words
// after an @ — and never cuts a letter in two: the set is Cyrillic, and a cut
// by bytes would leave half a letter at the edge.
func TestTheExcerptShowsTheWordsOfTheLink(t *testing.T) {
	text := "Уточнить у [Анна Ковалёва](urn:uuid:anna) про две недели на вёрстку после сдачи текста, а потом ещё про обложку и выходные."
	got := excerptAround(text, "anna")
	if strings.Contains(got, "urn:uuid") || strings.Contains(got, "](") {
		t.Errorf("the excerpt keeps the Markdown: %q", got)
	}
	if !strings.Contains(got, "@Анна Ковалёва") || !strings.HasPrefix(got, "Уточнить") {
		t.Errorf("the excerpt = %q, want the words around @Анна Ковалёва", got)
	}
	if !utf8.ValidString(got) || strings.HasSuffix(got, "\ufffd") {
		t.Errorf("the excerpt broke a letter: %q", got)
	}
	if long := excerptAround(strings.Repeat("слово ", 40)+"[Анна](urn:uuid:anna)"+strings.Repeat(" дальше", 20), "anna"); len([]rune(long)) > 161 || !strings.HasSuffix(long, "…") {
		t.Errorf("a long excerpt is %d runes: %q", len([]rune(long)), long)
	}
	// A text that does not name the card gives nothing, and so does an empty one.
	if excerptAround("Просто текст без ссылки.", "anna") != "" || excerptAround("", "anna") != "" {
		t.Error("a text without the link gave an excerpt")
	}
}
