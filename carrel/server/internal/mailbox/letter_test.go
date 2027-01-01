package mailbox

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/view"
)

// The letter of s-mailbox-6 as it arrives: a plain part and an HTML twin,
// a quotation under the text, a link whose address is shown, three parts
// attached. One letter, read for its page (M-5).
const letterOfFrames = `From: =?utf-8?B?0JDQvdC90LAg0JrQvtCy0LDQu9GR0LLQsA==?= <a.kovaleva@example.org>
To: =?utf-8?B?0JzQuNGF0LDQuNC7INCV0L3Rg9GH0LXQvdC60L4=?= <mix@home.example>
Cc: Pyotr <p.smirnov@example.org>
Subject: =?utf-8?Q?=D0=92=D1=91=D1=80=D1=81=D1=82=D0=BA=D0=B0_=D1=81=D0=B1=D0=BE=D1=80=D0=BD=D0=B8=D0=BA=D0=B0?=
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary=part

--part
Content-Type: text/plain; charset=utf-8

Михаил, добрый день!
Прислала правки — они в PDF. Главное: на с. 14 съехали подписи.
Схема проезда — на сайте: https://slovo.example/contacts.
> Анна, третья вёрстка у вас.
--
Анна Ковалёва

--part
Content-Type: text/html; charset=utf-8
Content-Disposition: inline

<html><head><style>p{}</style></head><body><p>HTML twin</p></body></html>

--part
Content-Type: text/calendar; name=meeting.ics
Content-Disposition: attachment; filename=meeting.ics
Content-Transfer-Encoding: base64

QkVHSU46VkNBTEVOREFSDQpFTkQ6VkNBTEVOREFSDQo=

--part
Content-Type: application/pdf; name="правки.pdf"
Content-Disposition: attachment; filename="правки.pdf"

%PDF-1.4
--part--
`

// Reading one letter for its page: the headers as the frames name them, the
// text as blocks of a note — a quotation a block of its own, a link with its
// address —, the parts listed, and \Seen still off until the page marks it.
func TestALetterReadsAsBlocks(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", letterOfFrames, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, err := c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		one, err := c.Read("INBOX", page.Letters[0].UID, 1<<20)
		if err != nil {
			return err
		}
		if one.From != "Анна Ковалёва <a.kovaleva@example.org>" || one.To != "Михаил Енученко <mix@home.example>" ||
			one.CC != "Pyotr <p.smirnov@example.org>" || !strings.HasPrefix(one.Topic, "Вёрстка сборника") {
			t.Errorf("headers = %q, %q, %q, %q", one.From, one.To, one.CC, one.Topic)
		}
		if one.Seen {
			t.Error("reading the letter marked it read: it is BODY.PEEK, \\Seen is the opening's own command")
		}
		if one.HTML {
			t.Error("HTML = true: a text/plain part is there, it is what the page shows")
		}
		if one.BadCharset != "" || one.Cut {
			t.Errorf("BadCharset=%q Cut=%v", one.BadCharset, one.Cut)
		}
		// The blocks: paragraphs, the link with its address, the quotation,
		// the signature as a paragraph of its own.
		var kinds []string
		var link *view.Block
		var quote *view.Block
		for i := range one.Blocks {
			b := &one.Blocks[i]
			kinds = append(kinds, string(b.Kind))
			for j := range b.Children {
				if b.Children[j].Kind == view.BlockLink {
					link = &b.Children[j]
				}
			}
			if b.Kind == view.BlockQuote {
				quote = b
			}
		}
		if !strings.Contains(strings.Join(kinds, " "), "para") {
			t.Errorf("kinds = %v", kinds)
		}
		if link == nil || link.Href != "https://slovo.example/contacts" || link.Address != "slovo.example/contacts" {
			t.Errorf("link = %+v", link)
		}
		if quote == nil || len(quote.Children) == 0 || !strings.Contains(plainOf(*quote), "третья вёрстка") {
			t.Errorf("quotation = %+v", quote)
		}
		if !strings.Contains(plainOf(one.Blocks[len(one.Blocks)-1]), "Анна Ковалёва") {
			t.Errorf("the signature did not stay a paragraph: %+v", one.Blocks)
		}
		// The parts: the .ics of 2 KB's body, the PDF, and nothing of the
		// HTML twin (it is the letter's text, not an attachment).
		var names []string
		for _, part := range one.Parts {
			names = append(names, part.Name+"|"+part.Key())
		}
		if strings.Join(names, " ") != "meeting.ics|3 правки.pdf|4" {
			t.Errorf("parts = %q", names)
		}
		return nil
	})
}

