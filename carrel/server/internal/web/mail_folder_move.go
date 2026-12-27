package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Moving and copying a folder of a mailbox (/app/mail/move, /app/mail/copy;
// s-mailbox-44, -45; M-5): the sheet of a folder's own place — where to put
// it, what goes with it. Its own address, as New folder and Rename have one:
// the answers are a redirect and a page (C-5). A system folder is not moved
// (s-mailbox-43); a copy of it is.

const (
	mailMoveTitle      = "Move folder"
	mailCopyTitle      = "Copy folder"
	mailWhere          = "Where to put it"
	mailTopLevel       = "top level"
	mailThisFolder     = "this folder"
	mailFolderMoveNote = "Letters and folders inside go with it. Into another mailbox they arrive there before they leave this one."
	mailFolderCopyNote = "Letters and folders inside are copied with it."
	// mailFolderBudget bounds a folder carried into another mailbox: its
	// letters go one by one, and the proxy in front of the instance cuts a
	// request at 300 s.
	mailFolderBudget = 4 * time.Minute
)

// Why nothing was done, in the sheet's own words.
var (
	errMailFolderIntoItself = errors.New("web: a folder cannot go into itself")
	errMailFolderAlready    = errors.New("web: the folder is already there")
	errMailFolderNoSuch     = errors.New("web: the folder to put it in is not there")
)

// mailFolderSheetHref is the sheet of a folder's move or copy: the mailbox's
// label, the folder as its page names it, and where to put it when one is
// chosen.
func (s *Server) mailFolderSheetHref(kind string, m sealed.Mailbox, name, to string) string {
	q := url.Values{"mailbox": {m.Name()}, "folder": {folderSlug(name)}}
	if to != "" {
		q["to"] = []string{to}
	}
	return s.postQuery("/app/mail/"+kind, q)
}

func (s *Server) getMailMove(w http.ResponseWriter, r *http.Request) { s.mailFolderSheet(w, r, "move") }
func (s *Server) getMailCopy(w http.ResponseWriter, r *http.Request) { s.mailFolderSheet(w, r, "copy") }
func (s *Server) postMailMove(w http.ResponseWriter, r *http.Request) {
	s.postMailFolderSheet(w, r, "move")
}
func (s *Server) postMailCopy(w http.ResponseWriter, r *http.Request) {
	s.postMailFolderSheet(w, r, "copy")
}

// mailFolderSystem says whether the folder is a system one, which is not
// moved (s-mailbox-43).
func (s *Server) mailFolderSystem(sess *session.Session, kind string, m sealed.Mailbox, name string) bool {
	if kind != "move" {
		return false
	}
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	return systemRole(m, name, st) != ""
}

// mailFolderSheet answers the sheet of a folder's move or copy.
func (s *Server) mailFolderSheet(w http.ResponseWriter, r *http.Request, kind string) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, ok := s.mailFolderNamed(r, sess)
	if !ok || s.mailFolderSystem(sess, kind, m, name) {
		s.notFound(w, r)
		return
	}
	s.writeMailFolderSheet(w, r, sess, kind, m, name, r.URL.Query().Get("to"), false, nil)
}

// postMailFolderSheet does what the sheet asked: «Open the folder» shows the
// sheet again with that folder opened and nothing done; the main button moves
// or copies the folder, and the page of its new place answers.
func (s *Server) postMailFolderSheet(w http.ResponseWriter, r *http.Request, kind string) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, ok := s.mailFolderNamed(r, sess)
	if !ok || s.mailFolderSystem(sess, kind, m, name) {
		s.notFound(w, r)
		return
	}
	_ = readForm(r)
	to := r.PostFormValue("to")
	if _, open := r.PostForm["open"]; open {
		s.writeMailFolderSheet(w, r, sess, kind, m, name, to, true, nil)
		return
	}
	if failure := s.carryMailFolder(w, r, sess, kind, m, name, to); failure != nil {
		s.writeMailFolderSheet(w, r, sess, kind, m, name, to, false, failure)
	}
}

