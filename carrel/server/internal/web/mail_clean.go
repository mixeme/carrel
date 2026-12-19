package web

import (
	"context"
	"net/http"
	"net/url"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The clean-up of a mailbox's folder (/app/mail/clean, записка Typecase 251,
// владелец 02.12.2026): «Clean up Inbox now» of the плашка without UIDPLUS
// (s-mailbox-5) opens its sheet (GET, s-mailbox-31), the sheet's button
// expunges the folder (POST) — the letters it struck through and the letters
// deleted in other mail programs (M-5). Its own address, as Disconnect has
// one: the folder's answers stay a redirect and a page (C-5).

// mailCleanHref is the sheet of the clean-up of a folder: its address with
// the mailbox's label, the folder as its page names it and how far the page
// is opened (shown).
func (s *Server) mailCleanHref(m sealed.Mailbox, name string, shown []string) string {
	slug := name
	if sameFolder(name, "INBOX") {
		slug = inboxSlug
	}
	q := url.Values{"mailbox": {m.Name()}, "folder": {slug}}
	if len(shown) > 0 {
		q["shown"] = shown
	}
	return s.postQuery("/app/mail/clean", q)
}

// mailCleanOf is the folder the address of the clean-up names, and the page
// of its folder. False — the address names no mailbox of the person.
func (s *Server) mailCleanOf(r *http.Request, sess *session.Session) (sealed.Mailbox, string, string, bool) {
	q := r.URL.Query()
	if q.Get("folder") == "" {
		return sealed.Mailbox{}, "", "", false
	}
	blob := s.catalogOf(r.Context(), sess)
	m, ok := mailboxByLabel(blob, q.Get("mailbox"))
	if !ok {
		return sealed.Mailbox{}, "", "", false
	}
	name := folderOf(q.Get("folder"))
	back := s.folderHref(m, name)
	if v := shownValue(q); len(v) > 0 {
		back += "?" + url.Values{"shown": v}.Encode()
	}
	return m, name, back, true
}

// getMailClean answers the sheet of the clean-up (s-mailbox-31 — «удалить
// навсегда» без строки выгрузки): копии уже сделаны переносом, лист называет
// цену вычистки, и его кнопка делает EXPUNGE.
func (s *Server) getMailClean(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, back, ok := s.mailCleanOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	s.writeMailClean(w, r, sess, m, name, back)
}

// postMailClean does what the sheet confirmed: EXPUNGE of the folder, then
// its page again. A mailbox that refused — the folder with the alarm of
// every mail answer (s-mailbox-5's family).
func (s *Server) postMailClean(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	m, name, back, ok := s.mailCleanOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	_ = readForm(r)
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		if err := c.Expunge(name); err != nil {
			return err
		}
		// The counts of the rail change with it: read them now.
		folders, ferr := c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	if err != nil {
		short, why := s.mailFailure(m, err)
		r.URL.RawQuery = url.Values{"shown": shownValue(r.URL.Query())}.Encode()
		s.writeMailFolder(w, r, sess, blob, m, name, &view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		return
	}
	s.redirect(w, r, back)
}

// writeMailClean draws the sheet over the folder it cleans (s-mailbox-31:
// «удалить навсегда» без строки выгрузки — копии уже сделаны переносом).
func (s *Server) writeMailClean(w http.ResponseWriter, r *http.Request, sess *session.Session, m sealed.Mailbox, name, back string) {
	label := text("Clean up " + folderLabel(m, name) + " now")
	f := s.plainForm("/app/mail/clean", "POST", csrfField(sess))
	f.Action = s.mailCleanHref(m, name, shownValue(r.URL.Query()))
	sheet := view.MailCleanSheet{
		Title:   label,
		Subject: text(m.Name() + " · " + folderLabel(m, name)),
		Warning: view.Runs{
			{Text: "Carrel keeps no copy:", Mark: view.RunStrong},
			{Text: " this cannot be undone. The clean-up also removes letters you deleted in other mail programs."},
		},
		Form: f,
		Actions: []view.Action{
			{ID: "mail.clean", Label: label, Method: "POST", Danger: true, Submits: true, Enabled: true},
			{ID: "mail.clean.cancel", Label: "Cancel", Href: s.route(back), Method: "GET", Enabled: true},
		},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	sheet.Under = s.underOf(r, "", back)
	s.writePage(w, r, http.StatusOK, sheet)
}
