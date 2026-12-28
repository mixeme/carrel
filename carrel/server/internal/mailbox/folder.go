package mailbox

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/quotedprintable"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"
)

// Folder is a folder of a mailbox as LIST and STATUS told it (M-5): its name
// on the server — decoded from modified UTF-7 —, the role the server
// announced, whether it can be opened, and its counts where they were read.
type Folder struct {
	Name     string
	Attrs    []imap.MailboxAttr
	NoSelect bool
	Messages int
	Unseen   int
	Counted  bool
	// Delim is the character the server separates a folder from its parent
	// with in a name ("/" where it named none): what a folder made inside
	// another one is called by.
	Delim rune
}

// IsInbox says whether the folder is the inbox: its name is INBOX in any case
// (RFC 3501, 5.1).
func (f Folder) IsInbox() bool { return strings.EqualFold(f.Name, "INBOX") }

// Folders lists the mailbox's folders with their counts of letters and of
// unread ones: one LIST that returns them where the server can (LIST-STATUS,
// RFC 5819; IMAP4rev2), else a STATUS a folder (M-4: the counts of the rail
// are taken once a build of it).
func (c *Conn) Folders() ([]Folder, error) {
	opts := &imap.ListOptions{}
	caps := c.c.Caps()
	if caps.Has(imap.CapSpecialUse) {
		opts.ReturnSpecialUse = true
	}
	counts := &imap.StatusOptions{NumMessages: true, NumUnseen: true}
	if caps.Has(imap.CapListStatus) || caps.Has(imap.CapIMAP4rev2) {
		opts.ReturnStatus = counts
	}
	list, err := c.c.List("", "*", opts).Collect()
	if err != nil {
		return nil, err
	}
	var out []Folder
	for _, l := range list {
		f := Folder{Name: l.Mailbox, Attrs: l.Attrs, Delim: l.Delim}
		f.NoSelect = slices.Contains(l.Attrs, imap.MailboxAttrNoSelect) || slices.Contains(l.Attrs, imap.MailboxAttrNonExistent)
		if l.Status != nil {
			f.Messages, f.Unseen, f.Counted = count(l.Status.NumMessages), count(l.Status.NumUnseen), true
		}
		out = append(out, f)
	}
	for i := range out {
		if out[i].Counted || out[i].NoSelect {
			continue
		}
		st, err := c.c.Status(out[i].Name, counts).Wait()
		if err != nil {
			var ie *imap.Error
			if asIMAP(err, &ie) {
				continue // this folder refused; the others are counted
			}
			return nil, err
		}
		out[i].Messages, out[i].Unseen, out[i].Counted = count(st.NumMessages), count(st.NumUnseen), true
	}
	return out, nil
}

func count(n *uint32) int {
	if n == nil {
		return 0
	}
	return int(*n)
}

// Letter is a letter of a folder's page (M-5): the sender, the topic and the
// beginning of its text, how many attachments, its size, when it arrived and
// its flags. Its key is the folder's UIDVALIDITY and its UID.
type Letter struct {
	UID      imap.UID
	From     string
	Topic    string
	Start    string
	Attached int
	Size     int64
	Arrived  time.Time
	Seen     bool
	Flagged  bool
	// Deleted is a letter marked for removal and still there: moved away on a
	// server that cannot remove only it (s-mailbox-5).
	Deleted bool
}

// Page is a page of a folder: its letters newest first, how many the folder
// holds, and whether the server sorted them (SORT, RFC 5256) or they are in
// the order of their numbers, which is the order they arrived in.
type Page struct {
	Total       int
	UIDValidity uint32
	Letters     []Letter
	Sorted      bool
}

// startBytes is how much of a letter's text part is read for the beginning
// shown in its row: a few hundred characters in any charset, encoded.
const startBytes = 2048

// startRunes is how long the beginning shown in a row is at most.
const startRunes = 100

