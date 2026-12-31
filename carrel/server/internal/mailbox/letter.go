package mailbox

import (
	"bufio"
	"bytes"
	"errors"
	"math"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

// ErrNoLetter is a UID the folder does not hold: the letter was removed or
// the address is stale — a missing page, not a failure of the mailbox.
var ErrNoLetter = errors.New("mailbox: no such letter in the folder")

// Reading one letter (carrel-mailbox.md M-5, s-mailbox-6…13): its headers,
// its text as the blocks of a note, its parts listed. The list, the search
// and the fan read a letter without touching it — BODY.PEEK everywhere;
// \Seen is the opening's own command, one, sent by the screen of the letter
// (MarkSeen).

// One is a letter read far enough to show (M-5): the envelope fields the
// page names, its text as blocks, and the parts it carries.
type One struct {
	UID   imap.UID
	From  string // «Анна Ковалёва <a.kovaleva@example.org>», as the header says it
	To    string
	CC    string
	Reply string // Reply-To, where it differs from From; empty — none
	Topic string
	Date  time.Time
	Size  int64
	Seen  bool
	// MessageID is the letter's own id in angle brackets, and References the
	// ids of the letters before it in the thread: what a reply quotes in its
	// headers (carrel-mailbox.md M-7). Empty when the letter carries none.
	MessageID  string
	References []string
	// Bcc is the blind copies a draft was saved with, as the header says
	// them: the envelope of a draft in Drafts does not carry them (M-7).
	Bcc string

	// Blocks is the letter's text as a note's text (C-6.9): paragraphs,
	// lists, quotations, links with their address. An HTML-only letter is
	// turned into these blocks (M-5).
	Blocks []view.Block
	// Muted is how many trailing Blocks came from the HTML letter's <footer>.
	Muted int
	// HTML — the text part the blocks came from was text/html: «Shown as»
	// says so, and the original may be opened (s-mailbox-6).
	HTML bool
	// HasHTML — the letter carries a text/html part at all: a letter shown
	// by its text part that «also has HTML» still opens the original
	// (s-mailbox-6: «The letter's text part · it also has HTML»).
	HasHTML bool
	// Cut — the text is longer than CARREL_MAILBOX_MAX_TEXT_BYTES: it ends
	// where the ceiling ends and says so (s-mailbox-8).
	Cut bool
	// BadCharset is the charset the text part declares and Carrel does not
	// know: the text is shown as it is, the mark names the charset
	// (s-mailbox-8). Empty — the charset was read or none was declared.
	BadCharset string
	// Parts are the letter's attachments in the order they come (M-5:
	// «Вложения — список: имя, тип, размер»).
	Parts []Part
}

// Part is one attachment of a letter: its path in the message's structure
// (the IMAP part number, RFC 3501 §6.4.5), its name, its media type and its
// size, and whether it is a picture the letter shows rather than a file it
// carries (an inline part with a Content-ID — a cid: of the original).
type Part struct {
	Path     []int // «2.1»
	Name     string
	Media    string
	Encoding string // base64, quoted-printable, 7bit…: how it is coded on the server
	Charset  string
	Size     int64
	Inline   bool
}

// Key is the path as the download address carries it: «2.1».
func (p Part) Key() string {
	var b strings.Builder
	for i, n := range p.Path {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.Itoa(n))
	}
	return b.String()
}

// readPart is the part the letter's text is read from: the path in the
// message's structure, how it is encoded and in which charset, and whether
// it is HTML.
type readPart struct {
	path     []int
	html     bool
	encoding string
	charset  string
	size     uint32
}

