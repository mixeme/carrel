package cal

import (
	"testing"

	"carrel.dev/carrel/server/view"
)

// A mention is a link of a text to a card, @[Имя](urn:uuid:…): the block
// keeps the name with @, the UID it names and no address of its own — the
// page settles where it leads (mentions-4). A link of another kind is what
// it was; a bare UID is a card's property form, not a text's.
func TestRenderMarkdownMention(t *testing.T) {
	blocks := RenderMarkdown("Письмо пишет @[Анна Ковалёва](urn:uuid:4f2b-9c31-a0e7), черновик.")
	if len(blocks) != 1 || len(blocks[0].Children) != 3 {
		t.Fatalf("blocks = %+v", blocks)
	}
	m := blocks[0].Children[1]
	if m.Kind != view.BlockLink || !m.Mention || m.Ref != "4f2b-9c31-a0e7" || m.Href != "" || string(m.Text) != "@Анна Ковалёва" {
		t.Errorf("the mention = %+v", m)
	}
	if got := string(blocks[0].Children[0].Text); got != "Письмо пишет " {
		t.Errorf("the words before = %q", got)
	}

	// The prefix in capitals is the same mention, and its UID keeps its case.
	m = RenderMarkdown("@[Пётр](URN:UUID:9C1E-07f2-B4a1)")[0].Children[0]
	if !m.Mention || m.Ref != "9C1E-07f2-B4a1" || string(m.Text) != "@Пётр" {
		t.Errorf("a mention in capitals = %+v", m)
	}
	// A bare UID and an ordinary link are not mentions.
	blocks = RenderMarkdown("[x](4f2b-9c31-a0e7) and [y](https://example.org/a)")
	for _, b := range blocks[0].Children {
		if b.Mention {
			t.Errorf("%+v is taken for a mention", b)
		}
	}
}