// Plain bullets become the same list block as HTML bullets, so the letter of
// s-mailbox-6 has its paragraph, list, linked paragraph and quotation in that
// order rather than one undivided paragraph.
func TestPlainBulletList(t *testing.T) {
	blocks := plainBlocks("Главное:\n\n- одно\n- два\n\nВ четверг: https://example.org.\n\n> цитата")
	if len(blocks) != 4 || blocks[0].Kind != view.BlockPara || blocks[1].Kind != view.BlockList ||
		blocks[2].Kind != view.BlockPara || blocks[3].Kind != view.BlockQuote {
		t.Fatalf("blocks = %+v", blocks)
	}
	if len(blocks[1].Children) != 2 || plainOf(blocks[1]) != "однодва" {
		t.Errorf("list = %+v", blocks[1])
	}
}

// plainOf is the words of a block and its children.
func plainOf(b view.Block) string {
	out := string(b.Text)
	for _, c := range b.Children {
		out += plainOf(c)
	}
	return out
}

// The opening marks the letter read by its own command, and reading it
// again writes nothing: MarkSeen is asked once, \Seen stays (M-5).
func TestOpeningMarksReadOnce(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", letterOfFrames, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, _ := c.Page("INBOX", 50)
		uid := page.Letters[0].UID
		if err := c.MarkSeen("INBOX", uid); err != nil {
			return err
		}
		folders, _ := c.Folders()
		if folders[0].Unseen != 0 {
			t.Errorf("unread after the opening = %d", folders[0].Unseen)
		}
		one, err := c.Read("INBOX", uid, 1<<20)
		if err != nil {
			return err
		}
		if !one.Seen {
			t.Error("the letter read again is not seen")
		}
		// Reading it left it seen: BODY.PEEK marked nothing new.
		folders, _ = c.Folders()
		if folders[0].Unseen != 0 {
			t.Errorf("unread after reading a seen letter = %d", folders[0].Unseen)
		}
		return nil
	})
}

// A letter that came only as HTML is turned into blocks of a note, and its
// original is the HTML itself (M-5, s-mailbox-11, -12).
func TestAnHTMLLetterIsTranslated(t *testing.T) {
	const htmlOnly = `From: Knizhnaya <news@fair.example>
Subject: Rassylka
MIME-Version: 1.0
Content-Type: text/html; charset=utf-8

<html><head><title>ignored</title><style>p{color:red}</style></head>
<body><h1>Сорок новинок осени</h1>
<p>Мы собрали книги: <strong>прозу</strong>, <em>нон-фикшн</em> и детское.</p>
<ul><li>Переплётчик</li><li>Как устроена типография</li></ul>
<p>Предзаказ до 5 октября. <a href="https://click.mailer.example/c/8f3a">Отписаться</a></p>
<blockquote>цитата рассылки</blockquote>
<img src="https://cdn.bookfair.example/cover.png" alt="обложка">
<footer><p>Вы получили рассылку. <a href="https://fair.example/unsubscribe">Отписаться</a></p></footer>
</body></html>
`
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", htmlOnly, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, _ := c.Page("INBOX", 50)
		one, err := c.Read("INBOX", page.Letters[0].UID, 1<<20)
		if err != nil {
			return err
		}
		if !one.HTML {
			t.Fatal("HTML = false for a letter that came only as HTML")
		}
		if one.Muted != 1 || len(one.Blocks) == 0 || !strings.Contains(plainOf(one.Blocks[len(one.Blocks)-1]), "Отписаться") {
			t.Errorf("footer: muted=%d blocks=%+v", one.Muted, one.Blocks)
		}
		var text strings.Builder
		var sawHeading, sawList, sawQuote, sawLink, sawBadHref bool
		for _, b := range one.Blocks {
			switch b.Kind {
			case view.BlockHeading:
				sawHeading = true
			case view.BlockList:
				sawList = len(b.Children) == 2
			case view.BlockQuote:
				sawQuote = true
			}
			if name := strings.ToLower(plainOf(b)); strings.Contains(name, "style") || strings.Contains(name, "color") ||
				strings.Contains(name, "ignored") || strings.Contains(name, "обложка") {
				sawBadHref = true
			}
			text.WriteString(plainOf(b))
			text.WriteString("\n")
			if b.Kind == view.BlockPara {
				for _, c := range b.Children {
					if c.Kind == view.BlockLink {
						sawLink = sawLink || c.Href == "https://click.mailer.example/c/8f3a" && c.Address == "click.mailer.example/c/8f3a"
					}
				}
			}
		}
		if !sawHeading || !sawList || !sawQuote || !sawLink {
			t.Errorf("blocks: heading=%v list=%v quote=%v link=%v (%s)", sawHeading, sawList, sawQuote, sawLink, text.String())
		}
		if sawBadHref {
			t.Errorf("a letter's style, title or picture leaked into its text: %s", text.String())
		}
		// The original is the HTML itself.
		var out bytes.Buffer
		if _, _, err := c.Original("INBOX", page.Letters[0].UID, &out); err != nil {
			return err
		}
		if !strings.Contains(out.String(), "<h1>Сорок новинок осени</h1>") {
			t.Errorf("original = %q", out.String())
		}
		return nil
	})
}

