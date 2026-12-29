// The app-side proxy (D-1.3): every request of the window goes through it, so
// the server sees a desktop application, not a browser. Wails on Windows
// appends only «wails.io» to the engine's agent and takes no per-request
// headers from the options, so the rewrite happens here — the server's
// isDesktopApp (S-27.2, note 101) reads «Carrel desktop/<version>» and issues
// the app's own kind of sign-in secret: one that does not rotate.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// rememberCookie is the name the server hands its sign-in secret under
// (internal/web/signin.go). It names one string in two places; the guard
// against a silent rename is that the proxy's own check below would fail
// to see the cookie at all — TestProxyKeepsTheSecretOutOfTheWindow.
const rememberCookie = "carrel_remember"

// appProxy is the listener the window opens; it forwards to the instance and
// appends the status line to whole HTML pages (D-1.2). It also serves the
// app's own settings page (app-settings, settings_page.go).
type appProxy struct {
	addr string // http://127.0.0.1:<port>/ — what the window opens
	// status is what the line says: both versions as a pair, the address;
	// in local mode — that the server is local and where the data live.
	status string
	// notice is the warning above the line, when the app is newer than the
	// server: the app's own page carries it as the instance's pages do.
	notice  string
	dataDir string // where desktop.json lives: the settings page reads and saves it
	server  *http.Server
	// onQuickSheetSaved is called when the quick sheet's POST was saved:
	// the server redirects to the list, and the sheet's own window closes
	// (D-5.3). A variable for the tests and for the application to set.
	onQuickSheetSaved func()
	// autostart is the system's registration of «Start at sign-in» (D-5.1),
	// which the settings page turns on or off; nil is a page without it.
	autostart autostart
	// onAutostartChanged tells the tray's tick of the new registration after
	// the page changed it: the menu item is a copy, not the system.
	onAutostartChanged func(bool)
	// onGlobalKeyChanged moves the global shortcut of the quick note to the
	// key the settings page saved (frame desktop-13, «Global note shortcut»):
	// the registration belongs to the application, not to this page.
	onGlobalKeyChanged func(string)
	// portable is a copy that keeps everything beside itself (D-7, frame
	// desktop-4): the settings page says so and does not offer «Start at
	// sign-in»; appDir and exeName are what it names in «Everything lives
	// here».
	portable bool
	appDir   string
	exeName  string
	// updates is where the releases are read from (D-8): the page's «Check
	// now» and the background check go through it; a test points it elsewhere.
	updates updateSource
	// appVersion is the app's own number: what «Installed» shows and what a
	// found release is compared with.
	appVersion string
	// onOpenExternal opens a link in the system's browser (the page of a
	// release); nil is a page whose links are not followed.
	onOpenExternal func(string)
	// onUpdateSettingsChanged is called when the page saved the settings with
	// «Check for updates automatically» on: a reason to look at the releases
	// now rather than at the next turn of the background check.
	onUpdateSettingsChanged func()
	// target is the instance the proxy forwards to, and client is what it
	// forwards with (the pinned transport): a kept quick sheet is sent back
	// through them with the app's own marks (pending.go, D-5.3).
	target *url.URL
	client *http.Client
	// reverse is the proxy itself, as a handler: a kept entry is replayed
	// through it, so the retry is the same request as the first try.
	reverse http.Handler
	// pending is the quick sheet's entries the instance did not take: in
	// memory only, sent at the next attempt.
	pending pendingBox
} // startProxy listens on a free loopback port and forwards to serverAddr with
// the User-Agent of the application. The sign-in secret the server sets never
// reaches the window: it goes to the OS keychain (D-1.3, decision of
// 15.12.2026), and comes back from there on later requests.
//
// When the local server did not start (startErr not empty), nothing is
// forwarded: every page is the failure's, saying what was started, how it
// ended, where the log is and what to try (D-5.1, «Служба не поднялась»).
// dataDir is where the server's data and its log live; notice is the warning
// above the status line (D-8: the app newer than the server), empty for none.
func startProxy(serverAddr string, status, notice, dataDir, startErr string) (*appProxy, error) {
	target, err := url.Parse(serverAddr)
	if err != nil {
		return nil, fmt.Errorf("server address: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("proxy port: %w", err)
	}
	s := &appProxy{
		addr:       "http://" + ln.Addr().String() + "/",
		status:     status,
		notice:     notice,
		dataDir:    dataDir,
		target:     target,
		client:     &http.Client{Transport: pinnedTransport(loadSettings(dataDir).CertPin), Timeout: 30 * time.Second},
		appVersion: version,
		updates:    updateSource{base: releasesAPI, client: &http.Client{Timeout: 20 * time.Second}},
	}
	if startErr != "" {
		failure := &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, failurePage(dataDir, startErr))
			}),
			ReadHeaderTimeout: 20 * time.Second,
		}
		s.server = failure
		go func() { _ = failure.Serve(ln) }()
		return s, nil
	}
	proxy := &httputil.ReverseProxy{
		// The confirmed certificate of a self-signed instance is the only one
		// trusted, and only it (pinned_tls.go); with no pin, none is.
		Transport: pinnedTransport(loadSettings(dataDir).CertPin),
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = target.Host
			// The whole agent is ours: the engine's tells the server a
			// browser, and the server answers as to a browser — a rotating
			// secret and no app row (D-1.3, S-27.2).
			r.Out.Header.Set("User-Agent", appUserAgent())
			// The window carries no secret: whatever it has is dropped, and
			// the one in the keychain rides along instead.
			dropCookie(r.Out, rememberCookie)
			if secret := loadSecret(); secret != "" {
				r.Out.AddCookie(&http.Cookie{Name: rememberCookie, Value: secret})
			}
		},
		// The window must never keep the secret: the answer's cookie is taken
		// out here and put in the OS keychain instead. Whole HTML pages carry
		// the status line after </body> (D-1.2): both versions as a pair, the
		// address; fragments, streams and JSON pass untouched.
		ModifyResponse: func(resp *http.Response) error {
			kept := resp.Cookies()[:0]
			for _, c := range resp.Cookies() {
				if c.Name != rememberCookie {
					kept = append(kept, c)
					continue
				}
				if c.Value == "" || c.MaxAge < 0 {
					_ = dropSecret()
				} else if err := saveSecret(c.Value); err != nil {
					slog.Warn("carrel-desktop: the secret did not reach the OS keychain: " + err.Error())
				}
			}
			resp.Header["Set-Cookie"] = nil
			for _, c := range kept {
				resp.Header.Add("Set-Cookie", c.String())
			}
			// The quick sheet was saved: its window closes itself (D-5.3).
			// The server answers the POST with a redirect to the list, and
			// only that POST does.
			if resp.StatusCode == http.StatusSeeOther && resp.Request.Method == http.MethodPost &&
				strings.Contains(resp.Request.URL.Path, "/quick") && s.onQuickSheetSaved != nil {
				s.onQuickSheetSaved()
			}
			if status != "" && isWholeHTMLPage(resp) {
				return appendStatusLine(resp, status, notice)
			}
			return nil
		},
		// The instance not answering at all is the app's to answer: a page
		// saying so, marked so the handler tells it from the instance's own
		// refusal (D-5.3).
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Debug("carrel-desktop: the instance did not answer: " + err.Error())
			w.Header().Set(noAnswerHeader, "1")
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	// The app's own settings page is served here, before the instance: it is
	// the app's, not the product's (settings_page.go); the page of what the
	// quick sheet could not send too (pending.go, D-5.3). A kept entry is
	// replayed through the proxy itself, never through this handler: the
	// handler's own watching would keep it a second time.
	s.reverse = proxy
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.serveAppSettings(w, r) || s.serveAppPending(w, r) {
			return
		}
		// A POST that may be kept is read here so the entry can be kept if the
		// instance does not answer at all: the body is read once, and the
		// proxy gets a copy of it (D-5.3).
		var body []byte
		if keeplable(r) {
			body, _ = io.ReadAll(io.LimitReader(r.Body, maxKeptBody))
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		into := &recordWriter{header: http.Header{}}
		proxy.ServeHTTP(into, r)
		// The instance did not answer: the entry stays in the app's memory,
		// and the window shows the page of what waits rather than the
		// transport's bare error. An answer, however bad, is the instance's
		// word on the entry, and nothing waits.
		if body != nil && into.header.Get(noAnswerHeader) != "" {
			kept := s.keep(entryOf(r, body))
			text := ""
			if !kept {
				text = summaryOfForm(body, r.Header.Get("Content-Type"))
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, pendingPageHTML(s.pending.all(), text))
			return
		}
		into.send(w)
	})
	s.server = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 20 * time.Second,
	}
	go func() { _ = s.server.Serve(ln) }()
	return s, nil
}

