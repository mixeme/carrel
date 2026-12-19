package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/provider/file"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// A letter's attachment into the files (carrel-mailbox.md M-8; s-mailbox-10):
// the part is streamed into a folder of the person's storage under the name
// the rule of S-20 gives it — the letter's day, its subject and the file's
// own name —, a taken name getting a number and nothing being overwritten.

// letterFileName is the name a letter's attachment takes in the files: the
// letter's day, its subject and the file's own name (M-8; S-20).
func letterAttachmentName(day time.Time, topic, original string) string {
	original = cleanFileName(original)
	ext := path.Ext(original)
	if ext == original || len(ext) > attachExtBytes || strings.Contains(ext, " ") {
		ext = ""
	}
	stem := strings.TrimSpace(strings.TrimSuffix(original, ext))
	if stem == "" {
		stem = "attachment"
	}
	head := day.Format("2006-01-02") + " "
	if t := cutName(cleanFileName(topic), attachTitleRunes, attachTitleBytes); t != "" {
		head += t + " — "
	}
	return cutName(head+stem, -1, attachNameBytes-len(ext)) + ext
}

// letterFreeName is the name the file takes in the folder: the one the rule
// gives it, or that name numbered — «правки (2).pdf» — when it is taken.
// It answers the number it had to take, 0 when the name was free. The
// folder, or the segments of it the server does not hold yet, is made first:
// the attachment folder is made on the first attachment, and a name chosen
// in settings before that is not there (review 15.12.2026, finding 39).
func letterFreeName(ctx context.Context, fc *fileCtx, base string) (string, int, error) {
	folder, err := fc.path(fc.segs, true)
	if err != nil {
		return "", 0, err
	}
	if _, err := fc.files.Stat(ctx, folder); file.NotFound(err) {
		for i := range fc.segs {
			p, _ := fc.path(fc.segs[:i+1], true)
			if err := fc.files.MkCol(ctx, p); err != nil && !dav.IsStatus(err, http.StatusMethodNotAllowed) {
				return "", 0, err
			}
		}
	} else if err != nil {
		return "", 0, err
	}
	entries, err := fc.files.List(ctx, folder)
	if err != nil {
		return "", 0, err
	}
	taken := map[string]bool{}
	for _, e := range entries {
		taken[strings.ToLower(e.Name)] = true
	}
	if !taken[strings.ToLower(base)] {
		return base, 0, nil
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if !taken[strings.ToLower(candidate)] {
			return candidate, n, nil
		}
	}
}

// filesNodeID is a node of the tree as its value: «connection/collection»,
// then the folder's segments. The collection's path is escaped, so that a
// path with a slash in it stays one part.
func filesNodeID(connID, colPath string, segs []string) string {
	id := connID + "/" + url.PathEscape(colPath)
	if len(segs) > 0 {
		id += "/" + strings.Join(segs, "/")
	}
	return id
}

// filesNodeOf takes a node's value apart.
func filesNodeOf(id string) (connID, colPath string, segs []string, ok bool) {
	connID, rest, ok := strings.Cut(id, "/")
	if !ok {
		return "", "", nil, false
	}
	escaped, in, _ := strings.Cut(rest, "/")
	colPath, err := url.PathUnescape(escaped)
	if err != nil {
		return "", "", nil, false
	}
	if in != "" {
		segs = strings.Split(in, "/")
	}
	return connID, colPath, segs, true
}

