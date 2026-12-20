package user

// Sign-in secrets (D-1.3, S-27.2): a password sign-in hands out a secret, and
// under it the server keeps a wrapper of the data key. The desktop app keeps
// its secret in the OS keychain, a browser in a long cookie; a session dies
// with the process, the secret does not. 32 random bytes are the key itself —
// a uniformly random secret needs no derivation — and the record is found by
// the id the secret carries in the clear: knowing the id opens nothing, the
// wrapper answers that, bound to the login and the id by its AAD.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/crypt"
	"carrel.dev/carrel/server/internal/store"
)

const (
	signInPrefix = "s-"
	// maxSignInSecrets is how many records one account keeps: a browser that
	// was asked to be remembered, the app, a few more. Past it the oldest
	// goes, a forgotten browser before a used one.
	maxSignInSecrets = 20
	// signInSecretBytes is the secret's own length: the wrapper's key.
	signInSecretBytes = crypt.KeyLen
	// signInRaceWindow is how long after a rotation a rotated-out browser
	// secret counts as the other tab of one browser, not a theft (finding 55;
	// the owner's decision of 20.12.2026, E). Two tabs of one cookie jar
	// arrive within moments of each other; a kept copy comes later.
	signInRaceWindow = 10 * time.Second
)

// NewSignInSecretID returns s- + 10 Crockford chars.
func NewSignInSecretID() (string, error) {
	return newEntityID(signInPrefix)
}

// IssueSignInSecret makes a secret and its wrapper, returned this once. The
// caller has just checked the password (S-27.2). from is store.SignInFromApp
// or store.SignInFromBrowser.
func (s *Service) IssueSignInSecret(ctx context.Context, userID string, dataKey [crypt.KeyLen]byte, agent, from string) (id, secret string, expires time.Time, err error) {
	id, err = NewSignInSecretID()
	if err != nil {
		return "", "", time.Time{}, err
	}
	raw := make([]byte, signInSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", time.Time{}, err
	}
	defer crypt.Wipe(raw)
	secret = id + "." + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	expires = now.Add(conf.SignInSecretTTL)
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(userID)
		if u == nil || u.Disabled {
			return nil, ErrNotFound
		}
		wrapped, err := crypt.WrapSignInKey(key32(raw), dataKey, u.Login, id)
		if err != nil {
			return nil, err
		}
		keepSignInSecrets(u, now)
		u.SignInSecrets = append(u.SignInSecrets, store.SignInSecret{
			ID: id, Name: agent, From: from, WrappedKey: wrapped, Created: now, ExpiresAt: expires,
		})
		return []store.AuditEntry{{When: now, Who: u.Login, What: "signin.issue", Whom: id, Detail: from + ": " + agent}}, nil
	})
	if err != nil {
		return "", "", time.Time{}, err
	}
	return id, secret, expires, nil
}

// keepSignInSecrets drops what expired and the oldest past the cap. Call
// inside Mutate.
func keepSignInSecrets(u *store.User, now time.Time) {
	kept := u.SignInSecrets[:0]
	for _, r := range u.SignInSecrets {
		if now.Before(r.ExpiresAt) {
			kept = append(kept, r)
		}
	}
	if len(kept) >= maxSignInSecrets {
		kept = kept[len(kept)-maxSignInSecrets+1:]
	}
	u.SignInSecrets = kept
}

// splitSignInSecret reads the id and the key bytes of a secret.
func splitSignInSecret(secret string) (id string, raw []byte, ok bool) {
	id, rest, found := strings.Cut(secret, ".")
	if !found || !strings.HasPrefix(id, signInPrefix) {
		return "", nil, false
	}
	b, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || len(b) != signInSecretBytes {
		return "", nil, false
	}
	return id, b, true
}

