package user

import (
	"context"

	"carrel.dev/carrel/server/internal/crypt"
	"carrel.dev/carrel/server/internal/store"
)

func inviteByID(st *store.State, id string) *store.Invite {
	for i := range st.Invites {
		if st.Invites[i].ID == id {
			return &st.Invites[i]
		}
	}
	return nil
}

func wouldRemoveLastAdmin(st *store.State, u *store.User, newRole store.Role) bool {
	if u == nil || u.Role != store.RoleAdmin || u.Disabled {
		return false
	}
	if newRole == store.RoleAdmin {
		return false
	}
	return store.AdminCount(st) <= 1
}

// RevokeInvite withdraws a live invitation (S-10.3).
func (s *Service) RevokeInvite(actorID, inviteID string) error {
	now := s.now()
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		inv := inviteByID(st, inviteID)
		if inv == nil || !inviteLive(inv, now) {
			return nil, ErrNotFound
		}
		inv.Revoked = true
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.invite.revoke", Whom: inv.Login,
		}}, nil
	})
}

// ExtendInvite pushes expiry to now + InviteTTL without changing the secret
// (architecture.md).
func (s *Service) ExtendInvite(actorID, inviteID string) error {
	now := s.now()
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		inv := inviteByID(st, inviteID)
		if inv == nil || !inviteLive(inv, now) {
			return nil, ErrNotFound
		}
		inv.ExpiresAt = now.Add(inviteTTL(st))
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.invite.extend", Whom: inv.Login,
		}}, nil
	})
}

// DeleteUser removes an account after the administrator types its login
// (S-10.6). Data and sessions are destroyed; the last administrator cannot
// be removed.
func (s *Service) DeleteUser(actorID, targetID, loginConfirm string) error {
	defer s.devicesChanged(targetID) // the proxy forgets the keys it opened
	loginConfirm = normalizeLogin(loginConfirm)
	err := s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil {
			return nil, ErrNotFound
		}
		if normalizeLogin(u.Login) != loginConfirm {
			return nil, ErrLoginConfirm
		}
		if u.Role == store.RoleAdmin && store.AdminCount(st) <= 1 {
			return nil, ErrLastAdmin
		}
		login := u.Login
		removeUser(st, targetID, login)
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "user.delete", Whom: login,
		}}, nil
	})
	if err != nil {
		return err
	}
	// Sessions end after Mutate: their OnEnd closes mailbox connections,
	// which must not hold the instance's state lock.
	s.mgr.EndAccount(targetID)
	return nil
}

// SetUserRole changes an account role; demoting the last administrator is
// refused (S-10.6).
func (s *Service) SetUserRole(actorID, targetID string, role store.Role) error {
	if role != store.RoleAdmin && role != store.RoleUser {
		return ErrNotFound
	}
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil {
			return nil, ErrNotFound
		}
		if wouldRemoveLastAdmin(st, u, role) {
			return nil, ErrLastAdmin
		}
		u.Role = role
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "user.role.set", Whom: u.Login,
		}}, nil
	})
}

// EndUserSessions terminates every live session of one account (S-10.6).
func (s *Service) EndUserSessions(actorID, targetID string) error {
	err := s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil {
			return nil, ErrNotFound
		}
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "user.sessions.end", Whom: u.Login,
		}}, nil
	})
	if err != nil {
		return err
	}
	s.mgr.EndAccount(targetID)
	return nil
}

// AdminResetPassword is «Reset a password» (s-admin-13, S-10.6): the
// account is wiped as by the two steps of /forgot — the connections sealed
// with the old password, the published links, the external triggers and the
// devices go — and opens with the temporary password the administrator typed,
// which the person changes at the next sign-in. Every wipe token of the
// person burns (Ф2-4), every session ends. The password goes into the key
// derivation and nowhere else: not into the state, not into the journal
// (user.reset). A disabled account and the administrator's own are not reset
// here.
func (s *Service) AdminResetPassword(ctx context.Context, actorID, targetID, temp string) error {
	if err := validatePassword(temp); err != nil {
		return err
	}
	now := s.now()
	var wiped string
	defer func() {
		if wiped != "" {
			s.devicesChanged(wiped)
		}
	}()
	var endID string
	err := s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil || u.Disabled || u.ID == actorID {
			return nil, ErrNotFound
		}
		store.WipeAccount(st, u)
		if err := store.ApplyPassword(ctx, u, u.Login, temp, st, now); err != nil {
			return nil, err
		}
		u.MustChangePassword = true
		burnWipeTokens(st, u.ID)
		pruneTokens(st, now)
		endID = u.ID
		store.NotePassword(u, now, "user.reset", actorLogin(st, actorID))
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.reset", Whom: u.Login,
		}}, nil
	})
	if err != nil {
		return err
	}
	wiped = endID
	s.mgr.EndAccount(endID)
	return nil
}

// SetSelfRegEnabled toggles open registration on the instance.
func (s *Service) SetSelfRegEnabled(actorID string, enabled bool) error {
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		// s-admin-1: «Cannot be turned on until mail works.» — nobody who
		// registered could confirm the address.
		if enabled && !st.Settings.SelfRegEnabled && !st.Settings.SMTP.Configured() {
			return nil, ErrSelfRegNeedsMail
		}
		st.Settings.SelfRegEnabled = enabled
		detail := "off"
		if enabled {
			detail = "on"
		}
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "settings.selfreg", Detail: detail,
		}}, nil
	})
}

func removeUser(st *store.State, userID, login string) {
	kept := st.Users[:0]
	for _, u := range st.Users {
		if u.ID != userID {
			kept = append(kept, u)
		}
	}
	st.Users = kept
	if login != "" {
		inv := st.Invites[:0]
		for _, x := range st.Invites {
			if normalizeLogin(x.Login) != normalizeLogin(login) {
				inv = append(inv, x)
			}
		}
		st.Invites = inv
	}
	tok := st.Tokens[:0]
	for _, t := range st.Tokens {
		if t.UserID != userID {
			tok = append(tok, t)
		}
	}
	st.Tokens = tok
	// The account's published links and its backups' state go with it, the
	// envelopes they hold wiped (s-admin-34: «Carrel forgets … published
	// links, devices, backups»): a link's carries a connection's
	// credentials, a job's trigger the data key under the server's key.
	pub := st.Published[:0]
	for _, l := range st.Published {
		if l.UserID == userID {
			crypt.Wipe(l.Envelope)
			continue
		}
		pub = append(pub, l)
	}
	st.Published = pub
	bk := st.Backups[:0]
	for _, b := range st.Backups {
		if b.UserID == userID {
			crypt.Wipe(b.KeyEnvelope)
			continue
		}
		bk = append(bk, b)
	}
	st.Backups = bk
}
