package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

// sseWriter is a stream's answer as a test reads it: the status and headers,
// and the bytes as they are written — safe for the handler's goroutine and
// the test's own to touch (httptest.ResponseRecorder is not).
type sseWriter struct {
	mu   sync.Mutex
	hdr  http.Header
	buf  bytes.Buffer
	code int
}

func newSSEWriter() *sseWriter { return &sseWriter{hdr: http.Header{}, code: http.StatusOK} }

func (w *sseWriter) Header() http.Header { return w.hdr }

func (w *sseWriter) WriteHeader(code int) {
	w.mu.Lock()
	w.code = code
	w.mu.Unlock()
}

func (w *sseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

// Flush is what http.NewResponseController asks a stream's writer for.
func (w *sseWriter) Flush() {}

func (w *sseWriter) body() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// waitFor waits for the stream's text to contain what, or fails.
func (w *sseWriter) waitFor(t *testing.T, what string, d time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if body := w.body(); strings.Contains(body, what) {
			return body
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %q in the stream in %s: %q", what, d, w.body())
	return ""
}

// M-4, s-mailbox-33: while a folder is open in a tab the page names a stream,
// and a letter that comes into it is one event — «2 new letters · Show» for
// the band. The stream answers with text/event-stream and the arrival comes
// by itself: the page is not read again for it.
func TestTheFolderStreamSaysWhatCame(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	// The test's servers answer no IDLE: the watch is a NOOP every poll, and
	// the instance's 60 s would outlast the test.
	h.cfg.MailboxPoll = 150 * time.Millisecond
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Старое\r\n\r\nТекст.\r\n",
		time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC), imap.FlagSeen)
	// The folder's page names the stream.
	page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	if page.NoticesStream == "" {
		t.Fatalf("the folder's page names no stream: %+v", page)
	}

	// The stream runs until the tab goes; the request's context is the tab.
	w := newSSEWriter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := get("/app/mail/home/inbox/arrivals", sess).WithContext(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.srv.Handler().ServeHTTP(w, req)
	}()
	// The stream is up once it has said it is alive: from there on the folder
	// is watched, and what comes is the watch's own news.
	w.waitFor(t, ": ping", 10*time.Second)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Новое\r\n\r\nТекст.\r\n",
		time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Ещё\r\n\r\nТекст.\r\n",
		time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC), imap.FlagSeen)
	body := w.waitFor(t, "event: arrived", 10*time.Second)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream does not end with the tab")
	}
	if ct := w.hdr.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("the stream's type: %q", ct)
	}
	at := strings.Index(body, "event: arrived\ndata: ")
	data := strings.TrimSpace(strings.SplitN(body[at+len("event: arrived\ndata: "):], "\n", 2)[0])
	var got struct {
		Target string      `json:"target"`
		Body   view.Notice `json:"body"`
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatalf("the event: %v: %s", err, data)
	}
	if got.Target != "notices" {
		t.Errorf("the target = %q, want notices", got.Target)
	}
	if want := "2 new letters"; string(got.Body.Title) != want {
		t.Errorf("the message = %q, want %q", got.Body.Title, want)
	}
}
