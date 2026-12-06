package mail_test

import (
	"context"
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
