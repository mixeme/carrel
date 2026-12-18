package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/provider/file"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

// Writes to a file collection (S-17.1, S-17.3). An upload never overwrites: a
// taken name is a question in the transfer queue — Skip, Keep both, Overwrite
// this one — and so is a move or a copy onto one. The name is looked up
// before the conditional PUT: a server that ignores If-None-Match (SFTPGo,
// docs/servers.md, SV-8)
// would overwrite otherwise. An upload that asks keeps its file in the
// temporary directory until the answer or the end of the session.

// transfer is one row of the queue. It does not change once kept: an answer
// takes it out and keeps what came of it.
type transfer struct {
	id    string
	kind  string // upload, rename, move, copy
	state view.OpState
	note  string // why it failed, or what it did instead
	short string // why it failed in a few words, beside the name (s-files-24); empty — the note says it
	size  int64
	dir   bool

	// where it goes: a folder of a collection, the folders inside it a folder
	// upload adds (S-17.1), and the name
	account, col string
	folder       []string
	rel          []string
	name         string

	// was is the version of what stood at the name when the question about
	// it arose (its ETag; empty — the server gave none): «Replace» answers
	// about that version and no other (S-17.1).
	was string

	// what it moves: a member of a collection. An upload keeps nothing of
	// its file (S-17.3, the owner's decision of 19.10.2026): the answer to
	// its question brings the file again, body is that answer's while it is
	// placed.
	body               io.Reader
	srcAccount, srcCol string
	src                []string
	// mergedFrom is the folder a move merged out of (mergeFolder), which goes
	// once the answers have left nothing in it (А11).
	mergedFrom []string
}

// label is what the queue row says: the path inside the chosen folder for a
// folder upload, so two files of one name are told apart, and the name alone
// for everything else.
func (t *transfer) label() string {
	return strings.Join(append(slices.Clone(t.rel), t.name), "/")
}

func (t *transfer) ID() string    { return t.id }
func (t *transfer) Waiting() bool { return t.state == view.OpIdle }
func (t *transfer) Discard()      {}

func newTransfer(kind string, dest *fileCtx, name string) (*transfer, error) {
	id, err := user.NewTransferID()
	if err != nil {
		return nil, err
	}
	return &transfer{id: id, kind: kind, account: dest.conn.ID, col: dest.col.Path, folder: slices.Clone(dest.segs), name: name}, nil
}

func (t *transfer) marker() string {
	if t.kind == "upload" {
		return "upload"
	}
	return "op"
}

// transferQueue is the session's queue as the queue target shows it: every
// question, and the rows finished since it was last shown. No rows, no queue.
func (s *Server) transferQueue(sess *session.Session) *view.TransferQueue {
	rows := sess.ReadTransfers()
	if len(rows) == 0 {
		return nil
	}
	q := &view.TransferQueue{}
	counts := map[view.OpState]int{}
	kinds := map[string]bool{}
	var total int64
	sized := false
	var reasons []string
	for _, row := range rows {
		t, ok := row.(*transfer)
		if !ok {
			continue
		}
		counts[t.state]++
		kinds[t.kind] = true
		tr := view.TransferRow{Name: text(t.label()), State: t.state}
		if !t.dir {
			tr.Size = formatSize(t.size)
			total, sized = total+t.size, true
		}
		if t.state == view.OpDone {
			tr.Percent = 100
		}
		if t.note != "" {
			reasons = append(reasons, t.label()+": "+t.note)
		}
		// A row refused says why beside its name (s-files-24): in its own
		// few words where it has them, else as the note says it.
		if t.state == view.OpFailed {
			if tr.Reason = text(t.short); tr.Reason == "" {
				tr.Reason = text(t.note)
			}
		}
		if t.Waiting() {
			at := fileHref(t.account, t.col, t.marker(), t.folder, true)
			answer := func(id, label, value string) view.Action {
				return view.Action{
					ID: id, Label: text(label), Method: "POST", Enabled: true,
					Href: s.postQuery(at, url.Values{"transfer": {t.id}, "answer": {value}}),
				}
			}
			// The frame's words and order (s-files-2): Replace overwrites on
			// purpose, the one write without a precondition (S-17.1).
			tr.Question = &view.NameClash{Name: text(t.label()), Options: []view.Action{
				answer("transfer.both", "Keep both", "both"),
				answer("transfer.overwrite", "Replace", "overwrite"),
				answer("transfer.skip", "Skip", "skip"),
			}}
			if t.kind == "upload" {
				// An upload kept nothing of its file (S-17.3): one form of
				// the answer (Typecase's note 100) — Keep both and Replace
				// pick the file again in a field of their own, Skip sends
				// answer=skip.
				action := s.postQuery(at, url.Values{"transfer": {t.id}})
				form := s.plainForm(action, "POST", csrfField(sess))
				tr.Question.Form = &form
				tr.Question.Options[0].Href, tr.Question.Options[0].File = s.route(action), "keep"
				tr.Question.Options[1].Href, tr.Question.Options[1].File = s.route(action), "replace"
			}
		}
		q.Rows = append(q.Rows, tr)
	}
	// The head (s-files-2): while a row waits for an answer, which one the
	// queue stands at; when all are answered, how many were done.
	n := len(q.Rows)
	verb := [2]string{"Transferring", "Transferred"}
	if len(kinds) == 1 {
		for k := range kinds {
			verb = map[string][2]string{"upload": {"Uploading", "Uploaded"}, "move": {"Moving", "Moved"},
				"copy": {"Copying", "Copied"}, "rename": {"Renaming", "Renamed"}}[k]
		}
	}
	if waiting := counts[view.OpIdle]; waiting > 0 {
		q.Title = text(fmt.Sprintf("%s %d of %d", verb[0], n-waiting+1, n))
	} else {
		q.Title = text(fmt.Sprintf("%s %d of %d", verb[1], counts[view.OpDone], n))
	}
	if sized {
		q.Total = formatSize(total)
	}
	q.Note = text(strings.Join(reasons, " · "))
	return q
}

// Upload (C-5.5). The body is read as it arrives: the middleware read the
// fields in front of the first file for _csrf, and every file part goes to the
// server or, when its name is taken, to a temporary file for the question.

// uploadBody is a multipart upload whose files are still unread.
type uploadBody struct {
	fields url.Values
	mr     *multipart.Reader
	next   *multipart.Part // the first file part, opened; nil when none came
	remain int64           // what is left of a form's worth of fields (MaxFormBodyBytes)
	done   bool            // the closing boundary has already been consumed
}

// keep reads a part that is no file into the fields, within what is left of
// a form's worth of bytes: the fields in front of the first file, and the
// ones between files — a second field of files has the sizes of its own
// files in front of it, after the first field's files (Typecase's note 41:
// Files and Folder of one form). A field of files nothing was chosen in
// comes as such a part too, empty.
func (up *uploadBody) keep(part *multipart.Part) error {
	data, err := io.ReadAll(io.LimitReader(part, up.remain+1))
	if err != nil {
		return err
	}
	if up.remain -= int64(len(data)); up.remain < 0 {
		return &http.MaxBytesError{Limit: conf.MaxFormBodyBytes}
	}
	up.fields.Add(part.FormName(), string(data))
	return nil
}

type uploadKey struct{}

// isFileUpload reports whether r is a multipart POST that carries a file to a
// storage: the upload route, or an attachment to a record (S-20), which goes
// to the attachment folder when it is large. Its body has no cap of Carrel's
// (C-12): only the fields in front of the files are bounded.
func isFileUpload(r *http.Request) bool {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return false
	}
	seg := strings.Split(r.URL.EscapedPath(), "/")
	switch {
	case len(seg) >= 6 && seg[1] == "app" && r.URL.Query().Get("op") == "" &&
		(len(seg) == 7 && seg[6] == "edit" || len(seg) == 6 && seg[5] == "new"):
		return recordKinds[seg[2]].segment != ""
	case len(seg) >= 7 && seg[1] == "app" && seg[2] == "files" && seg[5] == "upload":
		return true
	case len(seg) == 7 && seg[1] == "app" && seg[6] == "edit" && r.URL.Query().Get("op") == "attach":
		return recordKinds[seg[2]].component != ""
	case len(seg) == 6 && seg[1] == "app" && seg[5] == "new" && r.URL.Query().Get("op") == "attach":
		// A new form's Attach sends the form with its file (attach_new.go).
		return recordKinds[seg[2]].component != ""
	case len(seg) == 5 && seg[1] == "app" && seg[2] == "settings" && seg[3] == "backup" && seg[4] == "restore":
		// An archive brought from this computer: as large as a copy is.
		return true
	case (len(seg) == 4 || len(seg) == 6) && seg[1] == "app" && seg[len(seg)-1] == "import" && recordKinds[seg[2]].segment != "":
		// A file to import, of any size (Р-73): read as it arrives.
		return true
	case len(seg) == 6 && seg[1] == "app" && seg[2] == "settings" && seg[3] == "backup" && seg[4] == "restore" && seg[5] == "match":
		// Restore of an archive from this computer brings the parts of the
		// collections chosen (Typecase's note 109).
		return true
	}
	return false
}

// readUploadFields reads the fields in front of the first file, a form's worth
// of bytes at most (MaxFormBodyBytes), and stops at that file.
func readUploadFields(r *http.Request) (*uploadBody, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	up := &uploadBody{fields: url.Values{}, mr: mr, remain: int64(conf.MaxFormBodyBytes)}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			up.done = true
			return up, nil
		}
		if err != nil {
			return nil, err
		}
		if part.FileName() != "" {
			up.next = part
			return up, nil
		}
		if err := up.keep(part); err != nil {
			return nil, err
		}
	}
}

func uploadOf(r *http.Request) (*uploadBody, error) {
	if up, ok := r.Context().Value(uploadKey{}).(*uploadBody); ok {
		return up, nil
	}
	return readUploadFields(r)
}