// carryMailFolder moves or copies the folder where to says — «home» or
// «home/Рассылки»: the top level of a mailbox or one of its folders — and
// answers with the page of the folder at its new place. *view.Notice — nothing
// was done, and the sheet says why.
func (s *Server) carryMailFolder(w http.ResponseWriter, r *http.Request, sess *session.Session, kind string, m sealed.Mailbox, name, to string) *view.Notice {
	nothing, verb := "Nothing was moved", "moved"
	if kind == "copy" {
		nothing, verb = "Nothing was copied", "copied"
	}
	refuse := func(why string) *view.Notice {
		return &view.Notice{Role: view.NoticeAlert, Title: text(nothing), Body: text(why)}
	}
	label, path, _ := strings.Cut(to, "/")
	dst, ok := mailboxByLabel(s.catalogOf(r.Context(), sess), label)
	if !ok {
		return refuse("Choose where to put the folder.")
	}
	dstFolder := folderOf(path)
	timeout := s.cfg.ProgressSourceTimeout
	if dst.ID != m.ID {
		timeout = mailFolderBudget
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })

	side, carried, target := dst, false, ""
	carry := func(from, to *mailbox.Conn) error {
		carried = true
		srcFolders, err := from.Folders()
		if err != nil {
			side = m
			return err
		}
		dstFolders, err := to.Folders()
		if err != nil {
			side = dst
			return err
		}
		if dstFolder != "" && !mailHasFolder(dstFolders, dstFolder) {
			side = dst
			return errMailFolderNoSuch
		}
		// A folder cannot go into itself or into what is inside it.
		if dst.ID == m.ID && (sameFolder(dstFolder, name) || strings.HasPrefix(dstFolder, name+string(mailFolderDelim(srcFolders)))) {
			return errMailFolderIntoItself
		}
		_, leaf := mailFolderPath(srcFolders, name)
		at, bad := mailFolderIn(dstFolders, dstFolder, leaf)
		if bad != nil {
			return bad
		}
		if dst.ID == m.ID && sameFolder(at, name) {
			return errMailFolderAlready
		}
		if kind == "copy" {
			err = mailbox.CopyFolderTo(from, to, name, at)
		} else {
			err = mailbox.MoveFolderTo(from, to, name, at)
		}
		if err != nil {
			side = dst
			return err
		}
		// The rail's folders and their counts change with it: read them now.
		folders, ferr := to.Folders()
		to.Note(folders, ferr)
		if from != to {
			folders, ferr = from.Folders()
			from.Note(folders, ferr)
		}
		target = at
		return nil
	}
	var err error
	if dst.ID == m.ID {
		err = s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error { return carry(c, c) })
	} else {
		// The destination is opened first: a mailbox that does not answer is
		// its own refusal, and nothing is read from the folder yet.
		err = s.boxes.Use(ctx, sess.ID(), dst, func(to *mailbox.Conn) error {
			inner := s.boxes.Use(ctx, sess.ID(), m, func(from *mailbox.Conn) error { return carry(from, to) })
			if inner != nil && !carried {
				side = m
			}
			return inner
		})
	}
	where := dst.Name()
	if dstFolder != "" {
		where += " / " + folderLabel(dst, dstFolder)
	}
	switch {
	case err == nil:
		sayOnNextPage(sess, "Folder “"+folderLabel(m, name)+"” "+verb+" to "+where+".")
		s.redirect(w, r, s.folderHref(dst, target))
		return nil
	case errors.Is(err, errMailFolderAlready):
		sayOnNextPage(sess, "Folder “"+folderLabel(m, name)+"” is already there.")
		s.redirect(w, r, s.folderHref(m, name))
		return nil
	case errors.Is(err, errMailFolderIntoItself):
		return refuse("A folder cannot go into itself or into a folder inside it.")
	case errors.Is(err, errMailFolderNoSuch):
		return refuse("The folder to put it in is not in " + dst.Name() + " any more.")
	}
	short, why := s.mailFailure(side, err)
	return &view.Notice{Role: view.NoticeAlert, Title: text(nothing), Body: text(string(short) + " " + string(why))}
}

