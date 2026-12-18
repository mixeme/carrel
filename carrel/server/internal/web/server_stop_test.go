package web_test

import (
	"context"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 51): http.Server.Shutdown does not
// cancel the context of a handler under way, and the streams of arrivals
// and of the poll left only with the tab: a deploy with a mail tab open
// waited the whole CARREL_PROGRESS_TOTAL_TIMEOUT. web.Server.Stop is the
// signal of a shutdown, and serve calls it before Shutdown.
func TestStoppingTheServerEndsTheFolderStream(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	h.cfg.MailboxPoll = 150 * time.Millisecond
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Старое\r\n\r\nТекст.\r\n",
		time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC), imap.FlagSeen)
	if page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess))); page.NoticesStream == "" {
		t.Fatalf("the folder's page names no stream: %+v", page)
	}
	w := newSSEWriter()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := get("/app/mail/home/inbox/arrivals", sess).WithContext(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.srv.Handler().ServeHTTP(w, req)
	}()
	w.waitFor(t, ": ping", 10*time.Second)

	h.srv.Stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream does not end when the server stops")
	}
}
