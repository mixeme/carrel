package web_test

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	netmail "net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// The letter of s-mailbox-15 as it arrives: a sender, a copy, a thread
// before it, a text with a list and a link.
const replyLetter = "From: Анна Ковалёва <ann@example.org>\r\n" +
	"To: mix@home.example\r\n" +
	"Cc: Pyotr <p.smirnov@example.org>\r\n" +
	"Subject: Вёрстка\r\n" +
	"Message-ID: <second@example.org>\r\n" +
	"References: <first@example.org>\r\n" +
	"Date: Sun, 06 Dec 2026 10:00:00 +0000\r\n" +
	"\r\n" +
	"Михаил, добрый день!\r\n" +
	"\r\n" +
	"- правки в PDF\r\n" +
	"\r\n" +
	"Схема: https://slovo.example/contacts\r\n"

var replyDay = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

// replyHome is a home mailbox with a signature of its own and one letter in
// the inbox; it answers the letter's page and its UID.
func replyHome(t *testing.T) (*harness, *session.Session, *mailboxtest.Servers, string, view.MailLetterPage, uint32) {
	t.Helper()
	h, alice, ms, id := ownHome(t)
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Signature = "Михаил Енученко\nвёрстка"
			}
		}
	})
	ms.Append(t, "INBOX", replyLetter, replyDay)
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", alice)))
	if len(rows.Rows) != 1 {
		t.Fatalf("inbox rows = %+v", rows.Rows)
	}
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, alice)))
	uid, err := strconv.ParseUint(string(page.Source.UID), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	return h, alice, ms, id, page, uint32(uid)
}

// textOf is the text part of a letter as it went, read out of its coding.
func textOf(t *testing.T, data string) string {
	t.Helper()
	msg, err := netmail.ReadMessage(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/") {
		_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
		if err != nil {
			t.Fatal(err)
		}
		parts := multipart.NewReader(msg.Body, params["boundary"])
		for {
			part, err := parts.NextPart()
			if err != nil {
				return ""
			}
			if strings.HasPrefix(part.Header.Get("Content-Type"), "text/plain") {
				body, _ := io.ReadAll(quotedprintable.NewReader(part))
				return string(body)
			}
		}
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	return string(body)
}

// M-7: Reply opens the sheet from the mailbox the letter came to, with the
// sender in To, the mailbox's signature in the text and the text view of the
// letter quoted under it. The letter that goes names the letter it answers
// and the thread before it, and the original is marked \Answered.
func TestReplyQuotesTheLetterAndMarksItAnswered(t *testing.T) {
	h, alice, ms, id, page, uid := replyHome(t)
	sheet := decode[view.MailSheet](t, h.do(get(page.Reply.Href, alice)))
	if got := letterToValues(sheet); len(got) != 1 || got[0] != "ann@example.org" {
		t.Fatalf("to = %v", got)
	}
	if formRow(sheet.Form, "cc") != nil || formRow(sheet.Form, "bcc") != nil {
		t.Error("a copy line stands with nobody in it")
	}
	body := letterValue(sheet, "text")
	if !strings.HasPrefix(body, "-- \nМихаил Енученко\nвёрстка\n\n") {
		t.Fatalf("the text does not open with the mailbox's signature:\n%s", body)
	}
	if !strings.Contains(body, ", Анна Ковалёва:\n> Михаил, добрый день!\n>\n> — правки в PDF\n>\n> Схема: https://slovo.example/contacts") {
		t.Errorf("the quotation:\n%s", body)
	}
	// The sheet says nothing under the text: the frame draws no hint there
	// (s-mailbox-15), so «Signature of …» left the sheet.
	if r := formRow(sheet.Form, "text"); len(r.HintRuns) != 0 || r.Hint != "" {
		t.Errorf("the text's line = %+v", r)
	}

	rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Re: Вёрстка"}, "text": {body},
	}))
	if rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	got := ms.Sent()
	if len(got) != 1 {
		t.Fatalf("letters = %+v", got)
	}
	if !strings.Contains(got[0].Data, "In-Reply-To: <second@example.org>\r\n") ||
		!strings.Contains(got[0].Data, "References: <first@example.org> <second@example.org>\r\n") {
		t.Errorf("the letter that went:\n%s", got[0].Data)
	}
	// The signature above the quotation, and one mark of it only.
	text := strings.ReplaceAll(textOf(t, got[0].Data), "\r\n", "\n")
	sig, quote := strings.Index(text, "-- \nМихаил Енученко"), strings.Index(text, "Михаил, добрый день!")
	if sig < 0 || quote < 0 || sig > quote || strings.Count(text, "-- \n") != 1 {
		t.Errorf("text as it went:\n%s", text)
	}
	if !slices.Contains(ms.Flags(t, "INBOX", uid), imap.FlagAnswered) {
		t.Errorf("the letter answered is not marked: %v", ms.Flags(t, "INBOX", uid))
	}
}

