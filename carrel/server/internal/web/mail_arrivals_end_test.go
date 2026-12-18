package web_test

import (
	"context"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 36): the stream of a folder promises
// «The stream ends with the tab, the session or the mailbox», but the loop
// waited only for the tab's context, its ticker and the watch's arrivals:
// endWatch closed w.stop and left w.ch open, so an ended session or mailbox
// left the handler pinging until the tab was closed. The watch's end is now
// a signal the loop reads.
func TestTheFolderStreamEndsWithItsSession(t *testing.T) {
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

	// The session ends as sign-out ends it: the stream has nothing left to
	// follow, and returns by itself.
	h.mgr.End(sess.ID())
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream does not end with the session")
	}
}
