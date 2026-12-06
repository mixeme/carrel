package mail_test

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	cmail "carrel.dev/carrel/server/internal/mail"
	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"github.com/emersion/go-imap/v2"
)

func ownBox(s *mailboxtest.Servers) cmail.Mailbox {
	return cmail.Mailbox{
		Host: "mail.home.example", Port: 465, Security: cmail.None,
		Username: s.Login, Password: s.Password,
		From: s.Login, FromName: "Михаил Енученко", Dial: func(ctx context.Context, host string, port int, implicitTLS bool) (net.Conn, error) {
			return s.Dial(ctx, host, port, implicitTLS, "")
		},
	}
}

// M-7: a letter of a person's own mailbox has its address in From, not the
// relay's «via Carrel», and goes as flowed plain text. Reserved lines are
// space-stuffed.
func TestBuildAndSendOwnMailbox(t *testing.T) {
	s := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Sent": {imap.MailboxAttrSent}}, false)
	box := ownBox(s)
	data, err := cmail.BuildMailbox(box, cmail.Message{
		To: []string{"ann@example.org"}, Subject: "Встреча", Text: "> quote\nFrom here\n-- \nМихаил\n",
	}, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil || from.Address != "mix@home.example" || from.Name != "Михаил Енученко" {
		t.Errorf("From %q", msg.Header.Get("From"))
	}
	if ct := msg.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8; format=flowed" {
		t.Errorf("Content-Type %q", ct)
	}
	if !strings.Contains(string(data), " > quote") || !strings.Contains(string(data), " From here") {
		t.Errorf("flowed text is not stuffed:\n%s", data)
	}
	out, err := cmail.SendMailbox(context.Background(), box, []string{"ann@example.org"}, func() ([]byte, error) { return data, nil })
	if err != nil || out.Refused != nil {
		t.Fatalf("send: %+v %v", out, err)
	}
	got := s.Sent()
	if len(got) != 1 || got[0].From != "mix@home.example" || len(got[0].To) != 1 || got[0].To[0] != "ann@example.org" {
		t.Fatalf("letters = %+v", got)
	}
}

// M-7: SIZE from EHLO is checked before DATA — an oversized letter never
// reaches the server's queue.
func TestOwnMailboxSizeRefused(t *testing.T) {
	s := mailboxtest.Start(t, "mix@home.example", "secret", nil, false)
	box := ownBox(s)
	box.MaxLetter = 40
	_, err := cmail.SendMailbox(context.Background(), box, []string{"ann@example.org"}, func() ([]byte, error) {
		return []byte(strings.Repeat("x", 41)), nil
	})
	if err == nil || !strings.Contains(err.Error(), "accepts at most 40") {
		t.Fatalf("err = %v", err)
	}
	if got := s.Sent(); len(got) != 0 {
		t.Fatalf("oversized letter was taken: %+v", got)
	}
}

// M-7: a reply names the letter it answers and the thread before it; a
// letter written twice — the one that goes and the copy kept in Sent —
// keeps its id and differs by Bcc alone; an enclosed letter goes as it came,
// without base64.
func TestReplyHeadersAndEnclosedLetter(t *testing.T) {
	s := mailboxtest.Start(t, "mix@home.example", "secret", nil, false)
	box := ownBox(s)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	m := cmail.Message{
		To: []string{"ann@example.org"}, Cc: []string{"p.smirnov@example.org"},
		Subject: "Re: Тема", Text: "Ответ.\n",
		InReplyTo: "<second@example.org>", References: []string{"<first@example.org>", "<second@example.org>", "broken"},
		MessageID: "<mine@home.example>",
		Attachments: []cmail.Attachment{{Name: "письмо.eml", Type: "message/rfc822", Raw: true,
			Data: []byte("From: ann@example.org\nSubject: Тема\n\nТекст.\n")}},
	}
	data, err := cmail.BuildMailbox(box, m, now)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	h := msg.Header
	if h.Get("In-Reply-To") != "<second@example.org>" || h.Get("References") != "<first@example.org> <second@example.org>" {
		t.Errorf("reply headers = %q / %q", h.Get("In-Reply-To"), h.Get("References"))
	}
	if h.Get("Cc") != "p.smirnov@example.org" || h.Get("Bcc") != "" || h.Get("Message-ID") != "<mine@home.example>" {
		t.Errorf("Cc %q Bcc %q id %q", h.Get("Cc"), h.Get("Bcc"), h.Get("Message-ID"))
	}
	media, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil || media != "multipart/mixed" {
		t.Fatalf("content type = %q (%v)", h.Get("Content-Type"), err)
	}
	var enclosed string
	var transfer string
	parts := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := parts.NextPart()
		if err != nil {
			break
		}
		if strings.HasPrefix(part.Header.Get("Content-Type"), "message/rfc822") {
			body, _ := io.ReadAll(part)
			enclosed, transfer = string(body), part.Header.Get("Content-Transfer-Encoding")
		}
	}
	// The letter as it came, its lines ending as a letter's lines do.
	if !strings.Contains(enclosed, "Subject: Тема") || !strings.Contains(enclosed, "Текст.") ||
		!strings.Contains(enclosed, "\r\n\r\n") || strings.Contains(enclosed, "\n\n") {
		t.Errorf("enclosed = %q", enclosed)
	}
	if transfer != "8bit" {
		t.Errorf("transfer = %q", transfer)
	}
	// The copy in Sent: the same letter with Bcc.
	m.Bcc = []string{"secret@example.org"}
	copyData, err := cmail.BuildMailbox(box, m, now)
	if err != nil {
		t.Fatal(err)
	}
	copyMsg, err := mail.ReadMessage(strings.NewReader(string(copyData)))
	if err != nil {
		t.Fatal(err)
	}
	if copyMsg.Header.Get("Bcc") != "secret@example.org" || copyMsg.Header.Get("Message-ID") != "<mine@home.example>" {
		t.Errorf("copy: Bcc %q id %q", copyMsg.Header.Get("Bcc"), copyMsg.Header.Get("Message-ID"))
	}
	// A new letter gets an id of its own.
	m.MessageID = ""
	fresh, err := cmail.BuildMailbox(box, m, now)
	if err != nil {
		t.Fatal(err)
	}
	freshMsg, _ := mail.ReadMessage(strings.NewReader(string(fresh)))
	if id := freshMsg.Header.Get("Message-ID"); !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@home.example>") {
		t.Errorf("fresh id = %q", id)
	}
}
