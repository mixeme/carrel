package mailbox

import (
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// The letter's page (s-mailbox-6…8, -11): its own head, its fields and text,
// the attachments and their downloads, the sender, what the text came from,
// and the source. A cut and an unknown charset are marks of the text, not a
// refusal; the whole letter remains one download away.
func TestLetter(t *testing.T) {
	page := &view.MailLetterPage{
		// Back lives in Shell now (the way back is the head's first button,
		// view.Shell.Back), so it is set with the shell.
		Shell: view.Shell{Title: "Вёрстка сборника",
			Back: &view.Action{Label: "Inbox", Icon: "i-back", Href: "/app/mail/home/inbox", Method: "GET", Enabled: true}},
		Subtitle: view.Runs{{Text: "home · Inbox · "}, {Text: "2026-09-24 10:12", Mark: view.RunMono}},
		Prev:     &view.Action{Label: "Newer letter", Icon: "i-up", Href: "/app/mail/home/inbox/48214", Method: "GET", Enabled: true},
		Next:     &view.Action{Label: "Older letter", Icon: "i-down", Href: "/app/mail/home/inbox/48190", Method: "GET", Enabled: true},
		Download: &view.Action{Label: "Download .eml", Icon: "i-download", Href: "/app/mail/home/inbox/48213/eml", Method: "GET", Enabled: true},
		Reply:    &view.Action{ID: "mail.reply", Label: "Reply", Icon: "i-reply", Href: "/app/mail/compose?reply=reply", Method: "GET", Primary: true, Enabled: true},
		ReplyAll: &view.Action{ID: "mail.replyall", Label: "Reply all", Icon: "i-replyall", Href: "/app/mail/compose?reply=all", Method: "GET", Enabled: true},
		Forward:  &view.Action{ID: "mail.forward", Label: "Forward", Icon: "i-forward", Href: "/app/mail/compose?reply=forward", Method: "GET", Enabled: true},
		Archive:  &view.Action{ID: "mail.archive", Label: "Archive", Icon: "i-archive", Href: "/app/mail/home/inbox?op=archive", Method: "POST", CSRF: "c", Name: "letter", Value: "48213", Enabled: true},
		Trash:    &view.Action{ID: "mail.trash", Label: "Trash", Icon: "i-trash", Hint: "Move to Trash", Href: "/app/mail/home/inbox?op=trash", Method: "POST", CSRF: "c", Name: "letter", Value: "48213", Enabled: true},
		Fields: []view.MailLetterField{
			{Label: "From", Name: "Анна Ковалёва ", Address: "a.kovaleva@example.org", Href: "mailto:a.kovaleva@example.org"},
			{Label: "Date", Address: "2026-09-24 10:12"},
		},
		Doc: view.MailLetterDoc{Title: "Вёрстка сборника", Rendered: []view.Block{
			{Kind: view.BlockPara, Children: []view.Block{{Kind: view.BlockLink, Text: "Как нас найти", Href: "https://slovo.example/contacts", Address: "slovo.example/contacts"}}},
			{Kind: view.BlockQuote, Text: "Анна, третья вёрстка у вас."},
		}},
		BadCharset: view.Runs{{Text: "Carrel does not know the charset "}, {Text: "x-carrel-nowhere", Mark: view.RunMono}, {Text: ": some characters may be wrong."}},
		Cut:        true,
		Rest:       view.Runs{{Text: "The text is cut at 1 MB: the rest of the letter is still on the server."}},
		Attachments: &view.MailLetterFiles{Count: 1, Rows: []view.MailAttachmentRow{{
			Name: "meeting.ics", Kind: ".ics · 2 KB", Icon: "i-cal", Href: "/app/mail/home/inbox/48213/part/3",
		}}},
		Sender:   view.MailLetterSender{Name: "Анна Ковалёва", Email: "a.kovaleva@example.org"},
		ShownAs:  view.Runs{{Text: "The letter's text part · it also has HTML"}},
		Original: &view.Action{Label: "Show original", Href: "/app/mail/home/inbox/48213/original", Method: "GET", Enabled: true},
		Source:   view.MailLetterSource{UID: "48213", Folder: "INBOX", Size: "2.6 MB", Read: "just now"},
	}
	got := Letter(page).Render()
	for _, want := range []string{
		"Вёрстка сборника", "home · Inbox · ", "2026-09-24 10:12",
		"mailto:a.kovaleva@example.org", "Как нас найти", "slovo.example/contacts",
		"tc-doc__quote", "Attachments", "meeting.ics", "/part/3",
		"Sender", "Shown as", "Show original", "UID", "just now",
		"x-carrel-nowhere", "The text is cut at 1 MB", "Download .eml", "/eml",
		"Reply all", "Forward", "Archive", "Move to Trash",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the letter does not draw %q", want)
		}
	}
	forms := LetterForms(page)
	found := false
	for _, f := range forms {
		if f.ID != "mail.archive" {
			continue
		}
		for _, field := range f.Fields {
			if field.Name == "letter" && field.Value == "48213" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("Archive has no form carrying this letter's UID: %+v", forms)
	}
}

// HTML-only says that its styles and pictures are absent, with the original
// right there (s-mailbox-11).
func TestLetterHTMLOnly(t *testing.T) {
	page := &view.MailLetterPage{
		HTMLOnly: true,
		ShownAs:  view.Runs{{Text: "Shown as text: the letter came only as HTML, without its styles and pictures."}},
		Original: &view.Action{Label: "Show original", Href: "/original", Method: "GET", Enabled: true},
		Doc: view.MailLetterDoc{Muted: 1, Rendered: []view.Block{
			{Kind: view.BlockPara, Text: "Сорок новинок осени"},
			{Kind: view.BlockList, Children: []view.Block{{Kind: view.BlockPara, Children: []view.Block{{Kind: view.BlockPara, Children: []view.Block{
				{Kind: view.BlockLink, Text: "«Переплётчик»", Href: "https://bookfair.example/b/1182", Address: "bookfair.example/b/1182"},
				{Kind: view.BlockPara, Text: " — роман, 2026"},
			}}}}}},
			{Kind: view.BlockPara, Text: "Смотреть все новинки"},
			{Kind: view.BlockPara, Text: "Вы получили это письмо. Отписаться"},
		}},
	}
	got := Letter(page).Render()
	notice := strings.Index(got, "the letter came only as HTML")
	text := strings.Index(got, "Сорок новинок осени")
	if notice < 0 || text < 0 || notice > text {
		t.Fatalf("the HTML notice does not stand above the text: %s", got)
	}
	if !strings.Contains(got, "Show original") {
		t.Error("the HTML notice has no way to the original")
	}
	if !strings.Contains(got, "tc-prose--muted") {
		t.Error("the HTML footer is not muted")
	}
	if !strings.Contains(got, "tc-dim--accent") || !strings.Contains(got, "bookfair.example/b/1182") {
		t.Errorf("a link in a bullet lost its link or address: %s", got)
	}
	list := strings.Index(got, "tc-doc__bullets")
	end := -1
	if list >= 0 {
		end = strings.Index(got[list:], "</ul>")
	}
	if list < 0 || end < 0 || !strings.Contains(got[list:list+end], "tc-dim--accent") {
		t.Errorf("the bullet itself has no accent link: %s", got)
	}
}
