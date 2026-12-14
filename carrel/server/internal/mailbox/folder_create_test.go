package mailbox

import (
	"testing"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
)

// M-5, the owner 08.12.2026: New folder of a mailbox's rail makes a folder
// in it — CREATE —, and the folder is then in LIST; a name already taken is
// the server's refusal, not a folder made twice.
func TestCreateFolder(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Sent": {imap.MailboxAttrSent}}, nil)
	p, m := poolOver(t, s, 2)
	use(t, p, "s1", m, func(c *Conn) error { return c.CreateFolder("Стройка") })
	use(t, p, "s1", m, func(c *Conn) error {
		folders, err := c.Folders()
		if err != nil {
			return err
		}
		found := false
		for _, f := range folders {
			if f.Name == "Стройка" {
				found = true
			}
		}
		if !found {
			t.Fatalf("folders after CREATE = %+v, want «Стройка»", folders)
		}
		return nil
	})
	// The name is taken: the server refuses, and the folder stays one.
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.CreateFolder("Стройка"); err == nil {
			t.Fatal("CREATE of a taken name was not refused")
		}
		return nil
	})
}
