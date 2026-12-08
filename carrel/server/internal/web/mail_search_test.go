package web_test

import (
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// M-6: the general search asks every mailbox's Inbox, Sent and Archive with
// SEARCH TEXT, and their letters stand in the results as a segment of their
// own — after the records and files, with the mailbox's mark, the day, who
// wrote to whom, and where the letter lies.
func TestSearchFindsLettersOfTheMailboxes(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := connectHomeFolders(t, h, sess, map[string][]imap.MailboxAttr{"Sent": {imap.MailboxAttrSent}, "Архив": nil})
	editBlob(t, h, sess, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			b.Mailboxes[i].Folders.Sent = "Sent"
			b.Mailboxes[i].Folders.Archive = "Архив"
		}
	})
	day := time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC)
	ms.Append(t, "INBOX", "From: Пётр Смирнов <petr@example.org>\r\nSubject: Смета по второму этапу\r\n\r\nВо вложении смета.\r\n", day)
	ms.Append(t, "Sent", "From: mix@home.example\r\nTo: Пётр Смирнов <petr@example.org>\r\nSubject: Re: Смета\r\n\r\nПолучил.\r\n", day.Add(time.Hour))
	ms.Append(t, "Архив", "From: Бухгалтерия <buh@example.org>\r\nSubject: Смета за апрель\r\n\r\nСводная.\r\n", day.Add(-24*time.Hour))
	ms.Append(t, "INBOX", "From: Анна <ann@example.org>\r\nSubject: Другое\r\n\r\nНичего.\r\n", day)

	page := search(t, h, sess, "q=Смета")
	if page.Poll.TaskID == "" {
		t.Fatalf("no pass: %+v", page.Poll)
	}
	bar := waitPoll(t, h, sess, page.Poll.TaskID, nil)
	// The three folders of the mailbox answered, as any other source.
	for _, name := range []string{"Inbox", "Sent", "Archive"} {
		if sp := sourceNamed(t, bar, name); sp.State != view.SourceDone || sp.Count == nil {
			t.Errorf("%s = %+v", name, sp)
		}
	}
	page = search(t, h, sess, "q=Смета")
	var letters []view.FindRow
	for _, r := range page.Results {
		if r.Letter {
			letters = append(letters, r)
		}
	}
	if len(letters) != 3 {
		t.Fatalf("letters = %+v", page.Results)
	}
	// Newest first (24 Sep 11:00 before 10:00); the Inbox's letter says who
	// wrote it, the Sent one to whom.
	if !strings.HasSuffix(string(letters[0].Stamp), " · Sent") || !strings.HasSuffix(string(letters[1].Stamp), " · Inbox") {
		t.Errorf("the order = %+v", letters)
	}
	inbox, sent := letters[1], letters[0]
	if inbox.Detail != "from Пётр Смирнов" || inbox.Caption != "letter" || inbox.When == "" ||
		inbox.Colour == "" || !strings.HasPrefix(inbox.Href, "/app/mail/home/inbox/") {
		t.Errorf("the Inbox letter = %+v", inbox)
	}
	if sent.Detail != "to Пётр Смирнов" {
		t.Errorf("the Sent letter = %+v", sent)
	}
	// The segment, and the line: a mailbox that searched the text too says
	// nothing of it (s-mailbox-14 after Typecase's note 167) — the line of
	// the files stands instead.
	var mail, all bool
	for _, a := range page.Bar.Segments {
		if a.Label == "Mail" {
			mail = true
		}
		if a.Label == "All" {
			all = true
		}
	}
	if !mail || !all {
		t.Errorf("segments = %+v", page.Bar.Segments)
	}
	if note := saidRuns(page.Note); strings.Contains(note, "headers only") {
		t.Errorf("the mailboxes searched the text, and the line says otherwise: %q", note)
	}
	// The segment Mail keeps the letters and drops the records.
	page = search(t, h, sess, "q=Смета&kind=mail")
	if len(page.Results) != 3 {
		t.Fatalf("the Mail segment = %+v", page.Results)
	}
	for _, r := range page.Results {
		if !r.Letter {
			t.Errorf("a record in the Mail segment: %+v", r)
		}
	}
}

// M-6: a mailbox whose server looks only at the headers is named in the
// results, so that a letter not found by a word of its text is not read as
// «no such letter».
func TestTheSearchSaysWhenOnlyHeadersAreSearched(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	editBlob(t, h, sess, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			b.Mailboxes[i].HeadersOnly = true
		}
	})
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Совсем другое\r\n\r\nТекст.\r\n", time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC))
	page := search(t, h, sess, "q=смета")
	waitPoll(t, h, sess, page.Poll.TaskID, nil)
	page = search(t, h, sess, "q=смета")
	note := saidRuns(page.Note)
	if !strings.Contains(note, "⟨strong:home⟩") || !strings.Contains(note, "searches headers only: a letter with «смета» only in its text is not found there") {
		t.Errorf("note = %q", note)
	}
}
