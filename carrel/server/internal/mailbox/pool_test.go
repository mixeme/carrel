package mailbox

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
)

// poolOver is a pool whose prober dials the test servers s, and the mailbox
// that signs in to them.
func poolOver(t *testing.T, s *mailboxtest.Servers, max int) (*Pool, sealed.Mailbox) {
	t.Helper()
	p := NewProber(dav.NewGuard(&conf.Config{DAVConnectTimeout: 5 * time.Second, DAVRequestTimeout: 10 * time.Second, DAVMaxResponseBytes: 1 << 20}))
	p.Dial = s.Dial
	m := sealed.Mailbox{ID: "m-home", Label: "home", Address: s.Login, Login: s.Login,
		Credentials: sealed.MailCredentials{Method: sealed.MailPassword, Password: s.Password},
		IMAP:        sealed.MailServer{Host: "mail.home.example", Port: 993, Security: sealed.MailTLS}}
	return NewPool(p, max, time.Minute), m
}

func use(t *testing.T, p *Pool, sid string, m sealed.Mailbox, fn func(*Conn) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.Use(ctx, sid, m, fn); err != nil {
		t.Fatal(err)
	}
}

var day = time.Date(2026, 9, 24, 10, 12, 0, 0, time.UTC)

const plainLetter = `From: =?utf-8?B?0JDQvdC90LAg0JrQvtCy0LDQu9GR0LLQsA==?= <anna@example.org>
To: mix@home.example
Subject: =?utf-8?Q?=D0=92=D1=91=D1=80=D1=81=D1=82=D0=BA=D0=B0?=
Content-Type: text/plain; charset=utf-8

Михаил, добрый день!
> цитата, которой в начале нет
Прислала правки.
--
подпись, которой в начале нет
`

const koiLetter = "From: Pyotr <p@example.org>\nSubject: Smeta\nContent-Type: text/plain; charset=koi8-r\nContent-Transfer-Encoding: quoted-printable\n\n=F3=CD=C5=D4=C1 =D7=CF =D7=CC=CF=D6=C5=CE=C9=C9\n"

const mixedLetter = `From: Artyom <a@example.org>
Subject: Screens
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary=b

--b
Content-Type: text/html; charset=utf-8

<html><head><style>p{}</style></head><body><p>Лови &amp; смотри</p></body></html>
--b
Content-Type: image/png; name=one.png
Content-Disposition: attachment; filename=one.png
Content-Transfer-Encoding: base64

iVBORw0KGgo=
--b
Content-Type: application/pdf; name=two.pdf
Content-Transfer-Encoding: base64

JVBERi0=
--b--
`

// The rail's folders and their counts, the page newest first with what its
// row shows, and nothing marked read by reading them (M-5).
func TestAFolderReadsAsItsRows(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Стройка": nil}, imap.CapSet{imap.CapIMAP4rev2: {}})
	// In the order they arrived: the numbers are that order.
	s.Append(t, "INBOX", mixedLetter, day.Add(-2*time.Hour), imap.FlagSeen)
	s.Append(t, "INBOX", koiLetter, day.Add(-time.Hour))
	s.Append(t, "INBOX", plainLetter, day, imap.FlagFlagged)
	s.Append(t, "Стройка", plainLetter, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		folders, err := c.Folders()
		if err != nil {
			return err
		}
		var got []string
		for _, f := range folders {
			got = append(got, f.Name+":"+itoa(f.Messages)+"/"+itoa(f.Unseen))
		}
		if strings.Join(got, " ") != "INBOX:3/2 Стройка:1/1" {
			t.Errorf("folders = %q", got)
		}
		page, err := c.Page("INBOX", 2)
		if err != nil {
			return err
		}
		if page.Total != 3 || len(page.Letters) != 2 {
			t.Fatalf("page = %d letters of %d", len(page.Letters), page.Total)
		}
		first, second := page.Letters[0], page.Letters[1]
		if first.From != "Анна Ковалёва" || first.Topic != "Вёрстка" || first.Start != "Михаил, добрый день! Прислала правки." || !first.Flagged || first.Seen {
			t.Errorf("first = %+v", first)
		}
		if second.From != "Pyotr" || second.Start != "Смета во вложении" {
			t.Errorf("second = %+v", second)
		}
		page, err = c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		third := page.Letters[2]
		if third.Start != "Лови & смотри" || third.Attached != 2 || !third.Seen {
			t.Errorf("third = %+v", third)
		}
		// Reading the page marked nothing read.
		folders, _ = c.Folders()
		if folders[0].Unseen != 2 {
			t.Errorf("unread after reading = %d", folders[0].Unseen)
		}
		return nil
	})
	if p.Live() != 1 {
		t.Errorf("live = %d", p.Live())
	}
	p.End("s1")
	if p.Live() != 0 {
		t.Errorf("live after the end = %d", p.Live())
	}
}

