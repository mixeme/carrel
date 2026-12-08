package web

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/fanout"
	cmail "carrel.dev/carrel/server/internal/mail"
	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/provider/card"
	"carrel.dev/carrel/server/internal/publish"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// S-26.2: a person's letter. It is a sheet over the screen, held in the
// session between requests and never on disk: Carrel keeps no copy of a
// letter (C-2). What goes as a file and what as a link is decided when a
// thing is attached, and shown then — a folder always goes as a link, and
// anything over the ceiling of one attachment, or of the letter, does too.
// Links are made when the letter goes, so a letter abandoned leaves none.

// mailDraft is the letter being written.
type mailDraft struct {
	To      []string
	Cc      []string
	Bcc     []string
	Subject string
	// Body is what the person wrote, with the sender's signature block under
	// it when the sender has one (M-7); Quote is the quotation of the letter
	// answered, which stands under the signature. The sheet shows the two
	// as one text, and they are told apart again on every press.
	Body  string
	Quote string
	Parts []mailPart
	// Known are the people the suggestions offered, by address in lower
	// case: one chosen from them is drawn with the name and the book's
	// colour (Пб18; s-mail-1), one typed by hand as its address.
	Known map[string]knownRecipient
	// Back is the page the letter was opened from: the screen under it, its
	// Cancel, and where its attach sheets come back to (С21).
	Back string
	// Typed is what stands in «Name or address» and is no address yet: kept
	// with its suggestions until one is chosen. It is the To line's; Cc and
	// Bcc have their own (TypedCc, TypedBcc).
	Typed    string
	TypedCc  string
	TypedBcc string
	// CcOpen and BccOpen: the copy fields are hidden while they are empty,
	// and a button beside To opens one (s-mailbox-16). A field with someone
	// in it is open whatever this says.
	CcOpen  bool
	BccOpen bool
	// Opened is the copy line a button has just opened: the cursor stands
	// in it until the next press (s-mailbox-16). Empty — the cursor is in To.
	Opened string
	// Refused are those the relay would not take when the letter went, with
	// its words (s-mail-18): the letter is kept for «Send again to the
	// refused», and is gone once anything else is opened.
	Refused []cmail.Refusal
	// From is the chosen sender: a mailbox ID, or mailFromRelay (M-7).
	From string
	// Source is the letter this one answers or forwards (M-7): its headers
	// go into the reply's, its flags are set when the letter goes, and a
	// forward encloses it whole. Nil — a letter of its own.
	Source *mailSource
	// Sig is the signature block the service last put into Body, and
	// SigEdited that the person has changed it since: the block then stays
	// as it is when the sender changes (M-7).
	Sig       string
	SigEdited bool
	// DraftUID is the letter in the mailbox's Drafts this draft was last
	// saved as, DraftBox the mailbox it lies in, DraftAt when: what the
	// foot says, and what the next version replaces (M-7). 0 — none yet.
	DraftUID uint32
	DraftBox string
	DraftAt  time.Time
}

// mailSource is the letter a reply or a forward is written from.
type mailSource struct {
	Mailbox string // the mailbox's label, as its addresses name it
	Folder  string
	UID     uint32
	// Mode is mailReply or mailForward.
	Mode string
	// MessageID and References are the letter's own id and the ids before it
	// in the thread, read when the sheet opened.
	MessageID  string
	References []string
	// Topic and Size are what the sheet shows of a forwarded letter: its
	// name and how large the enclosure is.
	Topic string
	Size  int64
	// Enclosed — the person took the forwarded letter off the letter: it is
	// a letter of its own now, and nothing is marked on the original.
	Enclosed bool
}

// The kinds of letter a letter of a mailbox starts.
const (
	mailReply   = "reply"
	mailForward = "forward"
)

// knownRecipient is who an address is, as a suggestion said it.
type knownRecipient struct {
	Name, Colour string
}

// mailPart is one thing attached.
type mailPart struct {
	What    string // a key of attachKinds
	Kind    view.Kind
	Account string
	Col     string
	UID     string // one record
	Path    string // a file or folder under the collection root
	Folder  bool
	From    string // a calendar's days, 2006-01-02, both ends in it; empty: the whole calendar
	To      string
	Format  string // "md" or "ics" for a note
	Title   string
	// Detail tells this one from another after its title on the sheet's row
	// (Пб21): an event's day and hour, a contact's organisation, a folder's
	// count. The title alone names a link the letter makes.
	Detail string
	Name   string // the file name in the letter
	Media  string
	Size   int64
	AsLink bool
	// Terms are the publish sheet's form the person applied over the letter
	// to a link it will make (note 70 of Typecase): how long it lives and
	// what the visitor sees. Nil — the letter's own: thirty days, what the
	// sheet gives untouched.
	Terms url.Values
	// Token is the link made when the letter went: sent again to the
	// refused, it carries the same one.
	Token string
}

// attachKind is one line of the attach menu, in rail order.
type attachKind struct {
	What, Label, Segment string
	Kind                 view.Kind
}

var attachKinds = []attachKind{
	{"contact", "Contact", "contacts", view.KindContact},
	{"book", "Address book", "contacts", view.KindContact},
	{"event", "Event", "calendar", view.KindEvent},
	{"calendar", "Calendar", "calendar", view.KindEvent},
	{"task", "Task", "tasks", view.KindTask},
	{"note", "Note", "notes", view.KindNote},
	{"file", "File", filesSpec.segment, view.KindFile},
	{"folder", "Folder link", filesSpec.segment, view.KindFile},
}

func attachKindOf(what string) (attachKind, bool) {
	for _, k := range attachKinds {
		if k.What == what {
			return k, true
		}
	}
	return attachKind{}, false
}

func loadMailDraft(sess *session.Session) *mailDraft {
	d := &mailDraft{}
	if data := sess.Draft(session.DraftMail); data != nil {
		_ = gob.NewDecoder(bytes.NewReader(data)).Decode(d)
	}
	return d
}

func saveMailDraft(sess *session.Session, d *mailDraft) {
	var buf bytes.Buffer
	if gob.NewEncoder(&buf).Encode(d) == nil {
		sess.SetDraft(session.DraftMail, buf.Bytes())
	}
}

// linkToken is one of the person's links whole, from the blob.
func (s *Server) linkToken(sess *session.Session, id string) string {
	key, _ := sess.DataKey()
	return s.users.LinkOf(sess.AccountID(), key, id)
}

// relayOn reports whether the instance's relay sends people's letters (S-26):
// the instance lets them and there is a relay. What depends on the relay
// itself — the Reply-To a letter carries — asks this.
func (s *Server) relayOn() bool {
	return s.mailPolicy().People && s.mailConfigured()
}

// canSendLetters reports whether this person can send a letter at all: the
// relay, or a connected mailbox whose sending works (carrel-mailbox.md M-7).
// Every place that offers a letter asks this, not the relay alone.
func (s *Server) canSendLetters(sess *session.Session) bool {
	if s.relayOn() {
		return true
	}
	if !s.mailboxesOn() {
		return false
	}
	// A connected mailbox that cannot send keeps the sheet reachable: its
	// line stands disabled with the server's reason (M-7).
	return len(s.catalogOf(sess).Mailboxes) > 0
}

