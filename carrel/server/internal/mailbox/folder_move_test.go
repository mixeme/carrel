package mailbox

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
)

// letters counts the letters of a folder.
func letters(c *Conn, folder string) (int, error) {
	page, err := c.Page(folder, 10)
	return page.Total, err
}

// M-5, s-mailbox-44: a folder moved inside its mailbox takes its letters and
// the folders inside it along; nothing stays where it was.
func TestMoveFolderInTheSameMailbox(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil, "Архив": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "Стройка", plainLetter, day)
	s.Append(t, "Стройка/Этап 1", koiLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.MoveFolder("Стройка", "Архив/Стройка"); err != nil {
			return err
		}
		if hasFolder(c, "Стройка") || hasFolder(c, "Стройка/Этап 1") {
			t.Error("the folder stayed where it was")
		}
		if !hasFolder(c, "Архив/Стройка") || !hasFolder(c, "Архив/Стройка/Этап 1") {
			t.Error("the folder or the one inside it did not arrive")
		}
		if n, err := letters(c, "Архив/Стройка"); err != nil || n != 1 {
			t.Errorf("letters of the moved folder = %d (%v), want 1", n, err)
		}
		n, err := letters(c, "Архив/Стройка/Этап 1")
		if err != nil || n != 1 {
			t.Errorf("letters of the folder inside = %d (%v), want 1", n, err)
		}
		return nil
	})
}

// s-mailbox-45: a folder copied inside its mailbox leaves the first one as it
// was — letters, the folder inside it, and their flags.
func TestCopyFolderInTheSameMailbox(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil, "Архив": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "Стройка", plainLetter, day, imap.FlagSeen)
	s.Append(t, "Стройка", koiLetter, day.Add(time.Hour))
	s.Append(t, "Стройка/Этап 1", plainLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.CopyFolder("Стройка", "Архив/Стройка"); err != nil {
			return err
		}
		for _, f := range []string{"Стройка", "Стройка/Этап 1", "Архив/Стройка", "Архив/Стройка/Этап 1"} {
			if !hasFolder(c, f) {
				t.Errorf("no folder %q", f)
			}
		}
		if n, err := letters(c, "Архив/Стройка"); err != nil || n != 2 {
			t.Errorf("letters of the copy = %d (%v), want 2", n, err)
		}
		if n, err := letters(c, "Архив/Стройка/Этап 1"); err != nil || n != 1 {
			t.Errorf("letters of the folder inside the copy = %d (%v), want 1", n, err)
		}
		if n, err := letters(c, "Стройка"); err != nil || n != 2 {
			t.Errorf("letters of the folder itself = %d (%v), want 2", n, err)
		}
		// A taken name is the server's refusal; the first folder stays as it was.
		if err := c.CopyFolder("Стройка", "Архив"); err == nil {
			t.Error("a copy onto a taken name was not refused")
		}
		return nil
	})
}

// twoMailboxes is a pool over two test servers: home and office, each its
// own mailbox of one session.
func twoMailboxes(t *testing.T, home, office *mailboxtest.Servers) (*Pool, sealed.Mailbox, sealed.Mailbox) {
	t.Helper()
	p := NewProber(dav.NewGuard(&conf.Config{DAVConnectTimeout: 5 * time.Second, DAVRequestTimeout: 10 * time.Second, DAVMaxResponseBytes: 1 << 20}))
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		if strings.HasSuffix(host, "office.example") {
			return office.Dial(ctx, host, port, implicitTLS, pin)
		}
		return home.Dial(ctx, host, port, implicitTLS, pin)
	}
	box := func(id, label, host string, s *mailboxtest.Servers) sealed.Mailbox {
		return sealed.Mailbox{ID: id, Label: label, Address: s.Login, Login: s.Login,
			Credentials: sealed.MailCredentials{Method: sealed.MailPassword, Password: s.Password},
			IMAP:        sealed.MailServer{Host: host, Port: 993, Security: sealed.MailTLS}}
	}
	return NewPool(p, 2, time.Minute), box("m-home", "home", "mail.home.example", home), box("m-office", "office", "mail.office.example", office)
}