// countingReader counts what was read of an upload's body. The count is
// asked for when the upload has ended, and an upload that failed may have
// ended while the transport is still reading the body it was given — so it
// is counted atomically.
type countingReader struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func (s *Server) postFilesUpload(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openFiles(w, r, "upload")
	if !ok {
		return
	}
	if !c.dir {
		s.notFound(w, r)
		return
	}
	if id := r.URL.Query().Get("transfer"); id != "" {
		s.answerTransfer(w, r, c, "upload", id)
		return
	}
	if r.URL.Query().Get("op") == "taken" {
		s.takenNames(w, r, c)
		return
	}
	folder, _ := c.path(c.segs, true)
	if c.col.ReadOnly {
		s.answerUpload(w, r, c, readOnlyNotice)
		return
	}
	up, err := uploadOf(r)
	if err != nil {
		s.answerUpload(w, r, c, view.Notice{Role: view.NoticeAlert, Title: "Nothing was uploaded", Body: "The form did not carry a file."})
		return
	}
	n := 0
	made := map[string]bool{}
	for part := up.next; ; part = nil {
		if part == nil {
			if part, err = up.mr.NextPart(); err != nil {
				break
			}
		}
		if part.FileName() == "" {
			// A field between the files: the sizes of the files after it.
			if err = up.keep(part); err != nil {
				break
			}
			continue
		}
		n++
		if err := s.uploadOne(r, c, part, made, up.fields); err != nil {
			http.Error(w, "could not keep the upload", http.StatusInternalServerError)
			return
		}
	}
	forgetFolder(c.sess, c.conn.ID, folder)
	switch {
	case err != nil && err != io.EOF:
		s.answerUpload(w, r, c, view.Notice{Role: view.NoticeAlert, Title: "The upload broke off", Body: "What arrived before is in the queue. Upload the rest again."})
	case n == 0:
		s.answerUpload(w, r, c, view.Notice{Role: view.NoticeAlert, Title: "No file was chosen", Body: "Choose the files to upload and send the form again."})
	default:
		// An upload from the menu's sheet remembers its folder for the next
		// one (s-notes-11: «Change it here and the next upload from this
		// menu goes to the new one»).
		if r.URL.Query().Get("menu") != "" {
			key, _ := c.sess.DataKey()
			_ = s.users.SetUploadFolder(c.sess.AccountID(), key, sealed.AttachmentFolder{AccountID: c.conn.ID, Path: c.col.Path, Folder: c.segs})
		}
		s.answerUpload(w, r, c)
	}
}

// uploadOne sends one file part: straight to the server when its name is
// free, to a temporary file and a question when it is taken. The length goes
// with it when the page sent one (S-17.1). A folder upload names every part by
// its path inside the chosen folder, so the folders it needs are created
// first, and made keeps the ones this upload has already made. A taken name
// the page asked about before the files went (takenNames) carries its answer
// in fields, «taken.<name>» — keep or replace —, and goes with it at once.
func (s *Server) uploadOne(r *http.Request, c *fileCtx, part *multipart.Part, made map[string]bool, fields url.Values) error {
	ctx := r.Context()
	rel, name := uploadPath(partName(part))
	t, err := newTransfer("upload", c, name)
	if err != nil {
		return err
	}
	t.rel = rel
	defer func() { c.sess.KeepTransfer(t) }()
	if name == "" {
		t.name, t.state, t.note = part.FileName(), view.OpFailed, badNameNote
		return nil
	}
	target, err := c.path(append(append(slices.Clone(c.segs), rel...), name), false)
	if err != nil {
		t.state, t.note = view.OpFailed, badNameNote
		return nil
	}
	if err := s.makeFolders(ctx, c, rel, made); err != nil {
		t.state, t.note = view.OpFailed, folderNote(err)
		return nil
	}
	label := t.label()
	there, err := c.files.Stat(ctx, target)
	switch answer := fields.Get("taken." + label); {
	case err == nil && answer == "replace":
		// Replace was said of what stood there when the page asked: the
		// server is told the version (If-Match), and another one written
		// since is not this answer's to replace.
		t.was = there.ETag
		s.sendUpload(r, t, part, label, changedNote("upload"), func(body io.Reader) error {
			_, err := c.files.UploadReplace(ctx, target, body, there.ETag)
			return err
		})
	case err == nil && answer == "keep":
		// Keep both: the first free name with a number, as an answer in
		// the queue takes it.
		if t.name, err = s.freeName(ctx, c, rel, name); err == nil {
			target, err = c.path(append(append(slices.Clone(c.segs), rel...), t.name), false)
		}
		if err != nil {
			t.name, t.state, t.note = name, view.OpFailed, sentenceEnd(fileReason(err))
			return nil
		}
		s.sendUpload(r, t, part, label, takenNote(t.name), func(body io.Reader) error {
			_, err := c.files.UploadCreate(ctx, target, body)
			return err
		})
	case err == nil:
		// The name is taken: a question, and nothing of the file is kept
		// to answer it — not on Carrel's disk, not on the server (S-17.3,
		// the owner's decision of 19.10.2026). Skip writes nothing; Keep
		// both and Replace bring the file again with the answer.
		t.was = there.ETag
		if t.size, err = io.Copy(io.Discard, part); err != nil {
			t.state, t.note = view.OpFailed, interruptedNote(t.size)
			return nil
		}
		t.state = view.OpIdle
	case file.NotFound(err):
		s.sendUpload(r, t, part, label, takenWhileNote, func(body io.Reader) error {
			_, err := c.files.UploadCreate(ctx, target, body)
			return err
		})
	default:
		t.state, t.note = view.OpFailed, sentenceEnd(fileReason(err))
	}
	return nil
}

// sendUpload writes one file part with write, its length in front when the
// page sent one under label (S-17.1), and sets the row from what came of it;
// occupied is what the row says when the server found the name taken.
func (s *Server) sendUpload(r *http.Request, t *transfer, part *multipart.Part, label, occupied string, write func(io.Reader) error) {
	body := &countingReader{r: part}
	var send io.Reader = dav.Typed(body, uploadType(part, t.name))
	declared := declaredSize(r, label)
	if declared >= 0 {
		send = dav.Sized(send, declared)
	}
	err := write(send)
	t.size = body.n.Load()
	switch {
	case err == nil:
		t.state = view.OpDone
	case file.ErrOccupied(err):
		t.state, t.note = view.OpFailed, occupied
	case declared < 0 && needsLength(err):
		// S-17.1: the length was not sent and this server will not write
		// without one. Carrel does not keep the body to measure it — there
		// is no ceiling on a file — so it says so instead.
		t.state, t.note = view.OpFailed, needsSizeNote
		t.short = needsSizeShort // s-files-24
	default:
		t.state, t.note = view.OpFailed, sentenceEnd(fileReason(err))
	}
}

// takenNames answers, before an upload's files go, which of their names are
// taken where they would go (S-17.3; FileField.Taken, Typecase's note 100):
// the page sends the form's fields and a «name» for each file — its path
// inside a folder upload —, and gets the taken ones back as sent, a line
// each. Each folder is listed once; one not there yet takes no name. A
// read-only storage answers none: the upload is refused when it goes. An
// answer that is not 2xx lets the page send the files at once, and the
// queue asks after (uploadOne).
func (s *Server) takenNames(w http.ResponseWriter, r *http.Request, c *fileCtx) {
	up, err := uploadOf(r)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var out strings.Builder
	listed := map[string]map[string]bool{}
	for _, sent := range up.fields["name"] {
		rel, name := uploadPath(sent)
		if c.col.ReadOnly || name == "" || strings.ContainsAny(sent, "\r\n") {
			continue
		}
		key := strings.Join(rel, "/")
		there, ok := listed[key]
		if !ok {
			there = map[string]bool{}
			if folder, err := c.path(append(slices.Clone(c.segs), rel...), true); err == nil {
				entries, err := c.files.List(r.Context(), folder)
				if err != nil && !file.NotFound(err) {
					http.Error(w, "the folder could not be read", http.StatusBadGateway)
					return
				}
				for _, e := range entries {
					there[e.Name] = true
				}
			}
			listed[key] = there
		}
		if there[name] {
			out.WriteString(sent + "\n")
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, out.String())
}

// partName is the file name a part carries, whole. Part.FileName cuts the
// directory off it — RFC 7578 §4.2 tells a server not to use path information,
// and Go obeys — but a folder upload carries the path of each file inside the
// chosen folder there, and that path is the one thing it must keep (S-17.1).
// What to make of the name is uploadPath's business, not this one's.
func partName(part *multipart.Part) string {
	if _, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition")); err == nil {
		if name := params["filename"]; name != "" {
			return name
		}
	}
	return part.FileName()
}

// uploadPath takes a part's file name apart: a folder upload names every file
// by its path inside the chosen folder ("photos/2020/a.jpg"), a plain upload
// by its name alone. Browsers write that path with "/" and older ones with
// "\\"; an empty segment and "." carry nothing and go. ".." stays, to be
// refused where the address is built rather than normalised away in silence
// (S-17.4).
func uploadPath(filename string) (rel []string, name string) {
	sep := func(r rune) bool { return r == '/' || r == '\\' }
	segs := strings.FieldsFunc(filename, sep)
	kept := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg == "." {
			continue
		}
		kept = append(kept, seg)
	}
	if len(kept) == 0 {
		return nil, ""
	}
	// An address on the person's own machine is not a path inside the chosen
	// folder: a browser that sends "C:\fakepath\photo.jpg" for one file
	// means the name alone, and so does a name that starts at the root.
	if sep(rune(filename[0])) || strings.Contains(kept[0], ":") {
		return nil, kept[len(kept)-1]
	}
	return kept[:len(kept)-1], kept[len(kept)-1]
}