// A flag set and taken off at once; MOVE where the server has it; without
// MOVE and UIDPLUS the letters copied and struck, not removed by a plain
// EXPUNGE that would take another program's marked letters too (M-5,
// s-mailbox-5).
func TestLettersMoveWithoutRemovingOthers(t *testing.T) {
	for _, rev2 := range []bool{true, false} {
		caps := imap.CapSet{imap.CapIMAP4rev1: {}}
		if rev2 {
			caps = imap.CapSet{imap.CapIMAP4rev2: {}}
		}
		s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Стройка": nil}, caps)
		s.Append(t, "INBOX", mixedLetter, day.Add(-2*time.Hour))
		s.Append(t, "INBOX", koiLetter, day.Add(-time.Hour), imap.FlagDeleted) // another program's mark
		s.Append(t, "INBOX", plainLetter, day)
		p, m := poolOver(t, s, 4)
		use(t, p, "s1", m, func(c *Conn) error {
			page, err := c.Page("INBOX", 50)
			if err != nil {
				return err
			}
			first := page.Letters[0].UID
			if err := c.Flag("INBOX", []imap.UID{first}, imap.FlagSeen, true); err != nil {
				return err
			}
			moved, err := c.Move("INBOX", []imap.UID{first}, "Стройка")
			if err != nil {
				return err
			}
			page, _ = c.Page("INBOX", 50)
			there, _ := c.Page("Стройка", 50)
			switch {
			case rev2 && (moved != MovedAway || page.Total != 2):
				t.Errorf("MOVE: %v, %d left", moved, page.Total)
			case !rev2 && (moved != MovedStruck || page.Total != 3 || !page.Letters[0].Deleted || !page.Letters[1].Deleted):
				t.Errorf("no MOVE: %v, %d left, %+v", moved, page.Total, page.Letters)
			}
			if there.Total != 1 || !there.Letters[0].Seen {
				t.Errorf("Стройка = %+v", there)
			}
			return nil
		})
	}
}

// The clean-up of a folder (записка Typecase 251): EXPUNGE takes the letters
// the move struck and the letters another program marked too — the price the
// sheet names before it is paid (s-mailbox-31).
func TestExpungeTakesTheOthersMarkedToo(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Стройка": nil}, imap.CapSet{imap.CapIMAP4rev1: {}})
	s.Append(t, "INBOX", mixedLetter, day.Add(-2*time.Hour))
	s.Append(t, "INBOX", koiLetter, day.Add(-time.Hour), imap.FlagDeleted) // another program's mark
	s.Append(t, "INBOX", plainLetter, day)
	p, m := poolOver(t, s, 4)
	use(t, p, "s1", m, func(c *Conn) error {
		page, err := c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		moved, err := c.Move("INBOX", []imap.UID{page.Letters[0].UID}, "Стройка")
		if err != nil {
			return err
		}
		if moved != MovedStruck {
			t.Errorf("move = %v, want struck", moved)
		}
		if err := c.Expunge("INBOX"); err != nil {
			return err
		}
		page, _ = c.Page("INBOX", 50)
		if page.Total != 1 || page.Letters[0].Deleted {
			t.Errorf("after the clean-up: %d, %+v", page.Total, page.Letters)
		}
		return nil
	})
}

// The process's ceiling: a second session waits for the first one's
// connection to close, then refuses as a mailbox that did not answer; a
// refused password is said as such; the end of a session frees its place.
func TestThePoolKeepsItsCeiling(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	p, m := poolOver(t, s, 1)
	use(t, p, "s1", m, func(*Conn) error { return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := p.Use(ctx, "s2", m, func(*Conn) error { return nil })
	if !errors.Is(err, ErrBusy) || !TimedOut(err) {
		t.Fatalf("over the ceiling: %v", err)
	}
	p.End("s1")
	use(t, p, "s2", m, func(*Conn) error { return nil })
	p.End("s2")
	wrong := m
	wrong.Credentials.Password = "wrong"
	if err := p.Use(context.Background(), "s3", wrong, func(*Conn) error { return nil }); !errors.Is(err, ErrRefused) {
		t.Errorf("wrong password: %v", err)
	}
	if p.Live() != 0 {
		t.Errorf("live = %d", p.Live())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
