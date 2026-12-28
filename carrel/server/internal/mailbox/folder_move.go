package mailbox

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
)

// Moving and copying a folder of a mailbox whole (M-5; s-mailbox-44, -45):
// its letters and the folders inside it go with it. In the same mailbox the
// server does it (RENAME, COPY); into another one, where COPY does not reach,
// every letter is read whole and appended there — and a move takes the folder
// away from here only after all of it has arrived.

// MoveFolder gives the folder another place in the same mailbox (IMAP RENAME):
// the letters stay in it and the folders inside it follow it. A server that
// takes the folders inside along with their folder (RFC 3501) leaves nothing
// behind; one that renames the folder alone keeps them under the old name,
// and each of them is renamed after it, the outermost first.
func (c *Conn) MoveFolder(old, name string) error {
	if err := c.c.Rename(old, name, nil).Wait(); err != nil {
		return err
	}
	delim, err := c.delim(name)
	if err != nil {
		return err
	}
	all, err := c.c.List("", old+delim+"*", &imap.ListOptions{}).Collect()
	if err != nil {
		return err
	}
	var left []string
	for _, l := range all {
		if strings.HasPrefix(l.Mailbox, old+delim) {
			left = append(left, l.Mailbox)
		}
	}
	slices.SortStableFunc(left, func(a, b string) int { return strings.Count(a, delim) - strings.Count(b, delim) })
	for _, f := range left {
		if err := c.c.Rename(f, name+delim+strings.TrimPrefix(f, old+delim), nil).Wait(); err != nil {
			return err
		}
	}
	return nil
}

// CopyFolder makes a copy of the folder at path dst of the same mailbox: the
// folder, its letters and the folders inside it.
func (c *Conn) CopyFolder(src, dst string) error {
	if err := c.CreateFolder(dst); err != nil {
		return err
	}
	uids, err := c.AllUIDs(src)
	if err != nil {
		return err
	}
	if len(uids) > 0 {
		if _, err := c.selectFolder(src); err != nil {
			return err
		}
		if _, err := c.c.Copy(imap.UIDSetNum(uids...), dst).Wait(); err != nil {
			return err
		}
	}
	children, delim, err := c.children(src)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := c.CopyFolder(child, dst+delim+strings.TrimPrefix(child, src+delim)); err != nil {
			return err
		}
	}
	return nil
}

// CopyFolderTo copies the folder src of the connection from to path dst of
// the connection to. The same connection: the server copies it; another one:
// each letter is read whole from there and appended here.
func CopyFolderTo(from, to *Conn, src, dst string) error {
	if from == to {
		return from.CopyFolder(src, dst)
	}
	if err := to.CreateFolder(dst); err != nil {
		return err
	}
	uids, err := from.AllUIDs(src)
	if err != nil {
		return err
	}
	for _, uid := range uids {
		whole, err := from.Whole(src, uid)
		if err != nil {
			return err
		}
		if err := to.Put(dst, whole); err != nil {
			return err
		}
	}
	children, delim, err := from.children(src)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := CopyFolderTo(from, to, child, dst+delim+strings.TrimPrefix(child, src+delim)); err != nil {
			return err
		}
	}
	return nil
}

// MoveFolderTo moves the folder src of the connection from to path dst of
// the connection to. The same connection: RENAME. Another one: everything
// arrives there first, and only then leaves here.
func MoveFolderTo(from, to *Conn, src, dst string) error {
	if from == to {
		return from.MoveFolder(src, dst)
	}
	if err := CopyFolderTo(from, to, src, dst); err != nil {
		return err
	}
	return from.RemoveFolderTree(src)
}

// RemoveFolderTree removes a folder with the folders inside it, the deepest
// first. A folder the connection has selected is not deleted while it is
// selected: the connection is moved to the Inbox before that folder goes,
// because a server may close the connection with its selected folder (SoGo)
// and the folders still to go would find nothing.
func (c *Conn) RemoveFolderTree(name string) error {
	delim, err := c.delim(name)
	if err != nil {
		return err
	}
	all, err := c.c.List("", name+delim+"*", &imap.ListOptions{}).Collect()
	if err != nil {
		return err
	}
	var inside []string
	for _, l := range all {
		if strings.HasPrefix(l.Mailbox, name+delim) {
			inside = append(inside, l.Mailbox)
		}
	}
	slices.SortStableFunc(inside, func(a, b string) int { return strings.Count(b, delim) - strings.Count(a, delim) })
	for _, f := range append(inside, name) {
		if c.selected == f {
			if _, serr := c.selectFolder("INBOX"); serr != nil {
				return serr
			}
		}
		if _, err := c.DeleteFolder(f); err != nil {
			return err
		}
	}
	return nil
}

// children are the folders inside this one, by their full names in the order
// the server lists them, and the character that separates them.
func (c *Conn) children(name string) ([]string, string, error) {
	delim, err := c.delim(name)
	if err != nil {
		return nil, "", err
	}
	all, err := c.c.List("", name+delim+"*", &imap.ListOptions{}).Collect()
	if err != nil {
		return nil, "", err
	}
	var out []string
	for _, l := range all {
		rest, ok := strings.CutPrefix(l.Mailbox, name+delim)
		if !ok || strings.Contains(rest, delim) {
			continue
		}
		out = append(out, l.Mailbox)
	}
	return out, delim, nil
}

// delim is the character the server separates a folder from its parent with
// in a name; "/" where it named none.
func (c *Conn) delim(name string) (string, error) {
	one, err := c.c.List("", name, &imap.ListOptions{}).Collect()
	if err != nil {
		return "", err
	}
	if len(one) > 0 && one[0].Delim != 0 {
		return string(one[0].Delim), nil
	}
	return "/", nil
}

// Whole is a letter as it lies on the server: its bytes, its flags and when
// it arrived.
type Whole struct {
	Data  []byte
	Flags []imap.Flag
	Date  time.Time
}

// Whole reads a letter whole: what a copy into another mailbox carries.
func (c *Conn) Whole(folder string, uid imap.UID) (Whole, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return Whole{}, err
	}
	msgs, err := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{
		UID: true, Flags: true, InternalDate: true,
		BodySection: []*imap.FetchItemBodySection{{Peek: true}},
	}).Collect()
	if err != nil {
		return Whole{}, err
	}
	if len(msgs) == 0 || len(msgs[0].BodySection) == 0 {
		return Whole{}, fmt.Errorf("mailbox: letter %d is not in %q", uid, folder)
	}
	return Whole{Data: msgs[0].BodySection[0].Bytes, Flags: keepFlags(msgs[0].Flags), Date: msgs[0].InternalDate}, nil
}

// Put appends a letter read whole into a folder as it was: its flags and the
// time it arrived.
func (c *Conn) Put(folder string, whole Whole) error {
	cmd := c.c.Append(folder, int64(len(whole.Data)), &imap.AppendOptions{Flags: whole.Flags, Time: whole.Date})
	if _, err := cmd.Write(whole.Data); err != nil {
		_ = cmd.Close()
		return err
	}
	if err := cmd.Close(); err != nil {
		return err
	}
	_, err := cmd.Wait()
	return err
}

// keepFlags are the flags a letter may be appended with: \Recent is the
// session's own and no APPEND may set it.
func keepFlags(flags []imap.Flag) []imap.Flag {
	out := make([]imap.Flag, 0, len(flags))
	for _, f := range flags {
		if !strings.EqualFold(string(f), `\Recent`) {
			out = append(out, f)
		}
	}
	return out
}