// makeFolders creates the folders a file's path inside the chosen folder needs,
// outermost first and once each per upload (S-17.1). A folder already there
// answers 405, which is not a failure: a folder upload sent twice writes into
// what is there rather than refusing the lot.
func (s *Server) makeFolders(ctx context.Context, c *fileCtx, rel []string, made map[string]bool) error {
	for i := range rel {
		p, err := c.path(append(slices.Clone(c.segs), rel[:i+1]...), true)
		if err != nil {
			return err
		}
		if made[p] {
			continue
		}
		switch err := c.files.MkCol(ctx, p); {
		case err == nil, dav.IsStatus(err, http.StatusMethodNotAllowed):
			made[p] = true
		default:
			return err
		}
	}
	return nil
}

// declaredSize is the length of a file the page sent in front of the files —
// "size.<name>", where the name is the path a folder upload gave the file —
// or -1 when nothing said. A body of unknown length goes out
// without a Content-Length, and some servers refuse that (S-17.1,
// docs/servers.md, SV-15); measuring it here would mean keeping the whole file,
// and there is no ceiling on one (C-12).
func declaredSize(r *http.Request, name string) int64 {
	up, err := uploadOf(r)
	if err != nil {
		return -1
	}
	return declaredSizeValues(up.fields, name)
}

func declaredSizeValues(fields url.Values, name string) int64 {
	for _, key := range []string{"size." + name, "size." + path.Base(name), "size"} {
		if v := fields.Get(key); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
				return n
			}
		}
	}
	return -1
}

// needsLength reports the refusals a server gives a body whose length it was
// not told: OpenCloud behind Apache answers 400 over HTTP/1.1 and 502 over
// HTTP/2 (docs/servers.md, SV-15).
func needsLength(err error) bool {
	return dav.IsStatus(err, http.StatusBadRequest) || dav.IsStatus(err, http.StatusBadGateway) ||
		dav.IsStatus(err, http.StatusLengthRequired)
}

// sentenceEnd is a reason as part of a longer line: without its full stop.
func sentenceEnd(s string) string {
	return strings.TrimSuffix(s, ".")
}

// The words of a row of the queue that did not go as asked (the owner's
// decision of 02.11.2026: direct and technically precise — the server's
// code and text, the numbers known, what became of the data).
const (
	badNameNote    = "invalid file name"
	needsSizeShort = "server requires the file size"
	needsSizeNote  = "The server accepts a file only with its size sent first; the page sent none. Turn on scripts or upload with another client"
	mergedNote     = "merged into the existing folder"
	takenWhileNote = "The name was taken during the upload; nothing overwritten. Upload again to choose"
)

// inLine is a refusal in the middle of a line: «no response from the
// server», a code as it is.
func inLine(reason string) string {
	r, n := utf8.DecodeRuneInString(reason)
	return string(unicode.ToLower(r)) + sentenceEnd(reason[n:])
}

// partialNote is a move or a copy of a folder that broke off after n
// entries: what was copied of a move stays a copy until the source goes, so
// the source is unchanged; a copy takes back what arrived.
func partialNote(kind string, n int, err error) string {
	if kind == "copy" {
		return "Copy failed after " + plural(n, "entry") + ": " + inLine(fileReason(err)) + ". Copied entries removed"
	}
	return "Move failed after " + plural(n, "entry") + ": " + inLine(fileReason(err)) + ". Source unchanged"
}

// folderNote is an upload whose folder could not be made.
func folderNote(err error) string {
	return "could not create its folder: " + inLine(fileReason(err))
}

// interruptedNote is an upload whose body stopped coming after n bytes.
func interruptedNote(n int64) string {
	return "upload interrupted after " + string(formatSize(n))
}

// takenNote is Keep both whose new name was taken too.
func takenNote(name string) string {
	return "New name «" + name + "» also taken; nothing overwritten"
}

// changedNote is Replace of a version that is no longer there.
func changedNote(kind string) string {
	verb := map[string]string{"upload": "Upload", "move": "Move", "copy": "Copy", "rename": "Rename"}[kind]
	if verb == "" {
		verb = "Send it"
	}
	return "The target changed while waiting for your answer; nothing overwritten. " + verb + " again to choose"
}

// overwriteNote is Replace the server would not do.
func overwriteNote(err error) string {
	return "Overwrite refused: " + inLine(fileReason(err))
}

// uploadType is the type the browser declared for a part, else the one its
// extension names.
func uploadType(part *multipart.Part, name string) string {
	if t := fileType("", part.Header.Get("Content-Type")); t != "" && t != "application/octet-stream" {
		return part.Header.Get("Content-Type")
	}
	if t := fileType(name, ""); t != "" {
		return t
	}
	return "application/octet-stream"
}

// answerUpload is the queue as a fragment (C-7.3), or the folder again for a
// plain form: its address after a success, the page with what went wrong
// otherwise. An upload from the folder's own bar brings the folder out of
// band (main): the file sent stands in its list at once, as the plain way's
// new page shows it; one from the sheet of the New menu (?menu=1) stands
// over another page, and the queue alone goes.
func (s *Server) answerUpload(w http.ResponseWriter, r *http.Request, c *fileCtx, notices ...view.Notice) {
	if render.WantsFragment(r) {
		q := s.transferQueue(c.sess)
		if q == nil {
			q = &view.TransferQueue{}
		}
		for _, n := range notices {
			q.Note = text(strings.TrimPrefix(string(q.Note)+" · "+string(n.Title)+". "+string(n.Body), " · "))
		}
		var extra []render.OOB
		if r.URL.Query().Get("menu") == "" {
			if page, ok := s.folderAfresh(r, c, c.segs); ok {
				page.Notices = append(page.Notices, notices...)
				extra = []render.OOB{{Target: render.TargetMain, Body: page}}
			}
		}
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetQueue, q, extra)
		return
	}
	if len(notices) == 0 {
		s.redirect(w, r, c.href("", c.segs, true))
		return
	}
	s.writeFolder(w, r, c, c.segs, "", url.Values{}, "", notices...)
}

// New folder (C-5.5): MKCOL of the name the form sends in the folder of the
// address. New folder of the bar and of the rail sends no name: the answer
// is the sheet that asks for it (s-files-23), and its form sends it. A
// refusal is the sheet again, with what was typed; a folder made, the folder.
func (s *Server) postFilesMkcol(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openFiles(w, r, "mkcol")
	if !ok {
		return
	}
	if !c.dir {
		s.notFound(w, r)
		return
	}
	// A read-only storage makes nothing, and its New folder stands off: a
	// request all the same is told so on the folder.
	if c.col.ReadOnly {
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, readOnlyNotice)
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	var failure *view.Notice
	if _, sent := r.PostForm["name"]; sent {
		if failure = s.makeFolder(r.Context(), c, name); failure == nil {
			s.redirect(w, r, c.href("", c.segs, true))
			return
		}
	}
	sheet := s.newFolderSheet(c, name, failure)
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// newFolderSheet is the sheet New folder of a folder's head and of the
// rail's foot opens (s-files-23): where the folder will be made, the field
// of its name with typed in it, why the last try made nothing, Create —
// the form's button — and Cancel, the folder.
func (s *Server) newFolderSheet(c *fileCtx, typed string, failure *view.Notice) view.FileOpSheet {
	create := s.route(c.href("mkcol", c.segs, true))
	name := view.FormRow{Name: "name", Label: "Name", Kind: view.InputText, Value: text(typed), Required: true}
	if len(c.segs) == 0 && failure == nil {
		// At the storage's root the folder is what links, devices and
		// backups are made on: its name is its address (s-profile-20).
		name.Hint = "A folder's name is its address: there is nothing else to ask."
	}
	form := view.Form{Action: create, Method: "POST", Target: render.TargetSheet,
		Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(c.sess), name}}}}
	form = focused(form, "name")
	return view.FileOpSheet{
		Op:      view.FileNewFolder,
		Title:   "New folder",
		Subject: text("in " + folderWhere(c.conn, c.segs)),
		Failure: failure,
		Form:    &form,
		Actions: []view.Action{
			{ID: "folder.new.create", Label: "Create", Href: create, Method: "POST", Primary: true, Enabled: true, Submits: true},
			{ID: "folder.new.cancel", Label: "Cancel", Href: s.route(c.href("", c.segs, true)), Method: "GET", Enabled: true},
		},
	}
}

// makeFolder is MKCOL of name in the folder c is at: nil when the folder is
// made, else why not. New folder of the bar and New folder of a tree (the
// move sheet, the upload picker) are this one step.
func (s *Server) makeFolder(ctx context.Context, c *fileCtx, name string) *view.Notice {
	switch {
	case c.col.ReadOnly:
		n := readOnlyNotice
		return &n
	case file.CheckName(name) != nil:
		return &view.Notice{Role: view.NoticeAlert, Title: "Nothing was created", Body: "A folder name cannot be empty, “.” or “..”, and cannot hold “/” or “\\”."}
	}
	folder, _ := c.path(c.segs, true)
	p, _ := c.path(append(slices.Clone(c.segs), name), true)
	err := c.files.MkCol(ctx, p)
	forgetFolder(c.sess, c.conn.ID, folder)
	switch {
	case err == nil:
	// It is already here because this very request put it here: the
	// guard sent the MKCOL twice after a connection died before the
	// answer. The folder is made, and saying otherwise sends the
	// person looking for a name that is taken by their own click.
	case landedOnTheFirstTry(err):
	case dav.IsStatus(err, http.StatusMethodNotAllowed):
		// The name is taken (s-files-13): said in one line, naming the
		// folder it is taken in, and whether a file or a folder holds it.
		what := "folder"
		if entries, lerr := c.files.List(ctx, folder); lerr == nil {
			if i := slices.IndexFunc(entries, func(e file.Entry) bool { return e.Name == name }); i >= 0 && !entries[i].Dir {
				what = "file"
			}
		}
		in := collectionLabel(c.col)
		if len(c.segs) > 0 {
			in = c.segs[len(c.segs)-1]
		}
		return &view.Notice{Role: view.NoticeAlert, Body: text("There is a " + what + " called «" + name + "» in " + in + " already. Choose another name.")}
	case dav.IsStatus(err, http.StatusConflict):
		return &view.Notice{Role: view.NoticeAlert, Title: "This folder is no longer there", Body: "The server has no folder to create it in. Nothing was created."}
	default:
		n := s.fileFailure(c, "The folder was not created", "MKCOL", p, err)
		return &n
	}
	return nil
}