// isWholeHTMLPage is the answer a status line is drawn under: a page of the
// shell or outside it, not a fragment of one, not a stream, not JSON. A
// fragment replaces a zone of the page the server named (C-7.2) — the page it
// belongs to keeps its line, and a line of its own would double it.
func isWholeHTMLPage(resp *http.Response) bool {
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		return false
	}
	return resp.Header.Get("Carrel-View") != "fragment"
}

// appendStatusLine adds the app's status line before </body> of a whole page.
// The body is replaced with one read whole: Carrel pages are small (the
// contract has no streams of HTML), and the line must sit before </body>,
// which a stream has no reason to end with. A page without </body> passes
// untouched — the line draws only where the frame draws the document's end.
func appendStatusLine(resp *http.Response, status, notice string) error {
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return err
	}
	i := strings.LastIndex(string(body), "</body>")
	if i < 0 {
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.Header.Del("Content-Length")
		return nil
	}
	line := []byte(statusLineHTML(status) + noticeHTML(notice))
	with := make([]byte, 0, len(body)+len(line))
	with = append(with, body[:i]...)
	with = append(with, line...)
	with = append(with, body[i:]...)
	resp.Body = io.NopCloser(bytes.NewReader(with))
	resp.Header.Del("Content-Length")
	return nil
}