// Read reads one letter of a folder (M-5) for its page: the envelope, the
// flags, the size and the structure first, then the text part alone, and no
// more of it than maxText bytes of source. Nothing is marked read.
func (c *Conn) Read(folder string, uid imap.UID, maxText int64) (One, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return One{}, err
	}
	msgs, err := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{
		UID: true, Flags: true, Envelope: true, RFC822Size: true, InternalDate: true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
	}).Collect()
	if err != nil {
		return One{}, err
	}
	if len(msgs) == 0 {
		return One{}, ErrNoLetter
	}
	m := msgs[0]
	one := One{UID: uid, Size: m.RFC822Size, Date: m.InternalDate}
	for _, f := range m.Flags {
		if f == imap.FlagSeen {
			one.Seen = true
		}
	}
	if e := m.Envelope; e != nil {
		one.Topic = strings.TrimSpace(e.Subject)
		one.From = addrs(e.From)
		one.To = addrs(e.To)
		one.CC = addrs(e.Cc)
		one.Reply = addrs(e.ReplyTo)
		if len(e.ReplyTo) > 0 && one.Reply == one.From {
			one.Reply = ""
		}
		// The envelope carries the id without its angle brackets.
		if e.MessageID != "" {
			one.MessageID = "<" + strings.TrimSpace(e.MessageID) + ">"
		}
	}
	if m.BodyStructure == nil {
		return one, nil
	}
	text, parts, hasHTML := structureOf(m.BodyStructure)
	one.Parts, one.HasHTML = parts, hasHTML
	if text == nil {
		return one, nil
	}
	// The text part alone, and no more of its source than the ceiling plus
	// a little: what is cut is named (s-mailbox-8), not fetched. With it the
	// References header, which the envelope does not carry: a reply needs
	// the thread's ids (M-7).
	limit := maxText
	if limit <= 0 {
		limit = 1 << 20
	}
	section := &imap.FetchItemBodySection{Part: text.path, Peek: true, Partial: &imap.SectionPartial{Size: limit + 4096}}
	refs := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"References", "Bcc"}, Peek: true}
	got, err := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section, refs}}).Collect()
	if err != nil {
		return one, err
	}
	if len(got) == 0 {
		return one, nil
	}
	one.References, one.Bcc = threadOf(got[0].FindBodySection(refs))
	if len(got[0].BodySection) == 0 {
		return one, nil
	}
	src := got[0].FindBodySection(section)
	one.HTML = text.html
	body, unknown := decodeText(src, text.encoding, text.charset)
	if unknown != "" {
		one.BadCharset = unknown
	}
	var cut bool
	body, cut = cutBytes(body, limit)
	// The source was cut by the fetch, or the part is longer than what came:
	// the letter goes on past what is shown (s-mailbox-8).
	one.Cut = cut || int64(text.size) > int64(len(src))
	if text.html {
		one.Blocks, one.Muted = htmlBlocks(body)
	} else {
		one.Blocks = plainBlocks(string(unflow(body)))
	}
	return one, nil
}

// Append puts a sent letter into a folder with \Seen: the copy in the
// mailbox's Sent when its server keeps none itself (M-7).
func (c *Conn) Append(folder string, data []byte) error {
	_, err := c.append(folder, data, []imap.Flag{imap.FlagSeen})
	return err
}

// AppendDraft puts a letter into a folder as a draft — \Draft, unread — and
// answers the UID the server gave it: the next version of a draft replaces
// this one (M-7).
func (c *Conn) AppendDraft(folder string, data []byte) (imap.UID, error) {
	return c.append(folder, data, []imap.Flag{imap.FlagDraft})
}

func (c *Conn) append(folder string, data []byte, flags []imap.Flag) (imap.UID, error) {
	cmd := c.c.Append(folder, int64(len(data)), &imap.AppendOptions{Flags: flags})
	if _, err := cmd.Write(data); err != nil {
		_ = cmd.Close()
		return 0, err
	}
	if err := cmd.Close(); err != nil {
		return 0, err
	}
	data2, err := cmd.Wait()
	if err != nil {
		return 0, err
	}
	return data2.UID, nil
}

// Searched is a letter the mailbox's server answered a search with: its
// envelope, as the row of the results names it (carrel-mailbox.md M-6).
type Searched struct {
	UID       imap.UID
	From      string
	To        string
	CC        string
	Topic     string
	Date      time.Time
	Size      int64
	Unread    bool
	MessageID string // the letter's own id, angle brackets as the header had them
}

// Search asks the server for the letters of a folder that hold the words —
// in their headers or in their text, as the server does it (M-6): SEARCH
// TEXT, then the envelopes of the newest answers. No body is read and
// nothing is marked; the newest limit letters are taken, by the order of
// their arrival.
func (c *Conn) Search(folder, text string, limit int) ([]Searched, error) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil, nil
	}
	return c.search(folder, &imap.SearchCriteria{Text: words}, limit)
}