// s-mailbox-45 into another mailbox: the letters arrive there whole, with
// their flags and the time they came, and the folders inside come too.
func TestCopyFolderIntoAnotherMailbox(t *testing.T) {
	home := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	office := mailboxtest.StartCaps(t, "m.yenuchenko@office.example", "secret", map[string][]imap.MailboxAttr{
		"INBOX": nil, "Архив": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	home.Append(t, "Стройка", plainLetter, day, imap.FlagSeen, imap.FlagFlagged)
	home.Append(t, "Стройка/Этап 1", koiLetter, day.Add(time.Hour))
	p, h, o := twoMailboxes(t, home, office)
	use(t, p, "s1", h, func(from *Conn) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return p.Use(ctx, "s1", o, func(to *Conn) error {
			if err := CopyFolderTo(from, to, "Стройка", "Архив/Стройка"); err != nil {
				return err
			}
			if n, err := letters(to, "Архив/Стройка"); err != nil || n != 1 {
				t.Errorf("letters in the other mailbox = %d (%v), want 1", n, err)
			}
			if n, err := letters(to, "Архив/Стройка/Этап 1"); err != nil || n != 1 {
				t.Errorf("letters of the folder inside = %d (%v), want 1", n, err)
			}
			page, err := to.Page("Архив/Стройка", 10)
			if err != nil {
				return err
			}
			if !page.Letters[0].Seen || !page.Letters[0].Flagged {
				t.Errorf("the letter arrived without its flags: %+v", page.Letters[0])
			}
			if !page.Letters[0].Arrived.Equal(day) {
				t.Errorf("the letter arrived at %v, want %v", page.Letters[0].Arrived, day)
			}
			if raw := office.Raw(t, "Архив/Стройка", uint32(page.Letters[0].UID)); !strings.Contains(raw, "Прислала правки") {
				t.Errorf("the letter arrived changed: %q", raw)
			}
			// The folder it was copied from is as it was.
			if n, err := letters(from, "Стройка"); err != nil || n != 1 {
				t.Errorf("letters of the folder copied from = %d (%v), want 1", n, err)
			}
			return nil
		})
	})
}

// s-mailbox-44 into another mailbox: everything arrives there first, and only
// then leaves here — the folder with the folders inside it.
func TestMoveFolderIntoAnotherMailbox(t *testing.T) {
	home := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil, "Стройка/Этап 1/Смета": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	office := mailboxtest.StartCaps(t, "m.yenuchenko@office.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	home.Append(t, "Стройка", plainLetter, day)
	home.Append(t, "Стройка/Этап 1", koiLetter, day)
	home.Append(t, "Стройка/Этап 1/Смета", plainLetter, day)
	p, h, o := twoMailboxes(t, home, office)
	use(t, p, "s1", h, func(from *Conn) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return p.Use(ctx, "s1", o, func(to *Conn) error {
			if err := MoveFolderTo(from, to, "Стройка", "Стройка"); err != nil {
				return err
			}
			for _, f := range []string{"Стройка", "Стройка/Этап 1", "Стройка/Этап 1/Смета"} {
				if hasFolder(from, f) {
					t.Errorf("%q is still in the mailbox it left", f)
				}
				if n, err := letters(to, f); err != nil || n != 1 {
					t.Errorf("letters of %q in the other mailbox = %d (%v), want 1", f, n, err)
				}
			}
			return nil
		})
	})
}

// A folder with folders inside it goes as a whole on a server that will not
// delete a folder while it holds letters or folders.
func TestRemoveFolderTreeOnAStrictServer(t *testing.T) {
	s := mailboxtest.StartStrict(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil, "Стройка/Этап 1/Смета": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	for _, f := range []string{"Стройка", "Стройка/Этап 1", "Стройка/Этап 1/Смета"} {
		s.Append(t, f, plainLetter, day)
	}
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.RemoveFolderTree("Стройка"); err != nil {
			return err
		}
		folders, err := c.Folders()
		if err != nil {
			return err
		}
		for _, f := range folders {
			if strings.HasPrefix(f.Name, "Стройка") {
				t.Errorf("%q is still there", f.Name)
			}
		}
		return nil
	})
}

// A letter read whole keeps what it lies on the server with, less the flag
// no APPEND may set.
func TestWholeLetter(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", plainLetter, day, imap.FlagSeen)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		uids, err := c.AllUIDs("INBOX")
		if err != nil {
			return err
		}
		whole, err := c.Whole("INBOX", uids[0])
		if err != nil {
			return err
		}
		if !strings.Contains(string(whole.Data), "Прислала правки") {
			t.Errorf("the letter's bytes = %q", whole.Data)
		}
		if !slices.Contains(whole.Flags, imap.FlagSeen) {
			t.Errorf("the letter's flags = %v", whole.Flags)
		}
		if _, err := c.Whole("INBOX", uids[0]+100); err == nil {
			t.Error("a letter that is not there was read")
		}
		return nil
	})
}
