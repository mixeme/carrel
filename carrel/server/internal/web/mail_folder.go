package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// The section Mail (carrel-mailbox.md M-4, M-5; s-mailbox-1…5): the rail of
// the person's mailboxes with their folders and counts of unread letters, a
// folder's page of letters newest first, and what is done to the letters
// chosen — read, unread, important, moved. Off on the instance, every address
// of it answers as one that does not exist (mailboxesGate, M-2).

// The words of the section (s-mailbox-1…5).
const (
	mailTitle  = "Mail"
	mailNoBox  = "No mailbox connected yet"
	mailRubric = "Mailboxes"
	// mailNoBoxFolder is why New folder stands off before a mailbox is
	// connected (s-mailbox-2).
	mailNoBoxFolder = "Connect a mailbox first: a folder is made in one."
	mailAbout       = "Carrel keeps no copy of your mail. You need the address and a password — for Gmail, Yandex, Mail.ru and iCloud an app password from the account's security settings."
	mailMoveNote    = "Folders are made and renamed where the mailbox lives"
	mailNewest      = "newest first"
	// mailNoLetters, mailNoTopic and the refusals of the rail other than «no
	// reply» are Carrel's words: no frame draws them yet (to-typecase.md).
	mailNoLetters = "No letters in this folder."
	mailNoTopic   = "(no topic)"
	// inboxSlug is the inbox in an address: /app/mail/home/inbox (s-mailbox-1).
	inboxSlug = "inbox"
	// mailShownMax bounds how far «Show 50 more» opens a folder: never the
	// whole folder (M-5).
	mailShownPages = 20
)

// A special folder: its role, its name on the screens and its icon, in the
// order the rail puts them first (s-mailbox-1).
type mailSpecial struct {
	role  string
	label string
	icon  string
}

var mailSpecials = []mailSpecial{
	{"inbox", "Inbox", "i-inbox"}, {"drafts", "Drafts", "i-pencil"}, {"sent", "Sent", "i-send"},
	{"archive", "Archive", "i-archive"}, {"junk", "Spam", "i-spam"}, {"trash", "Trash", "i-trash"},
}

// roleOf is the role of a folder of the mailbox: the inbox by its name, the
// rest as the mailbox keeps them (announced or chosen, M-3); "" — none.
func roleOf(m sealed.Mailbox, name string) string {
	switch {
	case strings.EqualFold(name, "INBOX"):
		return "inbox"
	case name == "":
		return ""
	case name == m.Folders.Drafts:
		return "drafts"
	case name == m.Folders.Sent:
		return "sent"
	case isArchive(m, name):
		return "archive"
	case name == m.Folders.Trash:
		return "trash"
	case isJunk(m, name):
		return "junk"
	}
	return ""
}

// isJunk says whether a folder is the mailbox's spam: the one announced or
// chosen, or one named as every mail program names it («Junk», «Spam») when
// the server announced none — the rail shows it with the others (s-mailbox-1).
func isJunk(m sealed.Mailbox, name string) bool {
	return name == m.Folders.Junk || m.Folders.Junk == "" &&
		(strings.EqualFold(name, "Junk") || strings.EqualFold(name, "Spam"))
}

// isArchive is the archive by its name where the server announced none, as
// isJunk (s-mailbox-1: «Archive»); «Архив» is how the set names it.
func isArchive(m sealed.Mailbox, name string) bool {
	return name == m.Folders.Archive || m.Folders.Archive == "" &&
		(strings.EqualFold(name, "Archive") || strings.EqualFold(name, "Архив"))
}

func specialOf(role string) (mailSpecial, int) {
	for i, sp := range mailSpecials {
		if sp.role == role {
			return sp, i
		}
	}
	return mailSpecial{}, -1
}

// folderLabel is a folder as the screens name it: a special one by its role,
// the rest by the server's name.
func folderLabel(m sealed.Mailbox, name string) string {
	if sp, i := specialOf(roleOf(m, name)); i >= 0 {
		return sp.label
	}
	return name
}

// mailboxByLabel is the person's mailbox of a label, as the section's
// addresses name it (s-mailbox-1: /app/mail/home/inbox).
func mailboxByLabel(blob sealed.Blob, label string) (sealed.Mailbox, bool) {
	for _, m := range blob.Mailboxes {
		if m.Name() == label {
			return m, true
		}
	}
	return sealed.Mailbox{}, false
}

// folderHref is the page of a folder of a mailbox.
func (s *Server) folderHref(m sealed.Mailbox, name string) string {
	slug := url.PathEscape(name)
	if strings.EqualFold(name, "INBOX") {
		slug = inboxSlug
	}
	return "/app/mail/" + url.PathEscape(m.Name()) + "/" + slug
}