// Recent asks the server for the newest letters of a folder without a
// search: what the folder holds now (the Add to album sheet's rows).
func (c *Conn) Recent(folder string, limit int) ([]Searched, error) {
	return c.search(folder, &imap.SearchCriteria{}, limit)
}

// SearchByAddress asks the server for the letters of a folder that name one
// of the addresses in FROM, TO or CC, inside the window — a person's
// timeline (M-6). A match is by an address, never by a name, and the window
// is the timeline's own; the matching is the server's, as SEARCH does it.
func (c *Conn) SearchByAddress(folder string, addresses []string, from, to time.Time, limit int) ([]Searched, error) {
	var conds []imap.SearchCriteria
	for _, addr := range addresses {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		for _, key := range []string{"FROM", "TO", "CC"} {
			conds = append(conds, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: addr}}})
		}
	}
	if len(conds) == 0 {
		return nil, nil
	}
	// SEARCH has no n-ary OR, and its keys are all ANDed: the alternatives
	// are one chain, OR (a) (OR (b) (…)) — any of the addresses, in any of
	// the fields.
	crit := conds[len(conds)-1]
	for i := len(conds) - 2; i >= 0; i-- {
		crit = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{conds[i], crit}}}
	}
	// The window stands beside the chain: SINCE and BEFORE are ANDed with it,
	// as they are with any key of a SEARCH.
	if !from.IsZero() {
		crit.Since = from.In(time.UTC).Truncate(24 * time.Hour)
	}
	if !to.IsZero() {
		crit.Before = to.In(time.UTC).Truncate(24*time.Hour).AddDate(0, 0, 1)
	}
	return c.search(folder, &crit, limit)
}

// search runs one SEARCH with its criteria and answers with the envelopes of
// the newest answers.
func (c *Conn) search(folder string, crit *imap.SearchCriteria, limit int) ([]Searched, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return nil, err
	}
	res, err := c.c.UIDSearch(crit, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := res.AllUIDs()
	slices.Sort(uids)
	if limit > 0 && len(uids) > limit {
		uids = uids[len(uids)-limit:]
	}
	if len(uids) == 0 {
		return nil, nil
	}
	msgs, err := c.c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID: true, Flags: true, Envelope: true, RFC822Size: true, InternalDate: true,
	}).Collect()
	if err != nil {
		return nil, err
	}
	out := make([]Searched, 0, len(msgs))
	for _, m := range msgs {
		f := Searched{UID: m.UID, Date: m.InternalDate, Size: m.RFC822Size}
		f.Unread = !slices.Contains(m.Flags, imap.FlagSeen)
		if e := m.Envelope; e != nil {
			f.Topic = strings.TrimSpace(e.Subject)
			f.MessageID = strings.TrimSpace(e.MessageID)
			f.From, f.To, f.CC = addrs(e.From), addrs(e.To), addrs(e.Cc)
		}
		out = append(out, f)
	}
	// Newest first, as the folders list them.
	slices.SortStableFunc(out, func(a, b Searched) int { return int(b.UID) - int(a.UID) })
	return out, nil
}

// MarkSeen sets \Seen of one letter of a folder: the opening of its page,
// one command (M-5). A letter already read is not written to again.
func (c *Conn) MarkSeen(folder string, uid imap.UID) error {
	return c.Flag(folder, []imap.UID{uid}, imap.FlagSeen, true)
}

// Remove deletes one letter of a folder (M-7): the new version of a draft is
// appended before the old one is removed.
func (c *Conn) Remove(folder string, uid imap.UID) error {
	return c.RemoveMany(folder, []imap.UID{uid})
}

