package session

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

// Info is one live session as its owner's account page shows it (C-6
// SessionRow). The session ID is a cookie and never leaves the server:
// PublicID stands for it.
type Info struct {
	PublicID string
	Agent    string
	Address  string
	Started  time.Time
	LastSeen time.Time
	// SignIn is the secret that opened this session (D-1.3, S-27.2); empty
	// when the password did. Such a row outlives the process, not the idle
	// timeout: the secret opens the next session.
	SignIn string
	// FromApp — сеанс открыт собственным приложением Carrel (D-1.2).
	FromApp bool
}

// PublicID is the name a session is shown and ended by: derived from the
// SID one way, so knowing it opens nothing.
func publicID(sid string) string {
	sum := sha256.Sum256([]byte("carrel.session.public|" + sid))
	return hex.EncodeToString(sum[:8])
}

// PublicID is this session's shown name.
func (s *Session) PublicID() string { return publicID(s.id) }

// SetClient notes what the session was started from: the browser and the
// address, as the owner will recognise them. Memory only, like the session.
func (s *Session) SetClient(agent, address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agent, s.address = agent, address
}

// SetFromApp marks a session opened by Carrel's own application (D-1.2): the
// account menu then carries the line to the app's settings, which only the
// app's window can open. A browser's session has no such line.
func (s *Session) SetFromApp(fromApp bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fromApp = fromApp
}

// FromApp says whether the session was opened by the application.
func (s *Session) FromApp() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fromApp
}

// SetSignIn names the sign-in secret that opened the session (D-1.3): the
// row of the session list can then end the secret with it.
func (s *Session) SetSignIn(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signInID = id
}

// SignIn is the secret that opened the session, or empty for a password.
func (s *Session) SignIn() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signInID
}

// SessionsOf lists an account's live sessions, the most recently seen first.
func (m *Manager) SessionsOf(accountID string) []Info {
	now := time.Now()
	m.mu.Lock()
	var list []*Session
	for _, s := range m.byID {
		if s.accountID == accountID && !s.ended && !s.expiredAt(now) {
			list = append(list, s)
		}
	}
	m.mu.Unlock()
	out := make([]Info, 0, len(list))
	for _, s := range list {
		s.mu.Lock()
		out = append(out, Info{PublicID: publicID(s.id), Agent: s.agent, Address: s.address, Started: s.created, LastSeen: s.lastSeen, SignIn: s.signInID, FromApp: s.fromApp})
		s.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

// EndPublic ends one of an account's sessions by its shown name; another
// account's session answers like none. It returns the sign-in secret that
// opened the session, if one did: ending a session a secret bought means
// ending the secret too, or the next request would revive it (D-1.3).
func (m *Manager) EndPublic(accountID, public string) (signIn string, ended bool) {
	m.mu.Lock()
	var found *Session
	for id, s := range m.byID {
		if s.accountID == accountID && publicID(id) == public {
			found = s
			delete(m.byID, id)
			break
		}
	}
	m.mu.Unlock()
	if found == nil {
		return "", false
	}
	signIn = found.SignIn()
	found.end()
	return signIn, true
}

// SignInsOf lists the sign-in secrets the account's live sessions were
// opened with, «end every other session» among them.
func (m *Manager) SignInsOf(accountID string) []string {
	now := time.Now()
	m.mu.Lock()
	var list []*Session
	for _, s := range m.byID {
		if s.accountID == accountID && !s.ended && !s.expiredAt(now) {
			list = append(list, s)
		}
	}
	m.mu.Unlock()
	var out []string
	for _, s := range list {
		if id := s.SignIn(); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// EndSignIn ends every session an account opened with one sign-in secret
// (D-1.3, S-27.2): revoking the secret outlaws the sessions it bought. It
// returns how many ended.
func (m *Manager) EndSignIn(accountID, secretID string) int {
	m.mu.Lock()
	var gone []*Session
	for id, s := range m.byID {
		s.mu.Lock()
		match := s.accountID == accountID && s.signInID == secretID
		s.mu.Unlock()
		if match {
			gone = append(gone, s)
			delete(m.byID, id)
		}
	}
	m.mu.Unlock()
	for _, s := range gone {
		s.end()
	}
	return len(gone)
}