// Operations (C-5.5): rename, move, copy and delete over names of one folder,
// one address with the named operation. Without go=1 the answer is the sheet,
// which says what will happen before it does; with it, the operation runs.
// A GET is only ever the sheet — a node of the tree chooses by its address
// (FileTreeNode.Href) — and runs, makes and answers nothing, go=1 or not.

func (s *Server) postFilesOp(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openFiles(w, r, "op")
	if !ok {
		return
	}
	q := r.URL.Query()
	if !c.dir {
		s.notFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		q.Del("go")
		q.Del("mkcol")
		q.Del("transfer")
	}
	// The tree of the sheet chooses a folder by the address of a node, or
	// with the form field to; the confirmed operation names it in its
	// address.
	if to := r.PostFormValue("to"); to != "" {
		q.Set("to", to)
	}
	// «Open the folder» of a sheet without scripts (note 61 of Typecase):
	// the same sheet with the folder ticked chosen and open, nothing done.
	if r.Method == http.MethodPost && r.PostFormValue("open") != "" {
		q.Del("go")
	}
	if id := q.Get("transfer"); id != "" {
		s.answerTransfer(w, r, c, "op", id)
		return
	}
	op := view.FileOp(q.Get("op"))
	// The names are those of the address and those ticked in the selection
	// form (FilesPage.Select): its fields «item».
	if r.Method == http.MethodPost {
		for _, name := range r.PostForm["item"] {
			if !slices.Contains(q["item"], name) {
				q.Add("item", name)
			}
		}
	}
	names := q["item"]
	if op != view.FileRename && op != view.FileMove && op != view.FileCopy && op != view.FileDelete {
		s.notFound(w, r)
		return
	}
	// A button of the selection form pressed over the wrong number of ticks
	// is told so on the folder.
	if reason := ""; len(names) == 0 || op == view.FileRename && len(names) != 1 {
		if reason = "Rename takes one item."; len(names) == 0 {
			reason = "Tick the files and folders first."
		}
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, view.Notice{Role: view.NoticeAlert, Title: "Nothing was done", Body: text(reason)})
		return
	}
	folder, _ := c.path(c.segs, true)
	entries, err := s.readFolder(r.Context(), c, folder, false)
	switch {
	case file.NotFound(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain)
		return
	}
	var items []file.Entry
	var missing []string
	for _, name := range names {
		if i := slices.IndexFunc(entries, func(e file.Entry) bool { return e.Name == name }); i >= 0 {
			if !slices.ContainsFunc(items, func(e file.Entry) bool { return e.Name == name }) {
				items = append(items, entries[i])
			}
		} else {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, view.Notice{
			Role:  view.NoticeAlert,
			Title: "Nothing was done",
			Body:  text("No longer in this folder: " + strings.Join(missing, ", ") + "."),
		})
		return
	}

	if q.Get("go") == "" {
		// New folder of the tree: MKCOL into the chosen folder, then the
		// same sheet with the new one chosen (s-files-4).
		var failure *view.Notice
		made := ""
		name := strings.TrimSpace(r.PostFormValue("name"))
		if q.Get("mkcol") != "" && (op == view.FileMove || op == view.FileCopy) {
			q.Del("mkcol")
			if dest, ok := s.destination(c, q); ok {
				if failure = s.makeFolder(r.Context(), dest, name); failure == nil {
					made = s.route(dest.href("", append(slices.Clone(dest.segs), name), true))
					q.Set("to", made)
				} else {
					// A refusal keeps the line of the name open (s-files-13).
					q.Set("new", "1")
				}
			}
		}
		sheet := s.opSheet(r, c, op, items, q)
		sheet.Failure = failure
		if failure != nil {
			keepTyped(sheet.Target, name)
		}
		if sheet.Target != nil {
			s.markTree(sheet.Target, c.blob, made)
		}
		if render.WantsFragment(r) {
			_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
			return
		}
		s.writePage(w, r, http.StatusOK, sheet)
		return
	}
	s.runOp(w, r, c, op, items, q)
}

// destination is the folder a move or a copy goes to: ?to= names it by its
// address, and the folder of the address is the default. A folder the
// catalog does not hold as a live file collection is no destination.
func (s *Server) destination(c *fileCtx, q url.Values) (*fileCtx, bool) {
	to := q.Get("to")
	if to == "" {
		return c.at(c.segs), true
	}
	return s.folderAddress(c.sess, to)
}

// folderAddress is the folder a href of the files section names — a node of
// the tree (C-6.7) — in a live file collection of the catalog.
func (s *Server) folderAddress(sess *session.Session, href string) (*fileCtx, bool) {
	dest, dir, ok := s.fileAddress(sess, href)
	if !ok || !dir {
		return nil, false
	}
	return dest, true
}

// fileAddress is the file or the folder a href of the files section names,
// in a live file collection of the catalog; dir says which.
func (s *Server) fileAddress(sess *session.Session, href string) (*fileCtx, bool, bool) {
	u, err := url.Parse(href)
	if err != nil || href == "" {
		return nil, false, false
	}
	escaped := u.EscapedPath()
	if s.basePath != "" {
		rest, ok := strings.CutPrefix(escaped, s.basePath)
		if !ok {
			return nil, false, false
		}
		escaped = rest
	}
	account, col, segs, dir, ok := parseFileAddress(escaped, "")
	if !ok {
		return nil, false, false
	}
	at, ok := s.fileCollection(sess, account, col)
	if !ok {
		return nil, false, false
	}
	at = at.at(segs)
	at.dir = dir
	return at, dir, true
}

// intoItself reports whether a folder would go under itself on its own
// server: a move there cannot happen, and a copy would never end.
func intoItself(c *fileCtx, e file.Entry, dest *fileCtx) bool {
	if !e.Dir || dest.conn.ID != c.conn.ID {
		return false
	}
	src, _ := c.path(append(slices.Clone(c.segs), e.Name), true)
	to, _ := dest.path(dest.segs, true)
	return strings.HasPrefix(to, src)
}

// moveBlock is why a move or a copy to dest cannot start, or "".
func moveBlock(c *fileCtx, op view.FileOp, items []file.Entry, dest *fileCtx) string {
	switch {
	case dest == nil:
		return "Choose a folder."
	case dest.col.ReadOnly:
		return "The chosen storage is read-only."
	case op == view.FileMove && c.col.ReadOnly:
		return readOnlyReason
	case op == view.FileMove && dest.conn.ID == c.conn.ID && dest.col.Path == c.col.Path && slices.Equal(dest.segs, c.segs):
		return "These items are already here."
	}
	for _, e := range items {
		if intoItself(c, e, dest) {
			return "A folder cannot go inside itself."
		}
	}
	return ""
}

var fileOpVerbs = map[view.FileOp]string{view.FileMove: "Move", view.FileCopy: "Copy", view.FileRename: "Rename", view.FileDelete: "Delete"}

// newFolder is New folder of a tree (s-files-4, s-notes-11) and the line it
// opens over the tree (s-files-13). New is a GET of the sheet at sheet with
// the query back and new=1, which answers it with the line open; the line
// is a POST of the field "name" to address with q, which makes the folder
// in dest, the chosen one, and answers the sheet with it chosen; its Cancel
// is the sheet with the line closed. open says the line stands now (new=1,
// or a refusal). New is closed with the reason where nothing can be made,
// and there is no line then.
func (s *Server) newFolder(tree *view.FileTree, dest *fileCtx, address string, q url.Values, sheet string, back url.Values, open bool) {
	a := &view.Action{ID: "files.tree.new", Label: "New folder", Icon: "i-plus", Method: "GET"}
	tree.New, tree.Name = a, nil
	switch {
	case dest == nil:
		a.Reason = "Choose a folder in the tree first."
		return
	case dest.col.ReadOnly:
		a.Reason = readOnlyReason
		return
	}
	q.Set("to", s.route(dest.href("", dest.segs, true)))
	create := s.postQuery(address, q)
	opened := cloneValues(back)
	opened.Set("new", "1")
	a.Enabled, a.Href = true, s.postQuery(sheet, opened)
	if !open {
		return
	}
	cancel := view.Action{ID: "files.tree.new.cancel", Label: "Cancel", Href: s.postQuery(sheet, back), Method: "GET", Enabled: true}
	tree.Name = &view.Form{Action: create, Method: "POST",
		Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(dest.sess),
			{Name: "name", Label: "Name of the new folder", Kind: view.InputText, Required: true}}}},
		Actions: []view.Action{{ID: "files.tree.new.create", Label: "Create", Href: create, Method: "POST", Primary: true, Enabled: true}, cancel}}
	*tree.Name = focused(*tree.Name, "name")
}

// markTree marks the attachment folder among the nodes of a tree and the
// one just made, fresh (s-notes-11: «attachment folder», «just created»).
// The fresh one stands first among the nodes beside it, whatever its name
// (s-notes-11: «2026-08» above «2026-07»); the others keep their order.
func (s *Server) markTree(tree *view.FileTree, blob sealed.Blob, fresh string) {
	attach := ""
	if a := blob.Attachments; a != nil {
		attach = s.route(fileHref(a.AccountID, a.Path, "", a.Folder, true))
	}
	var walk func(nodes []view.FileTreeNode)
	walk = func(nodes []view.FileTreeNode) {
		for i := range nodes {
			id := nodes[i].ID
			nodes[i].Attachments = !nodes[i].File && id == attach
			nodes[i].Fresh = fresh != "" && id == fresh
			walk(nodes[i].Children)
		}
		if i := slices.IndexFunc(nodes, func(n view.FileTreeNode) bool { return n.Fresh }); i > 0 {
			one := nodes[i]
			copy(nodes[1:i+1], nodes[:i])
			nodes[0] = one
		}
	}
	walk(tree.Nodes)
}

