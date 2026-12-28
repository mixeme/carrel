package web

import (
	"archive/zip"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Deleting letters of a mailbox for good (/app/mail/delete, M-5;
// s-mailbox-30, -31): only in Trash and Spam, with a confirmation — and the
// same «Trash» button where the mailbox has no Trash at all, which the sheet
// says in plain words. The same address, without letters, is the sheet of a
// folder's deletion (s-mailbox-42): the folder named, and how many letters go
// with it. Its own address, as the clean-up of a folder has one: the folder's
// answers stay a redirect and a page (C-5).

// mailDeleteHref is the sheet of the deletion: the mailbox's label, the
// folder as its page names it, the letters and how far the page is opened.
func (s *Server) mailDeleteHref(m sealed.Mailbox, name string, uids []imap.UID, shown []string) string {
	slug := name
	if sameFolder(name, "INBOX") {
		slug = inboxSlug
	}
	q := url.Values{"mailbox": {m.Name()}, "folder": {slug}}
	for _, u := range uids {
		q.Add("letter", strconv.FormatUint(uint64(u), 10))
	}
	if len(shown) > 0 {
		q["shown"] = shown
	}
	return s.postQuery("/app/mail/delete", q)
}

// mailFolderDeleteHref is the sheet of a folder's deletion: the mailbox's
// label and the folder as its page names it — no letters (s-mailbox-42).
func (s *Server) mailFolderDeleteHref(m sealed.Mailbox, name string) string {
	return s.postQuery("/app/mail/delete", url.Values{"mailbox": {m.Name()}, "folder": {folderSlug(name)}})
}

// mailDeleteOf is the folder and the letters the address of the deletion
// names, and the page of the folder. False — it names none of the person's.
func (s *Server) mailDeleteOf(r *http.Request, sess *session.Session) (sealed.Mailbox, string, []imap.UID, string, bool) {
	q := r.URL.Query()
	if q.Get("folder") == "" {
		return sealed.Mailbox{}, "", nil, "", false
	}
	m, ok := mailboxByLabel(s.catalogOf(r.Context(), sess), q.Get("mailbox"))
	if !ok {
		return sealed.Mailbox{}, "", nil, "", false
	}
	name := folderOf(q.Get("folder"))
	var uids []imap.UID
	for _, v := range q["letter"] {
		if n, err := strconv.ParseUint(v, 10, 32); err == nil && n > 0 {
			uids = append(uids, imap.UID(n))
		}
	}
	if len(uids) == 0 {
		return sealed.Mailbox{}, "", nil, "", false
	}
	back := s.folderHref(m, name)
	if v := shownValue(q); len(v) > 0 {
		back += "?" + url.Values{"shown": v}.Encode()
	}
	return m, name, uids, back, true
}

// foreverFolder is where letters may be deleted for good without further
// ado: Trash and Spam (M-5). A mailbox without a Trash has no such folder —
// its «Trash» is the deletion itself, said so.
func foreverFolder(m sealed.Mailbox, name string) bool {
	return m.Folders.Trash != "" && sameFolder(name, m.Folders.Trash) ||
		m.Folders.Junk != "" && sameFolder(name, m.Folders.Junk)
}

// getMailDelete answers the sheet of the deletion: in Trash and Spam the
// price and the way to take a copy along (s-mailbox-30); where the mailbox
// has no Trash, the plain words that the letter goes at once (s-mailbox-31).
func (s *Server) getMailDelete(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	if _, letters := r.URL.Query()["letter"]; !letters {
		s.getMailDeleteFolder(w, r, sess)
		return
	}
	m, name, uids, back, ok := s.mailDeleteOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	forever := foreverFolder(m, name)
	sheet := view.MailDeleteSheet{
		Title:   text("Delete forever"),
		Subject: text(m.Name() + " · " + folderLabel(m, name) + " · " + plural(len(uids), "letter")),
		Warning: view.Runs{{Text: "Carrel keeps no copy: this cannot be undone."}},
	}
	if !forever {
		sheet.Title = text("Delete")
		sheet.Warning = view.Runs{
			{Text: text(m.Name() + " has no Trash folder:"), Mark: view.RunStrong},
			{Text: text(" the letter is deleted at once and cannot be restored. A trash under another name is set in Connections.")},
		}
	} else {
		// The way to take a copy along, as the deletion of a collection has
		// it (s-mailbox-30): the letters whole, as .eml.
		files := "1 file"
		if len(uids) > 1 {
			files = strconv.Itoa(len(uids)) + " files"
		}
		sheet.Download = &view.Action{ID: "mail.delete.download", Label: text("Download"), Icon: "i-download",
			Href:   s.postQuery("/app/mail/eml", url.Values{"mailbox": {m.Name()}, "folder": {r.URL.Query().Get("folder")}, "uids": {uidsText(uids)}}),
			Method: "GET", Enabled: true}
		sheet.DownloadNote = text(files + ", straight to you")
	}
	hidden := []view.FormRow{csrfField(sess)}
	for _, u := range uids {
		hidden = append(hidden, view.FormRow{Name: "letter", Kind: view.InputHidden, Value: text(strconv.FormatUint(uint64(u), 10))})
	}
	sheet.Form = s.plainForm(s.mailDeleteHref(m, name, nil, shownValue(r.URL.Query())), "POST", hidden...)
	sheet.Actions = []view.Action{
		{ID: "mail.delete", Label: text("Delete forever"), Method: "POST", Danger: true, Submits: true, Enabled: true},
		{ID: "mail.delete.cancel", Label: "Cancel", Href: s.route(back), Method: "GET", Enabled: true},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	sheet.Under = s.underOf(r, "", back)
	s.writePage(w, r, http.StatusOK, sheet)
}

// getMailDeleteFolder answers the sheet of a folder's deletion
// (s-mailbox-42): the folder named, and how many letters go with it — the
// number the server gives through STATUS. An empty folder is named without
// that line. A system folder is not deleted (s-mailbox-43).
func (s *Server) getMailDeleteFolder(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	m, name, ok := s.mailFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	var letters int
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		n, err := c.Count(name)
		letters = n
		return err
	})
	back := s.folderHref(m, name)
	if err != nil {
		short, why := s.mailFailure(m, err)
		s.writeMailFolder(w, r, sess, s.catalogOf(r.Context(), sess), m, name, &view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		return
	}
	warning := view.Runs{{Text: "Carrel keeps no copy: this cannot be undone."}}
	if letters > 0 {
		goes := " go "
		if letters == 1 {
			goes = " goes "
		}
		warning = view.Runs{{Text: text(plural(letters, "letter") + goes + "with it. Carrel keeps no copy: this cannot be undone.")}}
	}
	sheet := view.MailDeleteSheet{
		Title:   text("Delete folder"),
		Subject: text(m.Name() + " / " + folderLabel(m, name)),
		Warning: warning,
		Form:    s.plainForm(s.mailFolderDeleteHref(m, name), "POST", csrfField(sess)),
		Actions: []view.Action{
			{ID: "mail.folder.delete.confirm", Label: text("Delete folder"), Method: "POST", Danger: true, Submits: true, Enabled: true},
			{ID: "mail.folder.delete.cancel", Label: "Cancel", Href: s.route(back), Method: "GET", Enabled: true},
		},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	sheet.Under = s.underOf(r, "", back)
	s.writePage(w, r, http.StatusOK, sheet)
}

// postMailDelete does what the sheet confirmed: the letters are deleted for
// good, and the folder answers. A mailbox that refused — the folder with
// the alarm of every mail answer.
func (s *Server) postMailDelete(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	_ = readForm(r)
	q := r.URL.Query()
	if q.Get("folder") == "" {
		s.notFound(w, r)
		return
	}
	m, ok := mailboxByLabel(blob, q.Get("mailbox"))
	if !ok {
		s.notFound(w, r)
		return
	}
	name := folderOf(q.Get("folder"))
	if _, letters := r.Form["letter"]; !letters {
		s.postMailDeleteFolder(w, r, sess, blob, m, name)
		return
	}
	var uids []imap.UID
	for _, v := range r.Form["letter"] {
		if n, err := strconv.ParseUint(v, 10, 32); err == nil && n > 0 {
			uids = append(uids, imap.UID(n))
		}
	}
	back := s.folderHref(m, name)
	if v := shownValue(q); len(v) > 0 {
		back += "?" + url.Values{"shown": v}.Encode()
	}
	if len(uids) == 0 {
		s.redirect(w, r, back)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		if err := c.RemoveMany(name, uids); err != nil {
			return err
		}
		// The counts of the rail change with it: read them now.
		folders, ferr := c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	if err != nil {
		short, why := s.mailFailure(m, err)
		r.URL.RawQuery = url.Values{"shown": shownValue(q)}.Encode()
		s.writeMailFolder(w, r, sess, blob, m, name, &view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		return
	}
	sayOnNextPage(sess, "Deleted "+plural(len(uids), "letter")+" for good.")
	s.redirect(w, r, back)
}

// postMailDeleteFolder does what the sheet of a folder's deletion
// confirmed: the folder goes with its letters, and the folder it was in —
// or the mailbox's inbox — answers. A system folder is not deleted
// (s-mailbox-43).
func (s *Server) postMailDeleteFolder(w http.ResponseWriter, r *http.Request, sess *session.Session, blob sealed.Blob, m sealed.Mailbox, name string) {
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	if systemRole(m, name, st) != "" {
		s.notFound(w, r)
		return
	}
	back := s.folderHref(m, "INBOX")
	if parent, _ := mailFolderPath(st.Folders, name); parent != "" {
		back = s.folderHref(m, parent)
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		open, err := c.DeleteFolder(name)
		if err != nil {
			return err
		}
		if open {
			// The folder was open on this connection, and a server may close
			// the connection with it (SoGo): it is closed here, and the page
			// that answers reads the folders on a connection of its own.
			c.Drop()
			return nil
		}
		// The rail's folders and their counts change with it: read them now.
		folders, ferr := c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	if err != nil {
		short, why := s.mailFailure(m, err)
		s.writeMailFolder(w, r, sess, blob, m, name, &view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		return
	}
	sayOnNextPage(sess, "Folder “"+folderLabel(m, name)+"” deleted.")
	s.redirect(w, r, back)
}

// uidsText is a list of UIDs as one value of an address.
func uidsText(uids []imap.UID) string {
	parts := make([]string, 0, len(uids))
	for _, u := range uids {
		parts = append(parts, strconv.FormatUint(uint64(u), 10))
	}
	return strings.Join(parts, ",")
}

// getMailEml gives the letters of a folder whole, as they lie on the server:
// one letter as its .eml, several as a zip of .eml files named by their
// topics (M-8: «скачать или сохранить в файлы как .eml»). Without ?uids= it
// is the folder whole, as a zip — «Download as .zip» of the folder's menu
// (s-mailbox-40).
func (s *Server) getMailEml(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	m, ok := mailboxByLabel(s.catalogOf(r.Context(), sess), q.Get("mailbox"))
	if !ok || q.Get("folder") == "" {
		s.notFound(w, r)
		return
	}
	name := folderOf(q.Get("folder"))
	var uids []imap.UID
	for _, v := range strings.Split(q.Get("uids"), ",") {
		if n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32); err == nil && n > 0 {
			uids = append(uids, imap.UID(n))
		}
	}
	whole := len(uids) == 0
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	if len(uids) == 1 && !whole {
		downloadHeaders(h, "letter.eml", "message/rfc822", false)
	} else {
		downloadHeaders(h, folderLabel(m, name)+".zip", "application/zip", false)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.cfg.ProgressSourceTimeout)
	defer cancel()
	var wrote bool
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		if whole {
			all, err := c.AllUIDs(name)
			if err != nil {
				return err
			}
			uids = all
		}
		if len(uids) == 1 && !whole {
			_, err := c.StreamWhole(name, uids[0], writerFunc(func(p []byte) (int, error) {
				if !wrote {
					wrote = true
					w.WriteHeader(http.StatusOK)
				}
				return w.Write(p)
			}))
			return err
		}
		// Several letters, or the folder whole: each streamed into the zip as
		// it is read.
		zw := zip.NewWriter(writerFunc(func(p []byte) (int, error) {
			if !wrote {
				wrote = true
				w.WriteHeader(http.StatusOK)
			}
			return w.Write(p)
		}))
		taken := map[string]int{}
		for _, u := range uids {
			one, err := c.Read(name, u, 0)
			if err != nil {
				_ = zw.Close()
				return err
			}
			file := letterFileName(one.Topic)
			taken[file]++
			if n := taken[file]; n > 1 {
				file = strings.TrimSuffix(file, ".eml") + "-" + strconv.Itoa(n) + ".eml"
			}
			part, err := zw.Create(file)
			if err != nil {
				_ = zw.Close()
				return err
			}
			if _, err := c.StreamWhole(name, u, part); err != nil {
				_ = zw.Close()
				return err
			}
		}
		return zw.Close()
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil && !wrote {
		s.mailStreamFailure(w, r, m, nil, err)
	}
}