// mailHasFolder says whether the mailbox holds a folder of that name that
// can be opened.
func mailHasFolder(folders []mailbox.Folder, name string) bool {
	for _, f := range folders {
		if !f.NoSelect && sameFolder(f.Name, name) {
			return true
		}
	}
	return false
}

// writeMailFolderSheet draws the sheet over the folder's list (s-mailbox-44:
// the icon, the title, where from; «Where to put it» with the tree of
// mailboxes and their folders; what goes with the folder; Move or Copy — the
// form's button —, «Open the folder» and Cancel). opened — the chosen folder
// is shown with the folders inside it, as «Open the folder» asks on a page
// without a script.
func (s *Server) writeMailFolderSheet(w http.ResponseWriter, r *http.Request, sess *session.Session, kind string, m sealed.Mailbox, name, to string, opened bool, failure *view.Notice) {
	title, verb, icon, note := mailMoveTitle, "Move", "i-move", mailFolderMoveNote
	if kind == "copy" {
		title, verb, icon, note = mailCopyTitle, "Copy", "i-dup", mailFolderCopyNote
	}
	tree := s.mailFolderTree(r.Context(), sess, kind, m, name, to, opened)
	confirm := view.Action{ID: "mail.folder." + kind + ".confirm", Label: text(verb), Method: "POST", Primary: true, Submits: true, Enabled: true}
	if tree.Chosen == "" {
		confirm.Enabled, confirm.Reason = false, text("Choose where to put the folder.")
	}
	form := s.plainForm(s.mailFolderSheetHref(kind, m, name, ""), "POST", csrfField(sess))
	form.Target = render.TargetSheet
	sheet := view.MailFolderMoveSheet{
		Title: text(title), Icon: icon, ID: "mail-" + kind + "-sheet",
		Subject: text("from " + m.Name() + " / " + folderLabel(m, name)),
		Rubric:  text(mailWhere),
		Tree:    tree,
		Note:    text(note),
		Failure: failure,
		Form:    form,
		Actions: []view.Action{confirm,
			{ID: "mail.folder.open", Label: "Open the folder", Method: "POST", Submits: true, Enabled: true},
			{ID: "mail.folder." + kind + ".cancel", Label: "Cancel", Href: s.route(s.folderHref(m, name)), Method: "GET", Enabled: true}},
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	sheet.Under = s.underOf(r, "", s.folderHref(m, name))
	s.writePage(w, r, http.StatusOK, sheet)
}

// mailFolderTree is the «Where to put it» of the sheet (s-mailbox-44, -45):
// every mailbox of the person — its top level and its folders —, a mailbox
// that did not answer off with its «no reply · 8 s», the folder itself off
// with «this folder». Chosen is the row to (when it is one of them), opened
// the folder whose folders inside it are shown.
func (s *Server) mailFolderTree(ctx context.Context, sess *session.Session, kind string, src sealed.Mailbox, srcName, chosen string, opened bool) view.MailFolderTree {
	tree := view.MailFolderTree{Field: "to"}
	label, path, _ := strings.Cut(chosen, "/")
	for _, m := range s.catalogOf(ctx, sess).Mailboxes {
		st, known := s.boxes.StateOf(sess.ID(), m.ID)
		if !known {
			// The session has not read this mailbox yet: its folders are read
			// now, as the rail reads them.
			readCtx, cancel := context.WithTimeout(ctx, s.cfg.ProgressSourceTimeout)
			err := s.boxes.Use(readCtx, sess.ID(), m, func(c *mailbox.Conn) error {
				folders, ferr := c.Folders()
				c.Note(folders, ferr)
				return ferr
			})
			cancel()
			if err != nil {
				s.boxes.NoteFailure(sess.ID(), m.ID, err)
			}
			st, _ = s.boxes.StateOf(sess.ID(), m.ID)
		}
		root := view.MailFolderTreeRow{ID: m.Name(), Label: text(m.Name()), Icon: "i-mail", Note: text(mailTopLevel),
			Href: s.mailFolderSheetHref(kind, src, srcName, m.Name())}
		if st.Err != nil && !st.Failed.Before(st.Read) {
			short, _ := s.mailFailure(m, st.Err)
			root.Off, root.Badge, root.Note, root.Href = true, short, "", ""
			tree.Rows = append(tree.Rows, root)
			continue
		}
		tree.Rows = append(tree.Rows, root)
		inside := ""
		if opened && label == m.Name() {
			inside = folderOf(path)
		}
		tree.Rows = append(tree.Rows, s.mailFolderRows(kind, src, srcName, m, st.Folders, inside)...)
	}
	for _, row := range tree.Rows {
		if row.ID == chosen && !row.Off {
			tree.Chosen = chosen
		}
	}
	return tree
}

// mailFolderRows are a mailbox's folders as rows of the sheet's tree: the
// special ones first in their order, the rest as the server lists them, a
// folder inside another under it — the folders inside the one opened with
// it. The folder the sheet moves or copies is off, with «this folder»; the
// folders inside it are not offered at all.
func (s *Server) mailFolderRows(kind string, src sealed.Mailbox, srcName string, m sealed.Mailbox, folders []mailbox.Folder, opened string) []view.MailFolderTreeRow {
	delim := string(mailFolderDelim(folders))
	type node struct {
		f    mailbox.Folder
		kids []*node
	}
	nodes := map[string]*node{}
	var order []*node
	for _, f := range folders {
		if f.NoSelect {
			continue
		}
		n := &node{f: f}
		nodes[f.Name] = n
		order = append(order, n)
	}
	var tops []*node
	for _, n := range order {
		parent, _ := mailFolderPath(folders, n.f.Name)
		if p := nodes[parent]; p != nil && parent != n.f.Name {
			p.kids = append(p.kids, n)
			continue
		}
		tops = append(tops, n)
	}
	role := func(f mailbox.Folder) string {
		if r := roleOf(m, f.Name); r != "" {
			return r
		}
		return announcedRole(f.Attrs)
	}
	rank := func(f mailbox.Folder) int {
		if _, i := specialOf(role(f)); i >= 0 {
			return i
		}
		return len(mailSpecials)
	}
	slices.SortStableFunc(tops, func(a, b *node) int { return rank(a.f) - rank(b.f) })
	var out []view.MailFolderTreeRow
	var walk func(ns []*node, depth int)
	walk = func(ns []*node, depth int) {
		for _, n := range ns {
			f := n.f
			if m.ID == src.ID && strings.HasPrefix(f.Name, srcName+delim) {
				continue // inside the folder itself: it cannot go there
			}
			_, leaf := mailFolderPath(folders, f.Name)
			label, icon := leaf, "i-file"
			if sp, i := specialOf(role(f)); i >= 0 {
				label, icon = sp.label, sp.icon
			}
			id := m.Name() + "/" + folderSlug(f.Name)
			row := view.MailFolderTreeRow{ID: id, Label: text(label), Icon: icon, Depth: depth, Href: s.mailFolderSheetHref(kind, src, srcName, id)}
			if m.ID == src.ID && sameFolder(f.Name, srcName) {
				row.Off, row.Badge, row.Href = true, text(mailThisFolder), ""
			}
			out = append(out, row)
			if opened != "" && (sameFolder(f.Name, opened) || strings.HasPrefix(f.Name, opened+delim)) {
				walk(n.kids, depth+1)
			}
		}
	}
	walk(tops, 1)
	return out
}