// Page reads the newest shown letters of a folder (M-5): the folder is never
// fetched whole — first the numbers of the page, then ENVELOPE, FLAGS,
// BODYSTRUCTURE and the size of those only, then the start of each one's
// text part, without marking anything read (BODY.PEEK).
func (c *Conn) Page(folder string, shown int) (Page, error) {
	sel, err := c.selectFolder(folder)
	if err != nil {
		return Page{}, err
	}
	page := Page{Total: int(sel.NumMessages), UIDValidity: sel.UIDValidity}
	if page.Total == 0 || shown <= 0 {
		return page, nil
	}
	var set imap.NumSet
	var order []imap.UID
	if c.c.Caps().Has(imap.CapSort) {
		uids, err := c.c.UIDSort(&imapclient.SortOptions{
			SearchCriteria: &imap.SearchCriteria{},
			SortCriteria:   []imapclient.SortCriterion{{Key: imapclient.SortKeyArrival, Reverse: true}},
		}).Wait()
		if err != nil {
			return Page{}, err
		}
		for _, n := range uids {
			order = append(order, imap.UID(n))
		}
		if len(order) > shown {
			order = order[:shown]
		}
		set, page.Sorted = imap.UIDSetNum(order...), true
	} else {
		from := page.Total - shown + 1
		if from < 1 {
			from = 1
		}
		var seq imap.SeqSet
		seq.AddRange(uint32(from), uint32(page.Total))
		set = seq
	}
	msgs, err := c.c.Fetch(set, &imap.FetchOptions{
		UID: true, Flags: true, Envelope: true, RFC822Size: true, InternalDate: true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
	}).Collect()
	if err != nil {
		return Page{}, err
	}
	byUID := map[imap.UID]*Letter{}
	parts := map[string][]textPart{}
	var bySeq []*imapclient.FetchMessageBuffer
	for _, m := range msgs {
		l := &Letter{UID: m.UID, Size: m.RFC822Size, Arrived: m.InternalDate}
		for _, f := range m.Flags {
			switch f {
			case imap.FlagSeen:
				l.Seen = true
			case imap.FlagFlagged:
				l.Flagged = true
			case imap.FlagDeleted:
				l.Deleted = true
			}
		}
		if e := m.Envelope; e != nil {
			l.Topic = strings.TrimSpace(e.Subject)
			if len(e.From) > 0 {
				l.From = strings.TrimSpace(e.From[0].Name)
				if l.From == "" {
					l.From = e.From[0].Addr()
				}
			}
		}
		if m.BodyStructure != nil {
			l.Attached = attachments(m.BodyStructure)
			if p, ok := textOf(m.BodyStructure); ok {
				p.uid = m.UID
				parts[p.key()] = append(parts[p.key()], p)
			}
		}
		byUID[m.UID] = l
		bySeq = append(bySeq, m)
	}
	// The beginnings: one FETCH for the letters whose text is the same part.
	for _, ps := range parts {
		var uids []imap.UID
		for _, p := range ps {
			uids = append(uids, p.uid)
		}
		item := &imap.FetchItemBodySection{Part: ps[0].path, Peek: true, Partial: &imap.SectionPartial{Size: startBytes}}
		got, err := c.c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{item}}).Collect()
		if err != nil {
			return Page{}, err
		}
		for _, g := range got {
			for _, p := range ps {
				if p.uid != g.UID || len(g.BodySection) == 0 {
					continue
				}
				if l := byUID[g.UID]; l != nil {
					l.Start = p.start(g.BodySection[0].Bytes)
				}
			}
		}
	}
	if page.Sorted {
		for _, u := range order {
			if l := byUID[u]; l != nil {
				page.Letters = append(page.Letters, *l)
			}
		}
		return page, nil
	}
	slices.SortFunc(bySeq, func(a, b *imapclient.FetchMessageBuffer) int { return int(b.SeqNum) - int(a.SeqNum) })
	for _, m := range bySeq {
		page.Letters = append(page.Letters, *byUID[m.UID])
	}
	return page, nil
}

// selectFolder opens the folder for reading and writing. SELECT marks
// nothing read; a letter is marked read when it is
// opened, by a command of its own (M-5).
func (c *Conn) selectFolder(name string) (*imap.SelectData, error) {
	sel, err := c.c.Select(name, nil).Wait()
	if err != nil {
		c.selected = ""
		return nil, err
	}
	c.selected = name
	return sel, nil
}