// M-7: Reply all answers the sender in To and puts every other address of
// the letter in Cc, the mailbox's own left out; the copy line is open
// because someone is in it.
func TestReplyAllTakesTheOthersIntoCc(t *testing.T) {
	h, alice, _, _, page, _ := replyHome(t)
	sheet := decode[view.MailSheet](t, h.do(get(page.ReplyAll.Href, alice)))
	if got := letterToValues(sheet); len(got) != 1 || got[0] != "ann@example.org" {
		t.Errorf("to = %v", got)
	}
	cc := formRow(sheet.Form, "cc")
	if cc == nil || len(cc.Options) != 1 || cc.Options[0].Value != "p.smirnov@example.org" {
		t.Fatalf("cc = %+v", cc)
	}
	if to := formRow(sheet.Form, "to"); len(to.Extras) != 1 || to.Extras[0].ID != "mail.bcc" {
		t.Errorf("the buttons beside To = %+v", to.Extras)
	}
}

// M-7: Forward encloses the letter whole as message/rfc822, as it came and
// without base64, and marks the original $Forwarded. The sheet shows the
// enclosure with its size, and its cross takes it off.
func TestForwardEnclosesTheLetterWhole(t *testing.T) {
	h, alice, ms, id, page, uid := replyHome(t)
	sheet := decode[view.MailSheet](t, h.do(get(page.Forward.Href, alice)))
	if got := letterValue(sheet, "subject"); got != "Fwd: Вёрстка" {
		t.Errorf("subject = %q", got)
	}
	if strings.Contains(letterValue(sheet, "text"), "> Михаил") {
		t.Errorf("a forward quotes the letter:\n%s", letterValue(sheet, "text"))
	}
	if len(sheet.Attach) != 1 || sheet.Attach[0].Title != "Вёрстка.eml" || sheet.Attach[0].Size == "" ||
		!strings.Contains(sheet.Attach[0].Remove.Href, "forward=1") {
		t.Fatalf("attached = %+v", sheet.Attach)
	}

	// Taken off, the letter goes on as one of its own: nothing enclosed,
	// nothing marked on the original.
	if rec := h.do(postForm(sheet.Attach[0].Remove.Href, alice, url.Values{"from": {id}})); rec.Code != 200 {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	sheet = decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	if len(sheet.Attach) != 0 {
		t.Fatalf("the enclosure stayed: %+v", sheet.Attach)
	}
	if rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"bob@example.org"}, "subject": {"Fwd: Вёрстка"}, "text": {"Пересылаю."},
	})); rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	if got := ms.Sent(); len(got) != 1 || strings.Contains(got[0].Data, "message/rfc822") {
		t.Errorf("the letter still encloses: %+v", got)
	}
	if slices.Contains(ms.Flags(t, "INBOX", uid), imap.Flag("$Forwarded")) {
		t.Error("a letter that was not forwarded is marked")
	}

	// Forwarded again, the enclosure is there and the original is marked.
	sheet = decode[view.MailSheet](t, h.do(get(page.Forward.Href, alice)))
	if len(sheet.Attach) != 1 {
		t.Fatalf("attached = %+v", sheet.Attach)
	}
	if rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"bob@example.org"}, "subject": {"Fwd: Вёрстка"}, "text": {"Пересылаю."},
	})); rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	got := ms.Sent()
	if len(got) != 2 || !strings.Contains(got[1].Data, "Content-Type: message/rfc822") ||
		!strings.Contains(got[1].Data, "Subject: Вёрстка") || strings.Contains(got[1].Data, "Content-Transfer-Encoding: base64") {
		t.Errorf("the letter that went:\n%s", got[1].Data)
	}
	if !slices.Contains(ms.Flags(t, "INBOX", uid), imap.Flag("$Forwarded")) {
		t.Errorf("the letter forwarded is not marked: %v", ms.Flags(t, "INBOX", uid))
	}
}