func (s *Server) writeMailSheet(w http.ResponseWriter, r *http.Request, sheet any) {
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// letterUser is the person writing, as the store has them.
func (s *Server) letterUser(sess *session.Session) *store.User {
	snap := s.store.Snapshot()
	return snap.UserByID(sess.AccountID())
}

func (s *Server) getMailCompose(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	if !s.canSendLetters(sess) {
		s.notFound(w, r)
		return
	}
	d := loadMailDraft(sess)
	// A copy line that has emptied is hidden again when the sheet is opened
	// anew (s-mailbox-16).
	if len(d.Cc) == 0 {
		d.CcOpen = false
	}
	if len(d.Bcc) == 0 {
		d.BccOpen = false
	}
	if r.URL.Query().Get("draft") != "" {
		// A letter of the Drafts folder opens in the sheet (M-7): it is the
		// letter being written, not a letter read.
		if s.openDraft(r, sess, d) != "" {
			s.notFound(w, r)
			return
		}
		s.knowRecipients(sess, d)
		saveMailDraft(sess, d)
	}
	if mode := r.URL.Query().Get("reply"); mode != "" {
		// Reply, Reply all and Forward of a mailbox letter start a new draft
		// in the existing compose sheet (s-mailbox-6, -15). The query carries
		// the addresses, the topic, the mailbox replied from and the letter
		// itself; the person writes above the quotation (M-7).
		from := d.From
		if id := r.URL.Query().Get("from"); id != "" {
			from = id
		}
		d = &mailDraft{Back: d.Back, To: splitRecipients(r.URL.Query()["to"]), Cc: splitRecipients(r.URL.Query()["cc"]),
			Subject: r.URL.Query().Get("subject"), From: from}
		note := s.startFromLetter(r, sess, d, mode)
		s.knowRecipients(sess, d)
		saveMailDraft(sess, d)
		if note != "" {
			s.writeMailSheet(w, r, s.mailSheet(r, sess, d, note, ""))
			return
		}
	}
	if len(d.Refused) > 0 {
		// The letter went to some (s-mail-18): «Send again to the refused»
		// writes it to them; opened any other way, it is a new letter.
		if r.URL.Query().Get("to") == "refused" {
			d.To = nil
			for _, rf := range d.Refused {
				d.To = append(d.To, rf.Address)
			}
			d.Refused = nil
		} else {
			d = &mailDraft{Back: d.Back, From: d.From}
		}
		saveMailDraft(sess, d)
	}
	// A letter started for a person from their timeline (s-mailbox-21):
	// «Write a letter» names the address, and the sheet opens with it in To.
	// A reply carries its own to= already (above): it is not a list to add.
	if guests := r.URL.Query()["to"]; r.URL.Query().Get("reply") == "" && len(guests) > 0 && r.URL.Query().Get("to") != "refused" {
		d.To = append(d.To, splitRecipients(guests)...)
		s.knowRecipients(sess, d)
		saveMailDraft(sess, d)
	}
	if back := r.URL.Query().Get("back"); back != "" {
		// Opened from a page (С21): the letter stands over it and goes back
		// to it.
		if p := s.sheetBack(r, back, false); p != "" && p != d.Back {
			d.Back = p
			saveMailDraft(sess, d)
		}
	}
	s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", ""))
}

// postMailCompose keeps what was typed and then does the op: attach opens
// the attach sheet, remove drops a part, discard throws the letter away,
// send sends it. A link given out before is sent by a letter of its own
// («Send this link», mail_link.go): it never joins this one (the owner's
// decision of 21.10.2026).
func (s *Server) postMailCompose(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	if !s.canSendLetters(sess) {
		s.notFound(w, r)
		return
	}
	d := loadMailDraft(sess)
	if r.Form.Has("from") {
		d.From = r.FormValue("from")
	}
	op := r.FormValue("op")
	if op == "discard" {
		// «Close and lose the text» (s-mail-15): the letter is thrown away,
		// and a version saved in Drafts goes with it (M-7).
		if err := s.dropLetterDraft(r.Context(), sess, d.DraftBox, d.DraftUID); err != nil {
			warnOnNextPage(sess, "The saved draft stayed in Drafts: "+sentence(err.Error()))
		}
		saveMailDraft(sess, &mailDraft{From: d.From})
		s.redirect(w, r, mailBack(d))
		return
	}
	// What was typed goes with every press and is kept (s-mail-1): the
	// recipients picked, the line typed after them, the subject, the text.
	if r.Form.Has("to") || r.Form.Has("to.add") || r.Form.Has("cc") || r.Form.Has("cc.add") ||
		r.Form.Has("bcc") || r.Form.Has("bcc.add") || r.Form.Has("subject") || r.Form.Has("text") {
		d.To = splitRecipients(r.Form[toField])
		d.Cc = splitRecipients(r.Form[ccField])
		d.Bcc = splitRecipients(r.Form[bccField])
		d.Subject = r.FormValue("subject")
		d.keepText(r.FormValue("text"))
		d.Typed = strings.TrimSpace(r.FormValue("to.add"))
		d.TypedCc = strings.TrimSpace(r.FormValue("cc.add"))
		d.TypedBcc = strings.TrimSpace(r.FormValue("bcc.add"))
	}
	if op != "cc" && op != "bcc" {
		d.Opened = ""
	}
	switch op {
	case "add":
		// Enter in «Name or address» without a script (Typecase's note 110
		// p. 3): an address joins the recipients of its line; a name is
		// looked up and its addresses offered, the line kept. Without a
		// script the browser sends the form with its first button — To's —
		// whichever line the Enter was in, so every line with something
		// typed is tried, in the order they stand.
		for _, field := range recipientFields {
			if d.typedIn(field) == "" {
				continue
			}
			if !s.resolveTyped(sess, d, field) {
				break
			}
		}
		saveMailDraft(sess, d)
		s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", ""))
		return
	case "cc", "bcc":
		// The buttons beside To open a copy line (s-mailbox-16): what was
		// typed is kept, and the line stands under To.
		if op == "cc" {
			d.CcOpen, d.Opened = true, ccField
		} else {
			d.BccOpen, d.Opened = true, bccField
		}
	case "attach":
		saveMailDraft(sess, d)
		s.redirect(w, r, "/app/mail/attach?what="+url.QueryEscape(r.FormValue("what")))
		return
	case "change":
		// «Change…» of a link the letter makes (С16): what was typed kept,
		// the publish sheet over the letter with its terms.
		i, err := strconv.Atoi(r.FormValue("i"))
		if err != nil || i < 0 || i >= len(d.Parts) || !d.Parts[i].AsLink {
			s.notFound(w, r)
			return
		}
		saveMailDraft(sess, d)
		s.redirect(w, r, "/app/publish?"+partPublishQuery(d.Parts[i], i).Encode())
		return
	case "terms":
		// Apply of the publish sheet over the letter (s-mail-1): the terms
		// of a link the letter makes when it goes; nothing is made now.
		i, err := strconv.Atoi(r.FormValue("i"))
		if err != nil || i < 0 || i >= len(d.Parts) || !d.Parts[i].AsLink {
			s.notFound(w, r)
			return
		}
		terms := url.Values{}
		for k, v := range r.PostForm {
			if k != csrfFormField && k != "op" && k != "i" {
				terms[k] = v
			}
		}
		d.Parts[i].Terms, d.Parts[i].Token = terms, ""
		saveMailDraft(sess, d)
		s.redirect(w, r, "/app/mail/compose")
		return
	case "remove":
		if r.FormValue("forward") == "1" {
			// The forwarded letter is taken off: the letter goes on as one
			// of its own, and nothing is marked on the original (M-7).
			if d.Source != nil && d.Source.Mode == mailForward {
				d.Source.Enclosed = false
			}
			break
		}
		if i, err := strconv.Atoi(r.FormValue("i")); err == nil && i >= 0 && i < len(d.Parts) {
			d.Parts = append(d.Parts[:i], d.Parts[i+1:]...)
			d.Parts = s.reckonDraftLinks(sess, d)
		}
	case "draft":
		// «Save draft» (s-mailbox-15): the letter goes into the Drafts of
		// its sender, and the foot says when (M-7).
		if err := s.saveLetterDraft(r, sess, d); err != nil {
			saveMailDraft(sess, d)
			s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", "The draft was not saved: "+sentence(err.Error())))
			return
		}
		saveMailDraft(sess, d)
		s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", ""))
		return
	case "close":
		// Cancel sends the form (s-mail-1, -14): nothing typed, the letter
		// closes and is forgotten; typed, it goes into Drafts where there
		// is one (M-7), and asks first where there is none (s-mail-15, -32).
		if d.written() == "" {
			saveMailDraft(sess, &mailDraft{From: d.From})
			s.redirect(w, r, mailBack(d))
			return
		}
		if box, folder := s.draftsOf(sess, d); folder != "" {
			if err := s.saveLetterDraft(r, sess, d); err != nil {
				// The text would be lost: ask, as without Drafts.
				saveMailDraft(sess, d)
				s.writeMailSheet(w, r, s.mailCloseSheet(r, sess, d, "The draft could not be saved in "+box.Name()+" · "+folder+": "+sentence(err.Error())))
				return
			}
			saveMailDraft(sess, &mailDraft{From: d.From})
			sayOnNextPage(sess, "The draft is saved in "+box.Name()+" · "+folder+".")
			s.redirect(w, r, mailBack(d))
			return
		}
		saveMailDraft(sess, d)
		s.writeMailSheet(w, r, s.mailCloseSheet(r, sess, d, ""))
		return
	case "preview", "", "send":
		// Send is the form's own button, no op (s-mail-1).
		for _, field := range recipientFields {
			if d.typedIn(field) != "" {
				s.resolveTyped(sess, d, field)
			}
		}
		saveMailDraft(sess, d)
		if _, typed := d.pendingTyped(); typed != "" {
			s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "Choose who «"+typed+"» is, or type an address.", ""))
			return
		}
		if op == "preview" {
			s.writeMailSheet(w, r, s.mailPreviewSheet(r, sess, d))
			return
		}
		taken, refused, err, copyErr := s.sendLetter(r, sess, d)
		switch {
		case err != nil:
			// It did not go (s-mail-17): the letter as it was, why first
			// under To.
			saveMailDraft(sess, d)
			s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", err.Error()))
		case len(refused) > 0:
			// It went to some (s-mail-18): the letter is kept for those it
			// did not reach.
			d.Refused = refused
			saveMailDraft(sess, d)
			s.writeMailSheet(w, r, s.mailSentSheet(r, sess, d, taken))
		default:
			// It went (s-mail-16): the sheet closes, the screen under it
			// says so once. A missing Sent copy is said separately (M-7).
			saveMailDraft(sess, &mailDraft{From: d.From})
			sayOnNextPage(sess, fmt.Sprintf("The letter went to %s.", plural(len(taken), "recipient")))
			if copyErr != nil {
				warnOnNextPage(sess, copyErr.Error())
			}
			s.redirect(w, r, mailBack(d))
		}
		return
	}
	saveMailDraft(sess, d)
	s.writeMailSheet(w, r, s.mailSheet(r, sess, d, "", ""))
}

// knowRecipients marks the addresses a reply or a draft brings with the
// people the ticked books know: the tag then shows the name and the book's
// mark, as one chosen from the suggestions does (s-mailbox-15; M-7).
func (s *Server) knowRecipients(sess *session.Session, d *mailDraft) {
	people := s.bookPeople(sess)
	for _, list := range [][]string{d.To, d.Cc, d.Bcc} {
		for _, a := range list {
			for _, p := range people {
				if strings.EqualFold(p.email, a) {
					if d.Known == nil {
						d.Known = map[string]knownRecipient{}
					}
					d.Known[strings.ToLower(a)] = knownRecipient{Name: p.name, Colour: string(p.colour)}
					break
				}
			}
		}
	}
}

// startFromLetter reads the letter a reply or a forward is written from:
// its text view becomes the quotation, its ids and place are kept in the
// draft for the headers, the flag and the enclosure (M-7). It answers what
// the sheet says under To when the letter could not be read: the sheet
// opens all the same, with its addresses and topic, and nothing is quoted.
func (s *Server) startFromLetter(r *http.Request, sess *session.Session, d *mailDraft, mode string) string {
	q := r.URL.Query()
	if mode != mailForward {
		mode = mailReply
	}
	notRead := "The letter it answers was not read, so its text is not quoted."
	if !s.mailboxesOn() {
		return notRead
	}
	m, ok := mailboxByLabel(s.catalogOf(sess), q.Get("mailbox"))
	if !ok {
		return notRead
	}
	n, err := strconv.ParseUint(q.Get("uid"), 10, 32)
	if err != nil || n == 0 {
		return notRead
	}
	folder := q.Get("folder")
	var one mailbox.One
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	err = s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		one, err = c.Read(folder, imap.UID(n), s.cfg.MailboxMaxTextBytes)
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		short, _ := s.mailFailure(m, err)
		return sentence(string(short)) + ": the letter it answers was not read, so its text is not quoted."
	}
	d.Source = &mailSource{Mailbox: m.Name(), Folder: folder, UID: uint32(n), Mode: mode,
		MessageID: one.MessageID, References: one.References, Topic: one.Topic, Size: one.Size, Enclosed: mode == mailForward}
	if mode == mailReply {
		d.Quote = letterQuote(one, s.timeFor(sess), s.cfg.MailboxMaxTextBytes)
	}
	return ""
}

// letterQuote is the quotation of a letter as a reply carries it (M-7): the
// day and the sender, then the text view of the letter, every line under
// «> ». A text cut at the ceiling says so in the quotation.
func letterQuote(one mailbox.One, tf timeFmt, maxText int64) string {
	who := headerName(one.From)
	if who == "" {
		who = addrOf(one.From)
	}
	head := string(tf.numStamp(one.Date))
	if who != "" {
		head += ", " + who
	}
	lines := []string{head + ":"}
	for _, l := range mailbox.TextLines(one.Blocks) {
		lines = append(lines, strings.TrimRight("> "+l, " "))
	}
	if one.Cut {
		lines = append(lines, "> "+strings.Replace(mailLetterCut, "%s", string(formatSize(maxText)), 1))
	}
	return strings.Join(lines, "\n")
}

