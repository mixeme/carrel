package web_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// byteCountConn is a connection that counts the bytes read from it: how much of a
// letter's attachment travels over the line.
type byteCountConn struct {
	net.Conn
	n *atomic.Int64
}

func (c byteCountConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// heavyLetter is a letter whose attachment is about size bytes of decoded
// data, base64 as it arrives.
func heavyLetter(size int) string {
	body := bytes.Repeat([]byte("0123456789"), size/10+1)[:size]
	b64 := base64.StdEncoding.EncodeToString(body)
	var b strings.Builder
	b.WriteString("From: Анна <a@example.org>\r\nSubject: Heavy\r\nMIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: multipart/mixed; boundary=p\r\n\r\n")
	b.WriteString("--p\r\nContent-Type: text/plain\r\n\r\nСмотри.\r\n")
	b.WriteString("--p\r\nContent-Type: application/octet-stream; name=big.bin\r\n")
	b.WriteString("Content-Disposition: attachment; filename=big.bin\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	for i := 0; i < len(b64); i += 76 {
		end := min(i+76, len(b64))
		b.WriteString(b64[i:end])
		b.WriteString("\r\n")
	}
	b.WriteString("--p--\r\n")
	return b.String()
}

// countedHome is connectHome with the mail connection's bytes counted.
func countedHome(t *testing.T, h *harness, sess *session.Session) (*mailboxtest.Servers, *atomic.Int64) {
	t.Helper()
	ms := connectHome(t, h, sess)
	var n atomic.Int64
	p := h.srv.MailProber()
	fast := p.Dial
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		conn, err := fast(ctx, host, port, implicitTLS, pin)
		if err != nil {
			return nil, err
		}
		return byteCountConn{Conn: conn, n: &n}, nil
	}
	return ms, &n
}

// slowHome is connectHome over a line that answers in small pieces with a
// pause between them, and the page's source timeout short: an attachment of
// some size cannot be read whole in it.
func slowHome(t *testing.T, h *harness, sess *session.Session) *mailboxtest.Servers {
	t.Helper()
	ms := connectHome(t, h, sess)
	h.cfg.ProgressSourceTimeout = 200 * time.Millisecond
	p := h.srv.MailProber()
	fast := p.Dial
	p.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		conn, err := fast(ctx, host, port, implicitTLS, pin)
		if err != nil {
			return nil, err
		}
		return &slowLine{Conn: conn, chunk: 4 << 10, delay: 40 * time.Millisecond}, nil
	}
	return ms
}

// slowLine is an IMAP connection that reads in small pieces with a pause
// between them, as a slow line does.
type slowLine struct {
	net.Conn
	chunk int
	delay time.Duration
}

func (s *slowLine) Read(p []byte) (int, error) {
	if len(p) > s.chunk {
		p = p[:s.chunk]
	}
	time.Sleep(s.delay)
	return s.Conn.Read(p)
}

// Review 15.12.2026, step 14 (finding 34), the 404 part: any error of the
// sheet's read used to answer 404, so a failure said «page not found»
// instead of naming the reason. This test holds the slow line alone: a line
// that answers in pieces must not turn the sheet into 404. It was green on
// the old code too — the source timeout never fires, because the IMAP client
// sets its own deadlines (as finding 2 found) — so it is a characterizing
// test, not a red-then-green one. The error path itself is covered where a
// read actually fails: the sheet now redirects with the reason
// (attachmentSize), where it used to answer 404.
func TestASlowAttachmentOpensTheSheet(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := slowHome(t, h, sess)
	ms.Append(t, "INBOX", heavyLetter(120<<10), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.files")
	if href == "" {
		t.Fatalf("the file has no «Save to files»: %+v", page.Attachments.Rows)
	}
	rec := h.do(get(href, sess))
	if rec.Code == http.StatusNotFound {
		t.Fatalf("the sheet over a slow line answers 404: %s", rec.Body.String())
	}
	if rec.Code != http.StatusOK && rec.Code != http.StatusSeeOther {
		t.Fatalf("the sheet over a slow line: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Code == http.StatusOK {
		sheet := decode[view.MailFilesSheet](t, rec)
		if rec := h.do(postForm(href, sess, url.Values{"to": {sheet.Tree.Chosen}})); rec.Code != http.StatusSeeOther {
			t.Fatalf("save over a slow line: %d %s", rec.Code, rec.Body.String())
		}
	}
}

// Review 15.12.2026, step 14 (finding 34): filesInto read the whole part into
// io.Discard to learn its size, and the POST called filesInto a second time,
// so one save read the attachment twice from the mailbox. The plan's check:
// on one POST the part travels once. The test counts the bytes the POST reads:
// one decoded stream is the encoded part plus its framing, two are twice that.
func TestSavingAnAttachmentReadsItOnce(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms, read := countedHome(t, h, sess)
	letter := heavyLetter(120 << 10)
	ms.Append(t, "INBOX", letter, time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.files")
	if href == "" {
		t.Fatalf("the file has no «Save to files»: %+v", page.Attachments.Rows)
	}
	sheet := decode[view.MailFilesSheet](t, h.do(get(href, sess)))
	read.Store(0)
	if rec := h.do(postForm(href, sess, url.Values{"to": {sheet.Tree.Chosen}})); rec.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	encoded := int64(len(letter))
	got := read.Load()
	// One read is the encoded part and its framing; two are twice that. The
	// limit allows the framing and a little slack, not a second copy.
	if got > encoded*3/2 {
		t.Errorf("the POST read %d bytes of a letter of %d: the attachment travelled more than once", got, encoded)
	}
	var found bool
	for _, name := range f.srv.Names(filesDocs) {
		found = found || strings.HasSuffix(name, "big.bin")
	}
	if !found {
		t.Errorf("the file did not reach the storage: %v", f.srv.Names(filesDocs))
	}
}
