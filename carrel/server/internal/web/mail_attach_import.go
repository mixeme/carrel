package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/internal/provider/cal"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// A letter's attachments and the desk (carrel-mailbox.md M-8; s-mailbox-6,
// -9): an .ics goes into a calendar and a .vcf into an address book, both
// by the import of S-19 with all its checks — the source is the attachment,
// not a file from the disk —, and Carrel sends no answer to the organiser
// (C-1: not iTIP), which the sheet says before the press.

// attachmentKindOf is what an attachment is to the desk: a calendar file, a
// card, or a file of any other kind.
func attachmentKindOf(p mailbox.Part) string {
	ext := strings.ToLower(path.Ext(p.Name))
	media := strings.ToLower(p.Media)
	switch {
	case ext == ".ics" || ext == ".ical" || media == "text/calendar":
		return "calendar"
	case ext == ".vcf" || media == "text/vcard" || media == "text/x-vcard":
		return "contacts"
	}
	return ""
}

// attachmentActions are the ties of an attachment to the desk (M-8): what
// the row of the letter offers besides the download. An import is offered
// only where a collection of its kind can take it.
func (s *Server) attachmentActions(sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, p mailbox.Part) []view.Action {
	var out []view.Action
	base := s.letterHref(m, name, uid) + "/attachments/" + p.Key()
	if kind := attachmentKindOf(p); kind != "" {
		spec := recordKinds[kind]
		if s.importHost(sess, spec) != nil {
			label, icon, what := "Add to calendar", "i-cal", "calendar"
			if kind == "contacts" {
				label, icon, what = "Add to address book", "i-con", "book"
			}
			out = append(out, view.Action{ID: "mail.attach." + what, Label: text(label), Icon: icon,
				Href: s.route(base + "/" + what), Method: "GET", Target: "sheet", Enabled: true})
		}
	}
	// Any attachment goes into the files, when there is a storage to take it.
	blob := s.catalogOf(nil, sess)
	for _, conn := range blob.Connections {
		for _, col := range blob.CollectionsOf(conn.ID) {
			if !col.Gone && !col.ReadOnly && col.Has(view.KindFile) {
				out = append(out, view.Action{ID: "mail.attach.files", Label: "Save to files", Icon: "i-file",
					Href: s.route(base + "/files"), Method: "GET", Target: "sheet", Enabled: true})
				return out
			}
		}
	}
	return out
}

// errAttachmentTooLarge is an attachment the import does not read: a letter
// cannot hold more than the letter ceiling, and the import holds the part in
// memory (review 15.12.2026, finding 37).
type errAttachmentTooLarge struct{ limit int64 }

func (e errAttachmentTooLarge) Error() string {
	return fmt.Sprintf("The attachment is larger than a letter can be (%s).", formatSize(e.limit))
}

// letterPart reads one attachment of a letter whole, for the import to take
// apart. Nothing is marked and nothing is kept: the bytes are read again
// when the import is written. The size is checked before reading and the
// stream is capped: a part larger than the letter ceiling is not held in
// memory (S-29.4; review 15.12.2026, finding 37).
func (s *Server) letterPart(r *http.Request, sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, key string) (mailbox.Part, []byte, error) {
	var part mailbox.Part
	var body bytes.Buffer
	limit := s.mailPolicy().Letter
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
			}
		}
		if part.Key() == "" {
			return mailbox.ErrNoPart
		}
		if part.Size > limit {
			return errAttachmentTooLarge{limit}
		}
		_, err = c.Stream(name, uid, part, &limitWriter{w: &body, left: limit, limit: limit})
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	return part, body.Bytes(), err
}

// limitWriter writes until limit bytes have gone, then refuses: a size the
// server announced can lie, and the part is not read past the ceiling.
type limitWriter struct {
	w     io.Writer
	left  int64
	limit int64
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > l.left {
		n, err := l.w.Write(p[:l.left])
		l.left -= int64(n)
		if err != nil {
			return n, err
		}
		return n, errAttachmentTooLarge{l.limit}
	}
	n, err := l.w.Write(p)
	l.left -= int64(n)
	return n, err
}

