package web

import (
	"testing"

	"carrel.dev/carrel/server/view"
)

// M-7: the signature block of the text follows the sender chosen — a
// mailbox's own block, none for a mailbox without a signature —, and a
// block the person has changed stays as it is for good.
func TestSignatureFollowsTheSender(t *testing.T) {
	d := &mailDraft{Body: "Набрано.", Quote: "2026-12-06 10:00, Анна:\n> Текст."}
	if !d.followSender("-- \nhome") || d.Body != "Набрано.\n\n-- \nhome" || d.Sig != "-- \nhome" {
		t.Fatalf("the block was not put in: %q", d.Body)
	}
	if d.text() != "Набрано.\n\n-- \nhome\n\n2026-12-06 10:00, Анна:\n> Текст." {
		t.Errorf("the sheet's text = %q", d.text())
	}
	if !d.followSender("-- \noffice") || d.Body != "Набрано.\n\n-- \noffice" {
		t.Fatalf("another sender: %q", d.Body)
	}
	// A sender without a signature: the block goes, the text stays.
	if !d.followSender("") || d.Body != "Набрано." {
		t.Fatalf("no signature: %q", d.Body)
	}
	if d.followSender("") {
		t.Error("the same sender changed the text again")
	}
	// Words added to the block make it the person's: it stays as it is,
	// whatever sender comes next.
	d.followSender("-- \nhome")
	d.Body = "Набрано.\n\n-- \nhome, с уважением"
	if d.followSender("-- \noffice") || d.Body != "Набрано.\n\n-- \nhome, с уважением" || !d.SigEdited {
		t.Fatalf("an edited block was replaced: %q", d.Body)
	}
	if d.followSender("-- \nthird") || d.Body != "Набрано.\n\n-- \nhome, с уважением" {
		t.Fatalf("a block was put into an edited text: %q", d.Body)
	}
	// A block between other lines is the service's too.
	e := &mailDraft{Body: "Раз\n\n-- \nhome\n\nДва", Sig: "-- \nhome"}
	if !e.followSender("") || e.Body != "Раз\n\nДва" {
		t.Errorf("a block between lines: %q", e.Body)
	}
}

// M-7: the quotation stays apart from what the person wrote while it stands
// as the service wrote it; once it is changed, it is text.
func TestKeepTextTellsTheQuotationFromTheText(t *testing.T) {
	quote := "2026-12-06 10:00, Анна:\n> Текст."
	d := &mailDraft{Body: "-- \nhome", Quote: quote}
	d.keepText("Ответ.\n\n-- \nhome\n\n" + quote + "\n")
	if d.Body != "Ответ.\n\n-- \nhome" || d.Quote != quote {
		t.Fatalf("body %q quote %q", d.Body, d.Quote)
	}
	d.keepText("Ответ.\n\n-- \nhome\n\n2026-12-06 10:00, Анна:\n> Другой текст.")
	if d.Quote != "" || d.Body != "Ответ.\n\n-- \nhome\n\n2026-12-06 10:00, Анна:\n> Другой текст." {
		t.Fatalf("body %q quote %q", d.Body, d.Quote)
	}
	// The links the letter makes stand above the signature block.
	if got := withLinks("Ответ.\n\n-- \nhome", "-- \nhome", []string{"a — http://x/1", "b — http://x/2"}); got != "Ответ.\n\na — http://x/1\nb — http://x/2\n\n-- \nhome" {
		t.Errorf("links = %q", got)
	}
	if got := withLinks("Ответ.", "", []string{"a — http://x/1"}); got != "Ответ.\n\na — http://x/1" {
		t.Errorf("links without a block = %q", got)
	}
}

// M-7, s-mailbox-18: the line under the list of a mailbox letter names the
// mailbox and what it takes, then what does not fit and how long its link
// lives. Without a link there is no line.
func TestLinksLineOfAMailboxLetter(t *testing.T) {
	video := mailPart{What: "file", Kind: view.KindFile, Title: "Съёмка обложки", Name: "съёмка-обложки.mov", Media: "video/quicktime", Size: 38 << 20, AsLink: true}
	pdf := mailPart{What: "file", Kind: view.KindFile, Title: "Правки", Name: "правки.pdf", Media: "application/pdf", Size: 1 << 20}
	want := "home takes letters up to 25 MB, and the video alone is 38 MB. It goes as a link for 30 days; revoke it in Published links."
	if got := wordsOf(linksLineOwn("home", 25<<20, []mailPart{video, pdf})); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
	if linksLineOwn("home", 25<<20, []mailPart{pdf}) != nil {
		t.Error("a line without a link")
	}
}

// wordsOf is the words of runs, one after another.
func wordsOf(r view.Runs) string {
	out := ""
	for _, run := range r {
		out += string(run.Text)
	}
	return out
}