// statusLineHTML is the line itself: a fixed bar at the bottom, outside the
// product's markup — the app's own, drawn by the app's proxy. The style lives
// in the line so the product's CSS is not touched (D-1.2: nothing of the
// product is redrawn).
func statusLineHTML(status string) string {
	return fmt.Sprintf(`<div style="all:initial;position:fixed;left:0;right:0;bottom:0;z-index:2147483647;`+
		`display:flex;gap:12px;align-items:center;padding:2px 10px;`+
		`background:#efece4;border-top:.5px solid #c9c4b4;font:11.5px/18px monospace;color:#5a5648;">`+
		`<span>%s</span></div>`, html.EscapeString(status))
}

// newerAppNotice is the warning D-8 names as the case usually forgotten: the
// app is newer than the server. It names both numbers, says that what both
// know still works, and gives the one action there is. Empty when the app is
// not newer, or when either number is not a number («unknown», «dev»).
func newerAppNotice(app, server string) string {
	cmp, ok := compareVersions(app, server)
	if !ok || cmp <= 0 {
		return ""
	}
	return fmt.Sprintf("Carrel %s (this app) is newer than the server, %s. Everything both know still works; what the app added is not there yet. To fix it, update the server where it runs.", app, server)
}

// compareVersions orders dotted numbers («0.6.10» after «0.6.9»): -1, 0 or 1.
// false when either is not a number (an empty one, «unknown», «dev»).
func compareVersions(a, b string) (int, bool) {
	pa, okA := versionParts(a)
	pb, okB := versionParts(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

func versionParts(v string) ([]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// noticeHTML is the warning above the status line: the app's own bar, as the
// line is, in the alert's tone (D-1.2: nothing of the product is redrawn).
func noticeHTML(notice string) string {
	if notice == "" {
		return ""
	}
	return fmt.Sprintf(`<div style="all:initial;position:fixed;left:0;right:0;bottom:18px;z-index:2147483647;`+
		`padding:4px 10px;background:#f4e4e0;border-top:.5px solid #c9a49c;font:11.5px/18px system-ui,sans-serif;color:#5a2a20;">`+
		`<span>%s</span></div>`, html.EscapeString(notice))
}

// failurePage is the page of a local server that did not start (D-5.1): what
// was started, how it ended, where the log is, and what to try. It is the
// app's own page, in the frames' plain look, and it says nothing of the
// product's data beyond where it lies.
func failurePage(dataDir, startErr string) string {
	logFile := dataDir
	esc := html.EscapeString
	return `<!doctype html><html lang="en"><head><meta charset="utf-8">` +
		`<title>Carrel did not start</title></head>` +
		`<body style="margin:0;font:14px/1.5 system-ui,sans-serif;color:#2f2b22;background:#f6f4ee;">` +
		`<main style="max-width:640px;margin:12vh auto;padding:0 24px;">` +
		`<h1 style="font-size:20px;margin:0 0 12px;">The local Carrel server did not start</h1>` +
		`<p style="margin:0 0 12px;">The app started the server beside itself, on this computer, and it stopped:</p>` +
		`<pre style="white-space:pre-wrap;background:#efece4;border:.5px solid #c9c4b4;padding:10px 12px;font:12px/1.5 monospace;">` + esc(startErr) + `</pre>` +
		`<p style="margin:0 0 6px;">The server's log is in <code style="font:12px monospace;">` + esc(logFile) + `</code>:</p>` +
		`<pre style="white-space:pre-wrap;background:#efece4;border:.5px solid #c9c4b4;padding:10px 12px;font:12px/1.5 monospace;">` + esc(summaryOf(startErr)) + `</pre>` +
		`<p style="margin:12px 0 6px;font-weight:600;">Try:</p>` +
		`<ul style="margin:0;padding-left:20px;">` +
		`<li>Close the other Carrel, or anything else on the port, and open the app again.</li>` +
		`<li>Check that <code style="font:12px monospace;">` + esc(logFile) + `</code> can be written by this account.</li>` +
		`<li>Quit from the tray and open the app again; the log there has the whole story.</li>` +
		`</ul></main></body></html>`
}

// summaryOf is the error as the log would hold it: the first line, whole.
func summaryOf(err string) string {
	line, _, _ := strings.Cut(err, "\n")
	return line
}

// dropCookie removes one cookie of a request header, leaving the rest.
func dropCookie(r *http.Request, name string) {
	cookies := r.Cookies()
	if len(cookies) == 0 {
		return
	}
	kept := cookies[:0]
	for _, c := range cookies {
		if c.Name != name {
			kept = append(kept, c)
		}
	}
	r.Header.Del("Cookie")
	for _, c := range kept {
		r.AddCookie(c)
	}
}

// stop ends the listener. Idempotent, like localService.stop.
func (p *appProxy) stop() error {
	if p == nil || p.server == nil {
		return nil
	}
	return p.server.Close()
}

// appUserAgent is what the server reads (note 101): the application's name and
// version, and the system — «Carrel desktop/0.1.2 (windows)».
func appUserAgent() string {
	return fmt.Sprintf("Carrel desktop/%s (%s)", version, runtime.GOOS)
}

// statusLine is what the app's line says (D-1.2): the server's version and
// the app's, as a pair — «app 0.1.4 · server 0.6.6» —, then the address the
// window is on; in local mode the address is the local one, the line says
// «local» and names the data directory, which it sometimes takes to copy. A
// portable copy (D-7) says «portable» and names its folder.
// The server's version is read from /api/version (C-5.1): its answer carries
// no session and no markup. An instance that does not answer is not a
// refusal of the line — the window still opens, the pair just names the
// app's number alone.
func statusLine(appVersion, serverAddr string, isLocal bool, dataDir string, portable bool) string {
	server := serverVersion(serverAddr)
	line := fmt.Sprintf("app %s · server %s", appVersion, server)
	switch {
	case portable:
		// The folder itself, not the data inside it (frame desktop-4).
		line += fmt.Sprintf(" · portable %s", filepath.Dir(dataDir))
	case isLocal:
		line += fmt.Sprintf(" · local %s · data %s", serverAddr, dataDir)
	default:
		line += fmt.Sprintf(" · %s", serverAddr)
	}
	return line
}

// serverVersion reads the build of the instance the proxy forwards to.
// «unknown» is what a server older than /api/version says: the line still
// names the pair, one half of it honestly unknown. The address is normalised
// first: «http://host:8090api/version» is nobody's address (review 15.12.2026,
// step 8).
func serverVersion(serverAddr string) string {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(instanceURL(serverAddr, "api/version"))
	if err != nil {
		return "unknown"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "unknown"
	}
	var out struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&out); err != nil || out.Version == "" {
		return "unknown"
	}
	return out.Version
}

// instanceURL is path under the instance's address, with one slash between
// them whatever the address ends with.
func instanceURL(serverAddr, path string) string {
	return strings.TrimSuffix(serverAddr, "/") + "/" + strings.TrimPrefix(path, "/")
}