// folderOf is the folder an address names.
func folderOf(slug string) string {
	if strings.EqualFold(slug, inboxSlug) {
		return "INBOX"
	}
	return slug
}

// folderSlug is a folder as an address names it: the inbox by its slug, the
// rest by the name.
func folderSlug(name string) string {
	if sameFolder(name, "INBOX") {
		return inboxSlug
	}
	return name
}

// systemRole is the role that makes a folder a system one (s-mailbox-43):
// the role the mailbox keeps for it, or the one the server announced. "" —
// the person's own folder, which may be renamed and deleted.
func systemRole(m sealed.Mailbox, name string, st mailbox.State) string {
	if role := roleOf(m, name); role != "" {
		return role
	}
	for _, f := range st.Folders {
		if sameFolder(f.Name, name) {
			return announcedRole(f.Attrs)
		}
	}
	return ""
}

// mailFolderDelim is the character the server separates a folder from its
// parent with, as its LIST said; "/" where it said none.
func mailFolderDelim(folders []mailbox.Folder) rune {
	for _, f := range folders {
		if f.Delim != 0 {
			return f.Delim
		}
	}
	return '/'
}

// mailFolderPath is a folder's parent and its own name, by that character:
// "Стройка/Этап 1" → "Стройка", "Этап 1".
func mailFolderPath(folders []mailbox.Folder, name string) (string, string) {
	delim := string(mailFolderDelim(folders))
	if i := strings.LastIndex(name, delim); i >= 0 {
		return name[:i], name[i+len(delim):]
	}
	return "", name
}

// mailFolderNamed is the mailbox and the folder an address of a folder's own
// sheet names (/app/mail/rename, /app/mail/delete without letters,
// /app/mail/move, /app/mail/copy). False — it names none of the person's.
func (s *Server) mailFolderNamed(r *http.Request, sess *session.Session) (sealed.Mailbox, string, bool) {
	q := r.URL.Query()
	if q.Get("folder") == "" {
		return sealed.Mailbox{}, "", false
	}
	m, ok := mailboxByLabel(s.catalogOf(r.Context(), sess), q.Get("mailbox"))
	if !ok {
		return sealed.Mailbox{}, "", false
	}
	return m, folderOf(q.Get("folder")), true
}

// mailFolderOf is mailFolderNamed without a system folder, which is neither
// renamed nor deleted (s-mailbox-43).
func (s *Server) mailFolderOf(r *http.Request, sess *session.Session) (sealed.Mailbox, string, bool) {
	m, name, ok := s.mailFolderNamed(r, sess)
	if !ok {
		return sealed.Mailbox{}, "", false
	}
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	if systemRole(m, name, st) != "" {
		return sealed.Mailbox{}, "", false
	}
	return m, name, true
}

// mailOpen is the folder a page shows, and what reading it does beside the
// rail's counts: the page of letters, or a move done just before.
type mailOpen struct {
	box  sealed.Mailbox
	name string
	read func(*mailbox.Conn) error
}

// mailRail reads what the rail of Mail shows (M-4): each mailbox's folders
// with their counts, in parallel, one connection each. What the session read
// within CARREL_CACHE_COLLECTION_TTL is not asked again — a mailbox that did
// not answer within it neither, unless again names it (Retry, ?retry=office)
// or all is set (Refresh). open's read goes over the open mailbox's
// connection in the same turn. The answer is the boxes in the order they
// were connected.
func (s *Server) mailRail(ctx context.Context, sess *session.Session, blob sealed.Blob, open *mailOpen, again string, all bool) []view.MailRailBox {
	sid := sess.ID()
	sess.OnEnd("mailboxes", func() { s.boxes.End(sid) })
	ttl := s.cfg.CacheCollectionTTL
	var wg sync.WaitGroup
	for _, m := range blob.Mailboxes {
		st, known := s.boxes.StateOf(sid, m.ID)
		fresh := known && !all && again != m.Name() && (time.Since(st.Read) < ttl || time.Since(st.Failed) < ttl && st.Err != nil)
		isOpen := open != nil && open.box.ID == m.ID
		if fresh && !isOpen {
			continue
		}
		if fresh && st.Err != nil {
			continue // the open mailbox did not answer a moment ago: the page says so
		}
		wg.Add(1)
		go func(m sealed.Mailbox) {
			defer wg.Done()
			err := s.boxes.Use(ctx, sid, m, func(c *mailbox.Conn) error {
				if !fresh {
					folders, err := c.Folders()
					c.Note(folders, err)
					if err != nil {
						return err
					}
				}
				if isOpen && open.read != nil {
					return open.read(c)
				}
				return nil
			})
			if err != nil {
				var ie *imap.Error
				if !errors.As(err, &ie) || !isOpen {
					s.boxes.NoteFailure(sid, m.ID, err)
				}
			}
		}(m)
	}
	wg.Wait()
	var out []view.MailRailBox
	for _, m := range blob.Mailboxes {
		st, _ := s.boxes.StateOf(sid, m.ID)
		box := view.MailRailBox{ID: m.ID, Label: text(m.Name()), Colour: view.Colour(m.Colour)}
		if st.Err != nil && !st.Failed.Before(st.Read) {
			box.Failed, box.Why = s.mailFailure(m, st.Err)
			box.Retry = &view.Action{ID: "mailbox.retry", Label: "Retry", Href: "?" + url.Values{"retry": {m.Name()}}.Encode(), Method: "GET", Enabled: true}
			out = append(out, box)
			continue
		}
		box.Folders = s.railFolders(m, st.Folders, open)
		out = append(out, box)
	}
	return out
}