// signatureBlock is what stands under what the person wrote for a sender:
// the mailbox's signature after the line «-- » (RFC 3676 §4.3; M-7). A
// mailbox without a signature, and the relay, have none.
func signatureBlock(choice mailChoice) string {
	if !choice.own() {
		return ""
	}
	sig := strings.TrimRight(strings.ReplaceAll(choice.Sender.Signature, "\r\n", "\n"), "\n ")
	if sig == "" {
		return ""
	}
	return "-- \n" + sig
}

// followSender keeps the signature block of the text in step with the
// sender chosen (M-7): the block the service put there is replaced by the
// new sender's; a block the person has changed stays as it is. It answers
// whether the text changed.
func (d *mailDraft) followSender(block string) bool {
	if d.SigEdited || d.Sig == block {
		return false
	}
	body := d.Body
	switch {
	case d.Sig == "":
		if block == "" {
			return false
		}
		body = strings.TrimRight(body, "\n")
		if body != "" {
			body += "\n\n"
		}
		body += block
	default:
		i := blockAt(body, d.Sig)
		if i < 0 {
			// The block is not there as the service wrote it: it is the
			// person's now.
			d.SigEdited = true
			return false
		}
		head, tail := strings.TrimRight(body[:i], "\n"), body[i+len(d.Sig):]
		switch {
		case block != "":
			body = head + "\n\n" + block + tail
		case tail == "":
			body = head
		default:
			body = head + tail
		}
	}
	d.Body, d.Sig = body, block
	return true
}

// blockAt is where a signature block stands in the text as a whole — at its
// end, or between line ends — and -1 when it does not: a block the person
// has added words to is not the service's any more.
func blockAt(body, block string) int {
	if block == "" {
		return -1
	}
	for from := 0; ; {
		i := strings.Index(body[from:], block)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(block)
		if (i == 0 || body[i-1] == '\n') && (end == len(body) || body[end] == '\n') {
			return i
		}
		from = i + 1
	}
}

// written is what the person wrote, without the signature block the service
// put under it: what closing the letter would lose. A block the person has
// changed is theirs, and counts.
func (d *mailDraft) written() string {
	if i := blockAt(d.Body, d.Sig); i >= 0 {
		return strings.TrimSpace(d.Body[:i])
	}
	return strings.TrimSpace(d.Body)
}

// text is the letter's text as the sheet shows it and as it goes: what the
// person wrote with the signature, then the quotation under it.
func (d *mailDraft) text() string {
	return joinText(d.Body, d.Quote)
}

func joinText(body, quote string) string {
	body = strings.TrimRight(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	quote = strings.TrimRight(strings.ReplaceAll(quote, "\r\n", "\n"), "\n")
	switch {
	case body == "":
		return quote
	case quote == "":
		return body
	}
	return body + "\n\n" + quote
}

// keepText takes the text as it came back from the sheet and tells what the
// person wrote from the quotation the service put under it. The quotation
// stays apart while it stands as it was written; once it is changed, it is
// part of the text.
func (d *mailDraft) keepText(sent string) {
	sent = strings.TrimRight(strings.ReplaceAll(sent, "\r\n", "\n"), "\n")
	quote := strings.TrimRight(d.Quote, "\n")
	if quote == "" || !strings.HasSuffix(sent, quote) {
		d.Body, d.Quote = sent, ""
		return
	}
	d.Body = strings.TrimRight(strings.TrimSuffix(sent, quote), "\n")
}

// draftsOf is the mailbox and the folder a draft of this letter goes into,
// or none: a letter through the relay has no drafts, and a mailbox without
// a Drafts folder neither (M-7).
func (s *Server) draftsOf(sess *session.Session, d *mailDraft) (sealed.Mailbox, string) {
	u := s.letterUser(sess)
	if u == nil {
		return sealed.Mailbox{}, ""
	}
	c := s.composeChoice(sess, u, d.From)
	if !c.own() || c.Box.Folders.Drafts == "" {
		return sealed.Mailbox{}, ""
	}
	return *c.Box, c.Box.Folders.Drafts
}

// saveLetterDraft puts the letter into the Drafts folder of its sender
// (M-7): its recipients, topic and text as they would go; what is attached
// stays in the session. The new version is appended before the old one is
// removed, so a failure between the two leaves an extra version and never
// none.
func (s *Server) saveLetterDraft(r *http.Request, sess *session.Session, d *mailDraft) error {
	u := s.letterUser(sess)
	if u == nil {
		return errors.New("no account")
	}
	choice := s.composeChoice(sess, u, d.From)
	if !choice.own() || choice.Box.Folders.Drafts == "" {
		return errors.New("this sender has no Drafts folder")
	}
	d.followSender(signatureBlock(choice))
	to, err := cmail.Addresses(d.To)
	if err != nil {
		return notAnAddress(err)
	}
	cc, err := cmail.Addresses(d.Cc)
	if err != nil {
		return notAnAddress(err)
	}
	bcc, err := cmail.Addresses(d.Bcc)
	if err != nil {
		return notAnAddress(err)
	}
	now := s.now()
	// The blind copies are written into the draft: it is the person's own
	// copy, as the one in Sent (M-7).
	data, err := s.writeLetter(r, choice.Sender, choice, d, letterGoing{
		To: to, Cc: cc, Bcc: bcc, WithBcc: true, ID: cmail.NewMessageID(choice.Sender.Address),
	}, now)
	if err != nil {
		return err
	}
	box, folder := *choice.Box, choice.Box.Folders.Drafts
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	var uid imap.UID
	err = s.boxes.Use(ctx, sess.ID(), box, func(c *mailbox.Conn) error {
		got, err := c.AppendDraft(folder, data)
		if err != nil {
			return err
		}
		uid = got
		if d.DraftUID == 0 || d.DraftBox != box.Name() {
			return nil
		}
		return c.Remove(folder, imap.UID(d.DraftUID))
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		return err
	}
	// A version saved in another mailbox's Drafts goes with it.
	if d.DraftUID != 0 && d.DraftBox != box.Name() {
		_ = s.dropLetterDraft(ctx, sess, d.DraftBox, d.DraftUID)
	}
	d.DraftUID, d.DraftBox, d.DraftAt = uint32(uid), box.Name(), now
	return nil
}

// dropLetterDraft removes a saved draft from the Drafts of a mailbox: the
// letter went, or the person threw it away (M-7). Nothing to do when none
// was saved, or the mailbox is gone.
func (s *Server) dropLetterDraft(ctx context.Context, sess *session.Session, label string, uid uint32) error {
	if uid == 0 {
		return nil
	}
	m, ok := mailboxByLabel(s.catalogOf(sess), label)
	if !ok || m.Folders.Drafts == "" {
		return nil
	}
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		return c.Remove(m.Folders.Drafts, imap.UID(uid))
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		return fmt.Errorf("the draft in %s was not removed: %s", m.Name(), err.Error())
	}
	return nil
}

// openDraft is a letter of the Drafts folder opened in the sheet (M-7):
// its recipients, topic and text, under the sender it was saved with. What
// was attached to it is not brought back. It answers what the sheet says
// under To when the draft could not be read.
func (s *Server) openDraft(r *http.Request, sess *session.Session, d *mailDraft) string {
	q := r.URL.Query()
	m, ok := mailboxByLabel(s.catalogOf(sess), q.Get("mailbox"))
	if !ok {
		return "The draft was not found: its mailbox is not connected."
	}
	n, err := strconv.ParseUint(q.Get("uid"), 10, 32)
	if err != nil || n == 0 {
		return "The draft was not found."
	}
	folder := q.Get("folder")
	var one mailbox.One
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	err = s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		one, err = c.Read(folder, imap.UID(n), s.cfg.MailboxMaxTextBytes)
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		short, _ := s.mailFailure(m, err)
		return sentence(string(short)) + ": the draft was not read."
	}
	from := m.ID
	if id := q.Get("from"); id != "" {
		from = id
	}
	*d = mailDraft{
		Back: d.Back, From: from,
		To: headerAddresses(one.To), Cc: headerAddresses(one.CC), Bcc: headerAddresses(one.Bcc),
		Subject: one.Topic, Body: strings.Join(mailbox.TextLines(one.Blocks), "\n"),
		DraftUID: uint32(n), DraftBox: m.Name(), DraftAt: one.Date,
	}
	// The signature block stands in the text as this sender's: the service
	// may still swap it when the sender changes.
	if u := s.letterUser(sess); u != nil {
		if block := signatureBlock(s.ownChoice(u, m)); blockAt(d.Body, block) >= 0 {
			d.Sig = block
		}
	}
	return ""
}

// mailBack is where the letter closes to: the page it was opened over, the
// contacts without one (s-mail-1).
func mailBack(d *mailDraft) string {
	if d.Back == "" {
		return "/app/contacts"
	}
	return d.Back
}

// The names of the lines a letter is addressed by, in the order the sheet
// draws them: To, then the copies that are open.
const (
	toField  = "to"
	ccField  = "cc"
	bccField = "bcc"
)

var recipientFields = []string{toField, ccField, bccField}

// listOf is a line's recipients; typedIn is what stands in its «Name or
// address» and is no address yet.
func (d *mailDraft) listOf(field string) *[]string {
	switch field {
	case ccField:
		return &d.Cc
	case bccField:
		return &d.Bcc
	}
	return &d.To
}

func (d *mailDraft) typedIn(field string) string {
	switch field {
	case ccField:
		return d.TypedCc
	case bccField:
		return d.TypedBcc
	}
	return d.Typed
}

func (d *mailDraft) setTyped(field, typed string) {
	switch field {
	case ccField:
		d.TypedCc = typed
	case bccField:
		d.TypedBcc = typed
	default:
		d.Typed = typed
	}
}

// resolveTyped turns what is typed in a line into a recipient of that line,
// as Enter would: an address as it is, the one address of the ticked books'
// person whose name holds the words. False — the line stays as it is, and
// the sheet offers the addresses it found.
func (s *Server) resolveTyped(sess *session.Session, d *mailDraft, field string) bool {
	typed := d.typedIn(field)
	if typed == "" {
		return true
	}
	a, found := s.typedRecipient(sess, d, typed)
	if !found {
		return false
	}
	*d.listOf(field) = splitRecipients(append(*d.listOf(field), a))
	d.setTyped(field, "")
	return true
}

// pendingTyped is the first line with something typed that is no recipient.
func (d *mailDraft) pendingTyped() (string, string) {
	for _, field := range recipientFields {
		if typed := d.typedIn(field); typed != "" {
			return field, typed
		}
	}
	return "", ""
}

// shows is whether a line of copies stands on the sheet: while it is empty
// it is hidden, and a button beside To opens it (s-mailbox-16). A line with
// someone in it is never hidden.
func (d *mailDraft) shows(field string) bool {
	if len(*d.listOf(field)) > 0 {
		return true
	}
	return field == ccField && d.CcOpen || field == bccField && d.BccOpen
}