// wherePath is a chosen folder the way the head of a picker names it:
// «Documents / carrel / 2026-08».
func wherePath(c *fileCtx) view.Text {
	if c == nil {
		return ""
	}
	return text(folderWhere(c.conn, c.segs))
}

// keepTyped opens the line of New folder again with the name a refusal
// turned down (s-files-13).
func keepTyped(tree *view.FileTree, name string) {
	if tree == nil || tree.Name == nil {
		return
	}
	for i, r := range tree.Name.Sets[0].Rows {
		if r.Name == "name" {
			tree.Name.Sets[0].Rows[i].Value = text(name)
		}
	}
}

// opSheet says what an operation will do before it runs: the names, where they
// go, and — between storages — that files travel through Carrel (S-17.1).
func (s *Server) opSheet(r *http.Request, c *fileCtx, op view.FileOp, items []file.Entry, q url.Values) view.FileOpSheet {
	sheet := view.FileOpSheet{Op: op, Title: text(fileOpVerbs[op] + " " + plural(len(items), "item"))}
	if op == view.FileRename {
		sheet.Title = "Rename"
	}
	// A move and a copy say where from (s-files-4); a rename and a deletion
	// say where the item is (s-files-21, -22).
	sheet.Subject = text(folderWhere(c.conn, c.segs))
	if op == view.FileMove || op == view.FileCopy {
		sheet.Subject = "from " + sheet.Subject
	}
	names := make([]string, len(items))
	for i, e := range items {
		names[i] = e.Name
		sheet.Items = append(sheet.Items, text(e.Name))
	}
	run := url.Values{"op": {string(op)}, "item": names, "go": {"1"}}
	// Move, Copy and Rename are the sheet's primary button
	// (s-files-4, s-files-11, s-files-21); the deletion's is destructive
	// (s-files-22).
	confirm := view.Action{ID: "file." + string(op) + ".confirm", Method: "POST", Primary: op != view.FileDelete, Enabled: true}
	switch op {
	case view.FileRename:
		// The new name is the form's field "name".
		confirm.Label = "Rename"
		confirm = writeAction(c, confirm)
		// Published links follow it (Б42, server v0.2.410); notes and events
		// keep the old address (s-files-21). A folder at the storage's root
		// is what links, devices and backups were made on (s-profile-18).
		sheet.Warning = line("Notes and events that point at it will not find it under the new name.")
		if len(c.segs) == 0 && len(items) == 1 && items[0].Dir {
			sheet.Warning = line("Links, devices and backups lose the old address.")
		}
	case view.FileDelete:
		confirm.Label, confirm.Danger = "Delete", true
		for _, e := range items {
			run.Add("etag", e.ETag)
		}
		confirm = writeAction(c, confirm)
		// One folder is its own sheet (s-files-27): the head names it by the
		// way to it from the storage's root — a folder at the root by its
		// name (s-profile-19 = s-files-27, task 306).
		if len(items) == 1 && items[0].Dir {
			sheet.Title = "Delete folder"
			sheet.Subject = text(strings.Join(append(slices.Clone(c.segs), items[0].Name), " / "))
		}
		sheet.Alert, sheet.Warning = deletionWords(items)
		sheet.References = s.deletionRefs(c, items)
	default:
		// «Move» and «Copy», not «Move here» (the owner's word of
		// 09.10.2026; the frames still say «here» — Typecase's task 147).
		confirm.Label = "Move"
		if op == view.FileCopy {
			confirm.Label = "Copy"
		}
		dest, ok := s.destination(c, q)
		if !ok {
			dest = nil
		}
		// The head chooses the server (s-files-4): the one asked for by the
		// address, else the chosen folder's. Another server asked for,
		// nothing of it is chosen yet.
		server := s.treeServer(c.blob, dest, q.Get("server"), false)
		if dest != nil && dest.conn.ID != server {
			dest = nil
		}
		sheet.Servers = s.fileServers(c.sess, c.blob, server, false, func(id string) string {
			return s.postQuery(c.href("op", c.segs, true), url.Values{"op": {string(op)}, "item": names, "server": {id}})
		})
		sheet.Target = s.fileTree(r.Context(), c, dest, server)
		linkTree(sheet.Target, func(id string) string {
			return s.postQuery(c.href("op", c.segs, true), url.Values{"op": {string(op)}, "item": names, "to": {id}})
		})
		// The folder the items are in says so whichever node is chosen, in
		// a copy as in a move (s-files-4, -11, -13, -25; the owner's
		// decision of 31.10.2026, Typecase's note 152, task 248).
		hereTree(sheet.Target, s.route(c.href("", c.segs, true)))
		back := url.Values{"op": {string(op)}, "item": names}
		if dest != nil {
			back.Set("to", s.route(dest.href("", dest.segs, true)))
		} else {
			back.Set("server", server)
		}
		s.newFolder(sheet.Target, dest, c.href("op", c.segs, true), url.Values{"op": {string(op)}, "item": names, "mkcol": {"1"}},
			c.href("op", c.segs, true), back, q.Get("new") != "")
		// The sheet is a form (s-files-4): a node is a tick of its field
		// «to», and the button sends it. What cannot be done is switched
		// off (the owner's rule of 09.10.2026): the button stands off, with
		// why, while the folder chosen cannot be the destination — a node's
		// address (Href) is the sheet with that node chosen, and the button
		// as it is for it.
		sheet.Target.Field = "to"
		confirm.Submits = true
		if reason := moveBlock(c, op, items, dest); reason != "" {
			confirm.Enabled, confirm.Reason = false, text(reason)
		} else {
			run.Set("to", s.route(dest.href("", dest.segs, true)))
		}
		// Only what the person would not think of (Р-77): that a file is
		// downloaded and uploaded again (s-files-11, -12). A move inside
		// one storage says nothing (s-files-4, -13).
		switch {
		case op == view.FileCopy:
			sheet.Warning = line("Each file is downloaded and uploaded again, even on one server.")
		case dest != nil && dest.conn.ID != c.conn.ID:
			sheet.Warning = line("Each file is downloaded and uploaded again.")
		}
	}
	address := s.postQuery(c.href("op", c.segs, true), run)
	if confirm.Enabled {
		confirm.Href = address
	}
	// The form stands while the button is off too: its address is the
	// operation's, the destination the field.
	if op == view.FileMove || op == view.FileCopy {
		sheet.Form = &view.Form{Action: address, Method: "POST", Target: render.TargetSheet,
			Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(c.sess)}}}}
	}
	// The new name is the form's field: without it Rename has nothing to
	// send (U-8). It starts as the name there now.
	if op == view.FileRename && confirm.Enabled {
		form := view.Form{Action: confirm.Href, Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{csrfField(c.sess),
			{Name: "name", Label: "Name", Kind: view.InputText, Value: text(items[0].Name), Required: true}}}}}
		form = focused(form, "name")
		sheet.Form = &form
	}
	sheet.Actions = []view.Action{confirm}
	if op == view.FileMove || op == view.FileCopy {
		// The second button of the form on a page without scripts
		// (s-files-4, -13): it sends the folder ticked and asks for the
		// sheet with it open. With a script a node opens by itself.
		sheet.Actions = append(sheet.Actions, view.Action{ID: "file.op.open", Label: "Open the folder", Method: "POST", Submits: true, Enabled: true})
	}
	sheet.Actions = append(sheet.Actions, view.Action{ID: "file.op.cancel", Label: "Cancel", Href: s.route(c.href("", c.segs, true)), Method: "GET", Enabled: true})
	return sheet
}

// deletionWords are the deletion's alarm — that there is no copy, after
// that what is in a folder goes too, since the screen does not show it — and
// that nobody looked for the files among the records (s-files-22, -27).
func deletionWords(items []file.Entry) (alert, warning view.Runs) {
	const noCopy = "Carrel keeps no copy: this cannot be undone."
	folders := 0
	for _, e := range items {
		if e.Dir {
			folders++
		}
	}
	switch {
	case len(items) == 1 && folders == 1:
		return line("Everything in it goes too. " + noCopy), line("Notes or events may hold files from it as attachments: Carrel does not look through the records.")
	case len(items) == 1:
		return line(noCopy), line("Notes or events may hold it as an attachment: Carrel does not look through the records.")
	case folders == 1:
		alert = line("Everything in the folder goes too. " + noCopy)
	case folders > 1:
		alert = line("Everything in the folders goes too. " + noCopy)
	default:
		alert = line(noCopy)
	}
	return alert, line("Notes or events may hold them as attachments: Carrel does not look through the records.")
}

// fileTree is where a move or a copy can go (C-6.7): every live file
// collection of the catalog as a root, read-only ones shown and marked, and
// the folders on the way to the chosen one opened, one PROPFIND a level.
func (s *Server) fileTree(ctx context.Context, c *fileCtx, chosen *fileCtx, server string) *view.FileTree {
	return s.tree(ctx, c.blob, chosen, "", false, 0, server)
}

// treeCollection says whether a collection of the catalog stands in a tree:
// a live file collection — and, in a tree a file is chosen from, not a
// subscribed folder.
func treeCollection(blob sealed.Blob, col sealed.Collection, files bool) bool {
	_, ok := blob.Connection(col.AccountID)
	return ok && !col.Gone && col.Has(view.KindFile) && !(files && col.Feed)
}

// treeServer is the server a sheet's tree shows (s-files-4: the pick of the
// head): the one the address asks for, when it has storages; else the
// chosen folder's; else the first that has any.
func (s *Server) treeServer(blob sealed.Blob, chosen *fileCtx, asked string, files bool) string {
	first := ""
	for _, col := range blob.Collections {
		if !treeCollection(blob, col, files) {
			continue
		}
		if col.AccountID == asked {
			return asked
		}
		if first == "" {
			first = col.AccountID
		}
	}
	if chosen != nil {
		return chosen.conn.ID
	}
	return first
}