// railAddress is the mailbox's own name of a folder the rail shows: the
// archive and the junk by their configured names where the mailbox keeps
// them, so that the folder's role and its address agree.
func railAddress(m sealed.Mailbox, name string) string {
	switch {
	case m.Folders.Archive != "" && isArchive(m, name):
		return m.Folders.Archive
	case m.Folders.Junk != "" && isJunk(m, name):
		return m.Folders.Junk
	}
	return name
}

// folderKey is the name under which the mailbox keeps the folder the rail
// shows, and so the name its address opens.
func folderKey(m sealed.Mailbox, shown string) string {
	if names := m.Folders; names.Archive != "" && isArchive(m, shown) {
		return names.Archive
	}
	return railAddress(m, shown)
}

// announcedRole is the role a server announces for a folder by its
// attribute (RFC 6154), where the mailbox keeps none for it (M-3).
func announcedRole(attrs []imap.MailboxAttr) string {
	for _, a := range attrs {
		switch a {
		case imap.MailboxAttrDrafts:
			return "drafts"
		case imap.MailboxAttrSent:
			return "sent"
		case imap.MailboxAttrArchive:
			return "archive"
		case imap.MailboxAttrJunk:
			return "junk"
		case imap.MailboxAttrTrash:
			return "trash"
		}
	}
	return ""
}

// railFolders are a mailbox's folders in the rail (s-mailbox-1): the special
// ones first in their order, by their icons; the rest by the server's names
// in the order it listed them. A folder that cannot be opened is not there.
func (s *Server) railFolders(m sealed.Mailbox, folders []mailbox.Folder, open *mailOpen) []view.MailRailFolder {
	type ranked struct {
		rank int
		f    view.MailRailFolder
	}
	var rows []ranked
	for i, f := range folders {
		if f.NoSelect {
			continue
		}
		// The address opens the folder the rail names under the name the
		// mailbox itself keeps for it (folderKey).
		row := view.MailRailFolder{Action: view.Action{ID: "mail.folder", Label: text(f.Name), Icon: "i-file", Href: s.route(s.folderHref(m, folderKey(m, f.Name))), Method: "GET", Enabled: true}}
		// A special folder shows by its role, whichever way the role was
		// found (roleOf: announced, chosen, by its name) — among the
		// special ones, in their order (s-mailbox-1: Trash, Spam).
		role := roleOf(m, f.Name)
		if role == "" {
			role = announcedRole(f.Attrs)
		}
		rank := len(mailSpecials) + i
		if sp, at := specialOf(role); at >= 0 {
			row.Label, row.Icon, rank = text(sp.label), sp.icon, at
		} else if isArchive(m, f.Name) {
			// A folder named «Archive» the server announced no attribute
			// for is one too (isArchive): it goes where the role's would.
			sp, at := specialOf("archive")
			row.Label, row.Icon, rank = text(sp.label), sp.icon, at
		}
		row.On = open != nil && open.box.ID == m.ID && sameFolder(open.name, f.Name)
		if f.Counted && f.Unseen > 0 {
			n := f.Unseen
			row.Unread = &n
		}
		rows = append(rows, ranked{rank, row})
	}
	slices.SortStableFunc(rows, func(a, b ranked) int { return a.rank - b.rank })
	out := make([]view.MailRailFolder, len(rows))
	for i, r := range rows {
		out[i] = r.f
	}
	return out
}

func sameFolder(a, b string) bool {
	if strings.EqualFold(a, "INBOX") {
		return strings.EqualFold(b, "INBOX")
	}
	return a == b
}