// M-7: a new letter opens with To alone; the buttons beside it open Cc and
// Bcc. Bcc goes in the envelope and in the copy kept in Sent, and nowhere in
// the letter the recipients get.
func TestCopiesAreHiddenUntilAskedAndBccStaysBlind(t *testing.T) {
	h, alice, ms, id, _, _ := replyHome(t)
	sheet := decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	to := formRow(sheet.Form, "to")
	if formRow(sheet.Form, "cc") != nil || formRow(sheet.Form, "bcc") != nil {
		t.Fatal("a copy line stands with nobody in it")
	}
	if to == nil || len(to.Extras) != 2 || to.Extras[0].ID != "mail.cc" || to.Extras[1].ID != "mail.bcc" ||
		!strings.Contains(to.Extras[0].Href, "op=cc") || !strings.Contains(to.Extras[1].Href, "op=bcc") {
		t.Fatalf("the buttons beside To = %+v", to)
	}
	// The Cc button opens the line and keeps what was typed; its button is
	// gone, Bcc's stays.
	sheet = decode[view.MailSheet](t, h.do(postForm(to.Extras[0].Href, alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Набрано."},
	})))
	if formRow(sheet.Form, "cc") == nil || formRow(sheet.Form, "bcc") != nil {
		t.Fatalf("after Cc: cc %+v bcc %+v", formRow(sheet.Form, "cc"), formRow(sheet.Form, "bcc"))
	}
	if to := formRow(sheet.Form, "to"); len(to.Extras) != 1 || to.Extras[0].ID != "mail.bcc" {
		t.Errorf("the buttons beside To = %+v", to.Extras)
	}
	if got := letterValue(sheet, "text"); got != "Набрано." {
		t.Errorf("the text kept: %q", got)
	}

	rec := h.do(postForm("/app/mail/send", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "cc": {"p.smirnov@example.org"}, "bcc": {"secret@example.org"},
		"subject": {"Тема"}, "text": {letterValue(sheet, "text")},
	}))
	if rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	got := ms.Sent()
	if len(got) != 1 || len(got[0].To) != 3 || !slices.Contains(got[0].To, "secret@example.org") {
		t.Fatalf("the envelope = %+v", got)
	}
	if !strings.Contains(got[0].Data, "Cc: p.smirnov@example.org\r\n") || strings.Contains(got[0].Data, "Bcc:") {
		t.Errorf("the letter that went:\n%s", got[0].Data)
	}
	sent := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/Sent", alice)))
	if len(sent.Rows) != 1 {
		t.Fatalf("Sent rows = %+v", sent.Rows)
	}
	uid, err := strconv.ParseUint(strings.TrimPrefix(sent.Rows[0].Href, "/app/mail/home/Sent/"), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	if raw := ms.Raw(t, "Sent", uint32(uid)); !strings.Contains(raw, "Bcc: secret@example.org") {
		t.Errorf("the copy in Sent has no Bcc:\n%s", raw)
	}
}

// S-26.2: a letter through the relay goes to To alone. Its sheet has no
// buttons beside To; copies typed before the sender was changed stay in the
// draft, and Send says why the letter does not go.
func TestRelayLetterHasNoCopies(t *testing.T) {
	h, alice, ms, id, _, _ := replyHome(t)
	h.cfg.MailEnabled = true // the instance lets people write through its relay
	// The mailbox's sheet opens Cc from the button beside To.
	sheet := decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	to := formRow(sheet.Form, "to")
	if to == nil || len(to.Extras) != 2 {
		t.Fatalf("the mailbox's To = %+v", to)
	}
	sheet = decode[view.MailSheet](t, h.do(postForm(to.Extras[0].Href, alice, url.Values{"from": {id}, "to": {"ann@example.org"}})))
	if formRow(sheet.Form, "cc") == nil {
		t.Fatal("the copy line did not open for the mailbox")
	}
	// Switched to the relay: the line stays in the draft, the buttons are
	// gone, Send is off and says why.
	sheet = decode[view.MailSheet](t, h.do(postForm("/app/mail/send?op=add", alice, url.Values{
		"from": {"relay"}, "to": {"ann@example.org"}, "cc": {"p.smirnov@example.org"}, "subject": {"Тема"}, "text": {"Текст."},
	})))
	if to := formRow(sheet.Form, "to"); len(to.Extras) != 0 || formRow(sheet.Form, "cc") == nil {
		t.Fatalf("through the relay: to %+v cc %+v", to, formRow(sheet.Form, "cc"))
	}
	var send view.Action
	for _, a := range sheet.Form.Actions {
		if a.ID == "mail.send" {
			send = a
		}
	}
	if send.Enabled || !strings.Contains(string(send.Reason), "To alone") {
		t.Fatalf("Send = %+v", send)
	}
	rec := h.do(postForm("/app/mail/send", alice, url.Values{"from": {"relay"}}))
	if rec.Code != 200 || !strings.Contains(letterHint(decode[view.MailSheet](t, rec)), "To alone") {
		t.Fatalf("the letter went through the relay with copies: %d %s", rec.Code, rec.Body)
	}
	if got := ms.Sent(); len(got) != 0 {
		t.Errorf("letters = %+v", got)
	}
}
