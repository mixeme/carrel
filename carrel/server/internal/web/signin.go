package web

// «Remember this browser» and the desktop app's steadier cousin (D-1.3,
// S-27.2). A password sign-in can leave a secret in a long cookie; with no
// session cookie but that one, the server opens the data key with the secret
// and makes an ordinary session. The desktop app keeps the same secret in the
// OS keychain and sends it in the same cookie.
//
// A browser's secret rotates at every use, and one that comes back stale is
// taken for a stolen one: the record is revoked and the journal says so
// (user.RotateSignInSecret, user.RevokeSignInSecret). The app's secret does
// not rotate — the OS keychain is not a profile any extension may read — and
// that is what the record's From says.

import (
	"net/http"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/store"
)

const rememberCookieName = "carrel_remember"

// rememberCookie is the name «Remember this browser» writes.
func (s *Server) rememberCookie() string {
	if s.hostCookies() {
		return "__Host-" + rememberCookieName
	}
	return rememberCookieName
}

func (s *Server) setRememberCookie(w http.ResponseWriter, r *http.Request, secret string, until time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.rememberCookie(),
		Value:    secret,
		Path:     s.cookiePath(),
		Expires:  until,
		MaxAge:   int(time.Until(until).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secureCookies(r),
	})
}

func (s *Server) clearRememberCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.rememberCookie(),
		Value:    "",
		Path:     s.cookiePath(),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secureCookies(r),
	})
}

// isDesktopApp says the sign-in came from Carrel's own application: its
// User-Agent names it (Typecase's note 101).
func isDesktopApp(ua string) bool {
	return strings.Contains(ua, "Carrel desktop/") || strings.Contains(ua, "Carrel/")
}

// issueRemember hands a secret to the browser or the app, keeps it in the
// cookie and marks the session the password just opened with it: End on that
// row means «this browser no longer enters without the password», not merely
// «this session is over». from is store.SignInFromApp or
// store.SignInFromBrowser.
func (s *Server) issueRemember(w http.ResponseWriter, r *http.Request, sess *session.Session, dataKey [32]byte, from string) {
	id, secret, expires, err := s.users.IssueSignInSecret(r.Context(), sess.AccountID(), dataKey, agentLabel(r.UserAgent()), from)
	if err != nil {
		// The sign-in stands; only «remember» did not, and a second sheet over
		// the first would be worse than the omission.
		return
	}
	sess.SetSignIn(id)
	s.setRememberCookie(w, r, secret, expires)
}

// reviveRemember opens a session from the remember cookie when the request
// carries no session of its own. It writes the refreshed cookie and returns
// the session, or nil when there was nothing to open.
//
// It runs for GET and HEAD only. A POST is checked for the session's CSRF
// token before any handler sees it (middleware.go), and the token belongs to
// a session; a session made here would have just been handed its own token by
// the very request that changes something. So a POST without a session is a
// sign-in request, not a change: it goes to the page and the browser revives
// the session by loading it.
func (s *Server) reviveRemember(w http.ResponseWriter, r *http.Request) *session.Session {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return nil
	}
	c, err := r.Cookie(s.rememberCookie())
	if err != nil || c.Value == "" {
		return nil
	}
	start := time.Now()
	if !s.limit.allowAnon(s.clientIP(r), start) {
		return nil
	}
	signed, ok := s.users.UnlockSignIn(r.Context(), c.Value)
	if !ok {
		// Expired, revoked or unknown: the cookie goes, quietly. A stale
		// secret is a stolen one; its line is written where the record is
		// found — user.RotateSignInSecret names the old one.
		s.clearRememberCookie(w, r)
		return nil
	}
	sess, err := s.sessions.Create(signed.UserID, signed.Login, signed.DataKey)
	if err != nil {
		return nil
	}
	sess.SetSignIn(signed.SecretID)
	sess.SetClient(signed.Name, s.clientIP(r))
	sess.SetFromApp(isDesktopApp(r.UserAgent()))
	if signed.From == store.SignInFromBrowser {
		// A browser's secret is good once: the use above was the last, and
		// the cookie carries the next.
		if next, err := s.users.RotateSignInSecret(r.Context(), signed.SecretID, signed.DataKey); err == nil {
			if rec, live := s.users.SignInSecretOf(signed.UserID, signed.SecretID); live {
				s.setRememberCookie(w, r, next, rec.ExpiresAt)
			}
		}
	}
	s.setSessionCookie(w, r, sess.ID())
	return sess
}
