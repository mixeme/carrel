package mailbox

import (
	"bytes"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
)

// slowConn is a network line that reads in small chunks with a pause between
// them: 4 KiB every 30 ms ≈ 130 KB/s, like a slow line, while a local test
// server answers at once.
type slowConn struct {
	net.Conn
	chunk int
	delay time.Duration
}

func (s *slowConn) Read(p []byte) (int, error) {
	if len(p) > s.chunk {
		p = p[:s.chunk]
	}
	time.Sleep(s.delay)
	return s.Conn.Read(p)
}

// Step 2 of the review of 15.12.2026: a streamed attachment is cut by the
// request's deadline after a fixed time. The plan's check: a Conn.Stream of a
// large part over a slow line (the request deadline set to 200 ms, the line
// needs more than a second) — before the fix it stops with a timeout, after
// it reaches the end.
func TestSlowStreamIsNotCutByTheRequestDeadline(t *testing.T) {
	s := mailboxtest.StartCaps(t, "mix@home.example", "secret", nil, imap.CapSet{imap.CapIMAP4rev2: {}})
	body := bytes.Repeat([]byte("abcdefghij"), 8<<10) // 80 KiB
	b64 := base64.StdEncoding.EncodeToString(body)
	letter := "From: a@example.org\r\nSubject: Big\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHi\r\n" +
		"--b\r\nContent-Type: application/octet-stream; name=big.bin\r\n" +
		"Content-Disposition: attachment; filename=big.bin\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		b64 + "\r\n--b--\r\n"
	s.Append(t, "INBOX", letter, day)

	fast, m := poolOver(t, s, 4)
	var uid imap.UID
	use(t, fast, "s1", m, func(c *Conn) error {
		page, err := c.Page("INBOX", 50)
		if err != nil {
			return err
		}
		uid = page.Letters[0].UID
		return nil
	})

	p, m2 := poolOver(t, s, 4)
	p.Prober.Dial = func(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
		conn, err := s.Dial(ctx, host, port, implicitTLS, pin)
		if err != nil {
			return nil, err
		}
		return &slowConn{Conn: conn, chunk: 4 << 10, delay: 30 * time.Millisecond}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	part := Part{Path: []int{2}, Name: "big.bin", Media: "application/octet-stream", Encoding: "base64"}
	started := time.Now()
	err := p.Use(ctx, "s2", m2, func(c *Conn) error {
		_, err := c.Stream("INBOX", uid, part, &out)
		return err
	})
	if err != nil {
		t.Fatalf("stream cut after %s: %v (got %d of %d bytes)", time.Since(started).Round(time.Millisecond), err, out.Len(), len(body))
	}
	if out.Len() != len(body) || !strings.HasPrefix(out.String(), "abcdefghij") {
		t.Errorf("streamed %d bytes of %d", out.Len(), len(body))
	}
}