// A footer counts the blocks it actually contributed to the whole body: its
// paragraphs can be one inline run there, and must not mute the letter's own
// last paragraph by being counted separately.
func TestHTMLFooterCountsItsRenderedBlocks(t *testing.T) {
	blocks, muted := htmlBlocks([]byte(`<html><body><p>main text</p><footer><p>foot one</p><p>foot two</p></footer></body></html>`))
	if len(blocks) != 2 || muted != 1 {
		t.Fatalf("blocks=%d muted=%d: %+v", len(blocks), muted, blocks)
	}
	if !strings.Contains(plainOf(blocks[0]), "main text") || strings.Contains(plainOf(blocks[0]), "foot") {
		t.Errorf("the letter's last paragraph was folded into the footer: %+v", blocks[0])
	}
	if !strings.Contains(plainOf(blocks[1]), "foot one") || !strings.Contains(plainOf(blocks[1]), "foot two") {
		t.Errorf("footer = %+v", blocks[1])
	}
}

// An unknown charset is no refusal: the text comes as it is, the charset is
// named, and koi8-r and windows-1251 are read (M-11, s-mailbox-8).
func TestCharsetsAreReadOrNamed(t *testing.T) {
	for _, tc := range []struct {
		name, charset, body, want, bad string
	}{
		{"koi8-r", "koi8-r", "=F3=CD=C5=D4=C1 =D7=CF =D7=CC=CF=D6=C5=CE=C9=C9", "Смета во вложении", ""},
		{"windows-1251", "windows-1251", "=D1=EC=E5=F2=E0 =E2=EE =E2=EB=EE=E6=E5=ED=E8=E8", "Смета во вложении", ""},
		{"unknown", "x-carrel-nowhere", "Добрий день", "Добрий день", "x-carrel-nowhere"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			letter := "From: P <p@example.org>\nSubject: S\nContent-Type: text/plain; charset=" + tc.charset + "\nContent-Transfer-Encoding: quoted-printable\n\n" + tc.body + "\n"
			s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
			s.Append(t, "INBOX", letter, day)
			p, m := poolOver(t, s, 4)
			use(t, p, "s1", m, func(c *Conn) error {
				page, _ := c.Page("INBOX", 50)
				one, err := c.Read("INBOX", page.Letters[0].UID, 1<<20)
				if err != nil {
					return err
				}
				var got strings.Builder
				for _, b := range one.Blocks {
					got.WriteString(plainOf(b))
					got.WriteString(" ")
				}
				if !strings.Contains(got.String(), tc.want) {
					t.Errorf("text = %q, want %q", got.String(), tc.want)
				}
				if one.BadCharset != tc.bad {
					t.Errorf("bad charset = %q, want %q", one.BadCharset, tc.bad)
				}
				return nil
			})
		})
	}
}

// A letter longer than the ceiling is cut where the ceiling ends, and the
// page says so (s-mailbox-8: CARREL_MAILBOX_MAX_TEXT_BYTES, 1 MB).
func TestALongLetterIsCutAndSaysSo(t *testing.T) {
	line := strings.Repeat("Слово ", 20) + "\n"
	body := strings.Repeat(line, 30000) // ~3.4 MB of text
	letter := "From: P <p@example.org>\nSubject: Long\nContent-Type: text/plain; charset=utf-8\n\n" + body
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", letter, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, _ := c.Page("INBOX", 50)
		one, err := c.Read("INBOX", page.Letters[0].UID, 4096)
		if err != nil {
			return err
		}
		if !one.Cut {
			t.Error("a letter longer than the ceiling is not marked cut")
		}
		if len(one.Blocks) == 0 {
			t.Error("the cut letter has no text")
		}
		return nil
	})
}