// RemoveMany deletes letters of a folder for good: \Deleted and UID EXPUNGE
// where the server has UIDPLUS; without it they stay marked, and the
// folder's clean-up takes them (M-5). Without UIDPLUS the letters are left
// marked rather than expunged with the folder's other marked letters.
func (c *Conn) RemoveMany(folder string, uids []imap.UID) error {
	if len(uids) == 0 {
		return nil
	}
	if err := c.Flag(folder, uids, imap.FlagDeleted, true); err != nil {
		return err
	}
	if !c.c.Caps().Has(imap.CapUIDPlus) {
		return nil
	}
	if _, err := c.selectFolder(folder); err != nil {
		return err
	}
	return c.c.UIDExpunge(imap.UIDSetNum(uids...)).Close()
}

// MarkAnswered sets \Answered of the letter a reply answered (M-7).
func (c *Conn) MarkAnswered(folder string, uid imap.UID) error {
	return c.Flag(folder, []imap.UID{uid}, imap.FlagAnswered, true)
}

// MarkForwarded sets $Forwarded of the letter a forward carried (M-7).
func (c *Conn) MarkForwarded(folder string, uid imap.UID) error {
	return c.Flag(folder, []imap.UID{uid}, imap.Flag("$Forwarded"), true)
}

// threadOf reads the two headers a reply and a draft need and the envelope
// does not carry: the message ids of References, each in angle brackets —
// a malformed one is left out, it would only break the reply's own header —,
// and the Bcc a draft was saved with (M-7).
func threadOf(header []byte) (references []string, bcc string) {
	if len(header) == 0 {
		return nil, ""
	}
	h, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(header))).ReadMIMEHeader()
	if len(h) == 0 && err != nil {
		return nil, ""
	}
	for _, v := range h.Values("References") {
		for _, id := range strings.Fields(v) {
			if len(id) > 2 && strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") &&
				!strings.ContainsAny(id[1:len(id)-1], "<> \t\r\n") {
				references = append(references, id)
			}
		}
	}
	return references, strings.Join(h.Values("Bcc"), ", ")
}

// addrList writes the envelope addresses of a header the way the page names
// them: «Имя <адрес>», a second one after a comma.
func addrs(list []imap.Address) string {
	var out []string
	for _, a := range list {
		name := strings.TrimSpace(a.Name)
		addr := a.Addr()
		switch {
		case name != "" && addr != "":
			out = append(out, name+" <"+addr+">")
		case addr != "":
			out = append(out, addr)
		case name != "":
			out = append(out, name)
		}
	}
	return strings.Join(out, ", ")
}

// structureOf walks the letter's structure: the part its text is read from
// (the first text/plain that is not an attachment, else the first text/html)
// and the parts that are attachments — files with a name, inline pictures
// with a Content-ID, and attached letters (message/rfc822).
func structureOf(bs imap.BodyStructure) (*readPart, []Part, bool) {
	var text *readPart
	var plain, rich *readPart
	var parts []Part
	bs.Walk(func(path []int, part imap.BodyStructure) bool {
		sp, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			return true // a multipart: its parts come after it
		}
		d := sp.Disposition()
		attached := d != nil && strings.EqualFold(d.Value, "attachment")
		name := sp.Filename()
		id := sp.ID
		switch {
		case sp.MediaType() == "message/rfc822":
			parts = append(parts, Part{Path: slices.Clone(path), Name: name, Media: "message/rfc822", Encoding: strings.ToLower(sp.Encoding), Size: int64(sp.Size)})
			return false // its own parts are not this letter's attachments
		case attached || name != "" && (d == nil || !strings.EqualFold(d.Value, "inline")):
			parts = append(parts, Part{Path: slices.Clone(path), Name: name, Media: sp.MediaType(), Encoding: strings.ToLower(sp.Encoding), Charset: sp.Params["charset"], Size: int64(sp.Size)})
		case d != nil && strings.EqualFold(d.Value, "inline") && id != "" && !strings.HasPrefix(sp.MediaType(), "text/"):
			parts = append(parts, Part{Path: slices.Clone(path), Name: name, Media: sp.MediaType(), Encoding: strings.ToLower(sp.Encoding), Charset: sp.Params["charset"], Size: int64(sp.Size), Inline: true})
		}
		if attached {
			return true
		}
		switch sp.MediaType() {
		case "text/plain":
			if plain == nil {
				plain = &readPart{path: slices.Clone(path), encoding: strings.ToLower(sp.Encoding), charset: sp.Params["charset"], size: sp.Size}
			}
		case "text/html":
			if rich == nil {
				rich = &readPart{path: slices.Clone(path), html: true, encoding: strings.ToLower(sp.Encoding), charset: sp.Params["charset"], size: sp.Size}
			}
		}
		return true
	})
	switch {
	case plain != nil:
		text = plain
	case rich != nil:
		text = rich
	}
	return text, parts, rich != nil
}

