package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// New folder of a mailbox (/app/mail/newfolder): the button of the rail's
// foot (s-mailbox-1, the owner 08.12.2026 «У почты можно создавать папки как
// аналог коллекций», Typecase ab7b10b) opens the sheet (GET, s-files-23 is
// its frame: one field, Create, Cancel), the sheet's form makes the folder
// (POST). Its own address, as the clean-up has one: the folder's answers
// stay a redirect and a page (C-5).

// mailNewFolderHref is the sheet of a new folder in a mailbox: the mailbox
// by its label, and the folder to come back to — none, the section.
func (s *Server) mailNewFolderHref(label, back string) string {
	q := url.Values{"mailbox": {label}}
	if back != "" {
		q["back"] = []string{back}
	}
	return s.postQuery("/app/mail/newfolder", q)
}

// mailNewFolderOf is the mailbox the address names, and where Cancel comes
// back to. False — no mailbox of that label, or none at all: the button of
// the rail's foot is off while there is nothing to make a folder in.
func (s *Server) mailNewFolderOf(r *http.Request, sess *session.Session) (box sealed.Mailbox, back string, ok bool) {
	blob := s.catalogOf(r.Context(), sess)
	label := r.URL.Query().Get("mailbox")
	var m sealed.Mailbox
	if label != "" {
		m, ok = mailboxByLabel(blob, label)
	} else if len(blob.Mailboxes) > 0 {
		m, ok = blob.Mailboxes[0], true
	}
	if !ok {
		return sealed.Mailbox{}, "", false
	}
	back = r.URL.Query().Get("back")
	if back == "" {
		back = "/app/mail"
	}
	return m, back, true
}

// getMailNewFolder answers the sheet of a new folder.
func (s *Server) getMailNewFolder(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, back, ok := s.mailNewFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	s.writeMailNewFolder(w, r, sess, m, "", nil, back)
}

// postMailNewFolder makes the folder the form names: made, the folder's page;
// refused, the sheet again with what was typed and why.
func (s *Server) postMailNewFolder(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, back, ok := s.mailNewFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	_ = readForm(r)
	name := strings.TrimSpace(r.PostFormValue("name"))
	var failure *view.Notice
	if _, sent := r.PostForm["name"]; sent {
		if failure = s.makeMailFolder(r, sess, m, name); failure == nil {
			s.redirect(w, r, s.folderHref(m, name))
			return
		}
	}
	s.writeMailNewFolder(w, r, sess, m, name, failure, back)
}

// makeMailFolder is CREATE of name in the mailbox: nil when the folder is
// made, else what the page says. The server's own refusal is passed as a
// mail failure (S-21) — the name is taken, the server does not allow it.
func (s *Server) makeMailFolder(r *http.Request, sess *session.Session, m sealed.Mailbox, name string) *view.Notice {
	switch {
	case name == "":
		return &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: "A folder needs a name."}
	case strings.ContainsAny(name, "/\\"):
		return &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: "A folder's name cannot hold “/” or “\\”: a folder of a mailbox is one level."}
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		if err := c.CreateFolder(name); err != nil {
			return err
		}
		// The rail's folders and their counts change with it: read them now.
		folders, ferr := c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	if err != nil {
		short, why := s.mailFailure(m, err)
		return &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: text(string(short) + " " + string(why))}
	}
	return nil
}

// writeMailNewFolder draws the sheet over the section (s-files-23: one field,
// Create — the form's button — and Cancel; a refusal keeps what was typed).
func (s *Server) writeMailNewFolder(w http.ResponseWriter, r *http.Request, sess *session.Session, m sealed.Mailbox, typed string, failure *view.Notice, back string) {
	create := s.mailNewFolderHref(m.Name(), back)
	name := view.FormRow{Name: "name", Label: "Name", Kind: view.InputText, Value: text(typed), Required: true}
	form := view.Form{Action: create, Method: "POST", Target: render.TargetSheet,
		Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(sess), name}}}}
	form = focused(form, "name")
	sheet := view.FileOpSheet{
		Op:      view.FileNewFolder,
		Title:   "New folder",
		Subject: text("in " + m.Name()),
		Failure: failure,
		Form:    &form,
		Actions: []view.Action{
			{ID: "mail.folder.new.create", Label: "Create", Href: create, Method: "POST", Primary: true, Enabled: true, Submits: true},
			{ID: "mail.folder.new.cancel", Label: "Cancel", Href: s.route(back), Method: "GET", Enabled: true},
		},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}
