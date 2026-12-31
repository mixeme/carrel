package web

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// Mail in the general search (carrel-mailbox.md M-6; s-mailbox-14): every
// mailbox's Inbox, Sent and Archive are sources of the same fan as the
// collections — asked with SEARCH TEXT, with the fan's timeouts and states —
// and their letters stand in the results as a segment of their own.

// mailSegment is what the segment of letters is called in the address of
// the search: «Mail» (M-6). A letter is no kind of records, so it is not a
// view.Kind.
const mailSegment = "mail"

// mailSegmentLabel is the segment's words on the bar (s-mailbox-14, -21).
const mailSegmentLabel = "Mail"

// mailAskedIn says whether a mailbox's folder was one of the fan's sources:
// the segment of letters stands only where one was asked (M-6).
func (s *Server) mailAskedIn(snap fanout.Snapshot) bool {
	for _, st := range snap.Sources {
		if strings.HasPrefix(st.ID, "mail:") {
			return true
		}
	}
	return false
}

// mailKnown says whether this session has read the mailbox's folders: only
// then does the rail know which roles the mailbox has none of, and draws a
// switched-off row for one it lacks (s-mailbox-14: «office · Sent —»). A
// mailbox that did not answer has no such rows — its inbox alone stands, as
// s-mailbox-21 draws it.
func (s *Server) mailKnown(sess *session.Session, m sealed.Mailbox) bool {
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	return len(st.Folders) > 0
}

// mailFolderSourceID is a folder of a mailbox as a source of the fan names itself.
func mailFolderSourceID(m sealed.Mailbox, folder string) string {
	return "mail:" + m.ID + ":" + folder
}

// mailFolderOf is the folder a mailbox keeps for a role — the Sent, the
// Archive — by the role's name as roleOf reads it; "" — the mailbox has none.
func mailFolderOf(m sealed.Mailbox, role string) string {
	switch role {
	case "sent":
		return m.Folders.Sent
	case "archive":
		return m.Folders.Archive
	}
	return ""
}

// mailFolderSource is one folder of one mailbox behind a search.
type mailFolderSource struct {
	s      *Server
	sess   *session.Session
	m      sealed.Mailbox
	folder string
	// person — the timeline's way: the letters that name one of the person's
	// addresses in FROM, TO or CC inside the fan's window (M-6; s-mailbox-21),
	// instead of the letters holding the query's words.
	person *timelinePerson
	// mids — the album's way: the letters whose Message-ID is one of the
	// album's mid: links (C-5.10), angle brackets aside.
	mids []string
	// recent — the Add to album sheet's way: without a query the folder's
	// newest letters, as the folder holds them now.
	recent bool
}

func (src *mailFolderSource) ID() string { return mailFolderSourceID(src.m, src.folder) }

// Run asks the mailbox's server for the letters of the folder that hold the
// words, and answers with what it found. A mailbox that does not answer in
// time is a source that failed, as any other (M-6: a slow mailbox holds
// nobody up).
func (src *mailFolderSource) Run(ctx context.Context, q fanout.Query) ([]fanout.Item, error) {
	byAddress := src.person != nil
	byMid := len(src.mids) > 0
	if !byAddress && !byMid && !src.recent && strings.TrimSpace(q.Text) == "" {
		return nil, nil
	}
	var found []mailbox.Searched
	err := src.s.boxes.Use(ctx, src.sess.ID(), src.m, func(c *mailbox.Conn) error {
		var err error
		if byMid {
			found, err = c.SearchByMessageID(src.folder, src.mids, src.s.cfg.MailboxPage)
			return err
		}
		if byAddress {
			from, to := time.Time{}, time.Time{}
			if q.From != nil {
				from = *q.From
			}
			if q.To != nil {
				to = *q.To
			}
			found, err = c.SearchByAddress(src.folder, src.person.addresses, from, to, src.s.cfg.MailboxPage)
			return err
		}
		if src.recent && strings.TrimSpace(q.Text) == "" {
			found, err = c.Recent(src.folder, src.s.cfg.MailboxPage)
			return err
		}
		found, err = c.Search(src.folder, q.Text, src.s.cfg.MailboxPage)
		return err
	})
	src.sess.OnEnd("mailboxes", func() { src.s.boxes.End(src.sess.ID()) })
	if err != nil {
		return nil, err
	}
	out := make([]fanout.Item, 0, len(found))
	for _, f := range found {
		out = append(out, fanout.Item{Letter: &fanout.Letter{
			Mailbox: src.m.Name(), Account: src.m.ID, Folder: src.folder, UID: uint32(f.UID),
			Topic: f.Topic, From: f.From, To: f.To, CC: f.CC, Date: f.Date, Size: f.Size, Unread: f.Unread,
			MessageID: f.MessageID,
		}})
	}
	return out, nil
}

// mailFolders are the folders of a mailbox the search asks (M-6): its Inbox,
// its Sent and its Archive, the ones it has.
func mailFolders(m sealed.Mailbox) []string {
	var out []string
	for _, folder := range []string{"INBOX", m.Folders.Sent, m.Folders.Archive} {
		if folder != "" {
			out = append(out, folder)
		}
	}
	return out
}

