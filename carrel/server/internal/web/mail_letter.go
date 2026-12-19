package web

import (
	"context"
	"errors"
	"net/http"
	netmail "net/mail"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// One letter (carrel-mailbox.md M-5; s-mailbox-6…8, -11, -12): its page,
// its text as blocks of a note, its attachments streamed, the letter whole
// as .eml, the HTML original in a sandbox. Reading the page sets \Seen by
// one command of its own: the list, the search and the fan read letters
// with BODY.PEEK and mark nothing (M-5, M-11).

// The words of the letter's page that no frame draws yet (to-typecase).
const (
	mailLetterNoTopic  = "(no topic)"
	mailLetterCut      = "The text is cut at %s: the rest of the letter is still on the server."
	mailBadCharset     = "Carrel does not know the charset "
	mailBadCharsetRest = ": some characters may be wrong."
	mailTextPart       = "The letter's text part"
	mailAlsoHTML       = "· it also has HTML"
	mailOnlyHTML       = "Shown as text: the letter came only as HTML, without its styles and pictures."
	mailNoAddress      = "This letter has no sender."
)

// mailLetterOf is the letter an address names: the mailbox, its folder and
// the UID.
func (s *Server) mailLetterOf(r *http.Request, sess *session.Session) (sealed.Mailbox, string, imap.UID, bool) {
	blob := s.catalogOf(r.Context(), sess)
	m, ok := mailboxByLabel(blob, r.PathValue("mailbox"))
	if !ok {
		return sealed.Mailbox{}, "", 0, false
	}
	n, err := strconv.ParseUint(r.PathValue("uid"), 10, 32)
	if err != nil || n == 0 {
		return sealed.Mailbox{}, "", 0, false
	}
	return m, folderOf(r.PathValue("folder")), imap.UID(n), true
}

// letterHref is the page of a letter.
func (s *Server) letterHref(m sealed.Mailbox, folder string, uid imap.UID) string {
	return s.folderHref(m, folder) + "/" + strconv.FormatUint(uint64(uid), 10)
}

// letterNeighbourSpan is how many letters of the folder the head's Drop
// carries on each side of the open one (s-mailbox-6): the whole folder for a
// usual one, a window only for a very large one, as the notes' rail is
// windowed (neighbourSpan).
const letterNeighbourSpan = 250

// letterNeighbours is the head's Drop of the letters beside the open one
// (s-mailbox-6): the folder's letters in its order, the open one On, the
// place «N of M». Its icon is the envelope. nil — nothing to show: the
// folder was not listed, the letter is not among its letters, or it is the
// only one.
func (s *Server) letterNeighbours(m sealed.Mailbox, folder string, uid imap.UID, letters []mailbox.Searched, at, total int) *view.Neighbours {
	if len(letters) < 2 || total < 2 || at <= 0 {
		return nil
	}
	n := &view.Neighbours{At: at, Of: total}
	for _, l := range letters {
		topic := l.Topic
		if topic == "" {
			topic = mailLetterNoTopic
		}
		n.Items = append(n.Items, view.Action{ID: "mail.neighbour", Label: text(topic), Icon: "i-mail",
			Href: s.letterHref(m, folder, l.UID), Method: "GET", Enabled: true, On: l.UID == uid})
	}
	return n
}

// getMailLetter answers the page of one letter (s-mailbox-6): the rail, the
// letter read (BODY.PEEK) and then marked read by its own command, its
// headers, its text as blocks, its attachments listed, the sender, and the
// neighbours to go on to.
func (s *Server) getMailLetter(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	if m.Folders.Drafts != "" && sameFolder(name, m.Folders.Drafts) {
		// A letter of the Drafts folder is the letter being written: it
		// opens in the sheet, over the folder (M-7).
		q := url.Values{"draft": {"1"}, "mailbox": {m.Name()}, "folder": {name},
			"uid": {strconv.FormatUint(uint64(uid), 10)}, "back": {s.folderHref(m, name)}}
		s.redirect(w, r, "/app/mail/compose?"+q.Encode())
		return
	}
	var one mailbox.One
	var younger, older imap.UID
	var around []mailbox.Searched
	var at, total int
	var readErr error
	open := &mailOpen{box: m, name: name}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	markSeen := r.URL.Query().Get("unread") == ""
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		if one, err = c.Read(name, uid, s.cfg.MailboxMaxTextBytes); err != nil {
			readErr = err
			return err
		}
		younger, older, _ = c.Neighbours(name, uid)
		// The head's Drop of neighbours (s-mailbox-6): a failure here leaves
		// the letter readable, the line without the counter.
		around, at, total, _ = c.Around(name, uid, letterNeighbourSpan)
		if markSeen && !one.Seen {
			// The opening marks it read: one command, after the text was
			// read without touching it (M-5).
			if err := c.MarkSeen(name, uid); err != nil {
				return err
			}
			one.Seen = true
			// The counts of the rail change with it: read them now.
			folders, ferr := c.Folders()
			c.Note(folders, ferr)
		}
		return nil
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if errors.Is(err, mailbox.ErrNoLetter) || errors.Is(readErr, mailbox.ErrNoLetter) {
		s.notFound(w, r)
		return
	}
	boxes := s.mailRail(ctx, sess, blob, open, "", r.URL.Query().Get("refresh") != "")
	page := view.MailLetterPage{Shell: s.mailShell(sess, blob, titleOr(one.Topic, mailLetterNoTopic), boxes, &m)}
	if err != nil {
		short, why := s.mailFailure(m, readErr)
		page.Notices = append(page.Notices, view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		page.Subtitle = view.Runs{{Text: text(m.Name() + " · ")}, {Text: text(folderLabel(m, name))}}
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	s.letterPage(&page, sess, m, name, uid, one, younger, older)
	page.Neighbours = s.letterNeighbours(m, name, uid, around, at, total)
	s.writePage(w, r, http.StatusOK, page)
}

// letterPage fills the page of a letter read: its head, its headers, its
// text, its attachments, the sender and the source.
func (s *Server) letterPage(page *view.MailLetterPage, sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, one mailbox.One, younger, older imap.UID) {
	tf := s.timeFor(sess)
	page.Subtitle = view.Runs{{Text: text(m.Name() + " · " + folderLabel(m, name) + " · ")}, {Text: view.Text(tf.numStamp(one.Date)), Mark: view.RunMono}}
	back := s.folderHref(m, name)
	here := s.letterHref(m, name, uid)
	page.Back = &view.Action{ID: "mail.back", Label: text(folderLabel(m, name)), Icon: "i-back", Href: s.route(back), Method: "GET", Enabled: true}
	if younger != 0 {
		page.Prev = &view.Action{ID: "mail.prev", Label: "Newer letter", Icon: "i-up", Href: s.route(s.letterHref(m, name, younger)), Method: "GET", Enabled: true}
	}
	if older != 0 {
		page.Next = &view.Action{ID: "mail.next", Label: "Older letter", Icon: "i-down", Href: s.route(s.letterHref(m, name, older)), Method: "GET", Enabled: true}
	}
	senders := headerAddresses(one.From)
	if one.Reply != "" {
		senders = headerAddresses(one.Reply)
	}
	page.Reply = s.letterCompose(sess, m, name, uid, "mail.reply", "Reply", "i-reply", mailReply, replySubject(one.Topic, "Re: "), senders, nil, here, true)
	allTo, allCc := replyAll(m, one, senders)
	page.ReplyAll = s.letterCompose(sess, m, name, uid, "mail.replyall", "Reply all", "i-replyall", mailReply, replySubject(one.Topic, "Re: "), allTo, allCc, here, false)
	page.Forward = s.letterCompose(sess, m, name, uid, "mail.forward", "Forward", "i-forward", mailForward, replySubject(one.Topic, "Fwd: "), nil, nil, here, false)
	page.Archive = s.letterMove(sess, m, name, uid, "archive", m.Folders.Archive)
	page.Trash = s.letterMove(sess, m, name, uid, "trash", m.Folders.Trash)
	if foreverFolder(m, name) || m.Folders.Trash == "" {
		// In Trash and Spam, and where there is no Trash, the letter's
		// «Trash» is the deletion: its sheet says what it costs
		// (s-mailbox-30, -31).
		label, hint := "Delete forever", "Delete forever"
		if !foreverFolder(m, name) {
			label, hint = "Delete", "Delete"
		}
		page.Trash = &view.Action{ID: "mail.trash", Label: text(label), Icon: "i-trash", Hint: text(hint),
			Href: s.postQuery(s.folderHref(m, name), url.Values{"op": {"delete"}}), Method: "POST", Enabled: true,
			CSRF: string(csrfField(sess).Value), Name: "letter", Value: strconv.FormatUint(uint64(uid), 10)}
	}
	page.Download = &view.Action{ID: "mail.download", Label: "Download .eml", Icon: "i-download", Href: s.route(here + "/eml"), Method: "GET", Enabled: true}
	page.Top.Refresh.Action = view.Action{ID: "mail.refresh", Label: "Refresh", Icon: "i-refresh",
		Href: s.route(here + "?refresh=1"), Method: "GET", Enabled: true}
	page.Fields = letterFields(one, tf)
	page.Doc = view.MailLetterDoc{Title: text(one.Topic), Rendered: one.Blocks, Muted: one.Muted}
	if one.BadCharset != "" {
		page.BadCharset = view.Runs{{Text: text(mailBadCharset)}, {Text: text(one.BadCharset), Mark: view.RunMono}, {Text: text(mailBadCharsetRest)}}
	}
	page.HTMLOnly = one.HTML
	page.Cut = one.Cut
	if one.Cut {
		page.Rest = view.Runs{{Text: view.Text(strings.Replace(mailLetterCut, "%s", string(formatSize(s.cfg.MailboxMaxTextBytes)), 1))}}
	}
	if len(one.Parts) > 0 {
		page.Attachments = s.letterAttachments(sess, m, name, uid, one.Parts)
	}
	page.Sender = s.letterSender(sess, one)
	// «Shown as»: what stands before the person, and the way to the original
	// (s-mailbox-6, -11; M-5).
	original := &view.Action{ID: "mail.original", Label: "Show original", Icon: "i-eye", Href: s.route(s.letterHref(m, name, uid) + "/original"), Method: "GET", Enabled: true}
	switch {
	case one.HTML:
		page.ShownAs = view.Runs{{Text: mailOnlyHTML}}
		page.Original = original
	case one.HasHTML:
		page.ShownAs = view.Runs{{Text: mailTextPart}, {Text: " " + mailAlsoHTML}}
		page.Original = original
	default:
		page.ShownAs = view.Runs{{Text: mailTextPart}}
	}
	read := ""
	if one.Seen {
		read = "just now"
	}
	page.Source = view.MailLetterSource{UID: text(strconv.FormatUint(uint64(uid), 10)), Folder: view.Text(folderLabel(m, name)), Size: view.Text(formatSize(one.Size)), Read: view.Text(read)}
}

// letterCompose opens the existing compose sheet as a reply or a forward:
// the recipients, the topic and the source mailbox are filled, Cancel
// returns to the letter, and the address names the letter itself — its
// text is quoted, its ids go into the reply's headers, its flags are set
// when the letter goes (M-7).
func (s *Server) letterCompose(sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, id, label, icon, mode, subject string, to, cc []string, back string, primary bool) *view.Action {
	q := url.Values{"reply": {mode}, "subject": {subject}, "back": {back}, "from": {m.ID},
		"mailbox": {m.Name()}, "folder": {name}, "uid": {strconv.FormatUint(uint64(uid), 10)}}
	joined := func(list []string) string {
		var addresses []string
		for _, a := range list {
			if a != "" {
				addresses = append(addresses, a)
			}
		}
		return strings.Join(addresses, ",")
	}
	if v := joined(to); v != "" {
		q.Set("to", v)
	}
	if v := joined(cc); v != "" {
		q.Set("cc", v)
	}
	a := &view.Action{ID: id, Label: text(label), Icon: icon, Href: s.route("/app/mail/compose?" + q.Encode()),
		Method: "GET", Target: "sheet", Primary: primary, Enabled: s.canSendLetters(sess)}
	if !a.Enabled {
		a.Reason = "Sending letters is off on this instance."
	}
	return a
}

// replySubject adds Re or Fwd once, not once per reply in a thread.
func replySubject(topic, prefix string) string {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		topic = mailLetterNoTopic
	}
	if strings.HasPrefix(strings.ToLower(topic), strings.ToLower(prefix)) {
		return topic
	}
	return prefix + topic
}

// replyAll is who a reply to all goes to: the sender in To, every other
// address of the letter — its To and its Cc — in Cc, the mailbox's own
// address left out, each once (M-7).
func replyAll(m sealed.Mailbox, one mailbox.One, senders []string) (to, cc []string) {
	seen := map[string]bool{strings.ToLower(m.Address): true}
	add := func(list []string, a string) []string {
		key := strings.ToLower(a)
		if a == "" || seen[key] {
			return list
		}
		seen[key] = true
		return append(list, a)
	}
	for _, a := range senders {
		to = add(to, a)
	}
	for _, header := range []string{one.To, one.CC} {
		for _, a := range headerAddresses(header) {
			cc = add(cc, a)
		}
	}
	return to, cc
}

// letterMove is Archive or Trash of the open letter through the folder's
// existing move operation. Nil — that role is absent or already open.
func (s *Server) letterMove(sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, op, destination string) *view.Action {
	if destination == "" || sameFolder(name, destination) {
		return nil
	}
	label, icon, hint := "Archive", "i-archive", ""
	if op == "trash" {
		label, icon, hint = "Trash", "i-trash", "Move to Trash"
	}
	id := "mail." + op
	return &view.Action{ID: id, Label: text(label), Icon: icon, Hint: text(hint),
		Href: s.postQuery(s.folderHref(m, name), url.Values{"op": {op}}), Method: "POST", Enabled: true,
		CSRF: string(csrfField(sess).Value), Name: "letter", Value: strconv.FormatUint(uint64(uid), 10)}
}

// letterFields are the letter's headers as the page draws them (s-mailbox-6):
// From, To, Cc — each a person or a list — and the arrival's day.
func letterFields(one mailbox.One, tf timeFmt) []view.MailLetterField {
	out := []view.MailLetterField{letterField("From", one.From)}
	if one.To != "" {
		out = append(out, letterField("To", one.To))
	}
	if one.CC != "" {
		out = append(out, letterField("Cc", one.CC))
	}
	out = append(out, view.MailLetterField{Label: "Date", Address: view.Text(tf.numStamp(one.Date))})
	return out
}

// letterField keeps every name and address of a header. Its mailto carries
// the addresses as a comma-separated list, without the display's spaces.
func letterField(label, header string) view.MailLetterField {
	addresses := headerAddresses(header)
	return view.MailLetterField{Label: view.Text(label), Name: text(headerName(header)),
		Address: text(strings.Join(addresses, ", ")), Href: mailto(strings.Join(addresses, ","))}
}

// headerName is every display name a header carries, without the addresses:
// the fields show the two beside each other, not the address twice.
func headerName(header string) string {
	if parsed, err := netmail.ParseAddressList(header); err == nil {
		var names []string
		for _, a := range parsed {
			if a.Name != "" {
				names = append(names, a.Name)
			}
		}
		return strings.Join(names, ", ")
	}
	if i := strings.LastIndexByte(header, '<'); i >= 0 {
		return strings.TrimSpace(header[:i])
	}
	if addrOf(header) != "" {
		return ""
	}
	return header
}

// headerAddresses is every address of a header. If one malformed member makes
// the whole list unparseable, its well-formed neighbours still survive.
func headerAddresses(header string) []string {
	if parsed, err := netmail.ParseAddressList(header); err == nil {
		out := make([]string, 0, len(parsed))
		for _, a := range parsed {
			out = append(out, a.Address)
		}
		return out
	}
	var out []string
	for _, part := range strings.Split(header, ",") {
		if a, err := netmail.ParseAddress(strings.TrimSpace(part)); err == nil {
			out = append(out, a.Address)
		}
	}
	if len(out) == 0 {
		if addr := addrOf(header); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}

// addrOf is the address inside a header value written «Имя <адрес>»; a value
// without the brackets is its own address.
func addrOf(header string) string {
	if i := strings.LastIndexByte(header, '<'); i >= 0 {
		if j := strings.IndexByte(header[i:], '>'); j > 0 {
			return header[i+1 : i+j]
		}
	}
	if strings.Contains(header, "@") {
		return strings.TrimSpace(header)
	}
	return ""
}

// mailto is a header's address as a link that writes to it; "" — none.
func mailto(addr string) string {
	if addr == "" || !strings.Contains(addr, "@") {
		return ""
	}
	return "mailto:" + addr
}

// letterAttachments lists the letter's attachments (s-mailbox-6): each its
// name, its type and size, the icon of its kind, and the way to take it —
// streamed.
func (s *Server) letterAttachments(sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, parts []mailbox.Part) *view.MailLetterFiles {
	out := &view.MailLetterFiles{Count: len(parts)}
	base := s.letterHref(m, name, uid) + "/part/"
	for _, p := range parts {
		kind := attachmentKind(p)
		out.Rows = append(out.Rows, view.MailAttachmentRow{
			Name:    text(attachmentName(p)),
			Kind:    text(kind),
			Icon:    attachmentIcon(p),
			Href:    s.route(base + p.Key()),
			Inline:  p.Inline,
			Actions: s.attachmentActions(sess, m, name, uid, p),
		})
	}
	return out
}

// partName is an attachment's name as the page writes it: its file name, a
// part without one named by its media type.
func attachmentName(p mailbox.Part) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Media
}

// attachmentKind is the line under an attachment's name: its extension and
// size — «.ics · 2 KB», «2.4 MB» (s-mailbox-6).
func attachmentKind(p mailbox.Part) string {
	ext := strings.ToLower(path.Ext(p.Name))
	size := string(formatSize(p.Size))
	if ext != "" {
		return ext + " · " + size
	}
	return size
}

// attachmentIcon is the icon of an attachment by the file it is: a calendar,
// a card, or any other file (s-mailbox-6).
func attachmentIcon(p mailbox.Part) string {
	switch strings.ToLower(path.Ext(p.Name)) {
	case ".ics", ".ical":
		return "i-cal"
	case ".vcf":
		return "i-con"
	}
	if p.Inline {
		return "i-image"
	}
	return "i-doc"
}

// letterSender is who sent the letter as the right column names it
// (s-mailbox-6; M-8): the person of the ticked books the address belongs to —
// the card, the book's mark and its name, the timeline —, or, when no book
// knows the address, the name and the address as the header writes them and
// «Add to address book», which opens a new card with both.
func (s *Server) letterSender(sess *session.Session, one mailbox.One) view.MailLetterSender {
	addr := addrOf(one.From)
	name := headerName(one.From)
	if name == "" {
		name = addr
	}
	if addr == "" {
		name = mailNoAddress
	}
	out := view.MailLetterSender{Name: text(name), Email: text(addr)}
	if addr == "" {
		return out
	}
	for _, p := range s.bookPeople(sess) {
		if !strings.EqualFold(p.email, addr) {
			continue
		}
		out.Name, out.Href, out.Colour = text(p.name), p.href, p.colour
		out.What, out.Email = text("· "+p.source+" · "+p.book), ""
		out.Timeline = &view.Action{ID: "mail.sender.timeline", Label: "Timeline", Icon: "i-all", Href: p.href + "/timeline", Method: "GET", Enabled: true}
		return out
	}
	// No book knows the address: the first ticked book of contacts takes a
	// new card with the header's name and address.
	blob := s.catalogOf(nil, sess)
	for _, pick := range blob.Selected {
		conn, hasConn := blob.Connection(pick.AccountID)
		col, hasCol := blob.Collection(pick.AccountID, pick.Path)
		if pick.Kind != view.KindContact || !hasConn || !hasCol || col.Gone || col.ReadOnly {
			continue
		}
		q := url.Values{"fn": {name}, "email": {addr}}
		out.Add = &view.Action{ID: "mail.sender.add", Label: "Add to address book",
			Href: s.route(origin{conn: conn, col: col}.listPath(segmentOf(view.KindContact)) + "/new?" + q.Encode()), Method: "GET", Enabled: true}
		break
	}
	return out
}

// streamLetterPart writes one attachment of a letter to the browser (M-5,
// S-29.4): decoded on the way, always an attachment, never shown on Carrel's
// origin.
func (s *Server) getMailLetterPart(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	key := r.PathValue("part")
	var part mailbox.Part
	var readErr error
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		one, err := c.Read(name, uid, 0)
		if err != nil {
			return err
		}
		for _, p := range one.Parts {
			if p.Key() == key {
				part = p
				return nil
			}
		}
		readErr = mailbox.ErrNoPart
		return readErr
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		s.mailStreamFailure(w, r, m, readErr, err)
		return
	}
	h := w.Header()
	downloadHeaders(h, attachmentName(part), part.Media, false)
	h.Set("Cache-Control", "private, no-cache")
	// The part is written as the mailbox hands it, out of its own
	// connection: one more Use, so that the first one is free when the
	// copy begins.
	ctx2, cancel2 := context.WithTimeout(context.WithoutCancel(r.Context()), s.cfg.ProgressSourceTimeout)
	defer cancel2()
	err = s.boxes.Use(ctx2, sess.ID(), m, func(c *mailbox.Conn) error {
		_, err := c.Stream(name, uid, part, w)
		return err
	})
	if err != nil {
		// Nothing to do about a cut answer but stop: the headers are out.
		s.mailStreamFailure(w, r, m, mailbox.ErrNoPart, err)
	}
}

// getMailLetterEml writes the letter whole as .eml (M-8): the export of mail.
func (s *Server) getMailLetterEml(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	h := w.Header()
	downloadHeaders(h, letterFileName(""), "message/rfc822", false)
	h.Set("Cache-Control", "private, no-cache")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.cfg.ProgressSourceTimeout)
	defer cancel()
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		_, err := c.StreamWhole(name, uid, w)
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		s.mailStreamFailure(w, r, m, nil, err)
	}
}