// fileServers are the servers the head of a sheet chooses among: every
// connection with a storage in the tree, in the catalog's order, the one
// shown on, the others the sheet's address with them (href).
func (s *Server) fileServers(sess *session.Session, blob sealed.Blob, on string, files bool, href func(id string) string) []view.FileServer {
	var out []view.FileServer
	seen := map[string]bool{}
	for _, col := range blob.Collections {
		if !treeCollection(blob, col, files) || seen[col.AccountID] {
			continue
		}
		seen[col.AccountID] = true
		conn, _ := blob.Connection(col.AccountID)
		// Every server is a link to the same sheet over it, the open one
		// too (s-files-26, note 83 of Typecase); one whose last answer this
		// session was a refusal is off with why — unless it is the open one.
		srv := view.FileServer{Label: text(connLabel(conn)), On: conn.ID == on, Href: href(conn.ID)}
		if !srv.On && lastRefused(sess, blob, conn.ID) {
			srv.Href, srv.Reason = "", text(connLabel(conn)+" did not answer.")
		}
		out = append(out, srv)
	}
	return out
}

// lastRefused is whether the newest answer of a server this session read
// was a refusal: none of its collections answered after it.
func lastRefused(sess *session.Session, blob sealed.Blob, account string) bool {
	if sess == nil {
		return false
	}
	var answered, refused time.Time
	for _, col := range blob.CollectionsOf(account) {
		if r, ok := sess.ReadingOf(account, col.Path); ok {
			if r.At.After(answered) {
				answered = r.At
			}
			if r.Refused.After(refused) {
				refused = r.Refused
			}
		}
	}
	return refused.After(answered)
}

// sourceTree is the tree a file is chosen from (From Files of Attach): the
// same roots and folders, and the files of every folder opened after its
// folders. A read-only storage is a source like any other, so nothing in it
// is closed; a subscribed folder is no source (postAttachFile) and is not
// shown. name is the file chosen in the folder at, "" when none is. Each
// file says its size and, by limit — the most a record holds inside (S-20)
// — whether it would go inside the record or as a link (s-files-16).
func (s *Server) sourceTree(ctx context.Context, blob sealed.Blob, at *fileCtx, name string, limit int64, server string) *view.FileTree {
	return s.tree(ctx, blob, at, name, true, limit, server)
}

// tree is the storages of one server — the one the head of the sheet
// chooses (s-files-4) — as roots, which therefore do not name it.
func (s *Server) tree(ctx context.Context, blob sealed.Blob, chosen *fileCtx, name string, files bool, limit int64, server string) *view.FileTree {
	tree := &view.FileTree{}
	var cols []sealed.Collection
	for _, col := range blob.Collections {
		if treeCollection(blob, col, files) && col.AccountID == server {
			cols = append(cols, col)
		}
	}
	// A server's one storage is the server (S-6, Typecase's note 244): the
	// tree is its folders, «Documents», «Public» (s-files-4, -16), not a
	// node «Files» above them.
	if len(cols) == 1 {
		col := cols[0]
		conn, _ := blob.Connection(col.AccountID)
		at := chosen
		if at == nil || at.conn.ID != conn.ID || at.col.Path != col.Path {
			at = nil
			if p, err := s.fileProvider(conn); err == nil {
				at = &fileCtx{blob: blob, conn: conn, col: col, files: p, dir: true, root: fileRoot(conn, col)}
			}
		}
		if at != nil {
			tree.Nodes = s.treeLevel(ctx, at, nil, files, limit)
		}
	}
	for _, col := range cols {
		if len(cols) == 1 {
			break
		}
		conn, _ := blob.Connection(col.AccountID)
		node := view.FileTreeNode{
			ID:       s.route(fileHref(conn.ID, col.Path, "", nil, true)),
			Label:    collectionLabel(col),
			ReadOnly: col.ReadOnly && !files,
		}
		if chosen != nil && chosen.conn.ID == conn.ID && chosen.col.Path == col.Path {
			node.Expanded, node.Children = true, s.treeLevel(ctx, chosen, nil, files, limit)
		}
		tree.Nodes = append(tree.Nodes, node)
	}
	switch {
	case chosen != nil && name != "":
		tree.Chosen = s.route(chosen.href("", append(slices.Clone(chosen.segs), name), false))
	case chosen != nil:
		tree.Chosen = s.route(chosen.href("", chosen.segs, true))
	}
	return tree
}

// hereTree marks the node of the folder the items of a move or a copy are
// in (FileTreeNode.Here, «the items are here»), wherever it stands.
func hereTree(tree *view.FileTree, id string) {
	var walk func(nodes []view.FileTreeNode)
	walk = func(nodes []view.FileTreeNode) {
		for i := range nodes {
			nodes[i].Here = !nodes[i].File && nodes[i].ID == id
			walk(nodes[i].Children)
		}
	}
	walk(tree.Nodes)
}

// linkTree gives every node a reader can choose the address of its sheet
// with that node chosen (FileTreeNode.Href): a link chooses without scripts.
// A node closed for this purpose has none.
func linkTree(tree *view.FileTree, href func(id string) string) {
	var walk func(nodes []view.FileTreeNode)
	walk = func(nodes []view.FileTreeNode) {
		for i := range nodes {
			if !nodes[i].ReadOnly {
				nodes[i].Href = href(nodes[i].ID)
			}
			walk(nodes[i].Children)
		}
	}
	walk(tree.Nodes)
}

func (s *Server) treeLevel(ctx context.Context, dest *fileCtx, at []string, files bool, limit int64) []view.FileTreeNode {
	folder, err := dest.path(at, true)
	if err != nil {
		return nil
	}
	entries, err := dest.files.List(ctx, folder)
	if err != nil {
		return nil
	}
	var dirs, names []string
	sizes := map[string]int64{}
	closed := map[string]bool{} // folders whose server names no right to create in them
	for _, e := range entries {
		switch {
		case e.Dir:
			dirs = append(dirs, e.Name)
			closed[e.Name] = !e.CanCreate()
		case files:
			names = append(names, e.Name)
			sizes[e.Name] = e.Size
		}
	}
	byName := func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }
	slices.SortFunc(dirs, byName)
	slices.SortFunc(names, byName)
	if len(dirs) > s.cfg.FilesMaxEntries {
		dirs = dirs[:s.cfg.FilesMaxEntries]
	}
	if room := s.cfg.FilesMaxEntries - len(dirs); len(names) > room {
		names = names[:room]
	}
	var out []view.FileTreeNode
	for _, name := range dirs {
		segs := append(slices.Clone(at), name)
		// A folder is read-only by its own rights too (S-6): «Public»
		// (s-files-4: off, «read-only»).
		node := view.FileTreeNode{ID: s.route(dest.href("", segs, true)), Label: name, ReadOnly: (dest.col.ReadOnly || closed[name]) && !files}
		if len(dest.segs) > len(at) && dest.segs[len(at)] == name {
			node.Expanded, node.Children = true, s.treeLevel(ctx, dest, segs, files, limit)
		}
		out = append(out, node)
	}
	for _, name := range names {
		node := view.FileTreeNode{ID: s.route(dest.href("", append(slices.Clone(at), name), false)), Label: name, File: true}
		// What Attach would do with it (s-files-16): up to the limit it goes
		// inside the record, a larger one as a link. A size the server did
		// not say is not guessed.
		if n := sizes[name]; n >= 0 {
			node.Size, node.Lands = formatSize(n), "inside"
			if n > limit {
				node.Lands = "link"
			}
		}
		out = append(out, node)
	}
	return out
}

// deleteRefusal is an item of a delete the server did not delete.
type deleteRefusal struct {
	name string
	err  error
}

// deleteFailed is the notice of a delete the server refused for some of its
// items (the owner's words of 02.11.2026): «Delete failed for 3 of 5 items.
// 2 deleted, 3 unchanged.», the answer in the line when it is one for all;
// each item with its answer, and the raw reply, in the details.
func deleteFailed(total int, refused []deleteRefusal) view.Notice {
	failed := &view.Diagnostic{Summary: "Not deleted"}
	common := deleteReason(refused[0].err)
	for _, f := range refused {
		why := deleteReason(f.err)
		if why != common {
			common = ""
		}
		failed.Lines = append(failed.Lines, text(f.name+" · "+why+" "+f.err.Error()))
	}
	title := fmt.Sprintf("Delete failed for %d of %s", len(refused), plural(total, "item"))
	if common != "" {
		title += ": " + inLine(common)
	}
	return view.Notice{
		Role:    view.NoticeAlert,
		Title:   text(title + "."),
		Body:    text(fmt.Sprintf("%d deleted, %d unchanged.", total-len(refused), len(refused))),
		Details: failed,
	}
}

// deleteReason is the server's answer to a delete; 412 is the item changed
// since the folder was read, which is what the sheet's ETag asked about.
func deleteReason(err error) string {
	if dav.IsStatus(err, http.StatusPreconditionFailed) {
		return "412 Precondition Failed: changed since the folder was read."
	}
	return fileReason(err)
}