// mailFailure is what the rail says of a mailbox that did not answer: short
// beside its label, whole in its hint (s-mailbox-1). A server that did not
// answer in time — «no reply» and how long it was waited for; the process's
// connections all taken; the password refused; else what the server said.
func (s *Server) mailFailure(m sealed.Mailbox, err error) (view.Text, view.Text) {
	at := fmt.Sprintf("%s:%d", m.IMAP.Host, m.IMAP.Port)
	secs := int(s.cfg.ProgressSourceTimeout.Round(time.Second) / time.Second)
	const rest = " Other mailboxes and the rest of Carrel work."
	var ie *imap.Error
	switch {
	case errors.Is(err, mailbox.ErrBusy):
		return text(fmt.Sprintf("waited · %d s", secs)), text(fmt.Sprintf("Carrel has as many mail connections open as it may; this mailbox waited %d s for one.", secs) + rest)
	case mailbox.TimedOut(err):
		return text(fmt.Sprintf("no reply · %d s", secs)), text(fmt.Sprintf("%s did not answer in %d s.", at, secs) + rest)
	case errors.Is(err, mailbox.ErrRefused):
		return "password refused", text(at + " refused the saved password: " + strings.TrimPrefix(err.Error(), mailbox.ErrRefused.Error()+": ") + ". Open Connections to update it.")
	case errors.Is(err, mailbox.ErrHasChildren):
		// Carrel's own refusal, before the server is asked: the folder and
		// everything in it stay.
		return "not deleted", text("The folder has folders inside it, so it was not deleted. Delete the folders inside it first." + rest)
	case errors.As(err, &ie):
		return "refused", text(at + " answered " + string(ie.Type) + " " + ie.Text + "." + rest)
	}
	return "did not answer", text(at + ": " + err.Error() + "." + rest)
}

// mailNav is the section Mail in the rail (s-mailbox-1): after Files, while
// people's mailboxes are on; its count — the unread letters in the inboxes of
// every mailbox, as this session last read them (no mailbox is asked for a
// page outside Mail, M-4); nil — none read yet.
func (s *Server) mailNav(sess *session.Session, blob sealed.Blob, open bool) (view.NavRow, bool) {
	if sess == nil || !s.mailboxesOn() {
		return view.NavRow{}, false
	}
	row := view.NavRow{Action: view.Action{ID: "nav.mail", Label: mailTitle, Icon: "i-mail", Href: s.route("/app/mail"), Method: "GET", Enabled: true, On: open}}
	known := s.boxes.Known(sess.ID())
	sum, any := 0, false
	for _, m := range blob.Mailboxes {
		for _, f := range known[m.ID].Folders {
			if f.IsInbox() && f.Counted {
				sum, any = sum+f.Unseen, true
			}
		}
	}
	if any {
		row.Count = &sum
	}
	return row, true
}

// mailShell is the shell of a page of the section: the rail of mailboxes and
// its foot — New folder of the mailbox the page shows and Connect a mailbox
// —, the nav with Mail open and its count. open is the mailbox the page
// shows: New folder makes its folder. With no mailbox yet New folder stands
// off and says why (s-mailbox-2): a folder is made in a mailbox.
func (s *Server) mailShell(sess *session.Session, blob sealed.Blob, title string, boxes []view.MailRailBox, open *sealed.Mailbox) view.Shell {
	sh := s.buildShell(sess, title)
	sh.Rail.Nav = s.navRows(sess, blob, "mail")
	sh.Rail.Mailboxes = boxes
	if len(blob.Mailboxes) == 0 {
		sh.Rail.Sections = []view.RailSection{{Account: mailRubric, State: view.CollectionOK, Note: mailNoBox}}
	}
	sh.Rail.Foot = []view.Action{s.newMailFolderAction(open), s.connectMailboxAction()}
	sh.Print = view.Print{Title: sh.Title}
	return sh
}

// newMailFolderAction is New folder of the rail's foot (s-mailbox-1): it
// opens the sheet of a folder to be made in the mailbox the page shows;
// with none yet it is off with its reason (s-mailbox-2).
func (s *Server) newMailFolderAction(open *sealed.Mailbox) view.Action {
	a := view.Action{ID: "mail.folder.new", Label: "New folder", Icon: "i-plus", Method: "GET"}
	if open == nil {
		// Off, with no address: nothing to ask for (C-7.2).
		a.Reason = text(mailNoBoxFolder)
		return a
	}
	a.Href, a.Enabled, a.Target = s.mailNewFolderHref(open.Name(), "", s.folderHref(*open, "INBOX")), true, "sheet"
	return a
}