// Flag sets or takes off a flag of letters of a folder — \Seen, \Flagged —
// without the server answering with their flags (M-5).
func (c *Conn) Flag(folder string, uids []imap.UID, flag imap.Flag, on bool) error {
	if len(uids) == 0 {
		return nil
	}
	if _, err := c.selectFolder(folder); err != nil {
		return err
	}
	op := imap.StoreFlagsDel
	if on {
		op = imap.StoreFlagsAdd
	}
	return c.c.Store(imap.UIDSetNum(uids...), &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{flag}}, nil).Close()
}

// Moved is how letters left a folder: gone from it, or copied and marked for
// removal on a server that cannot remove only them (no UIDPLUS) — they stay
// struck through until the mailbox is cleaned by the person's mail program
// (s-mailbox-5).
type Moved int

const (
	MovedAway Moved = iota
	MovedStruck
)

// Move moves letters of a folder into another (M-5): MOVE (RFC 6851); without
// it a copy, \Deleted and the removal of these letters only (UID EXPUNGE,
// UIDPLUS); without that too, the copy and the mark and no removal — a plain
// EXPUNGE would remove letters somebody else marked and did not mean to
// remove yet.
func (c *Conn) Move(folder string, uids []imap.UID, to string) (Moved, error) {
	if len(uids) == 0 {
		return MovedAway, nil
	}
	if _, err := c.selectFolder(folder); err != nil {
		return MovedAway, err
	}
	set := imap.UIDSetNum(uids...)
	caps := c.c.Caps()
	if caps.Has(imap.CapMove) || caps.Has(imap.CapIMAP4rev2) {
		_, err := c.c.Move(set, to).Wait()
		return MovedAway, err
	}
	if _, err := c.c.Copy(set, to).Wait(); err != nil {
		return MovedAway, err
	}
	if err := c.c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		return MovedAway, err
	}
	if !caps.Has(imap.CapUIDPlus) {
		return MovedStruck, nil
	}
	return MovedAway, c.c.UIDExpunge(set).Close()
}

// Expunge removes the letters a folder has marked \Deleted — the clean-up of
// a server that cannot remove only the moved letters (no UIDPLUS). It takes
// the letters another mail program marked too: the sheet names this price
// before it is paid (s-mailbox-5, записка Typecase 251).
func (c *Conn) Expunge(folder string) error {
	if _, err := c.selectFolder(folder); err != nil {
		return err
	}
	return c.c.Expunge().Close()
}

// CreateFolder makes a folder of the mailbox (M-5, the owner 08.12.2026: «У
// почты можно создавать папки как аналог коллекций»): IMAP CREATE, the name
// as a person types it — the library encodes it as the server wants (UTF-7,
// where the server takes no UTF8=ACCEPT). The server's refusal — the name is
// taken, the parent is read-only — is its own error, handed to the page as
// every mail failure is (S-21).
func (c *Conn) CreateFolder(name string) error {
	return c.c.Create(name, nil).Wait()
}

// RenameFolder gives a folder of the mailbox another name (IMAP RENAME,
// M-5; s-mailbox-41): the letters stay in it. The server's refusal — the
// name is taken — is its own error, handed to the page as every mail
// failure is (S-21).
func (c *Conn) RenameFolder(old, name string) error {
	return c.c.Rename(old, name, nil).Wait()
}

// ErrHasChildren is a folder with folders inside it: it is not deleted, and
// nothing in it is touched (s-mailbox-42).
var ErrHasChildren = errors.New("mailbox: the folder has folders inside it")