// A part of a letter is streamed as it comes, decoded from base64 on the
// way: the .eml is the letter whole (M-5, M-8, S-29.4).
func TestPartsAndTheWholeLetterStream(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", letterOfFrames, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, _ := c.Page("INBOX", 50)
		uid := page.Letters[0].UID
		one, err := c.Read("INBOX", uid, 1<<20)
		if err != nil {
			return err
		}
		var ics bytes.Buffer
		var part Part
		for _, pt := range one.Parts {
			if pt.Name == "meeting.ics" {
				part = pt
			}
		}
		if _, err := c.Stream("INBOX", uid, part, &ics); err != nil {
			return err
		}
		if !strings.Contains(ics.String(), "BEGIN:VCALENDAR") {
			t.Errorf("the .ics part = %q: base64 was not decoded on the way", ics.String())
		}
		var whole bytes.Buffer
		if _, err := c.StreamWhole("INBOX", uid, &whole); err != nil {
			return err
		}
		if !strings.HasPrefix(whole.String(), "From:") || !strings.Contains(whole.String(), "boundary=part") {
			t.Errorf("the .eml does not begin with the letter's headers: %q", whole.String()[:60])
		}
		// A part the letter does not carry.
		if _, err := c.Stream("INBOX", uid, Part{Path: []int{9}}, &bytes.Buffer{}); err == nil {
			t.Error("a missing part was streamed")
		}
		return nil
	})
}

// The neighbours of a letter are the letters beside it in the order they
// arrived: the younger and the older (s-mailbox-6's ↑ and ↓).
func TestNeighboursOfALetter(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	for i := 0; i < 3; i++ {
		s.Append(t, "INBOX", "From: p@example.org\r\nSubject: L\r\n\r\nТело.\r\n", day.Add(time.Duration(i)*time.Hour))
	}
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, _ := c.Page("INBOX", 50)
		uids := []imap.UID{page.Letters[2].UID, page.Letters[1].UID, page.Letters[0].UID} // oldest first
		younger, older, err := c.Neighbours("INBOX", uids[1])
		if err != nil {
			return err
		}
		if younger != uids[0] || older != uids[2] {
			t.Errorf("neighbours of the middle = %d, %d; want %d, %d", younger, older, uids[0], uids[2])
		}
		if y, _, _ := c.Neighbours("INBOX", uids[0]); y != 0 {
			t.Errorf("the oldest has a younger neighbour: %d", y)
		}
		if _, o, _ := c.Neighbours("INBOX", uids[2]); o != 0 {
			t.Errorf("the newest has an older neighbour: %d", o)
		}
		return nil
	})
}

// flowed is RFC 3676's format: a line ending in a space goes on in the next
// one, space-stuffing taken off (M-5).
func TestFlowedTextIsUnflown(t *testing.T) {
	got := string(unflow([]byte("This line flows \ninto the next one.\n\n > quoted\n")))
	if !strings.Contains(got, "This line flows into the next one.") {
		t.Errorf("flowed = %q", got)
	}
	// Space-stuffing: « > quoted» is a line that begins with a space; what
	// stays is «> quoted», a quotation's mark — not a stuffed space.
	if d := quoteDepth("> quoted"); d != 1 || plainOf(view.Block{Text: view.Text(got)}) == "" {
		t.Errorf("flowed = %q", got)
	}
	if !strings.Contains(got, "\n> quoted") {
		t.Errorf("the space-stuffing was not taken off: %q", got)
	}
}

// M-7: the text view of a letter written out for a reply to quote — a
// paragraph a line, a list item under «— », a quotation a level deeper, a
// link with its address, a blank line between blocks.
func TestTextLinesOfALetter(t *testing.T) {
	blocks := plainBlocks("Главное:\n\n- одно\n- два\n\nСхема: https://slovo.example/contacts\n\n> цитата\n> вторая")
	want := []string{"Главное:", "", "— одно", "", "— два", "", "Схема: https://slovo.example/contacts", "", "> цитата", "> вторая"}
	if got := TextLines(blocks); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("lines = %q, want %q", got, want)
	}
	// A link under other words keeps the address beside them.
	words := []view.Block{{Kind: view.BlockPara, Children: []view.Block{
		{Kind: view.BlockPara, Text: "Как нас найти"},
		{Kind: view.BlockLink, Text: "здесь", Href: "https://slovo.example/contacts", Address: "slovo.example/contacts"},
	}}}
	if got := TextLines(words); len(got) != 1 || got[0] != "Как нас найтиздесь (slovo.example/contacts)" {
		t.Errorf("link line = %q", got)
	}
	// An HTML letter's blocks are quoted the same way.
	rich, _ := htmlBlocks([]byte("<p>Раз</p><ul><li>два</li></ul><blockquote><p>три</p></blockquote>"))
	if got := TextLines(rich); strings.Join(got, "|") != "Раз||— два||> три" {
		t.Errorf("html lines = %q", got)
	}
}