// mailboxesOf are the mailboxes of the person: none while mailboxes are off
// on the instance, or while the session cannot open them (M-2).
func (s *Server) mailboxesOf(sess *session.Session, blob sealed.Blob) []sealed.Mailbox {
	if !s.mailboxesOn() || sess == nil {
		return nil
	}
	if _, live := sess.DataKey(); !live {
		return nil
	}
	return blob.Mailboxes
}

// mailTimelineSources are the folders the timeline asks for a person (M-6):
// the same Inbox, Sent and Archive, each searching its own server for the
// addresses of the card in FROM, TO and CC inside the window.
func (s *Server) mailTimelineSources(sess *session.Session, person timelinePerson) []fanout.Source {
	var out []fanout.Source
	for _, m := range s.mailboxesOf(sess, s.catalogOf(nil, sess)) {
		for _, folder := range mailFolders(m) {
			out = append(out, &mailFolderSource{s: s, sess: sess, m: m, folder: folder, person: &person})
		}
	}
	return out
}

// mailSearchSources are the folders the search asks by default (M-6): the
// Inbox, the Sent and the Archive of every mailbox. Nil while mailboxes are
// off, or the session cannot open them.
func (s *Server) mailSearchSources(sess *session.Session, blob sealed.Blob) []fanout.Source {
	var out []fanout.Source
	for _, m := range s.mailboxesOf(sess, blob) {
		for _, folder := range mailFolders(m) {
			out = append(out, &mailFolderSource{s: s, sess: sess, m: m, folder: folder})
		}
	}
	return out
}

// mailFolderSourceOf is the mailbox and the folder a source of the fan names, when
// it is one of a mailbox's folders.
func mailFolderSourceOf(blob sealed.Blob, id string) (sealed.Mailbox, string, bool) {
	rest, ok := strings.CutPrefix(id, "mail:")
	if !ok {
		return sealed.Mailbox{}, "", false
	}
	mailboxID, folder, ok := strings.Cut(rest, ":")
	if !ok {
		return sealed.Mailbox{}, "", false
	}
	m, ok := blob.Mailbox(mailboxID)
	return m, folder, ok
}

// letterRow is a letter of the results (s-mailbox-14): the mailbox's mark,
// the day it came, its topic with what was found strong, who wrote it and
// to whom — «from Пётр Смирнов», «to Пётр Смирнов» —, «letter», and where it
// lies: «home · Inbox».
func (s *Server) letterRow(tf timeFmt, blob sealed.Blob, l *fanout.Letter) view.FindRow {
	m, ok := blob.Mailbox(l.Account)
	if !ok {
		return view.FindRow{Letter: true, Title: text(l.Topic)}
	}
	row := view.FindRow{Letter: true, Colour: view.Colour(m.Colour), Stamp: view.Stamp(m.Name() + " · " + folderLabel(m, l.Folder))}
	row.Title = text(titleOr(l.Topic, "(no topic)"))
	if !l.Date.IsZero() {
		row.When = text(tf.shortDay(l.Date))
	}
	// Which way the letter went: from the mailbox's own address it is one
	// the person wrote — «to …»; otherwise one they received — «from …».
	// The address is compared whole: «me@example.com» inside
	// «notme@example.com» is another address (review 15.12.2026, finding 40).
	who, word := l.From, "from "
	if own := strings.ToLower(strings.TrimSpace(m.Address)); own != "" && fromOwnAddresses(l.From, own) {
		who, word = l.To, "to "
		if who == "" {
			who = l.CC
		}
	}
	if name := headerName(who); name != "" {
		row.Detail = text(word + name)
	}
	row.Caption = text("letter")
	row.Href = s.route(s.letterHref(m, l.Folder, imap.UID(l.UID)))
	return row
}

// fromOwnAddresses reports whether the From header of a letter names one of
// the addresses own, compared whole: a header of several writers is theirs
// if any of them is (review 15.12.2026, finding 40).
func fromOwnAddresses(from, own string) bool {
	for _, a := range headerAddresses(from) {
		if strings.ToLower(strings.TrimSpace(a)) == own {
			return true
		}
	}
	return false
}

// mailSearchNote is what the results say of what the mail servers searched
// (M-6; s-mailbox-14): a mailbox whose server looks only at the headers is
// named, so that a letter not found by a word of its text is not read as
// «no such letter». The frame says nothing about a server that searched the
// text too — the sentence about Carrel's having no index went with the
// frame's revision (Typecase's note 167).
func mailSearchNote(blob sealed.Blob, snap fanout.Snapshot, q string) view.Runs {
	var limited []string
	for _, st := range snap.Sources {
		m, _, ok := mailFolderSourceOf(blob, st.ID)
		if !ok || st.State != view.SourceDone && st.State != view.SourceEmpty {
			continue
		}
		if m.HeadersOnly && !slices.Contains(limited, m.Name()) {
			limited = append(limited, m.Name())
		}
	}
	if len(limited) == 0 {
		return nil
	}
	var out view.Runs
	for i, name := range limited {
		if i > 0 {
			out = append(out, view.Run{Text: text(" ")})
		}
		out = append(out,
			view.Run{Text: text(name), Mark: view.RunStrong},
			view.Run{Text: text(" searches headers only: a letter with «" + q + "» only in its text is not found there.")})
	}
	return out
}