// cutBytes cuts s at the ceiling, on a rune's boundary, and says whether it
// did: what the page marks at the end (s-mailbox-8).
func cutBytes(s []byte, limit int64) ([]byte, bool) {
	if int64(len(s)) <= limit {
		return s, false
	}
	s = s[:limit]
	for len(s) > 0 && !utf8OK(s[len(s)-1:]) {
		s = s[:len(s)-1]
	}
	return s, true
}

// utf8OK says whether b begins a whole UTF-8 rune (not a continuation byte
// left alone at the cut).
func utf8OK(b []byte) bool {
	return len(b) > 0 && b[0]&0xC0 != 0x80
}

// Neighbours are the letters beside one in its folder: the younger and the
// older by the order of their numbers — the order of arrival, which is the
// order the list shows them in without SORT (M-5; s-mailbox-6's ↑ and ↓).
// 0 — there is no such neighbour.
func (c *Conn) Neighbours(folder string, uid imap.UID) (younger, older imap.UID, err error) {
	if _, err := c.selectFolder(folder); err != nil {
		return 0, 0, err
	}
	// Everything under this number, the largest of them the younger; and
	// everything above, the smallest the older.
	if uid > 1 {
		var set imap.UIDSet
		set.AddRange(1, uid-1)
		res, err := c.c.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{set}}, nil).Wait()
		if err != nil {
			return 0, 0, err
		}
		for _, u := range res.AllUIDs() {
			if u < uid && u > younger {
				younger = u
			}
		}
	}
	var set imap.UIDSet
	set.AddRange(uid+1, imap.UID(math.MaxUint32))
	res, err := c.c.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{set}}, nil).Wait()
	if err != nil {
		return 0, 0, err
	}
	for _, u := range res.AllUIDs() {
		if u > uid && (older == 0 || u < older) {
			older = u
		}
	}
	return younger, older, nil
}

// Around are the letters of a folder beside one in its order — newest
// first, as the list shows them without SORT (M-5) — for the head's Drop of
// neighbours (s-mailbox-6: «N of M»): every letter of the folder, the open
// one marked, and its place among them. The window is limited to span on
// both sides, so a folder of thousands does not load whole; Total is the
// folder's count. Letters not in the folder, or a folder of one letter, give
// nothing to show.
func (c *Conn) Around(folder string, uid imap.UID, span int) (letters []Searched, at, total int, err error) {
	sel, err := c.selectFolder(folder)
	if err != nil {
		return nil, 0, 0, err
	}
	total = int(sel.NumMessages)
	if total < 2 {
		return nil, 0, total, nil
	}
	res, err := c.c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, 0, 0, err
	}
	uids := res.AllUIDs()
	slices.Sort(uids)
	// Newest first: the order the folder's list wears.
	slices.Reverse(uids)
	at = slices.Index(uids, uid)
	if at < 0 {
		return nil, 0, total, nil
	}
	from, to := max(0, at-span), min(len(uids), at+span+1)
	window := uids[from:to]
	msgs, err := c.c.Fetch(imap.UIDSetNum(window...), &imap.FetchOptions{
		UID: true, Envelope: true, InternalDate: true,
	}).Collect()
	if err != nil {
		return nil, 0, 0, err
	}
	byUID := map[imap.UID]*Searched{}
	for _, m := range msgs {
		s := &Searched{UID: m.UID, Date: m.InternalDate}
		if e := m.Envelope; e != nil {
			s.Topic = strings.TrimSpace(e.Subject)
		}
		byUID[m.UID] = s
	}
	for _, u := range window {
		if s, ok := byUID[u]; ok {
			letters = append(letters, *s)
		}
	}
	return letters, at + 1, total, nil
}