// M-7: a letter read for a reply carries its own Message-ID in angle
// brackets and the ids of the thread before it; a malformed id is left out.
func TestALetterCarriesItsThread(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Re: Тема\r\nMessage-ID: <second@example.org>\r\n"+
		"References: <first@example.org>\r\n <third@example.org>\r\n broken\r\n\r\nТекст.\r\n", day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, err := c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		one, err := c.Read("INBOX", page.Letters[0].UID, 1<<20)
		if err != nil {
			return err
		}
		if one.MessageID != "<second@example.org>" {
			t.Errorf("MessageID = %q", one.MessageID)
		}
		if strings.Join(one.References, " ") != "<first@example.org> <third@example.org>" {
			t.Errorf("References = %q", one.References)
		}
		return nil
	})
}

// M-7: a draft is appended with \Draft and unread, and the server gives it a
// UID — the next version replaces this one. Removing a letter takes it out
// of the folder for good where the server has UIDPLUS, and leaves it marked
// where it has not.
// Review 15.12.2026, step 1: linkify calls linkAt from the start of every
// word; while linkAt lowercases the whole tail, the time is quadratic — a
// 200 KB letter without links takes over a minute. Comparing the scheme in
// place keeps it in tens of milliseconds and leaves every link as it was.
func TestLinkifyOfALongTextWithoutLinks(t *testing.T) {
	// Solid Russian text without a single link: word after word, so that
	// linkify reaches linkAt at each of them.
	var b strings.Builder
	word := "Проверка схема проезда записка вёрстка сборника подписи "
	for b.Len() < 200<<10 {
		b.WriteString(word)
	}
	text := b.String()

	started := time.Now()
	blocks := linkify(text)
	// A second, not 100 ms: the budget guards against the quadratic version
	// (over a minute), it does not measure the machine — under a full run
	// the linear one took 0.20 s (01.01.2027).
	if d := time.Since(started); d > time.Second {
		t.Errorf("linkify of %d bytes took %s, want under 1 s", len(text), d)
	}
	if len(blocks) != 1 || blocks[0].Kind != view.BlockPara {
		t.Errorf("a text without links is one paragraph, got %d blocks", len(blocks))
	}
}

// A link at the very end of a long text, and mailto: after it, stay links.
func TestLinkAtKeepsTheTailLinks(t *testing.T) {
	var b strings.Builder
	for b.Len() < 200<<10 {
		b.WriteString("слово ")
	}
	text := b.String() + "https://slovo.example/contacts."
	start, end := linkAt(text, len(text)-len("https://slovo.example/contacts."))
	if start == 0 && end == 0 {
		t.Error("the link at the tail was not found")
	}
	if got := text[start:end]; got != "https://slovo.example/contacts" {
		t.Errorf("link = %q, the full stop stays with the sentence", got)
	}
	const mail = "Напишите: mailto:ann@example.org"
	start, end = linkAt(mail, len("Напишите: "))
	if start == 0 && end == 0 {
		t.Error("the mailto: link was not found")
	}
	if got := mail[start:end]; got != "mailto:ann@example.org" {
		t.Errorf("mailto link = %q", got)
	}
}

func TestAppendDraftAndRemove(t *testing.T) {
	letter := []byte("From: mix@home.example\r\nSubject: Тема\r\n\r\nТекст.\r\n")
	for _, caps := range []imap.CapSet{{imap.CapIMAP4rev2: {}}, {imap.CapIMAP4rev1: {}}} {
		s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Drafts": nil}, caps)
		p, m := poolOver(t, s, 4)
		use(t, p, "s1", m, func(c *Conn) error {
			uid, err := c.AppendDraft("Drafts", letter)
			if err != nil {
				return err
			}
			if uid == 0 {
				t.Error("the server gave the draft no UID")
			}
			if !slices.Contains(s.Flags(t, "Drafts", uint32(uid)), imap.FlagDraft) {
				t.Errorf("the draft is not marked: %v", s.Flags(t, "Drafts", uint32(uid)))
			}
			one, err := c.Read("Drafts", uid, 1<<20)
			if err != nil {
				return err
			}
			if one.Seen || one.Topic != "Тема" {
				t.Errorf("the draft = %+v", one)
			}
			if err := c.Remove("Drafts", uid); err != nil {
				return err
			}
			page, err := c.Page("Drafts", 50)
			if err != nil {
				return err
			}
			want := 0
			if !caps.Has(imap.CapUIDPlus) {
				want = 1 // marked, and the folder's clean-up takes it
			}
			if len(page.Letters) != want {
				t.Errorf("after Remove the folder holds %d letters, want %d", len(page.Letters), want)
			}
			return nil
		})
	}
}
