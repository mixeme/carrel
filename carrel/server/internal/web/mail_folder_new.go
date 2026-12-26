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

// New folder of a mailbox (/app/mail/newfolder): the button of the rail's
// foot (s-mailbox-1, the owner 08.12.2026 «У почты можно создавать папки как
// аналог коллекций», Typecase ab7b10b) and the «⋯» of a folder's head
// (s-mailbox-40: «New folder — вложенная внутрь этой») open the sheet (GET,
// s-files-23 is its frame: one field, Create, Cancel), the sheet's form makes
// the folder (POST). Its own address, as the clean-up has one: the folder's
// answers stay a redirect and a page (C-5).

// folderNameError is a name that cannot be a folder's own: it holds the
// character the server separates folders with.
type folderNameError struct{ delim rune }

func (e folderNameError) Error() string { return "web: a folder's name holds its separator" }

// why is what the sheet says of such a name.
func (e folderNameError) why() string {
	if e.delim == '/' || e.delim == '\\' {
		return "A folder's name cannot hold “/” or “\\”."
	}
	return "A folder's name cannot hold “" + string(e.delim) + "”."
}

// mailFolderIn is the name a new folder is made under: name itself at the
// top, parent and name joined by the character the server separates folders
// with where a parent is named. A name that holds that character, “/” or
// “\” is not a folder's own name.
func mailFolderIn(folders []mailbox.Folder, parent, name string) (string, error) {
	delim := mailFolderDelim(folders)
	if strings.ContainsAny(name, "/\\") || delim != '/' && delim != '\\' && strings.ContainsRune(name, delim) {
		return "", folderNameError{delim}
	}
	if parent == "" {
		return name, nil
	}
	return parent + string(delim) + name, nil
}

// mailNewFolderHref is the sheet of a new folder in a mailbox: the mailbox
// by its label, the folder it is made in (none — at the top, the rail's
// foot), and the folder to come back to — none, the section.
func (s *Server) mailNewFolderHref(label, parent, back string) string {
	q := url.Values{"mailbox": {label}}
	if parent != "" {
		q["folder"] = []string{parent}
	}
	if back != "" {
		q["back"] = []string{back}
	}
	return s.postQuery("/app/mail/newfolder", q)
}

// mailNewFolderOf is the mailbox the address names, the folder the new one
// is made in, and where Cancel comes back to. False — no mailbox of that
// label, or none at all.
func (s *Server) mailNewFolderOf(r *http.Request, sess *session.Session) (sealed.Mailbox, string, string, bool) {
	blob := s.catalogOf(r.Context(), sess)
	label := r.URL.Query().Get("mailbox")
	var m sealed.Mailbox
	var ok bool
	if label != "" {
		m, ok = mailboxByLabel(blob, label)
	} else if len(blob.Mailboxes) > 0 {
		m, ok = blob.Mailboxes[0], true
	}
	if !ok {
		return sealed.Mailbox{}, "", "", false
	}
	back := r.URL.Query().Get("back")
	if back == "" {
		back = "/app/mail"
	}
	return m, folderOf(r.URL.Query().Get("folder")), back, true
}

// getMailNewFolder answers the sheet of a new folder.
func (s *Server) getMailNewFolder(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, parent, back, ok := s.mailNewFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	s.writeMailNewFolder(w, r, sess, m, parent, "", nil, back)
}

// postMailNewFolder makes the folder the form names: made, the folder's page;
// refused, the sheet again with what was typed and why.
func (s *Server) postMailNewFolder(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, parent, back, ok := s.mailNewFolderOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	_ = readForm(r)
	name := strings.TrimSpace(r.PostFormValue("name"))
	var failure *view.Notice
	if _, sent := r.PostForm["name"]; sent {
		var made string
		if made, failure = s.makeMailFolder(r, sess, m, parent, name); failure == nil {
			s.redirect(w, r, s.folderHref(m, made))
			return
		}
	}
	s.writeMailNewFolder(w, r, sess, m, parent, name, failure, back)
}

// makeMailFolder is CREATE of name in the mailbox — in the folder parent,
// when one is named: the name it was made under and nil when the folder is
// made, else what the sheet says. The server's own refusal is passed as a
// mail failure (S-21) — the name is taken, the server does not allow it.
func (s *Server) makeMailFolder(r *http.Request, sess *session.Session, m sealed.Mailbox, parent, name string) (string, *view.Notice) {
	if name == "" {
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: "A folder needs a name."}
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	var made string
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		folders, ferr := c.Folders()
		if ferr != nil {
			return ferr
		}
		path, bad := mailFolderIn(folders, parent, name)
		if bad != nil {
			return bad
		}
		if err := c.CreateFolder(path); err != nil {
			return err
		}
		made = path
		// The rail's folders and their counts change with it: read them now.
		folders, ferr = c.Folders()
		c.Note(folders, ferr)
		return nil
	})
	var badName folderNameError
	if errors.As(err, &badName) {
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: text(badName.why())}
	}
	if err != nil {
		short, why := s.mailFailure(m, err)
		return "", &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: text(string(short) + " " + string(why))}
	}
	return made, nil
}

// writeMailNewFolder draws the sheet over the section (s-files-23: one field,
// Create — the form's button — and Cancel; a refusal keeps what was typed).
func (s *Server) writeMailNewFolder(w http.ResponseWriter, r *http.Request, sess *session.Session, m sealed.Mailbox, parent, typed string, failure *view.Notice, back string) {
	create := s.mailNewFolderHref(m.Name(), parent, back)
	name := view.FormRow{Name: "name", Label: "Name", Kind: view.InputText, Value: text(typed), Required: true}
	form := view.Form{Action: create, Method: "POST", Target: render.TargetSheet,
		Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(sess), name}}}}
	form = focused(form, "name")
	where := "in " + m.Name()
	if parent != "" {
		where += " / " + folderLabel(m, parent)
	}
	sheet := view.FileOpSheet{
		Op:      view.FileNewFolder,
		Title:   "New folder",
		Subject: text(where),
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
