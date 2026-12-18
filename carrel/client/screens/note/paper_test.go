package note

import (
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 18 (finding 67): plain glued a block's text and its
// children's with no separator, so a two-paragraph quotation printed as
// «OneTwo», a table as «NameAgeBob42», a nested list as «ParentChild». On
// paper a quotation and a table go line by line, and a block's own text is
// separated from what follows it.
func TestPaperSeparatesBlocksOfTheText(t *testing.T) {
	p := &view.NotePage{Doc: view.NoteDoc{Rendered: []view.Block{
		{Kind: view.BlockList, Children: []view.Block{
			{Kind: view.BlockItem, Text: "Parent", Children: []view.Block{
				{Kind: view.BlockList, Children: []view.Block{{Kind: view.BlockItem, Text: "Child"}}},
			}},
		}},
		{Kind: view.BlockQuote, Children: []view.Block{
			{Kind: view.BlockPara, Text: "One"},
			{Kind: view.BlockPara, Text: "Two"},
		}},
		{Kind: view.BlockTable, Children: []view.Block{
			{Kind: view.BlockRow, Header: true, Children: []view.Block{
				{Kind: view.BlockCell, Text: "Name"}, {Kind: view.BlockCell, Text: "Age"},
			}},
			{Kind: view.BlockRow, Children: []view.Block{
				{Kind: view.BlockCell, Text: "Bob"}, {Kind: view.BlockCell, Text: "42"},
			}},
		}},
	}}}
	html := Paper(p).Render()
	for _, glued := range []string{"ParentChild", "OneTwo", "NameAge", "Bob42", "NameAgeBob42"} {
		if strings.Contains(html, glued) {
			t.Errorf("blocks are glued as %q:\n%s", glued, html)
		}
	}
	for _, want := range []string{"Parent", "Child", "One", "Two", "Name", "Age", "Bob", "42"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in the printed note:\n%s", want, html)
		}
	}
}
