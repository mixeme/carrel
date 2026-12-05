package mailbox

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Parts of one letter handed to the browser as they come (carrel-mailbox.md
// M-5, s-mailbox-6, -12): an attachment decoded on the fly, the letter
// itself as .eml, the HTML original. Nothing is buffered whole: a part of
// 30 MB passes through the process as the person reads it (S-29.4, M-11
// «скачивание большого вложения не растит память»).

// ErrNoPart is a part the address names and the letter does not carry.
var ErrNoPart = errors.New("mailbox: the letter has no such part")

// Stream writes one part of a letter of a folder to w: the attachment at
// path (the IMAP part number, Part.Path), decoded from its transfer coding
// as it is written — a base64 part is decoded on the way, never held whole.
// The section is fetched with BODY.PEEK: reading a part marks nothing read.
func (c *Conn) Stream(folder string, uid imap.UID, part Part, w io.Writer) (int64, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return 0, err
	}
	cmd := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{
		UID:         true,
		BodySection: []*imap.FetchItemBodySection{{Part: part.Path, Peek: true}},
	})
	defer cmd.Close()
	for {
		msg := cmd.Next()
		if msg == nil {
			break
		}
		n, err := copySection(msg, w, part.Encoding)
		if err != nil {
			return n, err
		}
		if n > 0 {
			return n, cmd.Close()
		}
	}
	if err := cmd.Close(); err != nil {
		return 0, err
	}
	return 0, ErrNoPart
}

// StreamWhole writes the letter as it lies on the server — the .eml (M-8:
// «письмо целиком, как лежит на сервере»): the whole message's bytes, the
// headers and every part, streamed, BODY.PEEK, no decoding.
func (c *Conn) StreamWhole(folder string, uid imap.UID, w io.Writer) (int64, error) {
	if _, err := c.selectFolder(folder); err != nil {
		return 0, err
	}
	cmd := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{
		UID:         true,
		BodySection: []*imap.FetchItemBodySection{{Peek: true}},
	})
	defer cmd.Close()
	for {
		msg := cmd.Next()
		if msg == nil {
			break
		}
		n, err := copySection(msg, w, "")
		if err != nil {
			return n, err
		}
		if n > 0 {
			return n, cmd.Close()
		}
	}
	if err := cmd.Close(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("mailbox: letter %d is not in %q", uid, folder)
}

// copySection writes the body section of one FETCH answer to w as it comes:
// read in chunks, the transfer coding taken off on the way; n is 0 when the
// answer carried no section.
func copySection(msg *imapclient.FetchMessageData, w io.Writer, encoding string) (int64, error) {
	for {
		item := msg.Next()
		if item == nil {
			return 0, nil
		}
		sec, ok := item.(imapclient.FetchItemDataBodySection)
		if !ok || sec.Literal == nil {
			continue
		}
		return io.Copy(w, decodeReader(sec.Literal, encoding))
	}
}

// Original writes the letter's HTML original as it came — the part the text
// would be read from were it HTML (M-5: «Оригинал — HTML-часть без
// переделки») — and names its charset, so that the caller can put it in the
// answer's Content-Type. A letter without an HTML part is ErrNoPart.
func (c *Conn) Original(folder string, uid imap.UID, w io.Writer) (charset string, n int64, err error) {
	if _, err := c.selectFolder(folder); err != nil {
		return "", 0, err
	}
	msgs, err := c.c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{
		UID:           true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
	}).Collect()
	if err != nil {
		return "", 0, err
	}
	if len(msgs) == 0 || msgs[0].BodyStructure == nil {
		return "", 0, ErrNoPart
	}
	var part *Part
	msgs[0].BodyStructure.Walk(func(path []int, bs imap.BodyStructure) bool {
		sp, ok := bs.(*imap.BodyStructureSinglePart)
		if !ok {
			return true
		}
		if d := sp.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
			return true
		}
		if sp.MediaType() == "text/html" && part == nil {
			part = &Part{Path: append([]int(nil), path...), Media: "text/html", Encoding: strings.ToLower(sp.Encoding), Charset: sp.Params["charset"], Size: int64(sp.Size)}
		}
		return true
	})
	if part == nil {
		return "", 0, ErrNoPart
	}
	n, err = c.Stream(folder, uid, *part, w)
	return part.Charset, n, err
}
