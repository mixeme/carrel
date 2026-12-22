package web

import "testing"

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
