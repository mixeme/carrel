package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Letters that come while a folder is open in a tab (M-4; s-mailbox-33):
// the page names the stream (the band's own address) while the live layer
// is on, and the stream is that page's watching of the folder — IDLE where
// the server can, a check every CARREL_MAILBOX_POLL otherwise. The tab
// hidden closes the stream (the live layer's word), and that ends the
// watch: the service is no synchroniser and watches nothing without a tab.
//
// An arrival is a fragment of C-7.4: the message «2 new letters · Show» for
// the band, and out of band the rail, whose rows say how many letters a
// folder holds now.

// mailArrived is the event the band listens to (the frame's Notices.Changed,
// с-mailbox-33).
const mailArrived = "arrived"

// getMailArrivals streams the letters that come into the folder open in a
// tab (C-7.4). The watch reads the folder's count; each letter after it is
// one event. The stream ends with the tab, the session or the mailbox.
func (s *Server) getMailArrivals(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	m, ok := mailboxByLabel(blob, r.PathValue("mailbox"))
	if !ok {
		s.notFound(w, r)
		return
	}
	name := folderOf(r.PathValue("folder"))
	watch, err := s.boxes.Watch(sess.ID(), m, name, s.cfg.MailboxPoll)
	if err != nil {
		// The mailbox did not answer: the page itself says so, and a stream
		// has nothing to say of a folder it cannot watch.
		s.notFound(w, r)
		return
	}
	defer watch.Close()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })

	shown, here := s.mailShown(r), s.folderHref(m, name)
	token := sess.CSRFToken()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
		return
	}
	_ = rc.Flush()

	ping := time.NewTicker(sseKeepAlive)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.stopped:
			// The server shuts down: its streams leave rather than hold
			// Shutdown for the whole timeout (finding 51).
			return
		case <-watch.Ended():
			// The session or the mailbox ended under the tab: the stream has
			// nothing left to follow (finding 36).
			return
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			_ = rc.Flush()
		case a := <-watch.Arrivals():
			if err := s.mailArrivedEvent(w, sess, blob, m, name, here, shown, a, token); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

// mailArrivedEvent puts one arrival into the stream: the band's message, and
// the rail as the folders stand now. The rail is read again — a letter that
// came also changed an unread count — and a mailbox that did not answer is
// its own row, as on the page.
func (s *Server) mailArrivedEvent(w io.Writer, sess *session.Session, blob sealed.Blob, m sealed.Mailbox, name, here string, shown int, a mailbox.Arrival, token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	boxes := s.mailRail(ctx, sess, blob, nil, "", true)
	shell := s.mailShell(sess, blob, folderLabel(m, name), boxes, &m)
	// The rail as the page draws it: the counts changed with the letter,
	// and its rows are the rail's own part, not the page's.
	rail := stampView(shell.Rail, token, s.basePath)
	extra := []render.OOB{{Target: render.TargetRail, Body: rail}}
	msg := mailArrivalMessage(here, shown, a, folderLabel(m, name))
	return s.render.Event(w, mailArrived, render.TargetNotices, msg, extra)
}

// mailArrivalMessage is the band's line: «2 new letters · Show», the Show a
// GET of the folder as the page stands, read anew.
func mailArrivalMessage(here string, shown int, a mailbox.Arrival, folder string) view.Notice {
	n := a.New
	if n < 1 {
		n = 1
	}
	letters := "letters"
	if n == 1 {
		letters = "letter"
	}
	return view.Notice{
		Role:  view.NoticeInfo,
		Icon:  "i-inbox",
		Title: text(fmt.Sprintf("%d new %s", n, letters)),
		Actions: []view.Action{{ID: "mail.new.show", Label: "Show", Method: "GET", Enabled: true,
			Href: withShown(here, shown)}},
	}
}

// withShown is the folder's address as the page stands: the same window of
// letters, read anew.
func withShown(here string, shown int) string {
	if shown <= 0 {
		return here
	}
	return here + "?" + url.Values{"shown": {fmt.Sprint(shown)}}.Encode()
}
