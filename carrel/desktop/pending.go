// The quick sheet's unsent entry (D-5.3): when the instance does not answer,
// the window does not lose what was typed. The entry is kept in the app's
// memory — nothing of the person's is written to disk — and goes to the
// instance at the next attempt. The window says so and stays open; the tray's
// minute is the next attempt, and the page has its own «Try again now».
package main

import (
	"bytes"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// appPendingPath is the page of what waits, on the proxy.
const appPendingPath = "/app-pending"

// noAnswerHeader marks the answer the proxy itself makes when the instance
// does not answer at all: a real answer of the instance never carries it, so
// the two are told apart without guessing from the code.
const noAnswerHeader = "Carrel-Proxy"

// maxPending is the most entries the app holds: a few windows' worth, not a
// mailbox. Beyond it the entry is not kept, and the window shows the text so it
// can be copied before the window closes.
const maxPending = 20

// maxKeptBody is the ceiling of a kept body: a quick sheet's form is a title
// and a paragraph; anything bigger is not what this holds.
const maxKeptBody = 256 << 10

// pendingEntry is one save that did not reach the instance: the request as the
// window sent it. Replaying it through the proxy keeps the session cookie and
// the form's _csrf as they were, so the retry is the same request.
type pendingEntry struct {
	Path   string              `json:"path"`
	Header map[string][]string `json:"header"`
	Body   []byte              `json:"body"`
	At     time.Time           `json:"at"`
	// Summary is the text the page shows: the sheet's body field, or its
	// title, or nothing when the form is not a form to read.
	Summary string `json:"summary"`
}

// pendingBox is the queue behind one lock: the proxy's handler and the retry
// read it at the same time.
type pendingBox struct {
	mu   sync.Mutex
	kept []pendingEntry
}

func (b *pendingBox) add(e pendingEntry) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.kept) >= maxPending {
		return false
	}
	b.kept = append(b.kept, e)
	return true
}

func (b *pendingBox) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.kept)
}

func (b *pendingBox) all() []pendingEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]pendingEntry(nil), b.kept...)
}

// take removes one entry; true when it went.
func (b *pendingBox) take(e pendingEntry) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.kept {
		if b.kept[i].At.Equal(e.At) && b.kept[i].Path == e.Path && bytes.Equal(b.kept[i].Body, e.Body) {
			b.kept = append(b.kept[:i], b.kept[i+1:]...)
			return true
		}
	}
	return false
}

// keeplable says which POST of the window is kept when the instance does not
// answer: the quick sheet and the edit of a record. Both are safe to replay:
// the sheet writes a new record once (the retry leaves the box as it goes),
// and the edit carries the etag of the version it was typed on, so a second
// try either writes or meets the conflict screen, never overwrites silently.
//
// What is never kept: a delete (gone is gone), a move (the second try would
// look for what the first moved), a mail's send (the letter would go twice),
// and a poll or a decision, which are the instance's answer to a question the
// window can ask again.
func keeplable(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	path := r.URL.Path
	if strings.Contains(path, "/quick") {
		return true
	}
	return strings.HasSuffix(path, "/edit")
}

// keep records the request the instance did not take.
func (p *appProxy) keep(e pendingEntry) bool { return p.pending.add(e) }

// pendingCount is how many entries wait.
func (p *appProxy) pendingCount() int { return p.pending.count() }

// entryOf makes an entry of a request whose body was read already.
func entryOf(r *http.Request, body []byte) pendingEntry {
	return pendingEntry{
		Path:    r.URL.Path,
		Header:  r.Header.Clone(),
		Body:    body,
		At:      time.Now(),
		Summary: summaryOfForm(body, r.Header.Get("Content-Type")),
	}
}

// retryPending sends every kept entry once, oldest first, and stops at the
// first one the instance still does not answer: it is away, and the rest wait
// with it. An entry the instance answers leaves the box, whatever the answer:
// a refusal is the instance's word on the entry, not silence.
func (p *appProxy) retryPending() error {
	for _, e := range p.pending.all() {
		if p.answeredNo(e) {
			return errNoAnswer
		}
		p.pending.take(e)
	}
	return nil
}

// errNoAnswer is the instance not answering at all.
var errNoAnswer = errString("the instance does not answer")

type errString string

func (e errString) Error() string { return string(e) }

