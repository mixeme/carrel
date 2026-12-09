package mailbox

import (
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
)

// M-4: a folder open in a tab is watched — by IDLE where the server can, by
// a NOOP every Poll otherwise — and a letter that comes is an arrival the
// page is told about. What came is told by UID: a letter deleted and a letter
// come are the same count, and only the UID tells them apart (s-mailbox-33).
func TestTheOpenFolderSaysWhatCame(t *testing.T) {
	// IMAP4rev1 alone: no IDLE, so the watch is the NOOP every 200 ms.
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev1: {}})
	p, m := poolOver(t, s, 4)
	w, err := p.Watch("s1", m, "INBOX", 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s.Append(t, "INBOX", plainLetter, day)
	select {
	case a := <-w.Arrivals():
		if a.New != 1 || a.Total != 1 {
			t.Errorf("the arrival = %+v, want 1 of 1", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no arrival: the folder is not watched")
	}
	// The page reads the folder: the letters it shows are seen.
	w.Read(pageUIDs(t, p, "s1", m))
	s.Append(t, "INBOX", plainLetter, day.Add(time.Minute))
	select {
	case a := <-w.Arrivals():
		if a.New != 1 || a.Total != 2 {
			t.Errorf("the second arrival = %+v, want 1 of 2", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no second arrival")
	}
	// A letter that leaves is no arrival, and one that comes after it is one:
	// the count stays the same, the UID does not.
	uids := pageUIDs(t, p, "s1", m)
	w.Read(uids)
	use(t, p, "s1", m, func(c *Conn) error {
		if err := c.Remove("INBOX", uids[0]); err != nil {
			return err
		}
		return c.Expunge("INBOX")
	})
	select {
	case a := <-w.Arrivals():
		t.Errorf("a letter left and the watch says %+v", a)
	case <-time.After(1200 * time.Millisecond):
	}
	s.Append(t, "INBOX", plainLetter, day.Add(2*time.Minute))
	select {
	case a := <-w.Arrivals():
		if a.New != 1 {
			t.Errorf("after a letter left, one came: the arrival = %+v", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a letter that came after one left was not seen")
	}
}

// M-4: a server that can hold IDLE holds it — the watch takes it back after
// every request, and a letter that comes is an arrival.
func TestTheWatchHoldsIdleWhereTheServerCan(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	p, m := poolOver(t, s, 4)
	w, err := p.Watch("s1", m, "INBOX", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	// A request over the same connection: the IDLE goes, the request goes,
	// the IDLE comes back.
	use(t, p, "s1", m, func(c *Conn) error {
		if !c.watching() {
			return errWatchGone
		}
		_, err := c.Page("INBOX", 10)
		return err
	})
	s.Append(t, "INBOX", plainLetter, day)
	select {
	case a := <-w.Arrivals():
		if a.New != 1 || a.Total != 1 {
			t.Errorf("the arrival = %+v, want 1 of 1", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the IDLE said nothing of a letter that came")
	}
}

// errWatchGone is the watch having been ended by a request.
var errWatchGone = errWatchEnded{}

type errWatchEnded struct{}

func (errWatchEnded) Error() string { return "the watch is gone" }

// pageUIDs are the UIDs of the folder's letters as the page reads them.
func pageUIDs(t *testing.T, p *Pool, sid string, m sealed.Mailbox) []imap.UID {
	t.Helper()
	var out []imap.UID
	use(t, p, sid, m, func(c *Conn) error {
		page, err := c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		for _, l := range page.Letters {
			out = append(out, l.UID)
		}
		return nil
	})
	return out
}