// mailFolderMenu is the «⋯» of a folder's head (s-mailbox-40, -43): what
// can be done to the folder itself — New folder inside it, Download as
// .zip, Rename folder, Move, Copy, Delete folder last. Move and Copy open
// their sheets (s-mailbox-44, -45). Add to album the frames draw too: the
// server sends none of it until the album product exists. A system folder
// is not renamed, not moved and not deleted: the three stand off with the
// reason (s-mailbox-43).
func (s *Server) mailFolderMenu(m sealed.Mailbox, name, here string, st mailbox.State) []view.MenuItem {
	q := url.Values{"mailbox": {m.Name()}, "folder": {folderSlug(name)}}
	rename := view.Action{ID: "mail.folder.rename", Label: "Rename folder", Icon: "i-pencil", Href: s.postQuery("/app/mail/rename", q), Method: "GET", Target: "sheet", Enabled: true}
	del := view.Action{ID: "mail.folder.delete", Label: "Delete folder", Icon: "i-trash", Href: s.mailFolderDeleteHref(m, name), Method: "GET", Target: "sheet", Danger: true, Enabled: true}
	move := view.Action{ID: "mail.folder.move", Label: "Move", Icon: "i-move", Href: s.mailFolderSheetHref("move", m, name, ""), Method: "GET", Target: "sheet", Enabled: true}
	copy := view.Action{ID: "mail.folder.copy", Label: "Copy", Icon: "i-dup", Href: s.mailFolderSheetHref("copy", m, name, ""), Method: "GET", Target: "sheet", Enabled: true}
	if systemRole(m, name, st) != "" {
		why := text(folderLabel(m, name) + " is a system folder.")
		rename.Enabled, rename.Reason = false, why
		move.Enabled, move.Reason = false, why
		del.Enabled, del.Reason = false, why
	}
	return []view.MenuItem{
		{Action: view.Action{ID: "mail.folder.new.in", Label: "New folder", Icon: "i-plus", Href: s.mailNewFolderHref(m.Name(), folderSlug(name), here), Method: "GET", Target: "sheet", Enabled: true}},
		{Action: view.Action{ID: "mail.folder.download", Label: "Download as .zip", Icon: "i-download", Href: s.postQuery("/app/mail/eml", q), Method: "GET", Enabled: true}},
		{Action: rename},
		{Action: move},
		{Action: copy},
		{Separator: true, Action: del},
	}
}

func (s *Server) connectMailboxAction() view.Action {
	return view.Action{ID: "mailbox.connect", Label: "Connect a mailbox", Icon: "i-mail", Href: s.route("/app/settings/mailboxes/new"), Method: "GET", Enabled: true}
}

// getMail is the section without a folder: the first mailbox's inbox, or —
// no mailbox yet — what the mail of a mailbox is and how to connect one
// (s-mailbox-2).
func (s *Server) getMail(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.mailboxesGate(w, r)
	if !ok {
		return
	}
	blob := s.catalogOf(r.Context(), sess)
	if len(blob.Mailboxes) > 0 {
		s.redirect(w, r, s.folderHref(blob.Mailboxes[0], "INBOX"))
		return
	}
	page := view.MailFolderPage{Shell: s.mailShell(sess, blob, mailTitle, nil, nil),
		Subtitle: view.Runs{{Text: mailNoBox}}}
	connect := s.connectMailboxAction()
	connect.Icon, connect.Primary = "i-plus", true
	page.Empty = &view.Notice{Role: view.NoticeInfo, Body: mailAbout, Actions: []view.Action{connect}}
	s.writePage(w, r, http.StatusOK, page)
}

// mailShown is how many letters of the folder the address asks for: a page,
// or as far as «Show 50 more» opened it, never past mailShownPages pages.
func (s *Server) mailShown(r *http.Request) int {
	per := max(s.cfg.MailboxPage, 1)
	n, err := strconv.Atoi(r.URL.Query().Get("shown"))
	if err != nil || n < per {
		return per
	}
	return min(n, per*mailShownPages)
}

// getMailFolder is a folder of a mailbox (s-mailbox-1, -3, -5).
func (s *Server) getMailFolder(w http.ResponseWriter, r *http.Request) {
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
	s.writeMailFolder(w, r, sess, blob, m, folderOf(r.PathValue("folder")), nil)
}