// answeredNo replays one entry through the proxy's own path, so the User-Agent
// and the keychain's secret go on it as on any request; it returns true when
// the instance did not answer at all.
func (p *appProxy) answeredNo(e pendingEntry) bool {
	if p.reverse == nil {
		return true
	}
	req, err := http.NewRequest(http.MethodPost, p.addr+strings.TrimPrefix(e.Path, "/"), bytes.NewReader(e.Body))
	if err != nil {
		return true
	}
	for k, vs := range e.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	rec := &recordWriter{header: http.Header{}}
	p.reverse.ServeHTTP(rec, req)
	// The sheet's window closes on the answer itself: the proxy's own
	// ModifyResponse sees the redirect (D-5.3).
	return rec.header.Get(noAnswerHeader) != ""
}

// recordWriter is what a request answers into when the answer is judged
// first: the code, the headers and the body, for the real answer to go on.
type recordWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *recordWriter) Header() http.Header { return w.header }

func (w *recordWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *recordWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(b)
}

// send copies the recorded answer to the window: the code first, then the
// headers without the proxy's own mark, then the body. Without the code the
// window would answer 200 to everything, the certificate's refusal included.
func (w *recordWriter) send(to http.ResponseWriter) {
	for k, vs := range w.header {
		if k == noAnswerHeader {
			continue
		}
		for _, v := range vs {
			to.Header().Add(k, v)
		}
	}
	code := w.status
	if code == 0 {
		code = http.StatusOK
	}
	to.WriteHeader(code)
	_, _ = to.Write(w.body.Bytes())
}

// summaryOfForm is the text a kept form shows on the page: the sheet's body
// field, or its title, and nothing when the form cannot be read.
func summaryOfForm(body []byte, contentType string) string {
	if !strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
		return ""
	}
	vals, err := url.ParseQuery(string(body))
	if err != nil {
		return ""
	}
	if v := vals.Get("body"); v != "" {
		return v
	}
	return vals.Get("title")
}

// pendingPageHTML is what the window shows instead of the sheet: the entry is
// kept, in this app, and goes when the instance answers — with the attempt on
// demand, so nobody waits for a minute to see it go. lost is the text of an
// entry the box had no room for: it is shown to be copied, not kept.
func pendingPageHTML(kept []pendingEntry, lost string) string {
	esc := html.EscapeString
	var rows strings.Builder
	for _, e := range kept {
		if e.Summary != "" {
			rows.WriteString(`<li style="margin:0 0 6px;font:13px/1.45 monospace;white-space:pre-wrap;">` + esc(e.Summary) + `</li>`)
		}
	}
	list := ""
	if rows.Len() > 0 {
		list = `<ul style="margin:0 0 16px;padding-left:18px;">` + rows.String() + `</ul>`
	}
	why := `<p style="margin:0 0 12px;">The server did not answer. Your entry is kept in this app, in memory, and goes there when it answers. Nothing was written to disk.</p>`
	if lost != "" {
		why = `<p style="margin:0 0 12px;">The server did not answer, and this app already keeps as many entries as it can. This one is not kept: copy it now, before closing the window.</p>` +
			`<pre style="white-space:pre-wrap;background:#efece4;border:.5px solid #c9c4b4;padding:10px 12px;font:12px/1.5 monospace;">` + esc(lost) + `</pre>`
	}
	empty := ""
	if len(kept) == 0 && lost == "" {
		empty = `<p style="margin:0 0 12px;">Nothing is waiting.</p>`
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Waiting to be sent</title></head>` +
		`<body style="margin:0;font:14px/1.5 system-ui,sans-serif;color:#2f2b22;background:#f6f4ee;">` +
		`<main style="max-width:640px;margin:12vh auto;padding:0 24px;">` +
		`<h1 style="font-size:18px;margin:0 0 10px;">Waiting to be sent</h1>` + why + empty + list +
		`<p style="margin:0;color:#5a5648;">` +
		`<a href="` + appPendingPath + `/retry" style="color:#2f2b22;">Try again now</a> · ` +
		`<a href="/" style="color:#2f2b22;">Back to Carrel</a></p>` +
		`</main></body></html>`
}

// serveAppPending answers the page of what waits and its Retry: GET shows it,
// GET .../retry attempts the send now and says what happened.
func (p *appProxy) serveAppPending(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case appPendingPath:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, pendingPageHTML(p.pending.all(), ""))
		return true
	case appPendingPath + "/retry":
		_ = p.retryPending()
		if p.pendingCount() > 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, pendingPageHTML(p.pending.all(), ""))
			return true
		}
		http.Redirect(w, r, appPendingPath, http.StatusSeeOther)
		return true
	}
	return false
}