// importInto is the tree of collections an attachment may go into
// (s-mailbox-9): every collection of the kind, the read-only ones shown and
// closed, the one the address names — or the first that can be written —
// on. The value of a row is «connection/collection».
func (s *Server) importInto(sess *session.Session, spec kindSpec, chosen string) (view.TargetPicker, *collectionCtx) {
	picker := view.TargetPicker{Field: "into"}
	blob := s.catalogOf(nil, sess)
	var first *collectionCtx
	for _, conn := range blob.Connections {
		for _, col := range blob.CollectionsOf(conn.ID) {
			if col.Gone || !col.Holds(spec.kind) {
				continue
			}
			value := conn.ID + "/" + url.PathEscape(col.Path)
			opt := view.TargetOption{ID: value, Value: value, Label: text(collectionLabel(col)),
				Stamp: view.Stamp(connLabel(conn)), Colour: catalogColour(col)}
			if col.ReadOnly {
				opt.ReadOnly, opt.Reason = true, "Read-only"
			}
			picker.Options = append(picker.Options, opt)
			if col.ReadOnly {
				continue
			}
			dest, ok := s.collectionOf(nil, sess, spec, conn.ID, col.Path)
			if !ok {
				continue
			}
			if first == nil {
				first = dest
			}
			if value == chosen {
				picker.Chosen, first = value, dest
			}
		}
	}
	if picker.Chosen == "" && first != nil {
		picker.Chosen = first.conn.ID + "/" + url.PathEscape(first.col.Path)
	}
	return picker, first
}

// importFields is what the attachment carries, as the sheet shows it
// (s-mailbox-9): the first record's own words — an event's summary, when,
// place and organiser; a card's name and address.
func importFields(c *collectionCtx, spec kindSpec, d *importDraft) (fields []view.Field, organiser string) {
	if len(d.Records) == 0 {
		return nil, ""
	}
	obj, err := c.parse("", "", d.Records[0].Doc)
	if err != nil {
		return nil, ""
	}
	title, _ := importTitle(spec.kind, obj)
	if spec.kind == view.KindContact {
		fields = append(fields, view.Field{Label: text("Name"), Value: text(title)})
		if addr := c.detailOf(view.KindContact, obj); addr != "" {
			fields = append(fields, view.Field{Label: text("Address"), Value: text(addr), Mono: true})
		}
		if org := strings.TrimSpace(firstValue(obj, "ORG")); org != "" {
			fields = append(fields, view.Field{Label: text("Organisation"), Value: text(org)})
		}
		return fields, ""
	}
	fields = append(fields, view.Field{Label: text("Event"), Value: text(title)})
	if t, err := cal.TimingOf(obj, c.tf.tz); err == nil && !t.Start.IsZero() {
		// The day and the hour as numbers, as the frame writes them; the
		// end by the hour alone when it is the same day.
		when := string(c.tf.numStamp(t.Start))
		if !t.End.IsZero() && !t.AllDay {
			if c.tf.numDate(t.End) == c.tf.numDate(t.Start) {
				when += " — " + c.tf.clock(t.End)
			} else {
				when += " — " + string(c.tf.numStamp(t.End))
			}
		}
		fields = append(fields, view.Field{Label: text("When"), Value: text(when), Mono: true})
	}
	if where := icalText(firstValue(obj, "LOCATION")); where != "" {
		fields = append(fields, view.Field{Label: text("Where"), Value: text(where)})
	}
	if name, addr := organiserOf(obj); name != "" || addr != "" {
		fields = append(fields, view.Field{Label: text("Organiser"), Value: text(name), Aside: text(addr)})
		return fields, name
	}
	return fields, ""
}

// icalText is a property's value as the person wrote it: the escapes of
// RFC 5545 §3.3.11 taken off.
func icalText(s string) string {
	r := strings.NewReplacer(`\n`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)
	return strings.TrimSpace(r.Replace(s))
}

// organiserOf is the ORGANIZER of an event as a name and an address: the
// CN parameter and the mailto, or the address alone.
func organiserOf(obj *model.Object) (name, addr string) {
	for _, v := range obj.Props()["ORGANIZER"] {
		addr = strings.TrimPrefix(strings.TrimSpace(v.Text), "mailto:")
		name = strings.Trim(strings.TrimSpace(v.Params["CN"]), `"`)
		if name == "" {
			name = addr
		}
		return name, addr
	}
	return "", ""
}

