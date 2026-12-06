package mailbox

import (
	"testing"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
)

// M-7: the sent copy is appended with \Seen, and lands in the mailbox's Sent.
func TestAppendSentCopyIsSeen(t *testing.T) {
	s := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Sent": {imap.MailboxAttrSent},
	}, true)
	p, m := poolOver(t, s, 2)
	letter := "From: mix@home.example\r\nTo: ann@example.org\r\nSubject: Sent\r\n\r\nТело.\r\n"
	use(t, p, "s1", m, func(c *Conn) error { return c.Append("Sent", []byte(letter)) })
	use(t, p, "s1", m, func(c *Conn) error {
		page, err := c.Page("Sent", 10)
		if err != nil {
			return err
		}
		if page.Total != 1 || len(page.Letters) != 1 || !page.Letters[0].Seen {
			t.Fatalf("Sent = %+v", page)
		}
		return nil
	})
}