// letterFileName is the name of a letter's .eml — the download, and the
// enclosure of a forward: the topic, or «letter». A long topic is cut at
// sixty characters, not bytes: a name must stay whole letters.
func letterFileName(topic string) string {
	stem := strings.TrimSpace(topic)
	if stem == "" {
		stem = "letter"
	}
	if runes := []rune(stem); len(runes) > 60 {
		stem = string(runes[:60])
	}
	return stem + ".eml"
}

// getMailLetterOriginal answers the letter's HTML original — a foreign
// document in a sandbox of its own (C-11, M-5; s-mailbox-12, -13). Without
// ?pictures=1 the pictures of the letter itself (cid:) are data: and no
// other is loaded; with it the browser fetches https: pictures itself, and
// the person has been told the sender will see them.
func (s *Server) getMailLetterOriginal(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	pictures := r.URL.Query().Get("pictures") == "1"
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", referrerPolicyNoReferrer)
	h.Set("Cache-Control", "private, no-cache")
	imgSrc := "img-src data:"
	if pictures {
		imgSrc = "img-src data: https:"
	}
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; "+imgSrc)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.cfg.ProgressSourceTimeout)
	defer cancel()
	var wrote bool
	var streamErr error
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		_, n, err := c.Original(name, uid, writerFunc(func(p []byte) (int, error) {
			if !wrote {
				wrote = true
				w.WriteHeader(http.StatusOK)
			}
			return w.Write(p)
		}))
		if err != nil {
			streamErr = err
			return err
		}
		if n == 0 && !wrote {
			return mailbox.ErrNoPart
		}
		return nil
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		if errors.Is(streamErr, mailbox.ErrNoPart) || errors.Is(streamErr, mailbox.ErrNoLetter) || !wrote {
			h.Del("Content-Security-Policy")
			s.notFound(w, r)
		}
	}
}

// writerFunc is a writer of a function.
type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// mailStreamFailure answers a stream that failed before its body began: the
// mailbox's refusal as the section answers it, the missing part as 404.
func (s *Server) mailStreamFailure(w http.ResponseWriter, r *http.Request, m sealed.Mailbox, notFound, err error) {
	if errors.Is(notFound, mailbox.ErrNoPart) || errors.Is(err, mailbox.ErrNoPart) ||
		errors.Is(notFound, mailbox.ErrNoLetter) || errors.Is(err, mailbox.ErrNoLetter) {
		s.notFound(w, r)
		return
	}
	short, _ := s.mailFailure(m, err)
	http.Error(w, string(short), http.StatusBadGateway)
}