// mailImportSheet is the sheet «Add to calendar» / «Add to address book» of
// an attachment (s-mailbox-9): what the file carries, the collections it
// may go into, and what the person would not think of — that no answer goes
// to the organiser.
func (s *Server) mailImportSheet(w http.ResponseWriter, r *http.Request, kind view.Kind) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	spec, ok := recordKinds[segmentOf(kind)]
	if !ok {
		s.notFound(w, r)
		return
	}
	host := s.importHost(sess, spec)
	if host == nil {
		s.notFound(w, r)
		return
	}
	letter := s.letterHref(m, name, uid)
	back := func(why string) {
		warnOnNextPage(sess, why)
		s.redirect(w, r, letter)
	}
	part, body, err := s.letterPart(r, sess, m, name, uid, r.PathValue("part"))
	if err != nil {
		if err == mailbox.ErrNoPart || err == mailbox.ErrNoLetter {
			s.notFound(w, r)
			return
		}
		var tooLarge errAttachmentTooLarge
		if errors.As(err, &tooLarge) {
			back(tooLarge.Error() + " It was not read.")
			return
		}
		short, _ := s.mailFailure(m, err)
		back(sentence(string(short)) + ": the attachment was not read.")
		return
	}
	d, err := s.readImport(host, attachmentName(part), body)
	if err != nil {
		back("«" + attachmentName(part) + "» was not read: " + sentence(strings.TrimPrefix(err.Error(), "mail: ")))
		return
	}
	title, icon := "Add to calendar", "i-cal"
	if kind == view.KindContact {
		title, icon = "Add to address book", "i-con"
	}
	fields, organiser := importFields(host, spec, d)
	picker, dest := s.importInto(sess, spec, r.URL.Query().Get("into"))
	sheet := view.MailImportSheet{
		Title: text(title), Icon: icon, Fields: fields, Into: picker, Back: s.route(letter),
		Aside: text("from the letter · " + strings.TrimPrefix(strings.ToLower(path.Ext(attachmentName(part))), ".") + " · " + plural(len(d.Records), spec.noun)),
	}
	if organiser != "" {
		// Carrel is not iTIP: the organiser hears nothing, and the person
		// must not think «added» means «accepted» (s-mailbox-9).
		sheet.Note = view.Runs{{Text: text(organiser + " gets no answer from Carrel; if a reply is expected, send it as a letter.")}}
	}
	// S-16: a card already in the book, found among what this session has
	// read — the comparison asks no server (S-16, «обнаружение на лету»).
	if spec.kind == view.KindContact {
		sheet.Look = s.mailImportLook(sess, dest, d)
	}
	here := letter + "/attachments/" + part.Key() + "/" + map[view.Kind]string{view.KindEvent: "calendar", view.KindContact: "book"}[kind]
	sheet.Form = s.plainForm(here, "POST", csrfField(sess))
	add := view.Action{ID: "mail.import.add", Label: text("Add to " + collectionLabel(dest.col)), Method: "POST", Primary: true,
		Enabled: dest != nil, Submits: true, Href: s.postQuery(here, nil)}
	if dest == nil {
		add.Label, add.Reason = "Add", "There is no collection to add it to."
	}
	sheet.Form.Actions = []view.Action{add,
		{ID: "mail.import.cancel", Label: "Cancel", Method: "GET", Enabled: true, Href: s.route(letter)}}
	sheet.Under = s.underOf(r, letter, letter)
	s.writeMailSheet(w, r, sheet)
}

// mailImport writes the attachment into the collection chosen: the import
// of S-19 with all its checks — a record the collection already holds is
// skipped and named in the report —, and its report is what answers.
func (s *Server) mailImport(w http.ResponseWriter, r *http.Request, kind view.Kind) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	spec, ok := recordKinds[segmentOf(kind)]
	if !ok {
		s.notFound(w, r)
		return
	}
	host := s.importHost(sess, spec)
	if host == nil {
		s.notFound(w, r)
		return
	}
	to, into, _ := strings.Cut(r.FormValue("into"), "/")
	if into, err := url.PathUnescape(into); err == nil {
		dest := s.importTarget(host, to, into)
		if dest == nil {
			s.mailImportSheet(w, r, kind)
			return
		}
		part, body, err := s.letterPart(r, sess, m, name, uid, r.PathValue("part"))
		if err != nil {
			var tooLarge errAttachmentTooLarge
			if errors.As(err, &tooLarge) {
				warnOnNextPage(sess, tooLarge.Error()+" It was not read.")
				s.redirect(w, r, s.letterHref(m, name, uid))
				return
			}
			s.notFound(w, r)
			return
		}
		d, err := s.readImport(host, attachmentName(part), body)
		if err != nil {
			s.mailImportSheet(w, r, kind)
			return
		}
		// The tick «Link the new contact to it» of the sheet (S-16): the card
		// already in the book is kept in the draft, and the import links the
		// two once it knows the identity the book gave the new one. Only a
		// card's sheet carries the tick.
		if spec.kind == view.KindContact {
			d.Link = strings.TrimSpace(r.FormValue("link"))
		}
		saveImportDraft(host, d)
		s.runImport(w, r, host, dest)
		return
	}
	s.mailImportSheet(w, r, kind)
}

func (s *Server) getMailAttachmentCalendar(w http.ResponseWriter, r *http.Request) {
	s.mailImportSheet(w, r, view.KindEvent)
}

func (s *Server) postMailAttachmentCalendar(w http.ResponseWriter, r *http.Request) {
	s.mailImport(w, r, view.KindEvent)
}

func (s *Server) getMailAttachmentBook(w http.ResponseWriter, r *http.Request) {
	s.mailImportSheet(w, r, view.KindContact)
}

func (s *Server) postMailAttachmentBook(w http.ResponseWriter, r *http.Request) {
	s.mailImport(w, r, view.KindContact)
}