// filesInto is where a letter's attachment may be saved (s-mailbox-10): the
// storages of the person in the head's pick, and the folders of the one the
// address names — the folder of attachments when it is set, else the first
// storage — with the way to the chosen folder open. It answers the folder
// chosen and its label; how large the part is is attachmentSize's business.
func (s *Server) filesInto(r *http.Request, sess *session.Session, here, chosen string) (view.TargetPicker, view.FileTree, *fileCtx, string) {
	blob := s.catalogOf(r.Context(), sess)
	var picker view.TargetPicker
	var tree view.FileTree
	var fc *fileCtx
	label := ""
	// The folder of attachments is where such files usually go (S-20).
	if chosen == "" && blob.Attachments != nil {
		chosen = filesNodeID(blob.Attachments.AccountID, blob.Attachments.Path, blob.Attachments.Folder)
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	for _, conn := range blob.Connections {
		for _, col := range blob.CollectionsOf(conn.ID) {
			if col.Gone || !col.Has(view.KindFile) {
				continue
			}
			root := filesNodeID(conn.ID, col.Path, nil)
			opt := view.TargetOption{ID: root, Label: text(collectionLabel(col)), Stamp: s.storageStamp(blob, conn, col),
				Colour: catalogColour(col), Href: s.postQuery(here, url.Values{"to": {root}})}
			if col.ReadOnly {
				opt.ReadOnly, opt.Reason, opt.Href = true, "Read-only", ""
			}
			if chosen == "" && !col.ReadOnly {
				chosen = root
			}
			picker.Options = append(picker.Options, opt)
			if !strings.HasPrefix(chosen, root+"/") && chosen != root {
				continue
			}
			picker.Chosen = root
			c, ok := s.fileCollection(sess, conn.ID, col.Path)
			if !ok {
				continue
			}
			_, _, segs, _ := filesNodeOf(chosen)
			if col.ReadOnly {
				segs = nil
			}
			fc, label = c.at(segs), collectionLabel(col)
			if len(segs) > 0 {
				label = segs[len(segs)-1]
			}
			tree.Field, tree.Chosen = "to", chosen
			link := func(sgs []string) string { return filesNodeID(conn.ID, col.Path, sgs) }
			children := []view.FileTreeNode{}
			if prov, err := s.filesOf(conn); err == nil {
				children = s.folderLevel(ctx, prov, col.Path, nil, segs, link)
			}
			tree.Nodes = []view.FileTreeNode{{ID: root, Label: collectionLabel(col), Expanded: true, Children: children}}
		}
	}
	if fc == nil {
		return picker, tree, nil, ""
	}
	return picker, tree, fc, label
}

// attachmentSize is how large a letter's attachment is once decoded. The
// part is read and counted, not kept (S-17), and the number is kept with the
// session: the sheet «Save to files» asks for it, and the save that follows
// takes it from here instead of reading the part a second time (review
// 15.12.2026, finding 34). A letter's part never changes, so no version
// guards it.
func (s *Server) attachmentSize(ctx context.Context, sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, part mailbox.Part) (int64, error) {
	if n, ok := sess.Cache().GetPartSize(m.ID, name, uint32(uid), part.Key()); ok {
		return n, nil
	}
	var size int64
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		size, err = c.Stream(name, uid, part, io.Discard)
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if err != nil {
		return 0, err
	}
	sess.Cache().PutPartSize(m.ID, name, uint32(uid), part.Key(), size)
	return size, nil
}

// letterFilePart is the letter and the attachment an address names, read
// without the part's bytes.
func (s *Server) letterFilePart(r *http.Request, sess *session.Session, m sealed.Mailbox, name string, uid imap.UID, key string) (mailbox.One, mailbox.Part, error) {
	var one mailbox.One
	var part mailbox.Part
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		if one, err = c.Read(name, uid, 0); err != nil {
			return err
		}
		for _, p := range one.Parts {
			if p.Key() == key {
				part = p
			}
		}
		if part.Key() == "" {
			return mailbox.ErrNoPart
		}
		return nil
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	return one, part, err
}

// mailAttachmentFiles is the sheet «Save to files» of an attachment
// (s-mailbox-10): the storages and folders to choose from, and the name the
// file will take, numbered when that name is taken.
func (s *Server) getMailAttachmentFiles(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	letter := s.letterHref(m, name, uid)
	one, part, err := s.letterFilePart(r, sess, m, name, uid, r.PathValue("part"))
	if err != nil {
		if err == mailbox.ErrNoPart || err == mailbox.ErrNoLetter {
			s.notFound(w, r)
			return
		}
		short, _ := s.mailFailure(m, err)
		warnOnNextPage(sess, sentence(string(short))+": the attachment was not read.")
		s.redirect(w, r, letter)
		return
	}
	here := letter + "/attachments/" + part.Key() + "/files"
	picker, tree, fc, label := s.filesInto(r, sess, here, r.URL.Query().Get("to"))
	if fc == nil {
		s.notFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	size, err := s.attachmentSize(ctx, sess, m, name, uid, part)
	if err != nil {
		short, _ := s.mailFailure(m, err)
		warnOnNextPage(sess, sentence(string(short))+": the attachment was not read.")
		s.redirect(w, r, letter)
		return
	}
	base := letterAttachmentName(one.Date.In(s.timeFor(sess).tz), one.Topic, attachmentName(part))
	free, n, err := letterFreeName(ctx, fc, base)
	if err != nil {
		warnOnNextPage(sess, "The folder did not answer: the file was not saved.")
		s.redirect(w, r, letter)
		return
	}
	sheet := view.MailFilesSheet{Title: text("Save to files"), Icon: "i-file", Server: picker, Tree: tree,
		Aside: text(attachmentName(part) + " · " + string(formatSize(size))), Back: s.route(letter)}
	nameRow := view.FormRow{Name: "name", Label: "Saved as", Kind: view.InputText, Value: text(free), Mono: true, ReadOnly: true}
	if n > 0 {
		nameRow.HintRuns = view.Runs{{Text: text(fmt.Sprintf("(%d)", n)), Mark: view.RunStrong},
			{Text: text(": the name is taken in " + label + "; nothing is overwritten.")}}
	}
	sheet.Form = s.plainForm(here, "POST", csrfField(sess), nameRow)
	sheet.Form.Actions = []view.Action{
		{ID: "mail.files.save", Label: text("Save to " + label), Method: "POST", Primary: true, Enabled: true, Submits: true, Href: s.postQuery(here, nil)},
		{ID: "mail.files.cancel", Label: "Cancel", Method: "GET", Enabled: true, Href: s.route(letter)},
	}
	sheet.Under = s.underOf(r, letter, letter)
	s.writeMailSheet(w, r, sheet)
}

// postMailAttachmentFiles saves the attachment into the folder chosen: the
// part is streamed from the mailbox into the storage, never held in memory
// (S-17), under a name nothing else in the folder has.
func (s *Server) postMailAttachmentFiles(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	m, name, uid, ok := s.mailLetterOf(r, sess)
	if !ok {
		s.notFound(w, r)
		return
	}
	letter := s.letterHref(m, name, uid)
	one, part, err := s.letterFilePart(r, sess, m, name, uid, r.PathValue("part"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	here := letter + "/attachments/" + part.Key() + "/files"
	_, _, fc, label := s.filesInto(r, sess, here, r.FormValue("to"))
	if fc == nil {
		s.notFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.cfg.ProgressSourceTimeout)
	defer cancel()
	size, err := s.attachmentSize(ctx, sess, m, name, uid, part)
	if err != nil {
		warnOnNextPage(sess, "«"+attachmentName(part)+"» was not saved: the attachment was not read.")
		s.redirect(w, r, letter)
		return
	}
	base := letterAttachmentName(one.Date.In(s.timeFor(sess).tz), one.Topic, attachmentName(part))
	// One pipe: the mailbox writes the decoded part into it, the storage
	// reads it out. The connection stays held until the storage is done.
	pr, pw := io.Pipe()
	free := ""
	err = s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		// The name is chosen inside the connection's turn: two saves of one
		// attachment at once run one after the other, and a server that
		// ignores If-None-Match cannot have the second overwrite the first
		// (review 15.12.2026, finding 38).
		var err error
		if free, _, err = letterFreeName(ctx, fc, base); err != nil {
			return err
		}
		var target string
		if target, err = fc.path(append(slices.Clone(fc.segs), free), false); err != nil {
			return err
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err := streamInto(func(w io.Writer) (int64, error) { return c.Stream(name, uid, part, w) }, pw)
			_ = pw.CloseWithError(err)
		}()
		_, err = fc.files.UploadCreate(ctx, target, dav.Sized(dav.Typed(pr, part.Media), size))
		<-done
		return err
	})
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	if folder, ferr := fc.path(fc.segs, true); ferr == nil {
		forgetFolder(sess, fc.conn.ID, folder)
	}
	if err != nil {
		if free == "" {
			warnOnNextPage(sess, "The folder did not answer: nothing was saved.")
		} else {
			warnOnNextPage(sess, "«"+free+"» was not saved: "+sentence(strings.TrimPrefix(err.Error(), "file: ")))
		}
		s.redirect(w, r, letter)
		return
	}
	sayOnNextPage(sess, "Saved «"+free+"» to "+label+".")
	s.redirect(w, r, letter)
}

// streamInto runs the streaming of a foreign server's answer and turns a
// panic in it into the transfer's error: the goroutine that reads the
// response must not take the process down (S-21; review 15.12.2026,
// finding 35). The pipe is closed with the error, so the storage's upload
// fails and the letter says the file was not saved.
func streamInto(stream func(io.Writer) (int64, error), w io.Writer) (n int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("mailbox: the attachment stream failed: %v", r)
		}
	}()
	return stream(w)
}
