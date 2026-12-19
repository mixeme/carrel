package mailbox

import (
	"strings"
	"testing"
)

// Review 15.12.2026, step 10: plainBlocks did strings.ReplaceAll(text,
// "\nr\n", "\n") — a leftover: unflow has already turned CRLF into LF, and a
// lone CR (letters written on an old Mac) stayed in the text. A CR is a line
// break, so it is read as one.
func TestALoneCarriageReturnIsALineBreak(t *testing.T) {
	blocks := plainBlocks("первая строка\rвторая строка\r\rтретий абзац")
	for _, b := range blocks {
		if strings.ContainsRune(string(b.Text), '\r') {
			t.Errorf("a block keeps a CR: %q", b.Text)
		}
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks = %+v, want two paragraphs", blocks)
	}
	// A paragraph keeps its line break; what matters is that no CR is left
	// in the text and that both lines stand in the first paragraph.
	got := plainOf(blocks[0])
	if !strings.Contains(got, "первая строка") || !strings.Contains(got, "вторая строка") {
		t.Errorf("the first paragraph = %q", got)
	}
}