// writeMailFolder answers the folder's page; notice, when given, stands over it:
// what the action just done came to.
func (s *Server) writeMailFolder(w http.ResponseWriter, r *http.Request, sess *session.Session, blob sealed.Blob, m sealed.Mailbox, name string, notice *view.Notice) {
	q := r.URL.Query()
	shown := s.mailShown(r)
	var got mailbox.Page
	var readErr error
	var uids []imap.UID
	read := false
	open := &mailOpen{box: m, name: name, read: func(c *mailbox.Conn) error {
		got, readErr = c.Page(name, shown)
		read = readErr == nil
		if read {
			// The page shows this letter and everything before it: a letter
			// with a bigger UID is one that comes later, and the watch of the
			// folder counts from here (M-4).
			for _, l := range got.Letters {
				uids = append(uids, l.UID)
			}
		}
		return readErr
	}}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	boxes := s.mailRail(ctx, sess, blob, open, q.Get("retry"), q.Get("refresh") != "")
	// The watch knows the page read the folder: what comes is counted from the
	// last letter it shows, not from a letter another tab left unseen.
	if read {
		s.boxes.ReadFolder(sess.ID(), m.ID, uids)
	}
	here := s.folderHref(m, name)
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	page := view.MailFolderPage{Shell: s.mailShell(sess, blob, folderLabel(m, name), boxes, &m), Menu: s.mailFolderMenu(m, name, here, st)}
	// Letters that come while the folder is open (M-4; s-mailbox-33): the
	// band of the page watches this stream while the tab is seen. Without
	// the live layer nothing watches it, and the page is read anew when
	// opened and by Refresh, as before.
	page.NoticesStream = s.postQuery(here+"/arrivals", url.Values{"shown": shownValue(q)})
	// The answer is the mailbox's own: how long ago it last answered is
	// the rail's to say, not this section's (Refresh.Answered).
	page.Top.Refresh.Action = view.Action{ID: "mail.refresh", Label: "Refresh", Icon: "i-refresh",
		Href: s.postQuery(here, url.Values{"shown": shownValue(q), "refresh": {"1"}}), Method: "GET", Enabled: true}
	if notice != nil {
		page.Notices = append(page.Notices, *notice)
	}
	write := view.Action{ID: "mail.write", Label: "Write", Icon: "i-pencil", Primary: true, Method: "GET"}
	if s.canSendLetters(sess) {
		write.Href, write.Enabled = s.route("/app/mail/compose"), true
	} else {
		write.Reason = "Sending letters is off on this instance."
	}
	page.Write = &write
	var unread *int
	for _, f := range st.Folders {
		if sameFolder(f.Name, name) && f.Counted {
			n := f.Unseen
			unread = &n
		}
	}
	sub := view.Runs{{Text: text(m.Name() + " · ")}, {Text: text(m.Address), Mark: view.RunMono}}
	if !read {
		page.NotRead = true
		err := readErr
		if err == nil {
			err = st.Err
		}
		short, why := s.mailFailure(m, err)
		page.Notices = append(page.Notices, view.Notice{Role: view.NoticeAlert, Title: text(m.Name() + ": " + string(short)), Body: why})
		page.Subtitle = sub
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	line := " · " + groupDigits(got.Total) + " " + strings.TrimPrefix(plural(got.Total, "letter"), strconv.Itoa(got.Total)+" ")
	if unread != nil {
		line += fmt.Sprintf(" · %s unread", groupDigits(*unread))
	}
	page.Subtitle = append(sub, view.Run{Text: text(line + " · " + mailNewest)})
	if got.Total == 0 {
		page.Empty = &view.Notice{Role: view.NoticeInfo, Body: mailNoLetters}
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	tf := s.timeFor(sess)
	chosen := map[string]bool{}
	for _, u := range q["letter"] {
		chosen[u] = true
	}
	var size int64
	for _, l := range got.Letters {
		uid := strconv.FormatUint(uint64(l.UID), 10)
		row := view.MailRow{UID: uid, Href: s.route(s.letterHref(m, name, l.UID)), From: text(l.From), Topic: text(l.Topic), Start: text(l.Start), Attached: l.Attached,
			Size: formatSize(l.Size), Date: tf.numStamp(l.Arrived), Unread: !l.Seen, Important: l.Flagged, Done: l.Deleted,
			Selected: chosen[uid]}
		if row.Topic == "" {
			row.Topic = mailNoTopic
		}
		op, label := "flag", "Mark as important"
		if l.Flagged {
			op, label = "unflag", "Important"
		}
		row.Flag = view.Action{ID: "mail.flag." + uid, Label: text(label), Icon: "i-flag", Method: "POST", Enabled: true, On: l.Flagged,
			Href: s.postQuery(here, url.Values{"op": {op}, "letter": {uid}, "shown": shownValue(q)})}
		if row.Selected {
			page.Selected++
			size += l.Size
		}
		page.Rows = append(page.Rows, row)
	}
	if page.Selected > 0 {
		page.SelectedSize = formatSize(size)
	}
	if len(got.Letters) < got.Total && shown < max(s.cfg.MailboxPage, 1)*mailShownPages {
		per := max(s.cfg.MailboxPage, 1)
		page.More = &view.Action{ID: "mail.more", Label: text(fmt.Sprintf("Show %d more", per)), Method: "GET", Enabled: true,
			Href: s.postQuery(here, url.Values{"shown": {strconv.Itoa(shown + per)}})}
	}
	s.selectionOf(&page, sess, m, name, here, q, got)
	s.writePage(w, r, http.StatusOK, page)
}

func shownValue(q url.Values) []string {
	if v := q.Get("shown"); v != "" {
		return []string{v}
	}
	return nil
}

// selectionOf is the folder's form of the letters chosen and the actions of
// its bar (s-mailbox-3, -4): read, unread, important, Move to with the
// mailbox's other folders, Archive, Spam, Trash where the mailbox has them
// and they are not the folder open.
func (s *Server) selectionOf(page *view.MailFolderPage, sess *session.Session, m sealed.Mailbox, name, here string, q url.Values, got mailbox.Page) {
	keep := url.Values{"shown": shownValue(q)}
	f := s.plainForm(here, "POST", csrfField(sess))
	// The selection form answers its ticks into main, asking the folder
	// with «shown» kept and no «letter» (Typecase's note 292).
	f.Target, f.Select = render.TargetMain, s.postQuery(here, keep)
	all := url.Values{"shown": shownValue(q)}
	for _, l := range got.Letters {
		all.Add("letter", strconv.FormatUint(uint64(l.UID), 10))
	}
	f.Actions = []view.Action{
		{ID: "mail.select.all", Label: "Select all", Icon: "i-selectall", Href: s.postQuery(here, all), Method: "GET", Enabled: true, Pick: "all"},
	}
	if page.Selected > 0 {
		f.Actions = append(f.Actions, view.Action{ID: "mail.select.clear", Label: "Clear selection", Icon: "i-close", Href: s.postQuery(here, keep), Method: "GET", Enabled: true, Pick: "none"})
	}
	page.Select, page.SelectField = &f, "letter"
	// An operation answers a redirect (303), not a fragment: it goes the
	// plain way and does not ask the zone of the selection form.
	op := func(id, label, icon, op string, extra url.Values) view.Action {
		v := url.Values{"op": {op}, "shown": shownValue(q)}
		for k, vs := range extra {
			v[k] = vs
		}
		return view.Action{ID: id, Label: text(label), Icon: icon, Href: s.postQuery(here, v), Method: "POST", Enabled: true, Submits: true, Plain: true}
	}
	hinted := func(a view.Action, hint string) view.Action {
		a.Hint = text(hint)
		return a
	}
	// The labels as the bar writes them, the hints as its titles and the
	// items of its «⋯» (s-mailbox-3).
	acts := []view.Action{
		hinted(op("mail.read", "Read", "i-mailopen", "read", nil), "Mark as read"),
		hinted(op("mail.unread", "Unread", "i-mail", "unread", nil), "Mark as unread"),
		hinted(op("mail.flag", "Important", "i-flag", "flag", nil), "Mark as important"),
	}
	move := view.Action{ID: "mail.move", Label: "Move to", Icon: "i-move", Method: "POST", Enabled: true}
	st, _ := s.boxes.StateOf(sess.ID(), m.ID)
	openRole := roleOf(m, name)
	var drafts *view.MenuItem
	for _, f := range st.Folders {
		role := roleOf(m, f.Name)
		if f.NoSelect || sameFolder(f.Name, name) || role == "archive" || role == "junk" || role == "trash" || role == "sent" {
			continue
		}
		it := view.MenuItem{Action: op("mail.move.to", folderLabel(m, f.Name), "i-file", "move", url.Values{"to": {f.Name}})}
		if sp, at := specialOf(role); at >= 0 {
			it.Icon = sp.icon
		}
		if role == "drafts" {
			drafts = &it // after the folders of the person's own (s-mailbox-4)
			continue
		}
		move.Arrow = append(move.Arrow, it)
	}
	if drafts != nil {
		move.Arrow = append(move.Arrow, *drafts)
	}
	if len(move.Arrow) == 0 {
		move.Enabled, move.Reason = false, text("There is no other folder to move to.")
	}
	acts = append(acts, move)
	for _, sp := range []struct{ role, id, label, icon, folder string }{
		{"archive", "mail.archive", "Archive", "i-archive", m.Folders.Archive},
		{"junk", "mail.spam", "Spam", "i-spam", m.Folders.Junk},
		{"trash", "mail.trash", "Trash", "i-trash", m.Folders.Trash},
	} {
		if openRole == sp.role {
			continue
		}
		if sp.folder == "" {
			// No Trash at all: the same button deletes, and the sheet says
			// so in plain words (s-mailbox-31).
			if sp.role == "trash" {
				acts = append(acts, hinted(op(sp.id, sp.label, sp.icon, "delete", nil), "Delete"))
			}
			continue
		}
		a := op(sp.id, sp.label, sp.icon, strings.TrimPrefix(sp.id, "mail."), nil)
		if sp.role == "trash" {
			a.Hint = "Move to Trash"
		}
		acts = append(acts, a)
	}
	if foreverFolder(m, name) {
		// In Trash and Spam letters go for good — with the confirmation that
		// says so and offers to take a copy along (s-mailbox-30).
		acts = append(acts, hinted(op("mail.delete", "Delete forever", "i-trash", "delete", nil), "Delete forever"))
	}
	page.Actions = acts
	page.MoveNote = mailMoveNote
}

// postMailFolder does what was pressed over the letters of a folder: a
// row's flag, or a button of the bar of the letters chosen (s-mailbox-1,
// -3, -4). Then the folder again; a move a server could not finish says so
// over it (s-mailbox-5).
func (s *Server) postMailFolder(w http.ResponseWriter, r *http.Request) {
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
	_ = readForm(r)
	name := folderOf(r.PathValue("folder"))
	var uids []imap.UID
	for _, v := range r.Form["letter"] {
		if n, err := strconv.ParseUint(v, 10, 32); err == nil && n > 0 {
			uids = append(uids, imap.UID(n))
		}
	}
	back := s.folderHref(m, name)
	if v := r.URL.Query().Get("shown"); v != "" {
		back += "?" + url.Values{"shown": {v}}.Encode()
	}
	op := r.URL.Query().Get("op")
	to := ""
	switch op {
	case "move":
		to = r.FormValue("to")
	case "archive":
		to = m.Folders.Archive
	case "spam":
		to = m.Folders.Junk
	case "trash":
		to = m.Folders.Trash
	case "read", "unread", "flag", "unflag":
	case "delete":
		// The confirmation of the deletion is its own sheet (s-mailbox-30,
		// -31): the letters chosen go with the address.
		if len(uids) == 0 {
			s.redirect(w, r, back)
			return
		}
		s.redirect(w, r, s.mailDeleteHref(m, name, uids, shownValue(r.URL.Query())))
		return
	default:
		s.redirect(w, r, back)
		return
	}
	if len(uids) == 0 || (op == "move" || op == "archive" || op == "spam" || op == "trash") && to == "" {
		s.redirect(w, r, back)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.ProgressSourceTimeout)
	defer cancel()
	var moved mailbox.Moved
	sess.OnEnd("mailboxes", func() { s.boxes.End(sess.ID()) })
	err := s.boxes.Use(ctx, sess.ID(), m, func(c *mailbox.Conn) error {
		var err error
		switch op {
		case "read", "unread":
			err = c.Flag(name, uids, imap.FlagSeen, op == "read")
		case "flag", "unflag":
			err = c.Flag(name, uids, imap.FlagFlagged, op == "flag")
		default:
			moved, err = c.Move(name, uids, to)
		}
		if err != nil {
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
	if moved == mailbox.MovedStruck {
		// s-mailbox-5: the letters copied and struck through where they are;
		// the clean-up of the folder is its own button, and its title names
		// the price — it also removes letters deleted in other mail programs
		// (the owner, 02.12.2026; note 251).
		r.URL.RawQuery = url.Values{"shown": shownValue(r.URL.Query())}.Encode()
		s.writeMailFolder(w, r, sess, blob, m, name, &view.Notice{Role: view.NoticeInfo, Icon: "i-move", Runs: view.Runs{
			{Text: "The letters are copied to "}, {Text: text(folderLabel(m, to)), Mark: view.RunStrong},
			{Text: text(". In " + folderLabel(m, name) + " they stay struck through: this server cannot remove only these — the clean-up also removes letters you deleted in other mail programs.")},
		}, Actions: []view.Action{{
			ID:      "mail.clean",
			Label:   text("Clean up " + folderLabel(m, name) + " now"),
			Hint:    "Also removes letters you deleted in other mail programs.",
			Method:  "GET",
			Enabled: true,
			Href:    s.mailCleanHref(m, name, shownValue(r.URL.Query())),
		}}})
		return
	}
	s.redirect(w, r, back)
}