// runOp runs a confirmed operation. Rename, move and copy report in the queue,
// one row an item, a taken name as a question; delete reports in notices.
// The folders written into are read again.
func (s *Server) runOp(w http.ResponseWriter, r *http.Request, c *fileCtx, op view.FileOp, items []file.Entry, q url.Values) {
	ctx := r.Context()
	folder, _ := c.path(c.segs, true)
	defer forgetFolder(c.sess, c.conn.ID, folder)
	var notices []view.Notice
	switch op {
	case view.FileDelete:
		if c.col.ReadOnly {
			notices = append(notices, readOnlyNotice)
			break
		}
		etags := q["etag"]
		var refused []deleteRefusal
		for i, e := range items {
			etag := ""
			if i < len(etags) {
				etag = etags[i]
			}
			p, _ := c.path(append(slices.Clone(c.segs), e.Name), e.Dir)
			if err := c.files.Delete(ctx, p, etag); err != nil {
				refused = append(refused, deleteRefusal{e.Name, err})
			}
		}
		if len(refused) > 0 {
			notices = append(notices, deleteFailed(len(items), refused))
		}
	case view.FileRename:
		name := strings.TrimSpace(r.FormValue("name"))
		switch {
		case c.col.ReadOnly:
			notices = append(notices, readOnlyNotice)
		case file.CheckName(name) != nil:
			notices = append(notices, view.Notice{Role: view.NoticeAlert, Title: "Nothing was renamed", Body: "A name cannot be empty, “.” or “..”, and cannot hold “/” or “\\”."})
		case name != items[0].Name:
			if err := s.startItem(ctx, c, c.at(c.segs), "rename", items[0], name, nil); err != nil {
				http.Error(w, "could not keep the transfer", http.StatusInternalServerError)
				return
			}
		}
	default:
		dest, ok := s.destination(c, q)
		if !ok {
			dest = nil
		}
		if reason := moveBlock(c, op, items, dest); reason != "" {
			notices = append(notices, view.Notice{Role: view.NoticeAlert, Title: "Nothing was done", Body: text(reason)})
			break
		}
		destFolder, _ := dest.path(dest.segs, true)
		defer forgetFolder(c.sess, dest.conn.ID, destFolder)
		for _, e := range items {
			if err := s.startItem(ctx, c, dest, string(op), e, e.Name, nil); err != nil {
				http.Error(w, "could not keep the transfer", http.StatusInternalServerError)
				return
			}
		}
	}
	forgetFolder(c.sess, c.conn.ID, folder)
	if len(notices) == 0 && !render.WantsFragment(r) {
		s.redirect(w, r, c.href("", c.segs, true))
		return
	}
	s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, notices...)
}

// startItem moves, copies or renames one member of c's folder to name in
// dest's folder, and keeps the row: done, failed, or a question when the name
// is taken there. The name is looked up first, for servers that do not honour
// If-None-Match; a name taken in between still answers 412 or 405.
// mergedFrom is the folder a merge takes it out of (transfer.mergedFrom).
func (s *Server) startItem(ctx context.Context, c, dest *fileCtx, kind string, e file.Entry, name string, mergedFrom []string) error {
	t, err := newTransfer(kind, dest, name)
	if err != nil {
		return err
	}
	t.mergedFrom = mergedFrom
	t.srcAccount, t.srcCol, t.src, t.dir, t.size = c.conn.ID, c.col.Path, append(slices.Clone(c.segs), e.Name), e.Dir, e.Size
	defer func() { c.sess.KeepTransfer(t) }()
	target, _ := dest.path(append(slices.Clone(dest.segs), name), false)
	there, err := dest.files.Stat(ctx, target)
	switch {
	case err == nil:
		t.state, t.was = view.OpIdle, there.ETag
	case file.NotFound(err):
		s.finish(t, s.place(ctx, c.sess, dest, t, name, false))
		s.afterPlaced(c.sess, t)
	default:
		t.state, t.note = view.OpFailed, sentenceEnd(fileReason(err))
	}
	return nil
}

// finish sets a row from the result of place. A name taken after it was
// looked up becomes the question it would have been.
func (s *Server) finish(t *transfer, err error) {
	switch {
	case err == nil:
		t.state = view.OpDone
	case t.kind != "upload" && (file.ErrOccupied(err) || dav.IsStatus(err, http.StatusMethodNotAllowed)):
		t.state = view.OpIdle
	default:
		t.state, t.note = view.OpFailed, sentenceEnd(fileReason(err))
		var kept folderKept
		if errors.As(err, &kept) {
			t.note = string(kept)
		}
		var copied *partialCopy
		if errors.As(err, &copied) {
			t.note = partialNote(t.kind, copied.n, err)
		}
	}
}

// folderKept is why a folder that was copied whole was not moved after all —
// Carrel's own reason, in its words, not a refusal of the server.
type folderKept string

func (n folderKept) Error() string { return string(n) }

// partialCopy is a folder copy that stopped part way.
type partialCopy struct {
	n   int
	err error
}

func (p *partialCopy) Error() string { return p.err.Error() }
func (p *partialCopy) Unwrap() error { return p.err }

// place puts what a row moves at name in dest's folder. Inside one connection a
// move or a rename is MOVE; a copy, and anything between connections, is a GET
// streamed into a PUT, a folder at a time (S-17.1). A move between connections
// deletes the original only after the whole copy arrived.
func (s *Server) place(ctx context.Context, sess *session.Session, dest *fileCtx, t *transfer, name string, overwrite bool) error {
	dst, err := dest.path(append(append(slices.Clone(t.folder), t.rel...), name), t.dir)
	if err != nil {
		return err
	}
	if t.kind == "upload" {
		body := t.body
		if body == nil {
			return errNoAnswerFile
		}
		if overwrite {
			// The version asked about, and no other: a file written there
			// since is not this answer's to replace.
			_, err = dest.files.UploadReplace(ctx, dst, body, t.was)
		} else {
			_, err = dest.files.UploadCreate(ctx, dst, body)
		}
		return err
	}
	src, ok := s.fileCollection(sess, t.srcAccount, t.srcCol)
	if !ok {
		return errors.New("the storage it came from is no longer in the catalog")
	}
	srcPath, err := src.path(t.src, t.dir)
	if err != nil {
		return err
	}
	if t.kind != "copy" && t.srcAccount == dest.conn.ID {
		return dest.files.Move(ctx, srcPath, dst, overwrite)
	}
	if t.dir {
		// A folder is written beside its place first, under a name of this
		// transfer, and takes the place only when it is whole: a copy that
		// fails half way leaves the destination as it was — nothing stands
		// under the real name that is half a folder —, and overwriting
		// removes what was there only then.
		into, err := dest.path(append(append(slices.Clone(t.folder), t.rel...), name+".carrel-"+t.id), true)
		if err != nil {
			return err
		}
		// A move deletes the original, so the original is looked at before
		// the copy and after it: what it held when it was copied is what
		// may go (Б14 of the audit of 11.10.2026).
		var before []file.TreeFile
		if t.kind == "move" {
			if before, err = src.files.Tree(ctx, srcPath, s.cfg.FilesMaxEntries); err != nil {
				return err
			}
		}
		if n, made, err := file.CopyTree(ctx, src.files, srcPath, dest.files, into, s.cfg.FilesMaxEntries); err != nil {
			if made {
				_ = dest.files.Delete(context.WithoutCancel(ctx), into, "")
			}
			if n == 0 && dav.IsStatus(err, http.StatusMethodNotAllowed) {
				return err
			}
			return &partialCopy{n: n, err: err}
		}
		if t.kind == "move" {
			if why := movedWhole(ctx, src.files, srcPath, before, dest.files, into, s.cfg.FilesMaxEntries); why != "" {
				_ = dest.files.Delete(context.WithoutCancel(ctx), into, "")
				return folderKept(why + ", so it stays where it was and the copy was taken back. Move it again")
			}
		}
		if overwrite {
			if err := dest.files.Delete(ctx, dst, ""); err != nil {
				_ = dest.files.Delete(context.WithoutCancel(ctx), into, "")
				return err
			}
		}
		if err := dest.files.Move(ctx, into, dst, false); err != nil {
			return fmt.Errorf("the copy is whole under %s, but it could not take the name: %w", name+".carrel-"+t.id, err)
		}
	} else if err := file.Copy(ctx, src.files, srcPath, dest.files, dst, overwrite); err != nil {
		return err
	}
	if t.kind == "move" {
		return src.files.Delete(ctx, srcPath, "")
	}
	return nil
}

// movedWhole looks at a folder copied in order to be moved before its
// original is deleted: the original holds what it held before the copy — no
// file added, gone or written since —, and the copy holds every file of it
// at its size. The answer is why the original must stay, for the caller to
// finish the sentence with what it did about it; empty — it may go.
func movedWhole(ctx context.Context, from *file.Provider, src string, before []file.TreeFile, to *file.Provider, copied string, max int) string {
	after, err := from.Tree(ctx, src, max)
	if err != nil {
		return "the folder could not be read again after it was copied"
	}
	if at := file.TreeDiffers(before, after, true); at != "" {
		return "the folder changed while it was copied (" + at + ")"
	}
	got, err := to.Tree(ctx, copied, max)
	if err != nil {
		return "the copy could not be read back"
	}
	if at := file.TreeDiffers(after, got, false); at != "" {
		return "the copy is not whole (" + at + ")"
	}
	return ""
}

// changedSince reports whether what stands at a waiting row's name is no
// longer the version the question was asked about. A row that knows no
// version — the server gave none, or the name was found taken only by the
// write — has nothing to compare, and the answer is taken as it is.
func (s *Server) changedSince(ctx context.Context, dest *fileCtx, t *transfer) bool {
	if t.was == "" {
		return false
	}
	dst, err := dest.path(append(append(slices.Clone(t.folder), t.rel...), t.name), t.dir)
	if err != nil {
		return false
	}
	now, err := dest.files.Stat(ctx, dst)
	if file.NotFound(err) {
		return true
	}
	return err == nil && now.ETag != "" && strings.Trim(now.ETag, `"`) != strings.Trim(t.was, `"`)
}

// errNoAnswerFile is an answer to an upload's question that came without
// the file.
var errNoAnswerFile = errors.New("the file did not come with the answer")

// answerFile is the file an answer to an upload's question brings (S-17.3):
// the form's one file, of the name the row asks about, typed and sized as
// an upload is.
func (s *Server) answerFile(r *http.Request, t *transfer) (io.Reader, error) {
	up, err := uploadOf(r)
	if err != nil || up.next == nil {
		return nil, errors.New("Choose the file again: nothing of it was kept while the question waited, so the answer brings it.")
	}
	rel, name := uploadPath(partName(up.next))
	if got := strings.Join(append(rel, name), "/"); got != t.label() && name != t.name {
		return nil, fmt.Errorf("This is «%s», not «%s»: choose the file the question is about.", got, t.label())
	}
	var body io.Reader = dav.Typed(up.next, uploadType(up.next, t.name))
	if declared := declaredSize(r, t.label()); declared >= 0 {
		body = dav.Sized(body, declared)
	}
	return body, nil
}