// UnlockSignIn opens the data key with a sign-in secret: the account, its
// login, the key and the record that matched. A secret past its day opens
// nothing and its record goes. The use is journaled.
func (s *Service) UnlockSignIn(ctx context.Context, secret string) (signed store.SignedIn, ok bool) {
	id, raw, good := splitSignInSecret(secret)
	if !good {
		return signed, false
	}
	defer crypt.Wipe(raw)
	snap := s.st.Snapshot()
	var u *store.User
	var rec store.SignInSecret
	for i := range snap.Users {
		x := &snap.Users[i]
		if x.Disabled {
			continue
		}
		for _, r := range x.SignInSecrets {
			if r.ID == id {
				u, rec = x, r
				break
			}
		}
		if u != nil {
			break
		}
	}
	if u == nil {
		return signed, false
	}
	now := s.now()
	if !now.Before(rec.ExpiresAt) {
		_ = s.RevokeSignInSecret(u.ID, id)
		return signed, false
	}
	key, err := crypt.UnwrapSignInKey(key32(raw), rec.WrappedKey, u.Login, id)
	if err != nil {
		// The record is live but this secret is not the one it holds. For a
		// browser that is a stolen secret: rotation invalidates the old one at
		// every use, so a stale one arriving means somebody kept a copy
		// (S-27.2). The record goes and the journal says why. The app's secret
		// never rotates, so a mismatch there is a corrupted record, not a
		// theft, and nothing is revoked on its word.
		//
		// Right after a rotation it is the other tab of one browser more
		// likely than a theft (review 15.12.2026, finding 55; the owner's
		// decision of 20.12.2026, E): the tabs share one cookie jar, and the
		// loser still carries the secret the winner just rotated out. It
		// opens nothing and is handed nothing; the record stands, and the
		// next load of the browser carries the winner's cookie.
		if rec.From == store.SignInFromBrowser && now.Sub(rec.LastUsed) >= signInRaceWindow {
			s.revokeStale(u.Login, u.ID, id)
		}
		return signed, false
	}
	_ = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		x := st.UserByID(u.ID)
		if x == nil {
			return nil, nil
		}
		for i := range x.SignInSecrets {
			if x.SignInSecrets[i].ID == id {
				x.SignInSecrets[i].LastUsed = now
			}
		}
		return []store.AuditEntry{{When: now, Who: u.Login, What: "signin.use", Whom: id, Detail: rec.From}}, nil
	})
	return store.SignedIn{UserID: u.ID, Login: u.Login, DataKey: key, SecretID: rec.ID, Name: rec.Name, From: rec.From}, true
}

// RotateSignInSecret gives a browser a secret it has not used before and
// keeps the record: its id and its day stand, the wrapper is new (S-27.2).
func (s *Service) RotateSignInSecret(ctx context.Context, secretID string, dataKey [crypt.KeyLen]byte) (string, error) {
	raw := make([]byte, signInSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	defer crypt.Wipe(raw)
	secret := secretID + "." + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	err := s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		for i := range st.Users {
			u := &st.Users[i]
			for j := range u.SignInSecrets {
				r := &u.SignInSecrets[j]
				if r.ID != secretID {
					continue
				}
				if !now.Before(r.ExpiresAt) {
					return nil, ErrNotFound
				}
				wrapped, err := crypt.WrapSignInKey(key32(raw), dataKey, u.Login, r.ID)
				if err != nil {
					return nil, err
				}
				r.WrappedKey = wrapped
				r.LastUsed = now
				return []store.AuditEntry{{When: now, Who: u.Login, What: "signin.rotate", Whom: r.ID}}, nil
			}
		}
		return nil, ErrNotFound
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// revokeStale revokes a browser's record whose secret came back wrong, and
// writes the line that says why: the next use of a rotated-out secret is the
// only way a stolen one shows itself (S-27.2).
func (s *Service) revokeStale(login, userID, id string) {
	now := s.now()
	_ = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(userID)
		if u == nil {
			return nil, nil
		}
		kept := u.SignInSecrets[:0]
		found := false
		for _, r := range u.SignInSecrets {
			if r.ID == id {
				found = true
				continue
			}
			kept = append(kept, r)
		}
		if !found {
			return nil, nil
		}
		u.SignInSecrets = kept
		// «secret» is a word the journal refuses (store.validateAudit): a
		// line names the event, not the thing that leaked.
		return []store.AuditEntry{{When: now, Who: login, What: "signin.stale", Whom: id, Detail: "a rotated-out sign-in came back: revoked"}}, nil
	})
}

// RevokeSignInSecret deletes the record: from this request on the secret
// opens nothing.
func (s *Service) RevokeSignInSecret(userID, id string) error {
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(userID)
		if u == nil {
			return nil, ErrNotFound
		}
		kept := u.SignInSecrets[:0]
		found := false
		for _, r := range u.SignInSecrets {
			if r.ID == id {
				found = true
				continue
			}
			kept = append(kept, r)
		}
		if !found {
			return nil, ErrNotFound
		}
		u.SignInSecrets = kept
		return []store.AuditEntry{{When: s.now(), Who: u.Login, What: "signin.revoke", Whom: id}}, nil
	})
}

// SignInSecretOf is one record of an account, live or not.
func (s *Service) SignInSecretOf(userID, id string) (store.SignInSecret, bool) {
	snap := s.st.Snapshot()
	if u := snap.UserByID(userID); u != nil {
		for _, r := range u.SignInSecrets {
			if r.ID == id {
				return r, true
			}
		}
	}
	return store.SignInSecret{}, false
}

// SignInSecrets are the account's records, oldest first.
func (s *Service) SignInSecrets(userID string) []store.SignInSecret {
	snap := s.st.Snapshot()
	if u := snap.UserByID(userID); u != nil {
		return u.SignInSecrets
	}
	return nil
}

// extendSignInSecrets moves the day of every record of the account: a
// password sign-in is what a secret's 30 days count from (S-27.2). Call
// inside Mutate.
func extendSignInSecrets(u *store.User, now time.Time) {
	for i := range u.SignInSecrets {
		u.SignInSecrets[i].ExpiresAt = now.Add(conf.SignInSecretTTL)
	}
}