// enclosedSize is what a forwarded letter takes in the letter: the size of
// the letter enclosed, or nothing.
func (d *mailDraft) enclosedSize() int64 {
	if d.Source != nil && d.Source.Mode == mailForward && d.Source.Enclosed {
		return d.Source.Size
	}
	return 0
}

// typedRecipient is the address a line typed in «Name or address» names
// without scripts: an address as it is; else the one address of the
// ticked books whose person's name holds the words — that one known to the
// letter by the name and the book's mark (Пб18).
func (s *Server) typedRecipient(sess *session.Session, d *mailDraft, typed string) (string, bool) {
	people := s.bookPeople(sess)
	if a, err := cmail.Addresses([]string{typed}); err == nil && len(a) == 1 {
		// An address the books know is the person's, named and marked as
		// one picked from the suggestions (s-mail-1).
		for _, p := range people {
			if strings.EqualFold(p.email, a[0]) {
				if d.Known == nil {
					d.Known = map[string]knownRecipient{}
				}
				d.Known[strings.ToLower(a[0])] = knownRecipient{Name: p.name, Colour: string(p.colour)}
				break
			}
		}
		return a[0], true
	}
	needle := strings.ToLower(typed)
	var found []bookPerson
	for _, p := range people {
		if strings.Contains(strings.ToLower(p.name), needle) && !slices.ContainsFunc(found, func(f bookPerson) bool { return f.email == p.email }) {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	if d.Known == nil {
		d.Known = map[string]knownRecipient{}
	}
	d.Known[strings.ToLower(found[0].email)] = knownRecipient{Name: found[0].name, Colour: string(found[0].colour)}
	return found[0].email, true
}

// splitRecipients takes the field as typed — one address a value, or
// several with commas or semicolons — and keeps each once.
func splitRecipients(values []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range values {
		for _, a := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			a = strings.TrimSpace(a)
			if a != "" && !seen[strings.ToLower(a)] {
				seen[strings.ToLower(a)] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// mailSheet is the letter as it will go, one form (s-mail-1): who it is from
// and where replies go, the recipients, what goes as a file and what as a
// link. note is said first under the recipients: what the last press did;
// failed — why the letter did not go, said there as an alarm (s-mail-17).
func (s *Server) mailSheet(r *http.Request, sess *session.Session, d *mailDraft, note, failed string) view.MailSheet {
	u := s.letterUser(sess)
	if u == nil {
		return view.MailSheet{}
	}
	choice := s.chooseFrom(sess, u, d)
	if d.followSender(signatureBlock(choice)) {
		// The block the next press gets back is the one this sheet shows.
		saveMailDraft(sess, d)
	}
	d.Parts = s.reckonMailLinks(d.Parts, choice, d.enclosedSize())
	ls := choice.Sender
	submit := func(q url.Values) string { return s.postQuery("/app/mail/send", q) }
	foot := ls.replyNote()
	if choice.own() {
		// The mailbox's own address is where replies go: no instance line
		// in the foot (M-7; s-mailbox-15).
		foot = nil
	}
	sheet := view.MailSheet{
		Title: text(letterSheetTitle(d)), From: text(ls.Address), FromName: text(ls.FromName), ReplyTo: text(ls.ReplyTo), ReplyNote: foot,
	}
	from := view.FormRow{Name: "from", Label: "From", Kind: view.InputSelect, Value: text(d.From)}
	for _, m := range s.composeChoices(sess, u) {
		o := view.Option{Value: m.ID, Label: text(m.Address), Meta: text(m.Name())}
		o.Selected = m.ID == d.From
		if !m.CanSend() {
			o.Disabled = true
			o.Reason = text(m.SendRefused)
			if o.Reason == "" {
				o.Reason = "Sending is not configured."
			}
		}
		from.Options = append(from.Options, o)
	}
	if s.relayOn() {
		from.Options = append(from.Options, view.Option{Value: mailFromRelay, Label: text(s.relay().From), Meta: "relay", Selected: d.From == mailFromRelay})
	}
	if choice.own() && choice.Box.MaxLetter > 0 && len(d.Parts) == 0 {
		// With something attached, the note under the list says what the
		// letter takes (s-mailbox-15).
		from.Hint = text(fmt.Sprintf("This mail server accepts letters up to %s.", formatSize(choice.Box.MaxLetter)))
	}
	if _, typed := d.pendingTyped(); typed != "" {
		// A name typed without a script (op=add): its addresses offered.
		sheet.Suggest, sheet.NotAsked, _ = s.suggestRecipients(r.Context(), sess, typed)
		if len(sheet.Suggest) > 0 {
			if d.Known == nil {
				d.Known = map[string]knownRecipient{}
			}
			for _, rc := range sheet.Suggest {
				d.Known[strings.ToLower(string(rc.Address))] = knownRecipient{Name: string(rc.Name), Colour: string(rc.Colour)}
			}
			saveMailDraft(sess, d)
		}
	}
	// The recipients as tags (s-mail-1): the name and the address after it,
	// the book's mark; one typed by hand, its address alone. To, then the
	// copies that are open.
	recipients := func(field, label string) view.FormRow {
		row := view.FormRow{Name: field, Label: text(label), Kind: view.InputSelect, Multiple: true, Suggest: s.route("/app/mail/suggest"),
			Add: &view.FormRow{Name: field + ".add", Label: "Add a recipient", Kind: view.InputText, Placeholder: "Name or address", Value: text(d.typedIn(field))}}
		// The cursor is in To, or in the copy line just opened
		// (s-mailbox-15, -16).
		row.Focus = field == toField || d.Opened == field
		for _, a := range *d.listOf(field) {
			o := view.Option{Value: a, Label: text(a), Selected: true, Typed: true}
			if k, ok := d.Known[strings.ToLower(a)]; ok && k.Name != "" {
				o.Label, o.Meta, o.Colour, o.Typed = text(k.Name), text(a), view.Colour(k.Colour), false
			}
			row.Options = append(row.Options, o)
		}
		if len(row.Options) > 0 {
			row.Value = text(row.Options[0].Value)
		}
		return row
	}
	to := recipients(toField, "To")
	// Beside To, the buttons that open a copy line while it is hidden
	// (s-mailbox-16): the line stands under To, the button is gone. Copies
	// are a mailbox letter's (M-7); a letter through the relay goes to To
	// alone (S-26.2) and has no such buttons.
	if choice.own() && !d.shows(ccField) {
		to.Extras = append(to.Extras, view.Action{ID: "mail.cc", Label: "Cc", Hint: "Add copy", Method: "POST", Enabled: true, Submits: true,
			Href: submit(url.Values{"op": {"cc"}})})
	}
	if choice.own() && !d.shows(bccField) {
		to.Extras = append(to.Extras, view.Action{ID: "mail.bcc", Label: "Bcc", Hint: "Add blind copy", Method: "POST", Enabled: true, Submits: true,
			Href: submit(url.Values{"op": {"bcc"}})})
	}
	// Under To, how many at most and that all see all (s-mail-1); what the
	// last press did, first; why the letter did not go, first in alarm
	// (s-mail-17). A mailbox has no ceilings of Carrel's, and the line is
	// not drawn (M-7).
	var hint string
	if !choice.own() {
		hint = fmt.Sprintf("Up to %d recipients. Each sees the others' addresses.", s.mailPolicy().Recipients)
	}
	if note != "" {
		hint = strings.TrimSpace(sentence(note) + " " + hint)
	}
	to.Hint = text(hint)
	if failed != "" {
		to.Hint = text(strings.TrimSpace(sentence(failed) + " " + hint))
		to.HintRuns = view.Runs{{Text: text(sentence(failed)), Mark: view.RunDanger}}
		if hint != "" {
			to.HintRuns = append(to.HintRuns, view.Run{Text: text(" " + hint)})
		}
	}
	rows := []view.FormRow{to}
	if d.shows(ccField) {
		rows = append(rows, recipients(ccField, "Cc"))
	}
	if d.shows(bccField) {
		rows = append(rows, recipients(bccField, "Bcc"))
	}
	body := view.FormRow{Name: "text", Label: "Text", Kind: view.InputArea, Value: text(d.text())}
	if block := signatureBlock(choice); block != "" {
		// The signature is the mailbox's and follows the choice in From
		// (s-mailbox-15; M-7).
		body.HintRuns = view.Runs{{Text: "Signature of "}, {Text: text(choice.Box.Name()), Mark: view.RunStrong}, {Text: ": it follows the mailbox in From."}}
	}
	sheet.Form = s.plainForm("/app/mail/send", "POST", append([]view.FormRow{csrfField(sess)}, append(rows,
		view.FormRow{Name: "subject", Label: "Subject", Kind: view.InputText, Value: text(d.Subject)}, body)...)...)
	if len(s.composeChoices(sess, u)) > 0 {
		// With no connected mailbox the sheet keeps the frame's shape: one
		// sender is named by the head's tag. A mailbox adds the choice, even
		// when it is the only one and cannot send, so its reason is read.
		sheet.Form.Sets[0].Rows = append([]view.FormRow{from}, sheet.Form.Sets[0].Rows...)
	}

	var why []string
	if d.Source != nil && d.Source.Mode == mailForward && d.Source.Enclosed {
		// The letter forwarded goes as an enclosure of its own (M-7): its
		// name and size stand with the attachments, and the cross takes it
		// off — the letter goes on as one of its own.
		sheet.Attach = append(sheet.Attach, view.MailAttachRow{Kind: view.KindFile, Title: text(letterFileName(d.Source.Topic)),
			Size: formatSize(d.Source.Size),
			Remove: view.Action{ID: "mail.forward.remove", Label: "Remove", Method: "POST", Enabled: true, Submits: true,
				Href: submit(url.Values{"op": {"remove"}, "forward": {"1"}})}})
	}
	for i, p := range d.Parts {
		title := p.Title
		if p.Detail != "" {
			title += " · " + p.Detail
		}
		row := view.MailAttachRow{Kind: p.Kind, Title: text(title), AsLink: p.AsLink,
			Remove: view.Action{ID: "mail.attach.remove", Label: "Remove", Method: "POST", Enabled: true, Submits: true,
				Href: submit(url.Values{"op": {"remove"}, "i": {strconv.Itoa(i)}})}}
		switch {
		case p.Folder:
			row.Format = "folder"
		case p.Name != "":
			// A file's format is in its name (s-mail-1: «смета-подрядчик.pdf ·
			// 4.2 MB»); a record says the format it goes in («.vcf · 3 KB»).
			if p.Kind != view.KindFile {
				row.Format = text(p.Name[strings.LastIndex(p.Name, ".")+1:])
			}
			row.Size = formatSize(p.Size)
		}
		// A link the letter makes says its terms, and «Change…» opens the
		// publish sheet over the letter with them, what was typed kept (note
		// 70 of Typecase; С16).
		if p.AsLink {
			why = append(why, s.linkReason(p))
			row.Terms = text(livesWords(partLives(p)))
			row.Change = &view.Action{ID: "mail.link.terms", Label: "Change…", Method: "POST", Enabled: true, Submits: true,
				Href: submit(url.Values{"op": {"change"}, "i": {strconv.Itoa(i)}})}
		}
		sheet.Attach = append(sheet.Attach, row)
	}
	sheet.Links = linksLine(why)
	if choice.own() && choice.Box.MaxLetter > 0 {
		// The ceiling is the mail server's own (s-mailbox-18).
		sheet.Links = linksLineOwn(choice.Box.Name(), choice.Box.MaxLetter, d.Parts)
		if len(d.Parts) > 0 || d.enclosedSize() > 0 {
			// What the letter takes of what the server accepts
			// (s-mailbox-15).
			total := int64(len(d.text())) + d.enclosedSize()
			for _, p := range d.Parts {
				if !p.AsLink {
					total += p.Size
				}
			}
			sheet.SizeNote = text(fmt.Sprintf("%s of the %s %s takes.", formatSize(total), formatSize(choice.Box.MaxLetter), choice.Box.Name()))
		}
	}

	for _, k := range attachKinds {
		sheet.Actions = append(sheet.Actions, view.Action{ID: "mail.attach." + k.What, Label: text(k.Label), Method: "POST", Enabled: true, Submits: true,
			Href: submit(url.Values{"op": {"attach"}, "what": {k.What}})})
	}
	send := view.Action{ID: "mail.send", Label: "Send", Icon: "i-mail", Method: "POST", Primary: true, Enabled: true, Submits: true, Href: s.route("/app/mail/send")}
	left := s.users.LettersLeft(u.ID, s.mailPolicy().PerDay)
	_, typed := d.pendingTyped()
	all := len(d.To) + len(d.Cc) + len(d.Bcc)
	switch {
	case all == 0 && typed == "":
		send.Enabled, send.Reason = false, "Add a recipient."
	case !choice.own() && (len(d.Cc) > 0 || len(d.Bcc) > 0):
		send.Enabled, send.Reason = false, "A letter through Carrel goes to To alone: move the copies to To, or choose a mailbox."
	case !choice.own() && all > s.mailPolicy().Recipients:
		send.Enabled, send.Reason = false, text(fmt.Sprintf("A letter goes to %d recipients at most.", s.mailPolicy().Recipients))
	case !choice.own() && left == 0:
		send.Enabled, send.Reason = false, text(user.ErrLetterLimit.Error())
	}
	sheet.Form.Actions = []view.Action{send}
	if !choice.own() {
		// Preview keeps what was typed and shows the letter as the
		// recipients get it (s-mail-14). A letter from a mailbox is plain
		// text, and its sheet has no Preview (s-mailbox-15).
		sheet.Form.Actions = append(sheet.Form.Actions, view.Action{ID: "mail.preview", Label: "Preview", Method: "POST", Enabled: true, Submits: true,
			Href: submit(url.Values{"op": {"preview"}})})
	}
	if box, folder := s.draftsOf(sess, d); folder != "" {
		// «Save draft» — only where a draft has somewhere to lie (M-7).
		sheet.Form.Actions = append(sheet.Form.Actions, view.Action{ID: "mail.draft", Label: "Save draft", Method: "POST", Enabled: true, Submits: true,
			Href: submit(url.Values{"op": {"draft"}})})
		if d.DraftUID != 0 && d.DraftBox == box.Name() && !d.DraftAt.IsZero() {
			sheet.DraftNote = view.Runs{{Text: text("Draft saved in " + box.Name() + " · " + folder + " at ")},
				{Text: text(s.timeFor(sess).clock(d.DraftAt)), Mark: view.RunMono}}
		}
	}
	// Cancel sends what was typed (s-mail-1): with text, the letter goes
	// into Drafts where there is one, and the sheet asks before it closes
	// where there is none (s-mail-15, s-mailbox-32).
	sheet.Form.Actions = append(sheet.Form.Actions, view.Action{ID: "mail.cancel", Label: "Cancel", Method: "POST", Enabled: true, Submits: true,
		Href: submit(url.Values{"op": {"close"}})})
	sheet.Back = s.route(mailBack(d))
	sheet.Under = s.underOf(r, d.Back, "/app/contacts")
	return sheet
}

// letterSheetTitle is what the sheet's head calls the letter: «Reply»,
// «Reply all» or «Forward» for a letter written from a mailbox's letter,
// «Letter» for one of its own (s-mailbox-15).
func letterSheetTitle(d *mailDraft) string {
	if d.Source == nil {
		return "Letter"
	}
	if d.Source.Mode == mailForward {
		return "Forward"
	}
	if len(d.Cc) > 0 {
		return "Reply all"
	}
	return "Reply"
}

// mailPreviewSheet is the letter as the recipients get it (s-mail-14): the
// headers with the names, the text with the signature, the files, the links
// — not made yet, so said by where they will be — and the line a letter
// without an address to answer closes with.
func (s *Server) mailPreviewSheet(r *http.Request, sess *session.Session, d *mailDraft) view.MailPreviewSheet {
	u := s.letterUser(sess)
	if u == nil {
		return view.MailPreviewSheet{}
	}
	choice := s.composeChoice(sess, u, d.From)
	if d.followSender(signatureBlock(choice)) {
		saveMailDraft(sess, d)
	}
	ls := choice.Sender
	address := func(a string) view.Run { return view.Run{Text: text("<" + a + ">"), Mark: view.RunMono} }
	sheet := view.MailPreviewSheet{
		From:    view.Runs{{Text: text(ls.FromName), Mark: view.RunStrong}, {Text: " "}, address(ls.Address)},
		Subject: text(d.Subject),
	}
	if choice.own() {
		// Own mailbox: its address is the reply address, no instance line.
	} else if ls.ReplyTo != "" {
		sheet.ReplyTo = view.Runs{{Text: text(ls.Name + " ")}, address(ls.ReplyTo)}
	} else {
		sheet.NoReply = text(s.noReplyLine(r))
	}
	people := func(list []string) view.Runs {
		var runs view.Runs
		for i, a := range list {
			if i > 0 {
				runs = append(runs, view.Run{Text: ", "})
			}
			if k, ok := d.Known[strings.ToLower(a)]; ok && k.Name != "" {
				runs = append(runs, view.Run{Text: text(k.Name + " ")}, address(a))
			} else {
				runs = append(runs, view.Run{Text: text(a)})
			}
		}
		return runs
	}
	sheet.To = people(d.To)
	sheet.Cc = people(d.Cc)
	parts := s.reckonDraftLinks(sess, d)
	where := strings.TrimPrefix(strings.TrimPrefix(s.absURL(r, "/p/"), "https://"), "http://")
	if src := d.Source; src != nil && src.Mode == mailForward && src.Enclosed {
		sheet.Files = append(sheet.Files, view.MailPreviewFile{Name: text(letterFileName(src.Topic)), Kind: view.KindFile})
	}
	for _, p := range parts {
		if !p.AsLink {
			sheet.Files = append(sheet.Files, view.MailPreviewFile{Name: text(p.Name), Kind: p.Kind})
			continue
		}
		token := p.Token
		if token == "" {
			token = "…"
		}
		sheet.Links = append(sheet.Links, view.MailPreviewLink{Title: text(linkTitle(p)), Address: text(where + token)})
	}
	sheet.Text = text(strings.TrimSuffix(signedText(d.Body, d.Quote, choice, ls, ""), "\n"))
	sheet.Form = s.plainForm("/app/mail/send", "POST", csrfField(sess))
	sheet.Form.Actions = []view.Action{
		{ID: "mail.send", Label: "Send", Icon: "i-mail", Method: "POST", Primary: true, Enabled: true, Submits: true, Href: s.route("/app/mail/send")},
		{ID: "mail.edit", Label: "Edit", Method: "GET", Enabled: true, Href: s.route("/app/mail/compose")},
		{ID: "mail.cancel", Label: "Cancel", Method: "POST", Enabled: true, Submits: true, Href: s.postQuery("/app/mail/send", url.Values{"op": {"close"}})},
	}
	sheet.Under = s.underOf(r, d.Back, "/app/contacts")
	return sheet
}

// mailCloseSheet asks before a letter with text closes (s-mail-15): the
// sender has nowhere to keep a draft — the relay, or a mailbox without a
// Drafts folder (s-mailbox-32) —, so closing loses the text. why is what
// went wrong when a draft could not be saved.
func (s *Server) mailCloseSheet(r *http.Request, sess *session.Session, d *mailDraft, why string) view.MailCloseSheet {
	head := "Carrel keeps no drafts: "
	if u := s.letterUser(sess); u != nil {
		if c := s.composeChoice(sess, u, d.From); c.own() {
			head = c.Box.Name() + " has no Drafts folder: "
		}
	}
	if why != "" {
		head = why + " "
	}
	sheet := view.MailCloseSheet{
		Warning: view.Runs{{Text: text(head)}, {Text: "closing loses the text", Mark: view.RunStrong}, {Text: "."}},
		Form:    s.plainForm("/app/mail/send?op=discard", "POST", csrfField(sess)),
	}
	if u := s.letterUser(sess); u != nil {
		sheet.From = text(s.composeChoice(sess, u, d.From).Sender.Address)
	}
	sheet.Form.Actions = []view.Action{
		{ID: "mail.discard", Label: "Close and lose the text", Method: "POST", Danger: true, Enabled: true, Href: s.postQuery("/app/mail/send", url.Values{"op": {"discard"}})},
		{ID: "mail.keep", Label: "Keep writing", Method: "GET", Primary: true, Enabled: true, Href: s.route("/app/mail/compose")},
	}
	sheet.Under = s.underOf(r, d.Back, "/app/contacts")
	return sheet
}

// mailSentSheet is a letter that went to some (s-mail-18): a row a
// recipient, sent or refused with the relay's words, and the letter again
// to the refused.
func (s *Server) mailSentSheet(r *http.Request, sess *session.Session, d *mailDraft, taken []string) view.MailSentSheet {
	sheet := view.MailSentSheet{Notice: "The letter went, but not to everyone. Sending again goes only to the refused."}
	if u := s.letterUser(sess); u != nil {
		sheet.From = text(s.composeChoice(sess, u, d.From).Sender.Address)
	}
	row := func(a string) view.MailSentRow {
		out := view.MailSentRow{Address: text(a)}
		if k, ok := d.Known[strings.ToLower(a)]; ok {
			out.Name, out.Colour = text(k.Name), view.Colour(k.Colour)
		}
		return out
	}
	for _, a := range append(append(append([]string(nil), d.To...), d.Cc...), d.Bcc...) {
		if slices.ContainsFunc(taken, func(t string) bool { return strings.EqualFold(t, a) }) {
			rw := row(a)
			rw.Said = "sent"
			sheet.Rows = append(sheet.Rows, rw)
			continue
		}
		for _, rf := range d.Refused {
			if strings.EqualFold(rf.Address, a) {
				rw := row(a)
				rw.Said, rw.Refused = text("refused: «"+rf.Reply+"»"), true
				sheet.Rows = append(sheet.Rows, rw)
			}
		}
	}
	sheet.Actions = []view.Action{
		{ID: "mail.again", Label: "Send again to the refused", Method: "GET", Primary: true, Enabled: true,
			Href: s.postQuery("/app/mail/compose", url.Values{"to": {"refused"}})},
		{ID: "mail.close", Label: "Close", Method: "GET", Enabled: true, Href: s.route(mailBack(d))},
	}
	sheet.Under = s.underOf(r, d.Back, "/app/contacts")
	return sheet
}

// suggestRecipients asks the ticked address books for q, the same fanout as
// search (S-15), and offers every address of every card found — one row an
// address, labelled from the card. Books that did not answer are named: a
// silent list would read as "nobody by that name".
// It answers how many books were asked too.
func (s *Server) suggestRecipients(ctx context.Context, sess *session.Session, q string) ([]view.Recipient, []view.Stamp, int) {
	blob := s.catalogOf(sess)
	var sources []fanout.Source
	for _, pick := range blob.Selected {
		conn, hasConn := blob.Connection(pick.AccountID)
		col, hasCol := blob.Collection(pick.AccountID, pick.Path)
		if pick.Kind != view.KindContact || !hasConn || !hasCol || col.Gone {
			continue
		}
		src := s.openSource(sess, conn.ID+":"+col.Path, conn, col)
		src.kinds = []view.Kind{view.KindContact}
		sources = append(sources, src)
	}
	if len(sources) == 0 {
		return nil, nil, 0
	}
	opts := s.searchOptions(sess)
	opts.Finished = nil // a suggestion is not a search of the history
	id, err := user.NewTaskID()
	if err != nil {
		return nil, nil, 0
	}
	task, err := fanout.Start(id, fanout.Query{Text: q}, sources, opts)
	if err != nil {
		return nil, nil, 0
	}
	for task.Running() {
		changed := task.Changed()
		if !task.Running() {
			break
		}
		select {
		case <-changed:
		case <-ctx.Done():
			task.Cancel()
		}
	}
	snap := task.Snapshot()
	var out []view.Recipient
	seen := map[string]bool{}
	for _, it := range snap.Items {
		name := contactName(it.Object)
		for _, v := range it.Object.Props()["EMAIL"] {
			addr := strings.TrimSpace(v.Text)
			if addr == "" || seen[strings.ToLower(addr)] {
				continue
			}
			seen[strings.ToLower(addr)] = true
			// The label the card shows (S-11), not the raw TYPE: INTERNET and
			// the like are no label.
			label, _ := shownLabel("EMAIL", v.Params["TYPE"])
			r := view.Recipient{Address: text(addr), Name: text(name), Label: text(strings.ToLower(label))}
			// The book's mark before the name (s-mail-1, -3).
			if col, ok := blob.Collection(it.AccountID, it.Col); ok {
				r.Colour = catalogColour(col)
			}
			out = append(out, r)
		}
	}
	var notAsked []view.Stamp
	for _, st := range snap.Sources {
		if st.State == view.SourceDone || st.State == view.SourceEmpty {
			continue
		}
		account, path, _ := strings.Cut(st.ID, ":")
		origin, _ := sourceOrigin(blob, account, path)
		notAsked = append(notAsked, origin)
	}
	return out, notAsked, len(sources)
}

// getMailSuggest answers «Name or address» of a letter with the library's
// script (s-mail-3, С17): a row an address of the cards found — the name,
// the address, the card's label, the book's mark —, the line as typed, and
// the books that did not answer, named. A row's value is the address
// itself: a letter's recipient is no attendee.
func (s *Server) getMailSuggest(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	if !s.canSendLetters(sess) {
		s.notFound(w, r)
		return
	}
	out := view.SuggestList{Items: []view.SuggestItem{}}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		s.writePage(w, r, http.StatusOK, out)
		return
	}
	found, notAsked, asked := s.suggestRecipients(r.Context(), sess, q)
	typed := true
	for _, rc := range found {
		if len(out.Items) >= suggestMost {
			break
		}
		out.Items = append(out.Items, view.SuggestItem{Name: line(string(rc.Name)), Email: rc.Address, Colour: rc.Colour, Label: rc.Label, Value: string(rc.Address)})
		if strings.EqualFold(string(rc.Address), q) {
			typed = false
		}
	}
	if typed {
		out.Items = append(out.Items, view.SuggestItem{Email: text(q), Value: q, Add: true})
	}
	if len(notAsked) > 0 {
		out.Searched = text(fmt.Sprintf("Searched %d of %d address books", asked-len(notAsked), asked))
		out.NotAsked = notAsked
	}
	s.writePage(w, r, http.StatusOK, out)
}

// reckonLinks decides again what goes as a link: a folder always; a file
// over the attachment ceiling; and, in order, whatever would take the letter
// over its own. Run on every change, so the sheet shows the letter that
// will go.
func (s *Server) reckonLinks(parts []mailPart) []mailPart {
	return s.reckonLinksMax(parts, s.mailPolicy().Attach, s.mailPolicy().Letter)
}

// reckonLinksMax decides links under the limits of the way the letter goes:
// the relay's own, or the SIZE a mailbox's server announced (0 — none).
func (s *Server) reckonLinksMax(parts []mailPart, attach, letter int64) []mailPart {
	var total int64
	for i := range parts {
		p := &parts[i]
		if p.Folder {
			p.AsLink = true
			continue
		}
		p.AsLink = letter > 0 && (p.Size > attach || total+p.Size > letter)
		if !p.AsLink {
			total += p.Size
		}
	}
	return parts
}

// reckonMailLinks is the attachment policy of the chosen sender (M-7): no
// Carrel ceilings for a mailbox, only its announced SIZE. What a forwarded
// letter encloses takes its room first.
func (s *Server) reckonMailLinks(parts []mailPart, choice mailChoice, enclosed int64) []mailPart {
	attach, letter := s.mailPolicy().Attach, s.mailPolicy().Letter
	if choice.own() {
		attach, letter = choice.Box.MaxLetter, choice.Box.MaxLetter
	}
	return s.reckonLinksMax(parts, attach, letter-enclosed)
}

// reckonDraftLinks decides again what goes as a link for the letter as it
// stands: the ceilings of its sender, less what a forwarded letter encloses.
func (s *Server) reckonDraftLinks(sess *session.Session, d *mailDraft) []mailPart {
	u := s.letterUser(sess)
	if u == nil {
		return s.reckonLinks(d.Parts)
	}
	return s.reckonMailLinks(d.Parts, s.composeChoice(sess, u, d.From), d.enclosedSize())
}

// partContent is what an attached thing is as a file: its exchange format,
// read now.
func (s *Server) partContent(ctx context.Context, sess *session.Session, p mailPart, choice mailChoice) ([]byte, error) {
	k, ok := attachKindOf(p.What)
	if !ok {
		return nil, errors.New("nothing to read")
	}
	if k.Kind == view.KindFile {
		fc, ok := s.fileCollection(sess, p.Account, p.Col)
		if !ok {
			return nil, errors.New("the collection is not there")
		}
		segs, ok := relSegs(p.Path)
		if !ok {
			return nil, errors.New("no such file")
		}
		path, err := fc.path(segs, false)
		if err != nil {
			return nil, err
		}
		body, _, err := fc.files.Get(ctx, path, nil)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		limit := s.mailPolicy().Attach
		if choice.own() {
			if choice.Box.MaxLetter > 0 {
				limit = choice.Box.MaxLetter
			} else {
				// The mailbox announced no SIZE: its server sets no ceiling
				// either (M-7), so nothing of Carrel's applies here.
				return io.ReadAll(body)
			}
		}
		return io.ReadAll(io.LimitReader(body, limit+1))
	}
	c, ok := s.collectionOf(sess, recordKinds[k.Segment], p.Account, p.Col)
	if !ok || c.col.Gone {
		return nil, errors.New("the collection is not there")
	}
	var buf bytes.Buffer
	switch p.What {
	case "book":
		objs, err := c.contactsAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if err := card.Encode(&buf, o); err != nil {
				return nil, err
			}
		}
	case "calendar":
		if p.From == "" && p.To == "" {
			objs, bad, err := c.calQuery(ctx, "VEVENT", nil, nil) // the whole calendar
			if err != nil {
				return nil, err
			}
			// An event Carrel could not read goes as the server holds it;
			// a calendar that would go without one does not go (unreadKept).
			raw, err := c.unreadKept(ctx, bad)
			if err != nil {
				return nil, err
			}
			writeCalendar(&buf, objs, raw)
			break
		}
		from, okFrom := parseDay(c.tf, p.From)
		to, okTo := parseDay(c.tf, p.To)
		if !okFrom || !okTo {
			return nil, errors.New("no range")
		}
		to = to.AddDate(0, 0, 1)
		objs, bad, err := c.calQuery(ctx, "VEVENT", &from, &to)
		if err != nil {
			return nil, err
		}
		raw, err := c.unreadKept(ctx, bad)
		if err != nil {
			return nil, err
		}
		writeCalendar(&buf, objs, raw)
	default:
		obj, err := c.find(ctx, p.UID)
		if err != nil {
			return nil, err
		}
		switch {
		case p.What == "contact":
			err = card.Encode(&buf, obj)
		case p.What == "note" && p.Format == "md":
			err = cal.NoteMarkdown(&buf, obj)
		default:
			writeCalendar(&buf, []*model.Object{obj}, nil)
		}
		if err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// sendLetter checks the letter against the ceilings, reads what goes as
// files, and hands it to the relay recipient by recipient (s-mail-18). It
// returns those the relay took and those it refused; the error is what the
// sheet says first under To when the letter did not go (s-mail-17).
func (s *Server) sendLetter(r *http.Request, sess *session.Session, d *mailDraft) ([]string, []cmail.Refusal, error, error) {
	ctx := r.Context()
	u := s.letterUser(sess)
	if u == nil {
		return nil, nil, errors.New("no account"), nil
	}
	choice, err := s.composeChoiceStrict(sess, u, d.From)
	if err != nil {
		return nil, nil, err, nil
	}
	d.followSender(signatureBlock(choice))
	to, err := cmail.Addresses(d.To)
	if err != nil {
		return nil, nil, notAnAddress(err), nil
	}
	cc, err := cmail.Addresses(d.Cc)
	if err != nil {
		return nil, nil, notAnAddress(err), nil
	}
	bcc, err := cmail.Addresses(d.Bcc)
	if err != nil {
		return nil, nil, notAnAddress(err), nil
	}
	// Bcc goes in the envelope and nowhere in the letter that goes (M-7).
	all := append(append(append([]string(nil), to...), cc...), bcc...)
	switch {
	case len(all) == 0:
		return nil, nil, errors.New("Add a recipient."), nil
	case !choice.own() && (len(cc) > 0 || len(bcc) > 0):
		return nil, nil, errors.New("A letter through Carrel goes to To alone: move the copies to To, or choose a mailbox."), nil
	case !choice.own() && len(all) > s.mailPolicy().Recipients:
		return nil, nil, fmt.Errorf("A letter goes to %d recipients at most.", s.mailPolicy().Recipients), nil
	}

	var files []cmail.Attachment
	kinds := map[string]int{}
	var total int64
	if src := d.Source; src != nil && src.Mode == mailForward && src.Enclosed {
		// The letter forwarded goes enclosed whole, as it lies on the server
		// (M-7): nothing is re-coded, HTML included.
		if choice.own() && choice.Box.MaxLetter > 0 && src.Size > choice.Box.MaxLetter {
			return nil, nil, fmt.Errorf("The letter to forward is %s; this mail server accepts at most %s.", formatSize(src.Size), formatSize(choice.Box.MaxLetter)), nil
		}
		raw, err := s.enclosedLetter(ctx, sess, *src)
		if err != nil {
			return nil, nil, fmt.Errorf("The letter to forward could not be read: %s.", sentence(err.Error())), nil
		}
		if !choice.own() && int64(len(raw)) > s.mailPolicy().Letter {
			return nil, nil, fmt.Errorf("The letter to forward is %s; a letter through Carrel takes at most %s.", formatSize(int64(len(raw))), formatSize(s.mailPolicy().Letter)), nil
		}
		files = append(files, cmail.Attachment{Name: letterFileName(src.Topic), Type: "message/rfc822", Data: raw, Raw: true})
		kinds["letter"]++
		total += int64(len(raw))
	}
	d.Parts = s.reckonMailLinks(d.Parts, choice, total)

	for _, p := range d.Parts {
		if p.AsLink {
			continue
		}
		data, err := s.partContent(ctx, sess, p, choice)
		if err != nil {
			return nil, nil, fmt.Errorf("«%s» could not be read: %s. Remove it or try again.", p.Title, sentence(err.Error())), nil
		}
		if !choice.own() && (int64(len(data)) > s.mailPolicy().Attach || total+int64(len(data)) > s.mailPolicy().Letter) {
			return nil, nil, fmt.Errorf("«%s» has grown since it was attached and no longer fits the letter. Attach it again: it will go as a link.", p.Title), nil
		}
		total += int64(len(data))
		files = append(files, cmail.Attachment{Name: p.Name, Type: p.Media, Data: data})
		kinds[string(p.Kind)]++
	}

	if !choice.own() {
		if err := s.users.ReserveLetter(u.ID, s.mailPolicy().PerDay); err != nil {
			return nil, nil, err, nil
		}
	}
	sent := false
	defer func() {
		if !sent && !choice.own() {
			s.users.ReleaseLetter(u.ID)
		}
	}()
	ls := choice.Sender
	// The letter and the copy kept in Sent are one letter: the same id, the
	// same moment; they differ by Bcc alone (M-7).
	going := letterGoing{To: to, Cc: cc, Bcc: bcc, Files: files, ID: cmail.NewMessageID(ls.Address)}
	now := time.Now()
	// The links are made once the relay has taken someone: a letter that
	// does not go leaves no link behind it (s-mail-17), save the ones
	// already asked for when one cannot be made. Sent again to the refused,
	// the letter carries the links it made the first time.
	letter := func() ([]byte, error) {
		var links []string
		for i := range d.Parts {
			p := &d.Parts[i]
			if !p.AsLink {
				continue
			}
			if p.Token == "" {
				token, err := s.partLink(sess, *p)
				if err != nil {
					return nil, fmt.Errorf("The link to «%s» could not be made. Remove it or try again.", p.Title)
				}
				p.Token = token
			}
			links = append(links, linkTitle(*p)+" — "+s.absURL(r, "/p/"+p.Token))
			kinds[string(p.Kind)+" link"]++
		}
		going.Links = links
		return s.writeLetter(r, ls, choice, d, going, now)
	}
	sendCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var out cmail.Outcome
	var sentData []byte
	letterOut := func() ([]byte, error) {
		data, err := letter()
		if err == nil {
			sentData = data
		}
		return data, err
	}
	if choice.own() {
		out, err = cmail.SendMailbox(sendCtx, s.mailboxRelay(*choice.Box), all, letterOut)
	} else {
		out, err = cmail.SendEach(sendCtx, s.relay(), all, letterOut)
	}
	if err != nil {
		if !choice.own() {
			return nil, out.Refused, relayRefused(err), nil
		}
		return nil, out.Refused, mailboxRefused(err), nil
	}
	s.markSent()
	sent = true
	var taken []string
	for _, a := range all {
		if !slices.ContainsFunc(out.Refused, func(rf cmail.Refusal) bool { return rf.Address == a }) {
			taken = append(taken, a)
		}
	}
	var attached []string
	for _, k := range attachKinds {
		for _, suffix := range []string{"", " link"} {
			if n := kinds[string(k.Kind)+suffix]; n > 0 {
				attached = append(attached, fmt.Sprintf("%s%s ×%d", k.Kind, suffix, n))
				delete(kinds, string(k.Kind)+suffix)
			}
		}
	}
	if n := kinds["letter"]; n > 0 {
		attached = append(attached, fmt.Sprintf("letter ×%d", n))
	}
	// The letter answered or forwarded is marked in its mailbox (M-7): the
	// letter has gone by then, and a flag the mailbox would not take is said
	// beside the send, not as the send's failure.
	// The saved draft goes when the letter went (M-7).
	beside := joinWarnings(s.markSource(sendCtx, sess, d.Source), s.dropLetterDraft(sendCtx, sess, d.DraftBox, d.DraftUID))
	if choice.own() {
		s.users.Journal(u.ID, "mail.send", fmt.Sprintf("own mailbox; %d recipient(s); %s", len(taken), strings.Join(attached, ", ")))
		copyData := sentData
		if len(bcc) > 0 {
			// The copy the person keeps carries the blind copies; the letter
			// that went does not (M-7).
			going.WithBcc = true
			if data, err := s.writeLetter(r, ls, choice, d, going, now); err == nil {
				copyData = data
			}
		}
		return taken, out.Refused, nil, joinWarnings(beside, s.keepSentCopy(sendCtx, sess, *choice.Box, copyData))
	}
	s.users.LetterSent(u.ID, taken, strings.Join(attached, ", "))
	return taken, out.Refused, nil, beside
}

// letterGoing is a letter as it is about to go: who it goes to, what it
// carries, and the id it is written under.
type letterGoing struct {
	To, Cc, Bcc []string
	Links       []string
	Files       []cmail.Attachment
	ID          string
	// WithBcc writes the blind copies into the letter: the copy kept in
	// Sent, not the letter that goes (M-7).
	WithBcc bool
}

// notAnAddress is what the sheet says under To when a recipient is none.
func notAnAddress(err error) error {
	return errors.New("A recipient is not an address: " + strings.TrimPrefix(err.Error(), "mail: "))
}

// joinWarnings is what is said beside a letter that went: every warning of
// its own, in one line.
func joinWarnings(errs ...error) error {
	var said []string
	for _, err := range errs {
		if err != nil {
			said = append(said, err.Error())
		}
	}
	if len(said) == 0 {
		return nil
	}
	return errors.New(strings.Join(said, " "))
}

// enclosedLetter reads the letter a forward carries, whole, as it lies on
// the server (M-7).
func (s *Server) enclosedLetter(ctx context.Context, sess *session.Session, src mailSource) ([]byte, error) {
	m, ok := mailboxByLabel(s.catalogOf(sess), src.Mailbox)
	if !ok {
		return nil, errors.New("the mailbox is not connected")
	}
	var raw bytes.Buffer
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		_, err := c.StreamWhole(src.Folder, imap.UID(src.UID), &raw)
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		return nil, err
	}
	return raw.Bytes(), nil
}

// markSource sets the flag of the letter this one answered or forwarded:
// \Answered on a reply, $Forwarded on a forward (M-7).
func (s *Server) markSource(ctx context.Context, sess *session.Session, src *mailSource) error {
	if src == nil || src.Mode == mailForward && !src.Enclosed {
		return nil
	}
	m, ok := mailboxByLabel(s.catalogOf(sess), src.Mailbox)
	if !ok {
		return nil
	}
	what := "answered"
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		if src.Mode == mailForward {
			what = "forwarded"
			return c.MarkForwarded(src.Folder, imap.UID(src.UID))
		}
		return c.MarkAnswered(src.Folder, imap.UID(src.UID))
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		return fmt.Errorf("The letter it answers was not marked as %s: %s.", what, sentence(err.Error()))
	}
	return nil
}

// keepSentCopy puts the sent letter into the mailbox's Sent unless its
// server keeps one itself. Its failure is separate from the send (M-7).
func (s *Server) keepSentCopy(ctx context.Context, sess *session.Session, m sealed.Mailbox, data []byte) error {
	if m.ServerKeepsSent || m.Folders.Sent == "" || len(data) == 0 {
		return nil
	}
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		return c.Append(m.Folders.Sent, data)
	})
	if err != nil {
		return fmt.Errorf("The Sent copy was not saved: %s.", sentence(err.Error()))
	}
	return nil
}

// mailboxRefused is the mailbox server's answer as it is (M-7): the code
// and its words, not a summary of them. A letter larger than the SIZE the
// server announced is said in Carrel's words: what the letter weighs with
// everything in it, and what the server takes.
func mailboxRefused(err error) error {
	var tooLarge cmail.TooLarge
	if errors.As(err, &tooLarge) {
		return fmt.Errorf("The letter did not go: it is %s with everything in it, and this mail server accepts at most %s. Remove an attachment or the forwarded letter.",
			formatSize(tooLarge.Size), formatSize(tooLarge.Max))
	}
	var tp *textproto.Error
	if !errors.As(err, &tp) {
		return err
	}
	return errors.New("The letter did not go: the mail server answered «" + cmail.Reply(err) + "».")
}

// relayRefused is a letter that did not go as the sheet says it (s-mail-17):
// the relay's reply in its words; what the letter could not be written for,
// as it is.
func relayRefused(err error) error {
	var tp *textproto.Error
	if !errors.As(err, &tp) {
		return err
	}
	return errors.New("The letter did not go: the relay answered «" + cmail.Reply(err) + "».")
}

// linkTitle is a part that goes as a link as the letter names it before the
// link (s-mail-14): its title, and a folder what it holds.
func linkTitle(p mailPart) string {
	if p.Folder && p.Detail != "" {
		return p.Title + ", " + p.Detail
	}
	return p.Title
}

// letterText is what the person wrote and their name under «-- » (RFC 3676;
// s-mail-7): the letter's text as it goes and as Preview shows it.
func letterText(typed, name string) string {
	return strings.TrimRight(strings.ReplaceAll(typed, "\r\n", "\n"), "\n") + "\n\n-- \n" + name + "\n"
}

// withLinks puts the links the letter makes under what the person wrote
// and above the signature: a mail program greys what follows «-- » and
// drops it from a reply.
func withLinks(typed, sig string, links []string) string {
	joined := strings.Join(links, "\n")
	if i := blockAt(typed, sig); i >= 0 {
		return strings.TrimRight(typed[:i], "\n") + "\n\n" + joined + "\n\n" + typed[i:]
	}
	return strings.TrimRight(strings.ReplaceAll(typed, "\r\n", "\n"), "\n") + "\n\n" + joined
}

// signedText is the letter's text as it goes: what the person wrote with
// the links under it, then the signature — the mailbox's own, already in
// the text (M-7), or the person's name for a letter through the relay
// (s-mail-7) —, then the quotation of the letter answered, and, without an
// address to answer, the line that says a reply reaches nobody (s-mail-8).
func signedText(typed, quote string, choice mailChoice, ls letterSender, noReply string) string {
	if choice.own() {
		return joinText(typed, quote) + "\n"
	}
	body := letterText(typed, ls.Name)
	if quote != "" {
		body += "\n" + quote + "\n"
	}
	if noReply != "" {
		body += "\n" + noReply + "\n"
	}
	return body
}

// noReplyLine closes a letter without an address to answer (s-mail-8): a
// reply would reach nobody, and the letter says so after the signature.
func (s *Server) noReplyLine(r *http.Request) string {
	return "This letter was sent from Carrel at " + s.publicOrigin(r) +
		". Do not reply to it: the sender's address is not confirmed, and a reply would reach nobody."
}

// writeLetter writes a letter as it goes: the headers of the letter it
// answers (M-7), what the person wrote, the links each on a line of its
// own, the signature, the quotation, and the files.
func (s *Server) writeLetter(r *http.Request, ls letterSender, choice mailChoice, d *mailDraft, g letterGoing, now time.Time) ([]byte, error) {
	typed := d.Body
	if len(g.Links) > 0 {
		typed = withLinks(typed, d.Sig, g.Links)
	}
	noReply := ""
	if !choice.own() && ls.ReplyTo == "" {
		noReply = s.noReplyLine(r)
	}
	m := cmail.Message{
		To: g.To, Cc: g.Cc, ReplyTo: ls.ReplyTo, Sender: ls.Name, FromLogin: ls.FromLogin,
		Subject: d.Subject, Attachments: g.Files, MessageID: g.ID,
		Text: signedText(typed, d.Quote, choice, ls, noReply),
	}
	if g.WithBcc {
		m.Bcc = g.Bcc
	}
	if src := d.Source; src != nil && src.Mode == mailReply && src.MessageID != "" {
		// A reply names the letter it answers and the thread before it
		// (M-7).
		m.InReplyTo = src.MessageID
		m.References = append(append([]string(nil), src.References...), src.MessageID)
	}
	var data []byte
	var err error
	if choice.own() {
		box := s.mailboxRelay(*choice.Box)
		box.FromName = ls.FromName
		data, err = cmail.BuildMailbox(box, m, now)
	} else {
		data, err = cmail.Build(s.relay(), m, now)
	}
	if err != nil {
		return nil, errors.New("The letter could not be written: " + strings.TrimPrefix(err.Error(), "mail: "))
	}
	return data, nil
}

// relayLetter writes a letter and hands it to the relay whole: one
// recipient refused, it goes to nobody.
func (s *Server) relayLetter(r *http.Request, ls letterSender, to []string, subject, typed string, links []string, files []cmail.Attachment) error {
	if s.cfg.PublicURL == "" {
		return errNoPublicAddress // А4-6
	}
	d := &mailDraft{Subject: subject, Body: typed}
	data, err := s.writeLetter(r, ls, mailChoice{Sender: ls, Relay: s.relay()}, d, letterGoing{To: to, Links: links, Files: files}, time.Now())
	if err != nil {
		return err
	}
	sendCtx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if _, err := cmail.Send(sendCtx, s.relay(), to, data); err != nil {
		return errors.New("The relay did not take the letter: " + err.Error())
	}
	s.markSent()
	return nil
}

// partLink publishes an attached thing for thirty days (S-25.1).
func (s *Server) partLink(sess *session.Session, p mailPart) (string, error) {
	blob := s.catalogOf(sess)
	conn, ok := blob.Connection(p.Account)
	if !ok || conn.Feed {
		return "", errors.New("not the person's connection")
	}
	expires := time.Now().Add(publish.DefaultTTL)
	expiry := &expires
	// Days of a calendar over the letter's ceiling go as a link to these
	// days, as a published range is (С19; the owner's decision of
	// 21.10.2026): never the whole calendar.
	target := user.PublishTarget{AccountID: p.Account, Kind: string(p.Kind), Col: p.Col, Title: p.Title, From: p.From, To: p.To}
	if p.Kind == view.KindFile {
		target.Path, target.Folder = p.Path, p.Folder
	} else {
		target.UID = p.UID // empty for a book or a calendar: the whole of it
	}
	if p.Terms != nil {
		// The terms applied over the letter (note 70 of Typecase).
		expiry = s.expiryOf(p.Terms, "30")
		publishChoices(p.Terms, p.Kind, p.UID, &target)
	} else {
		// Left as they are, the link gives what the publish sheet gives
		// untouched (Пб38).
		sheetDefaults(p.Kind, &target)
	}
	key, _ := sess.DataKey()
	token, err := s.users.Publish(sess.AccountID(), key, conn, target, expiry)
	if err != nil {
		return "", err
	}
	return token, nil
}

// partLives is how long the link of a letter's part lives: what was applied
// over the letter, else the letter's thirty days.
func partLives(p mailPart) string {
	if v := p.Terms.Get("lives"); v != "" {
		return v
	}
	return "30"
}

// partPublishQuery is the publish sheet of a part the letter sends as a
// link, over the letter: mail names the part (note 70 of Typecase).
func partPublishQuery(p mailPart, i int) url.Values {
	var q url.Values
	if p.Kind == view.KindFile {
		q = url.Values{"k": {filesSpec.segment}, "a": {p.Account}, "c": {p.Col}, "f": {p.Path}}
		if p.Folder {
			q.Set("dir", "1")
		}
	} else {
		q = publishQuery(segmentOf(p.Kind), p.Account, p.Col, p.UID)
	}
	q.Set("mail", strconv.Itoa(i))
	return q
}

// linkFolder is how the line under the list names a folder (s-mail-1).
const linkFolder = "the folder"

// linkReason is a part that goes as a link as the line under the list names
// it, why in brackets (s-mail-1): «the PDF (over 2 MB)», a folder — it
// always goes so —, one the letter has no room left for.
func (s *Server) linkReason(p mailPart) string {
	if p.Folder {
		return linkFolder
	}
	what := "«" + p.Title + "»"
	if p.Size > s.mailPolicy().Attach {
		if i := strings.LastIndex(p.Name, "."); i >= 0 && i < len(p.Name)-1 {
			what = "the " + strings.ToUpper(p.Name[i+1:])
		}
		return what + " (over " + string(formatSize(s.mailPolicy().Attach)) + ")"
	}
	return what + " (the letter would be over " + string(formatSize(s.mailPolicy().Letter)) + ")"
}

// linksLineOwn is the line under the list of a mailbox letter when
// something goes as a link (s-mailbox-18): the ceiling is the mail
// server's, so the line names the mailbox and what it takes, then what
// does not fit and how long its link lives. Nil without links.
func linksLineOwn(name string, max int64, parts []mailPart) view.Runs {
	var said []string
	lives, same := "", true
	links := 0
	for _, p := range parts {
		if !p.AsLink {
			continue
		}
		links++
		switch {
		case p.Folder:
			said = append(said, linkFolder)
		case p.Size > max:
			said = append(said, partNoun(p)+" alone is "+string(formatSize(p.Size)))
		default:
			said = append(said, "«"+p.Title+"» would take the letter over "+string(formatSize(max)))
		}
		if l := partLives(p); lives == "" {
			lives = l
		} else if lives != l {
			same = false
		}
	}
	if links == 0 {
		return nil
	}
	what, it := "It goes as a link", "it"
	if links > 1 {
		what, it = "They go as links", "one"
	}
	if same && lives != "" {
		what += " for " + livesWords(lives)
	}
	return join(name+" takes letters up to ", strongRun(string(formatSize(max))), ", and "+strings.Join(said, ", and ")+". "+what+"; revoke "+it+" in ",
		strongRun("Published links"), ".")
}

// partNoun is what the line under the list calls a part that goes as a
// link: the video, the picture, the PDF — or its title in quotes.
func partNoun(p mailPart) string {
	switch strings.ToLower(strings.SplitN(p.Media, "/", 2)[0]) {
	case "video":
		return "the video"
	case "image":
		return "the picture"
	case "audio":
		return "the audio"
	}
	if i := strings.LastIndex(p.Name, "."); i >= 0 && i < len(p.Name)-1 {
		return "the " + strings.ToUpper(p.Name[i+1:])
	}
	return "«" + p.Title + "»"
}

// linksLine is the line under the list when something goes as a link
// (s-mail-1): what and why, and that revoking one in «Published links», in
// bold, closes it for this letter too. Nil without links.
func linksLine(why []string) view.Runs {
	if len(why) == 0 {
		return nil
	}
	var reasons []string
	folders := 0
	for _, w := range why {
		if w == linkFolder {
			folders++
		}
		if !slices.Contains(reasons, w) {
			reasons = append(reasons, w)
		}
	}
	if folders > 1 {
		reasons[slices.Index(reasons, linkFolder)] = fmt.Sprintf("the %d folders", folders)
	}
	said := reasons[0]
	if n := len(reasons); n > 1 {
		said = strings.Join(reasons[:n-1], ", ") + " and " + reasons[n-1]
	}
	if rest, ok := strings.CutPrefix(said, "the "); ok {
		said = "The " + rest
	}
	if len(why) == 1 {
		return join(said+" goes as a link; revoking it in ", strongRun("Published links"), " closes it for this letter too.")
	}
	return join(said+" go as links; revoking one in ", strongRun("Published links"), " closes it for this letter too.")
}
