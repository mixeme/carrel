package web

import (
	"testing"

	"carrel.dev/carrel/server/internal/model"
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
// once, and other properties are not links to a person.
func TestCardRefsReadTheCardsLinkProperties(t *testing.T) {
	obj := model.NewObject("/c/g.vcf", "1", map[string][]model.RawValue{
		"VERSION":                    {{Text: "4.0"}},
		"UID":                        {{Text: "g1"}},
		"FN":                         {{Text: "Team"}},
		"KIND":                       {{Text: "group"}},
		"MEMBER":                     {{Text: "urn:uuid:m1"}, {Text: "m2"}, {Text: "urn:uuid:m1"}},
		"RELATED":                    {{Text: "URN:UUID:R1"}},
		"X-ADDRESSBOOKSERVER-MEMBER": {{Text: "a1"}},
		"EMAIL":                      {{Text: "team@example.org"}},
		"NOTE":                       {{Text: "not a link to m3"}},
	})
	got := cardRefs(obj)
	// In the order of the properties, as linkProps names them: RELATED,
	// MEMBER, then Apple's group property.
	want := []string{"R1", "m1", "m2", "a1"}
	if len(got) != len(want) {
		t.Fatalf("cardRefs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref %d = %q, want %q", i, got[i], want[i])
		}
	}
	if cardRefs(nil) != nil {
		t.Error("a nil card named something")
	}
}
