package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Renaming a folder of a mailbox (/app/mail/rename, s-mailbox-41): the «⋯»
// of the folder's head opens the sheet (GET) — one field with the name the
// folder has, and under it that the letters stay — and the sheet's form
// renames it (POST, IMAP RENAME). Its own address, as New folder has one:
// the answers are a redirect and a page (C-5). A system folder is not
// renamed (s-mailbox-43).

// mailRenameHref is the sheet of a folder's rename.
func (s *Server) mailRenameHref(m sealed.Mailbox, name string) string {
	return s.postQuery("/app/mail/rename", url.Values{"mailbox": {m.Name()}, "folder": {folderSlug(name)}})
}

// getMailRename answers the sheet of a folder's rename.
func (s *Server) getMailRename(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, ok := s.mailFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	_, leaf := mailFolderPath(st.Folders, name)
	s.writeMailRename(w, r, sess, m, name, leaf, nil)
}

// postMailRename renames the folder to what the form names: renamed, the
// folder's page under its new name; refused, the sheet again with what was
// typed and why.
func (s *Server) postMailRename(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, ok := s.mailFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	_ = readForm(r)
	typed := strings.TrimSpace(r.PostFormValue("name"))
	var failure *view.Notice
	if _, sent := r.PostForm["name"]; sent {
		var to string
		if to, failure = s.renameMailFolder(r, sess, m, name, typed); failure == nil {
			s.redirect(w, r, s.folderHref(m, to))
			return
		}
	}
	s.writeMailRename(w, r, sess, m, name, typed, failure)
}

// renameMailFolder is RENAME of the folder to typed: the name it was given
// and nil when it is renamed, else what the sheet says. The server's own
// refusal is passed as a mail failure (S-21) — the name is taken.
func (s *Server) renameMailFolder(r *http.Request, sess *session.Session, m sealed.Mailbox, name, typed string) (string, *view.Notice) {
	if typed == "" {
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was renamed", Body: "A folder needs a name."}
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	var to string
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		folders, ferr := c.Folders()
		if ferr != nil {
			return ferr
		}
		parent, leaf := mailFolderPath(folders, name)
		path, bad := mailFolderIn(folders, parent, typed)
		if bad != nil {
			return bad
		}
		if typed == leaf {
			to = name // the name it has: nothing to do
			return nil
		}
		if err := c.RenameFolder(name, path); err != nil {
			return err
		}
		to = path
		// The rail's folders change with it: read them now.
		folders, ferr = c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	var badName folderNameError
	if errors.As(err, &badName) {
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was renamed", Body: text(badName.why())}
	}
	if err != nil {
		short, why := s.mailFailure(m, err)
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was renamed", Body: text(string(short) + " " + string(why))}
	}
	return to, nil
}

// writeMailRename draws the sheet over the folder's list (s-mailbox-41: one
// field with the name it has, Rename — the form's button — and Cancel; a
// refusal keeps what was typed).
func (s *Server) writeMailRename(w http.ResponseWriter, r *http.Request, sess *session.Session, m sealed.Mailbox, name, typed string, failure *view.Notice) {
	rename := s.mailRenameHref(m, name)
	field := view.FormRow{Name: "name", Label: "Name", Kind: view.InputText, Value: text(typed), Required: true}
	form := view.Form{Action: rename, Method: "POST", Target: render.TargetSheet,
		Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(sess), field}}}}
	form = focused(form, "name")
	sheet := view.FileOpSheet{
		Op:      view.FileRename,
		Title:   "Rename folder",
		Subject: text(m.Name()),
		Warning: view.Runs{{Text: "Letters stay in it: only the name changes."}},
		Failure: failure,
		Form:    &form,
		Actions: []view.Action{
			{ID: "mail.folder.rename.confirm", Label: "Rename", Href: rename, Method: "POST", Primary: true, Enabled: true, Submits: true},
			{ID: "mail.folder.rename.cancel", Label: "Cancel", Href: s.route(s.folderHref(m, name)), Method: "GET", Enabled: true},
		},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}
