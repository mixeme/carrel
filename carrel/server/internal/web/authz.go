package web

import (
	"net/http"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

func (s *Server) requireLogin(w http.ResponseWriter, r *http.Request) (*session.Session, bool) {
	sess, ok := s.sessionFrom(r)
	if !ok {
		// No session cookie, but «Remember this browser» or the app's secret
		// may open one without the password (D-1.3, S-27.2). A fragment asks
		// for a page's part, and a page not open on the server has no part:
		// the revive is for whole pages only.
		if !render.WantsFragment(r) {
			if sess = s.reviveRemember(w, r); sess != nil {
				ok = true
			}
		}
	}
	if !ok {
		if render.WantsFragment(r) {
			s.notFound(w, r)
			return nil, false
		}
		s.redirect(w, r, "/login")
		return nil, false
	}
	sess.Touch(time.Now())
	return sess, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (*session.Session, bool) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return nil, false
	}
	if !s.users.IsAdmin(sess.AccountID()) {
		s.notFound(w, r)
		return nil, false
	}
	return sess, true
}

// checkOwnership returns false and writes 404 when the viewer does not own the
// resource. Foreign and missing are indistinguishable (S-9.5). The checks
// read the catalog the request holds (finding 5): the same opening the page
// is drawn from.
func (s *Server) checkOwnership(w http.ResponseWriter, r *http.Request, sess *session.Session, account, col, uid string) bool {
	_, live := sess.DataKey()
	if !live {
		s.notFound(w, r)
		return false
	}
	if account == "" && col == "" && uid == "" {
		return true
	}
	blob := s.catalogOf(r.Context(), sess)
	if account != "" && !ownedAccount(blob, account) {
		s.notFound(w, r)
		return false
	}
	if col != "" && !ownedCollection(blob, account, col) {
		s.notFound(w, r)
		return false
	}
	if uid != "" && !ownedCollection(blob, account, col) {
		s.notFound(w, r)
		return false
	}
	return true
}

// ownedAccount is user.OwnsAccount's answer from an opened catalog: a
// connection or a subscription of the person (S-25.2).
func ownedAccount(blob sealed.Blob, account string) bool {
	if account == "" {
		return false
	}
	_, ok := blob.Connection(account)
	return ok
}

// ownedCollection is user.OwnsCollection's answer from an opened catalog: a
// live entry of the account, a gone one answering like a foreign one.
func ownedCollection(blob sealed.Blob, account, col string) bool {
	if account == "" || col == "" {
		return false
	}
	c, ok := blob.Collection(account, col)
	return ok && !c.Gone
}

func (s *Server) rejectPathTraversal(w http.ResponseWriter, r *http.Request, path string) bool {
	if path == "" {
		return true
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." {
			s.notFound(w, r)
			return false
		}
	}
	return true
}

// tokenNotFound responds uniformly for invalid, used, revoked, or expired
// secrets (S-9.5, S-10.7, C-11) with constant minimum delay: one page,
// «This link does not work» (rest-1), 404 — «not found» is true of a link
// that never was, and it is the only thing the answer may say. Nothing in
// it depends on the route or the secret: the words, the door and the
// headers are the same for /invite/, /forgot/, /confirm-email/ and /p/
// (their no-referrer is set by the path's family, not by the secret), and
// for the backup trigger's /api/backup/ as well.
func (s *Server) tokenNotFound(w http.ResponseWriter, r *http.Request, start time.Time) {
	constantTimeDelay(start, 200*time.Millisecond)
	s.writePage(w, r, http.StatusNotFound, view.DeadLinkPage{
		Plain: view.Plain{
			Title: "This link does not work",
			Lede:  line("It may have expired, been used already, or been withdrawn. Ask whoever sent it for a new one."),
		},
		SignIn: view.Action{ID: "deadlink.login", Label: "Sign in", Href: s.route("/login"), Method: "GET", Primary: true, Enabled: true},
	})
}
