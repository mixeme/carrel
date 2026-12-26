package mailbox

import (
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
)

// hasFolder says whether the mailbox holds a folder of that name.
func hasFolder(c *Conn, name string) bool {
	folders, err := c.Folders()
	if err != nil {
		return false
	}
	for _, f := range folders {
		if f.Name == name {
			return true
		}
	}
	return false
}

// M-5, s-mailbox-41: RENAME gives a folder another name and its letters stay
// in it; a name already taken is the server's refusal, and the folder keeps
// the name it had.
func TestRenameFolder(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Стройка": nil, "Архив": nil}, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "Стройка", plainLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.RenameFolder("Стройка", "Ремонт"); err != nil {
			return err
		}
		if hasFolder(c, "Стройка") || !hasFolder(c, "Ремонт") {
			t.Error("the folder was not renamed")
		}
		page, err := c.Page("Ремонт", 10)
		if err != nil {
			return err
		}
		if page.Total != 1 {
			t.Errorf("letters after RENAME = %d, want 1", page.Total)
		}
		if err := c.RenameFolder("Ремонт", "Архив"); err == nil {
			t.Error("RENAME to a taken name was not refused")
		}
		if !hasFolder(c, "Ремонт") {
			t.Error("a refused RENAME took the folder away")
		}
		taken, err := c.Page("Архив", 10)
		if err != nil {
			return err
		}
		if taken.Total != 0 {
			t.Errorf("the letters went into the folder of the taken name: %d", taken.Total)
		}
		return nil
	})
}

// M-5, s-mailbox-42: DELETE takes the folder with its letters, and the
// other folders stay as they are.
func TestDeleteFolder(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Стройка": nil}, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "Стройка", plainLetter, day)
	s.Append(t, "INBOX", plainLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.DeleteFolder("Стройка"); err != nil {
			return err
		}
		if hasFolder(c, "Стройка") {
			t.Error("the folder is still there")
		}
		page, err := c.Page("INBOX", 10)
		if err != nil {
			return err
		}
		if page.Total != 1 {
			t.Errorf("the Inbox holds %d letters, want 1", page.Total)
		}
		return nil
	})
}

// s-mailbox-42 on a server that will not delete a folder with letters in
// it: the letters go and the folder after them. A folder with a folder
// inside it is left as the server refused it — its letters stay.
func TestDeleteFolderWithLettersOnAStrictServer(t *testing.T) {
	s := mailboxtest.StartStrict(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Стройка": nil, "Стройка/Этап 1": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "Стройка", plainLetter, day)
	s.Append(t, "Стройка/Этап 1", plainLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.DeleteFolder("Стройка"); err == nil {
			t.Error("a folder with a folder inside it was deleted")
		}
		page, err := c.Page("Стройка", 10)
		if err != nil {
			return err
		}
		if page.Total != 1 {
			t.Errorf("letters of a folder that stayed = %d, want 1", page.Total)
		}
		if err := c.DeleteFolder("Стройка/Этап 1"); err != nil {
			return err
		}
		if hasFolder(c, "Стройка/Этап 1") {
			t.Error("the folder inside is still there")
		}
		if err := c.DeleteFolder("Стройка"); err != nil {
			return err
		}
		if hasFolder(c, "Стройка") {
			t.Error("the folder is still there")
		}
		return nil
	})
}

// The sheet of a folder's deletion names its letters (STATUS), and the
// folder's whole download takes every letter, newest first.
func TestCountAndAllUIDs(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	s.Append(t, "INBOX", plainLetter, day.Add(-time.Hour))
	s.Append(t, "INBOX", koiLetter, day)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error {
		n, err := c.Count("INBOX")
		if err != nil {
			return err
		}
		if n != 2 {
			t.Errorf("letters = %d, want 2", n)
		}
		uids, err := c.AllUIDs("INBOX")
		if err != nil {
			return err
		}
		if len(uids) != 2 || uids[0] <= uids[1] {
			t.Errorf("UIDs = %v, want both, newest first", uids)
		}
		folders, err := c.Folders()
		if err != nil {
			return err
		}
		for _, f := range folders {
			if f.Delim != '/' {
				t.Errorf("the separator of %q = %q, want “/”", f.Name, f.Delim)
			}
		}
		return nil
	})
}
