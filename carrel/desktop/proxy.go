// The app-side proxy (D-1.3): every request of the window goes through it, so
// the server sees a desktop application, not a browser. Wails on Windows
// appends only «wails.io» to the engine's agent and takes no per-request
// headers from the options, so the rewrite happens here — the server's
// isDesktopApp (S-27.2, note 101) reads «Carrel desktop/<version>» and issues
// the app's own kind of sign-in secret: one that does not rotate.
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"runtime"
	"time"
)

// rememberCookie is the name the server hands its sign-in secret under
// (internal/web/signin.go). It names one string in two places; the guard
// against a silent rename is that the proxy's own check below would fail
// to see the cookie at all — TestProxyKeepsTheSecretOutOfTheWindow.
const rememberCookie = "carrel_remember"

// appProxy is the listener the window opens; it forwards to the instance.
type appProxy struct {
	addr   string // http://127.0.0.1:<port>/ — what the window opens
	server *http.Server
}

// startProxy listens on a free loopback port and forwards to serverAddr with
// the User-Agent of the application. The sign-in secret the server sets never
// reaches the window: it goes to the OS keychain (D-1.3, decision of
// 15.12.2026), and comes back from there on later requests.
func startProxy(serverAddr string) (*appProxy, error) {
	target, err := url.Parse(serverAddr)
	if err != nil {
		return nil, fmt.Errorf("server address: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("proxy port: %w", err)
	}
	proxy := &httputil.ReverseProxy{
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
		// out here and put in the OS keychain instead.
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
			return nil
		},
	}
	s := &appProxy{
		addr: "http://" + ln.Addr().String() + "/",
		server: &http.Server{
			Handler:           proxy,
			ReadHeaderTimeout: 20 * time.Second,
		},
	}
	go func() { _ = s.server.Serve(ln) }()
	return s, nil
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