// DeleteFolder removes a folder of the mailbox with its letters (IMAP
// DELETE, M-5; s-mailbox-42). A folder with folders inside it is not
// deleted, and nothing in it is touched: the server is asked about them
// first, because a server that does not refuse such a DELETE — SoGo —
// would take the folder and leave the ones inside it with a parent that is
// gone (26.12.2026). A server that will not delete a folder with letters
// in it gets them removed first — marked \Deleted and expunged — and the
// folder deleted then.
//
// open says whether the folder was selected on the connection when it was
// deleted. A server may close the connection with its selected folder
// (SoGo does), and what follows on it would find nothing: the caller
// closes it (Drop), and the next request opens another.
func (c *Conn) DeleteFolder(name string) (open bool, err error) {
	inside, err := c.hasChildren(name)
	if err != nil {
		return false, err
	}
	if inside {
		return false, fmt.Errorf("%w: %s", ErrHasChildren, name)
	}
	open = c.selected == name
	err = c.c.Delete(name).Wait()
	if err == nil {
		if open {
			c.selected = ""
		}
		return open, nil
	}
	var ie *imap.Error
	if !asIMAP(err, &ie) {
		return false, err
	}
	if _, serr := c.selectFolder(name); serr != nil {
		return false, err
	}
	found, serr := c.c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if serr != nil {
		return false, err
	}
	if all := found.AllUIDs(); len(all) > 0 {
		if serr := c.c.Store(imap.UIDSetNum(all...), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); serr != nil {
			return false, err
		}
	}
	if serr := c.c.Expunge().Close(); serr != nil {
		return false, err
	}
	c.selected = ""
	// The folder is selected on the connection when this DELETE goes out.
	return true, c.c.Delete(name).Wait()
}

// hasChildren says whether the mailbox holds folders inside this one.
func (c *Conn) hasChildren(name string) (bool, error) {
	one, err := c.c.List("", name, &imap.ListOptions{}).Collect()
	if err != nil {
		return false, err
	}
	if len(one) == 0 {
		return false, nil
	}
	delim := one[0].Delim
	if delim == 0 {
		delim = '/'
	}
	all, err := c.c.List("", "*", &imap.ListOptions{}).Collect()
	if err != nil {
		return false, err
	}
	prefix := name + string(delim)
	for _, l := range all {
		if strings.HasPrefix(l.Mailbox, prefix) {
			return true, nil
		}
	}
	return false, nil
}

// Count is how many letters a folder holds (STATUS), as the sheet of its
// deletion names them (s-mailbox-42).
func (c *Conn) Count(name string) (int, error) {
	st, err := c.c.Status(name, &imap.StatusOptions{NumMessages: true}).Wait()
	if err != nil {
		return 0, err
	}
	return count(st.NumMessages), nil
}

// AllUIDs are the UIDs of every letter of a folder, newest first: what the
// download of the folder whole takes (s-mailbox-40: «Download as .zip»).
func (c *Conn) AllUIDs(folder string) ([]imap.UID, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return nil, err
	}
	found, err := c.c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := found.AllUIDs()
	slices.SortFunc(uids, func(a, b imap.UID) int { return int(b) - int(a) })
	return uids, nil
}

// attachments counts a letter's attachments: the parts said to be
// attachments, and the files that are not the letter's text or a picture
// shown in it.
func attachments(bs imap.BodyStructure) int {
	n := 0
	bs.Walk(func(path []int, part imap.BodyStructure) bool {
		sp, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		d := sp.Disposition()
		switch {
		case d != nil && strings.EqualFold(d.Value, "attachment"):
			n++
		case d != nil && strings.EqualFold(d.Value, "inline"):
		case sp.MediaType() == "message/rfc822":
			n++
		case sp.Filename() != "" && !strings.EqualFold(sp.Type, "text") && sp.ID == "":
			n++
		}
		return true
	})
	return n
}

// textPart is the part of a letter its text is read from: its path, how it
// is encoded and in which charset, whether it is HTML, and how large it is.
type textPart struct {
	uid      imap.UID
	path     []int
	encoding string
	charset  string
	html     bool
	size     uint32
}

func (p textPart) key() string {
	var b strings.Builder
	for _, n := range p.path {
		b.WriteString(strconv.Itoa(n))
		b.WriteByte('.')
	}
	return b.String()
}