// answerTransfer answers the question of one row. The row must be of this
// session and wait at this address; anything else is 404. Skip lets the file
// go; Keep both takes the first free name with a number; Overwrite this one is
// the one write without a precondition (S-17.1).
func (s *Server) answerTransfer(w http.ResponseWriter, r *http.Request, c *fileCtx, marker, id string) {
	answer := r.URL.Query().Get("answer")
	got, found := c.sess.TakeTransfer(id)
	t, ok := got.(*transfer)
	// An upload's answer is one form (s-files-2, Typecase's note 100): the
	// field its file came in says which — keep or replace —, or answer=skip.
	// Send with no file chosen is Keep both without its file: the question
	// stays, and says what it waits for.
	if ok && t.kind == "upload" && answer == "" {
		answer = "both"
		if up, err := uploadOf(r); err == nil {
			switch {
			case up.fields.Get("answer") == "skip":
				answer = "skip"
			case up.next != nil && up.next.FormName() == "replace":
				answer = "overwrite"
			}
		}
	}
	if !found || !ok || !t.Waiting() || t.marker() != marker || t.account != c.conn.ID || t.col != c.col.Path ||
		!slices.Equal(t.folder, c.segs) || (answer != "skip" && answer != "both" && answer != "overwrite") {
		if found {
			c.sess.KeepTransfer(got)
		}
		s.notFound(w, r)
		return
	}
	next := *t
	ctx := r.Context()
	// Keep both and Replace of an upload bring the file again (S-17.3): it
	// must be the file asked about, by its name; without it the question
	// stays.
	if t.kind == "upload" && answer != "skip" {
		body, err := s.answerFile(r, t)
		if err != nil {
			c.sess.KeepTransfer(got)
			s.answerUpload(w, r, c, view.Notice{Role: view.NoticeAlert, Title: text("«" + t.label() + "» is still waiting"), Body: text(err.Error())})
			return
		}
		t.body = body
	}
	switch answer {
	case "skip":
		next.state, next.note = view.OpCancelled, ""
	case "overwrite":
		if t.dir && t.kind != "upload" {
			// «Replace» of a folder merges (А11): nothing that stood there
			// goes, and each name taken there is a question of its own.
			if err := s.mergeFolder(ctx, c, t); err != nil {
				next.state, next.note = view.OpFailed, sentenceEnd(fileReason(err))
				break
			}
			next.state, next.note = view.OpDone, mergedNote
			break
		}
		// «Replace» was said of what stood there when the question was
		// asked. Whatever stands there now is looked at first: another
		// version, or nothing at all, is not what the person agreed to
		// lose. An upload says it to the server as well (If-Match), so the
		// write itself is refused when a version slips in between.
		changed := changedNote(t.kind)
		if s.changedSince(ctx, c, t) {
			next.state, next.note = view.OpFailed, changed
			break
		}
		err := s.place(ctx, c.sess, c, t, t.name, true)
		s.finish(&next, err)
		switch {
		case t.kind == "upload" && t.was != "" && file.ErrOccupied(err):
			next.state, next.note = view.OpFailed, changed
		case next.Waiting():
			next.state, next.note = view.OpFailed, overwriteNote(err)
		}
	case "both":
		name, err := s.freeName(ctx, c, t.rel, t.name)
		if err == nil {
			next.name = name
			err = s.place(ctx, c.sess, c, t, name, false)
		}
		s.finish(&next, err)
		if next.Waiting() || (next.kind == "upload" && file.ErrOccupied(err)) {
			next.state, next.note = view.OpFailed, takenNote(next.name)
		}
	}
	s.afterPlaced(c.sess, &next)
	if t.kind == "move" && t.mergedFrom != nil {
		s.dropEmptied(ctx, c.sess, t.srcAccount, t.srcCol, t.mergedFrom)
	}
	c.sess.KeepTransfer(&next)
	folder, _ := c.path(c.segs, true)
	forgetFolder(c.sess, c.conn.ID, folder)
	if t.kind == "move" || t.kind == "rename" {
		if src, ok := s.fileCollection(c.sess, t.srcAccount, t.srcCol); ok {
			from, _ := src.path(t.src[:len(t.src)-1], true)
			forgetFolder(c.sess, src.conn.ID, from)
		}
	}
	if marker == "upload" {
		s.answerUpload(w, r, c)
		return
	}
	if !render.WantsFragment(r) {
		s.redirect(w, r, c.href("", c.segs, true))
		return
	}
	_ = s.render.Fragment(w, r, http.StatusOK, render.TargetQueue, s.transferQueue(c.sess), nil)
}

// mergeFolder answers «Replace» of a folder moved or copied onto a folder of
// its name (А11 of the audit of 11.10.2026; the owner's decision of
// 12.10.2026: «the usual behaviour of a file manager: merge the contents; on
// a conflict — a question»). Each member of the folder goes into the one
// standing there the way a member of the open folder goes into another:
// under a free name at once, under a taken one as a question of its own in
// the queue — a folder answered «Replace» there merges in its turn. Nothing
// that stood there is deleted. A move takes the folder it came from away
// once nothing is left in it; what waits for an answer keeps it.
func (s *Server) mergeFolder(ctx context.Context, c *fileCtx, t *transfer) error {
	src, ok := s.fileCollection(c.sess, t.srcAccount, t.srcCol)
	if !ok {
		return errors.New("the storage it came from is no longer in the catalog")
	}
	srcPath, err := src.path(t.src, true)
	if err != nil {
		return err
	}
	entries, err := src.files.List(ctx, srcPath)
	if err != nil {
		return err
	}
	from, into := *src, *c
	from.segs = slices.Clone(t.src)
	into.segs = append(append(slices.Clone(t.folder), t.rel...), t.name)
	var mergedFrom []string
	if t.kind == "move" {
		mergedFrom = from.segs
	}
	for _, e := range entries {
		if err := s.startItem(ctx, &from, &into, t.kind, e, e.Name, mergedFrom); err != nil {
			return err
		}
	}
	if t.kind == "move" {
		s.dropEmptied(ctx, c.sess, t.srcAccount, t.srcCol, mergedFrom)
	}
	dst, _ := into.path(into.segs, true)
	forgetFolder(c.sess, c.conn.ID, dst)
	return nil
}

// dropEmptied takes away a folder a move merged out of once nothing is left
// in it (А11): at once, or when the last question about what it held is
// answered — a question waiting keeps its file there, and so its folder.
func (s *Server) dropEmptied(ctx context.Context, sess *session.Session, account, col string, segs []string) {
	src, ok := s.fileCollection(sess, account, col)
	if !ok || len(segs) == 0 {
		return
	}
	folder, err := src.path(segs, true)
	if err != nil {
		return
	}
	if left, err := src.files.List(ctx, folder); err == nil && len(left) == 0 {
		_ = src.files.Delete(ctx, folder, "")
	}
	forgetFolder(sess, src.conn.ID, folder)
	up, _ := src.path(segs[:len(segs)-1], true)
	forgetFolder(sess, src.conn.ID, up)
}

// freeName is the first name with a number the folder does not hold, read
// from one listing.
func (s *Server) freeName(ctx context.Context, c *fileCtx, rel []string, name string) (string, error) {
	folder, _ := c.path(append(slices.Clone(c.segs), rel...), true)
	entries, err := c.files.List(ctx, folder)
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, e := range entries {
		taken[e.Name] = true
	}
	for n := 2; ; n++ {
		if candidate := file.Suffixed(name, n); !taken[candidate] {
			return candidate, nil
		}
	}
}

// postFilesDownload is Download of the selection form (s-files-2): the
// items ticked in the folder of the address — one file that file, more or a
// folder a zip named after the folder, written while it is read. Nothing
// ticked, or a name no longer there, is the folder with why.
func (s *Server) postFilesDownload(w http.ResponseWriter, r *http.Request) {
	c, ok := s.openFiles(w, r, "download")
	if !ok {
		return
	}
	if !c.dir {
		s.notFound(w, r)
		return
	}
	names := r.PostForm["item"]
	refuse := func(why string) {
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, view.Notice{Role: view.NoticeAlert, Title: "Nothing was done", Body: text(why)})
	}
	if len(names) == 0 {
		refuse("Tick the files and folders first.")
		return
	}
	folder, _ := c.path(c.segs, true)
	entries, err := s.readFolder(r.Context(), c, folder, false)
	switch {
	case file.NotFound(err):
		s.notFound(w, r)
		return
	case err != nil:
		s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain)
		return
	}
	var items []file.Entry
	var missing []string
	for _, name := range names {
		i := slices.IndexFunc(entries, func(e file.Entry) bool { return e.Name == name })
		switch {
		case i < 0:
			missing = append(missing, name)
		case !slices.ContainsFunc(items, func(e file.Entry) bool { return e.Name == name }):
			items = append(items, entries[i])
		}
	}
	if len(missing) > 0 {
		refuse("No longer in this folder: " + strings.Join(missing, ", ") + ".")
		return
	}
	if len(items) == 1 && !items[0].Dir {
		if err := s.sendFile(w, r, c, items[0].Path, items[0].Name, false); err != nil {
			s.writeFolder(w, r, c, c.segs, "", url.Values{}, render.TargetMain, s.fileFailure(c, items[0].Name+" could not be opened", "GET", items[0].Path, err))
		}
		return
	}
	name := "files"
	if len(c.segs) > 0 {
		name = c.segs[len(c.segs)-1]
	} else if c.col.Name != "" {
		name = c.col.Name
	}
	// The zip is the answer here: what it met is cut, never answered
	// (review 30.11.2026, item 3).
	cutStream(r, "zip", s.zipOf(w, r, c, items, name))
}