// textOf is the letter's text part: the first text/plain that is not an
// attachment, else the first text/html.
func textOf(bs imap.BodyStructure) (textPart, bool) {
	var plain, rich *textPart
	bs.Walk(func(path []int, part imap.BodyStructure) bool {
		sp, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		if d := sp.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			return true
		}
		p := textPart{path: slices.Clone(path), encoding: strings.ToLower(sp.Encoding), charset: sp.Params["charset"], size: sp.Size}
		switch sp.MediaType() {
		case "text/plain":
			if plain == nil {
				plain = &p
			}
		case "text/html":
			if rich == nil {
				p.html = true
				rich = &p
			}
		}
		return true
	})
	switch {
	case plain != nil:
		return *plain, true
	case rich != nil:
		return *rich, true
	}
	return textPart{}, false
}

// start is the beginning of the text from the first bytes of its part:
// decoded, its charset turned into UTF-8, HTML turned into text, quotes and
// the signature left out, the spaces made one, cut on a word with «…» where
// the text goes on.
func (p textPart) start(raw []byte) string {
	more := uint32(len(raw)) < p.size
	var r io.Reader = bytes.NewReader(raw)
	switch p.encoding {
	case "base64":
		clean := bytes.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, raw)
		clean = clean[:len(clean)/4*4]
		r = base64.NewDecoder(base64.StdEncoding, bytes.NewReader(clean))
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	}
	body, _ := io.ReadAll(r) // a cut part ends in a broken piece: what was read is kept
	if p.charset != "" && !strings.EqualFold(p.charset, "utf-8") && !strings.EqualFold(p.charset, "us-ascii") {
		if cr, err := charset.Reader(p.charset, bytes.NewReader(body)); err == nil {
			if b, err := io.ReadAll(cr); err == nil || len(b) > 0 {
				body = b
			}
		}
	}
	text := string(bytes.ToValidUTF8(body, nil))
	if more {
		// The last character may be cut in half.
		for len(text) > 0 {
			r, n := utf8.DecodeLastRuneInString(text)
			if r != utf8.RuneError || n > 1 {
				break
			}
			text = text[:len(text)-1]
		}
	}
	if p.html {
		text = htmlText(text)
	}
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimRight(line, " ") == "--" {
			more = false // the signature: the text ended
			break
		}
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			continue
		}
		lines = append(lines, line)
	}
	words := strings.Fields(strings.Join(lines, " "))
	out := strings.Join(words, " ")
	if utf8.RuneCountInString(out) > startRunes {
		cut := []rune(out)[:startRunes]
		if i := lastSpace(cut); i > startRunes/2 {
			cut = cut[:i]
		}
		return strings.TrimRight(string(cut), " ,.;:—-") + "…"
	}
	if more && out != "" {
		return strings.TrimRight(out, " ,.;:—-") + "…"
	}
	return out
}

func lastSpace(rs []rune) int {
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] == ' ' {
			return i
		}
	}
	return -1
}

// htmlText is the text of an HTML piece for a row's beginning: the tags
// gone, what <head>, <style> and <script> hold gone, the entities read.
// The letter itself is turned into blocks by the reading of step 3, not by
// this.
func htmlText(s string) string {
	var b strings.Builder
	skip := ""
	for len(s) > 0 {
		lt := strings.IndexByte(s, '<')
		if lt < 0 {
			if skip == "" {
				b.WriteString(s)
			}
			break
		}
		if skip == "" {
			b.WriteString(s[:lt])
		}
		s = s[lt:]
		gt := strings.IndexByte(s, '>')
		if gt < 0 {
			break
		}
		tag := strings.ToLower(strings.TrimSpace(strings.Trim(s[1:gt], "/")))
		if i := strings.IndexAny(tag, " \t\n/"); i >= 0 {
			tag = tag[:i]
		}
		closing := strings.HasPrefix(s, "</")
		switch {
		case skip != "" && closing && tag == skip:
			skip = ""
		case skip == "" && !closing && (tag == "head" || tag == "style" || tag == "script" || tag == "title"):
			skip = tag
		case skip == "" && (tag == "br" || tag == "p" || tag == "div" || tag == "li" || tag == "tr"):
			b.WriteByte('\n')
		}
		s = s[gt+1:]
	}
	return html.UnescapeString(b.String())
}

// asIMAP says whether err is a server's refusal of a command (NO, BAD).
func asIMAP(err error, ie **imap.Error) bool { return errors.As(err, ie) }
