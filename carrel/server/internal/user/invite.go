package user

import (
	"context"
	"errors"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	cmail "carrel.dev/carrel/server/internal/mail"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/view"
)

const (
	tokenEmailConfirm = "email_confirm"
	tokenForgotWipe   = "forgot_wipe"
	tokenConsoleWipe  = "console_wipe"
)

func inviteLive(inv *store.Invite, now time.Time) bool {
	return !inv.Revoked && !inv.Used && now.Before(inv.ExpiresAt)
}

func hasLiveInvite(st *store.State, login string, now time.Time) bool {
	for i := range st.Invites {
		if st.Invites[i].Login == login && inviteLive(&st.Invites[i], now) {
			return true
		}
	}
	return false
}

func (s *Service) InviteValid(ctx context.Context, token string) bool {
	hash, err := hashToken(token)
	if err != nil {
		return false
	}
	snap := s.st.Snapshot()
	now := s.now()
	for i := range snap.Invites {
		inv := &snap.Invites[i]
		if !inviteLive(inv, now) {
			continue
		}
		if verifyHash(inv.SecretHash, hash) {
			return true
		}
	}
	return false
}

// InviteFor is what a live invitation says of itself, and whether the token
// is one.
func (s *Service) InviteFor(ctx context.Context, token string) (inv OpenInvite, valid bool) {
	hash, err := hashToken(token)
	if err != nil {
		return OpenInvite{}, false
	}
	snap := s.st.Snapshot()
	now := s.now()
	for i := range snap.Invites {
		in := &snap.Invites[i]
		if inviteLive(in, now) && verifyHash(in.SecretHash, hash) {
			return OpenInvite{Login: in.Login, Email: in.Email, By: in.By}, true
		}
	}
	return OpenInvite{}, false
}

// OpenInvite is what the page of an invitation shows (s-auth-12): the
// login it names (made before v0.2.68; empty — the person chooses one), the
// address it went to by letter (empty for a link), and who made it.
type OpenInvite struct {
	Login, Email, By string
}

// CompleteInvite accepts an invitation that names its login, with the
// address it names.
func (s *Service) CompleteInvite(ctx context.Context, token, password string) error {
	_, err := s.AcceptInvite(ctx, token, "", "", password)
	return err
}

// AcceptInvite sets the invited person's password and makes the account
// with the invitation's role (s-admin-8). An invitation naming no login
// takes the one the person chose; a login taken meanwhile — by an account,
// or by another invitation still waiting for it — answers ErrLoginTaken and
// leaves the invitation alive. email is the address the person gave
// (s-auth-12, -14; the owner's decision of 02.10.2026): empty — the one the
// invitation names; not one address — ErrBadAddress. Only the address the
// letter of the invitation went to is proven; any other waits as pending,
// and confirm is the token of its link for the mail layer.
func (s *Service) AcceptInvite(ctx context.Context, token, login, email, password string) (confirm string, err error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	hash, err := hashToken(token)
	if err != nil {
		return "", ErrNotFound
	}
	if email = strings.TrimSpace(email); email != "" {
		addrs, err := cmail.Addresses([]string{email})
		if err != nil || len(addrs) != 1 {
			return "", ErrBadAddress
		}
		email = addrs[0]
	}
	raw, confirmHash, err := newSecret()
	if err != nil {
		return "", err
	}
	login = normalizeLogin(login)
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		var inv *store.Invite
		for i := range st.Invites {
			if inviteLive(&st.Invites[i], now) && verifyHash(st.Invites[i].SecretHash, hash) {
				inv = &st.Invites[i]
				break
			}
		}
		if inv == nil {
			return nil, ErrNotFound
		}
		name := inv.Login
		if name == "" {
			if login == "" {
				return nil, ErrLoginEmpty
			}
			if st.UserByLogin(login) != nil || hasLiveInvite(st, login, now) {
				return nil, ErrLoginTaken
			}
			name = login
		}
		u := st.UserByLogin(name)
		if u != nil && len(u.LoginHash) > 0 {
			return nil, ErrLoginTaken
		}
		role := inviteRole(inv)
		if u == nil {
			id, err := NewUserID()
			if err != nil {
				return nil, err
			}
			st.Users = append(st.Users, store.User{
				ID: id, Login: name, Email: inv.Email, Role: role, CreatedAt: now,
			})
			u = st.UserByLogin(name)
		}
		u.Role = role
		applyEscrowCoverage(st, u)
		if err := store.ApplyPassword(ctx, u, u.Login, password, st, now); err != nil {
			return nil, err
		}
		// The address is proven only when the invitation went to it: a link
		// handed over proves nothing about the address typed beside it, and
		// with Reply-To (S-26.1) a wrong one sends people's answers to a
		// stranger.
		// An unproven address waits as pending with a link of its own — in
		// Email it would lock the person out: sign-in refuses an
		// unconfirmed Email (registration).
		address := email
		if address == "" {
			address = inv.Email
		}
		u.Email, u.PendingEmail, u.EmailConfirmed, u.EmailConfirmedAt = "", "", false, nil
		burnTokens(st, u.ID, tokenEmailConfirm)
		switch {
		case address != "" && inv.Mailed == "sent" && strings.EqualFold(address, inv.Email):
			u.Email, u.EmailConfirmed, u.EmailConfirmedAt = address, true, &now
			raw = ""
		case address != "":
			u.PendingEmail = address
			st.Tokens = append(st.Tokens, store.SecretToken{
				Kind: tokenEmailConfirm, Hash: confirmHash, UserID: u.ID, Email: address,
				CreatedAt: now, ExpiresAt: now.Add(conf.EmailConfirmTTL),
			})
		default:
			raw = ""
		}
		inv.Login = name
		inv.Used = true
		burnWipeTokens(st, u.ID)
		pruneTokens(st, now)
		return []store.AuditEntry{{
			When: now, Who: u.Login, What: "user.invite.complete", Whom: u.Login, Detail: roleDetail(role),
		}}, nil
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

// inviteRole is the role an invitation gives: a user unless it says
// otherwise (invitations before v0.2.68 said nothing).
func inviteRole(inv *store.Invite) store.Role {
	if inv.Role == store.RoleAdmin {
		return store.RoleAdmin
	}
	return store.RoleUser
}

// roleDetail is the role in the journal's words: a value of the event
// dictionary, never a field of the request.
func roleDetail(role store.Role) string {
	if role == store.RoleAdmin {
		return "role=admin"
	}
	return "role=user"
}

// CreateInvite adds an invitation for a named login, a user, and returns
// the raw secret for the link. A second invitation for the same login
// replaces the secret: the earlier link stops working (S-10.3). The panel
// makes invitations without a login (Invite); this one serves the tests and
// the invitations made before v0.2.68 are of its kind.
func (s *Service) CreateInvite(actorID, login, email string) (secret string, err error) {
	login = normalizeLogin(login)
	if login == "" {
		return "", ErrNotFound
	}
	return s.createInvite(actorID, login, email, store.RoleUser)
}

// Invite is the invitation of s-admin-1: the role chosen first, no login —
// the person chooses it with the password — and an address when it goes by
// letter.
func (s *Service) Invite(actorID, email string, role store.Role) (secret string, err error) {
	if role != store.RoleAdmin && role != store.RoleUser {
		return "", ErrNotFound
	}
	if email = strings.TrimSpace(email); email != "" {
		addrs, err := cmail.Addresses([]string{email})
		if err != nil || len(addrs) != 1 {
			return "", ErrBadAddress
		}
		email = addrs[0]
	}
	return s.createInvite(actorID, "", email, role)
}

func (s *Service) createInvite(actorID, login, email string, role store.Role) (secret string, err error) {
	raw, hash, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		if login != "" {
			if u := st.UserByLogin(login); u != nil && len(u.LoginHash) > 0 {
				return nil, ErrLoginTaken
			}
			for i := range st.Invites {
				if st.Invites[i].Login == login && inviteLive(&st.Invites[i], now) {
					st.Invites[i].Revoked = true
				}
			}
		}
		inviteID, err := NewInviteID()
		if err != nil {
			return nil, err
		}
		st.Invites = append(st.Invites, store.Invite{
			ID: inviteID, Login: login, Email: email, Role: role, By: actorLogin(st, actorID),
			SecretHash: hash, Secret: raw, CreatedAt: now, ExpiresAt: now.Add(inviteTTL(st)),
		})
		if login != "" {
			if st.UserByLogin(login) == nil {
				userID, err := NewUserID()
				if err != nil {
					return nil, err
				}
				st.Users = append(st.Users, store.User{
					ID: userID, Login: login, Email: email, Role: role, CreatedAt: now,
				})
			}
			applyEscrowCoverage(st, st.UserByLogin(login))
		}
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.invite.create", Whom: login, Detail: roleDetail(role),
		}}, nil
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

// ResendInvite gives a live invitation by letter a new secret and a new
// term (S-10.3, «отправить повторно с заменой секрета»): the link sent
// before stops working. It returns the secret and the address for the mail
// layer.
func (s *Service) ResendInvite(actorID, inviteID string) (secret, email string, err error) {
	raw, hash, err := newSecret()
	if err != nil {
		return "", "", err
	}
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		inv := inviteByID(st, inviteID)
		if inv == nil || !inviteLive(inv, now) || inv.Email == "" {
			return nil, ErrNotFound
		}
		inv.SecretHash, inv.Secret = hash, raw
		inv.ExpiresAt = now.Add(inviteTTL(st))
		inv.Mailed, inv.MailReply = "", ""
		email = inv.Email
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.invite.resend", Whom: inv.Login,
		}}, nil
	})
	if err != nil {
		return "", "", err
	}
	return raw, email, nil
}

// CreateUser is the temporary password of s-admin-1 (S-10.2): the account
// is made at once with the role, and the first sign-in asks for a new
// password — until then the administrator who handed this one over can sign
// in as the person, and the card says so. The password goes into the key
// derivation and nowhere else: not into the state, not into the journal.
// An address typed here is the administrator's word and waits unconfirmed.
// CheckNewUser is every refusal CreateUser would give, by the field it
// stands at — login, email, password —, all at once (Ад12; s-admin-19): a
// form answered one refusal at a time is sent again for each. Empty — none.
func (s *Service) CheckNewUser(login, email, password string) map[string]error {
	out := map[string]error{}
	login = normalizeLogin(login)
	snap := s.st.Snapshot()
	switch {
	case login == "":
		out["login"] = ErrLoginEmpty
	case snap.UserByLogin(login) != nil || hasLiveInvite(&snap, login, s.now()):
		out["login"] = ErrLoginTaken
	}
	if email = strings.TrimSpace(email); email != "" {
		if addrs, err := cmail.Addresses([]string{email}); err != nil || len(addrs) != 1 {
			out["email"] = ErrBadAddress
		}
	}
	if err := validatePassword(password); err != nil {
		out["password"] = err
	}
	return out
}

func (s *Service) CreateUser(ctx context.Context, actorID, login, email, password string, role store.Role) error {
	if role != store.RoleAdmin && role != store.RoleUser {
		return ErrNotFound
	}
	login = normalizeLogin(login)
	if login == "" {
		return ErrLoginEmpty
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	if email = strings.TrimSpace(email); email != "" {
		addrs, err := cmail.Addresses([]string{email})
		if err != nil || len(addrs) != 1 {
			return ErrBadAddress
		}
		email = addrs[0]
	}
	now := s.now()
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		if st.UserByLogin(login) != nil || hasLiveInvite(st, login, now) {
			return nil, ErrLoginTaken
		}
		id, err := NewUserID()
		if err != nil {
			return nil, err
		}
		st.Users = append(st.Users, store.User{
			ID: id, Login: login, Role: role, CreatedAt: now, PendingEmail: email,
		})
		u := st.UserByLogin(login)
		applyEscrowCoverage(st, u)
		if err := store.ApplyPassword(ctx, u, login, password, st, now); err != nil {
			return nil, err
		}
		u.MustChangePassword = true
		burnWipeTokens(st, u.ID)
		return []store.AuditEntry{{
			When: now, Who: actorLogin(st, actorID), What: "user.create", Whom: login, Detail: roleDetail(role),
		}}, nil
	})
}

// SuggestPassword is a temporary password a form offers (s-admin-1,
// s-admin-6): made here, kept nowhere.
func (s *Service) SuggestPassword() string {
	pw, err := newTempPassword()
	if err != nil {
		return ""
	}
	return pw
}

// Register creates an unconfirmed account and returns the confirmation
// token for the mail layer (S-10.2). An existing record is reused only when
// it is this same self-registration still awaiting confirmation: same login,
// same address, a password already set, and no invitation pending for the
// login. Anything else is somebody's account and answers ErrLoginTaken —
// open registration must never wipe or take over an existing record.
func (s *Service) Register(ctx context.Context, login, email, password string) (token string, err error) {
	if !s.RegisterOpen() {
		return "", ErrNotFound
	}
	if err := validatePassword(password); err != nil {
		return "", err
	}
	login = normalizeLogin(login)
	email = strings.TrimSpace(email)
	if login == "" || email == "" {
		return "", ErrNotFound
	}
	raw, hash, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		pruneTokens(st, now)
		u := st.UserByLogin(login)
		if u != nil {
			resubmit := u.Email != "" && !u.EmailConfirmed && len(u.LoginHash) > 0 &&
				strings.EqualFold(u.Email, email) && !hasLiveInvite(st, login, now)
			if !resubmit {
				return nil, ErrLoginTaken
			}
			store.WipeAccount(st, u)
			burnTokens(st, u.ID, tokenEmailConfirm)
		} else {
			if hasLiveInvite(st, login, now) {
				return nil, ErrLoginTaken
			}
			id, err := NewUserID()
			if err != nil {
				return nil, err
			}
			st.Users = append(st.Users, store.User{
				ID: id, Login: login, Email: email, Role: store.RoleUser, CreatedAt: now,
			})
			u = st.UserByLogin(login)
		}
		applyEscrowCoverage(st, u)
		if err := store.ApplyPassword(ctx, u, login, password, st, now); err != nil {
			return nil, err
		}
		u.EmailConfirmed, u.EmailConfirmedAt = false, nil
		burnWipeTokens(st, u.ID)
		st.Tokens = append(st.Tokens, store.SecretToken{
			Kind: tokenEmailConfirm, Hash: hash, UserID: u.ID,
			CreatedAt: now, ExpiresAt: now.Add(conf.EmailConfirmTTL),
		})
		return []store.AuditEntry{{
			When: now, Who: login, What: "user.register", Whom: login,
		}}, nil
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) ConfirmEmail(ctx context.Context, token string) bool {
	hash, err := hashToken(token)
	if err != nil {
		return false
	}
	now := s.now()
	ok := false
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		for i := range st.Tokens {
			t := &st.Tokens[i]
			if t.Kind != tokenEmailConfirm || t.Used || !now.Before(t.ExpiresAt) {
				continue
			}
			if !verifyHash(t.Hash, hash) {
				continue
			}
			u := st.UserByID(t.UserID)
			if u == nil {
				continue
			}
			if t.Email != "" {
				if !strings.EqualFold(t.Email, u.PendingEmail) && !strings.EqualFold(t.Email, u.Email) {
					continue // an address asked for and then replaced
				}
				u.Email, u.PendingEmail = t.Email, ""
			}
			u.EmailConfirmed, u.EmailConfirmedAt = true, &now
			t.Used = true
			ok = true
			pruneTokens(st, now)
			return []store.AuditEntry{{
				When: now, Who: u.Login, What: "user.email.confirm", Whom: u.Login,
			}}, nil
		}
		return nil, ErrNotFound
	})
	return ok && err == nil
}

// forgotUser is the account /forgot can help (S-10.4): found by its login
// or its address, not disabled, with a confirmed address. Unknown login,
// unconfirmed address and a disabled account all come back nil: none of
// them can be helped from the sign-in screen, and none is told apart.
func forgotUser(snap *store.State, loginOrEmail string) *store.User {
	loginOrEmail = strings.TrimSpace(loginOrEmail)
	for i := range snap.Users {
		x := &snap.Users[i]
		if strings.EqualFold(x.Login, loginOrEmail) || (x.Email != "" && strings.EqualFold(x.Email, loginOrEmail)) {
			if x.Disabled || x.Email == "" || !x.EmailConfirmed {
				return nil
			}
			return x
		}
	}
	return nil
}

// ForgotLookup is the first answer of /forgot (s-auth-6, s-auth-7): whether
// the account has a confirmed address — the wipe by letter is offered —,
// and whether the administrator can be asked instead: escrow is on and the
// account deposited its key. It changes nothing.
func (s *Service) ForgotLookup(loginOrEmail string) (login string, hasMail, canAsk bool) {
	snap := s.st.Snapshot()
	u := forgotUser(&snap, loginOrEmail)
	if u == nil {
		return "", false, false
	}
	return u.Login, true, snap.Settings.EscrowEnabled && store.UserDeposited(u)
}

// ForgotRequest issues the wipe link of /forgot (S-10.4) and returns its
// token for the mail layer; "" when the account cannot be helped
// (forgotUser).
// ErrForgotRecent: a /forgot letter went to the account within
// conf.ForgotLetterGap — nothing is issued, and the page answers as when a
// letter went (audit №4, А4-7).
var ErrForgotRecent = errors.New("a recovery letter went a moment ago")

func (s *Service) ForgotRequest(ctx context.Context, loginOrEmail string) (token string, err error) {
	if snap := s.st.Snapshot(); forgotUser(&snap, loginOrEmail) == nil {
		return "", nil
	}
	raw, hash, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now()
	issued := false
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := forgotUser(st, loginOrEmail)
		if u == nil {
			return nil, nil
		}
		pruneTokens(st, now)
		// One letter per account in the gap, and one live link: a new one
		// burns the one before (audit №4, А4-7; the owner, 25.11.2026).
		for _, t := range st.Tokens {
			if t.Kind == tokenForgotWipe && t.UserID == u.ID && now.Sub(t.CreatedAt) < conf.ForgotLetterGap {
				return nil, ErrForgotRecent
			}
		}
		burnTokens(st, u.ID, tokenForgotWipe)
		st.Tokens = append(st.Tokens, store.SecretToken{
			Kind: tokenForgotWipe, Hash: hash, UserID: u.ID, Step: string(view.WipeConfirm),
			CreatedAt: now, ExpiresAt: now.Add(conf.ForgotLinkTTL),
		})
		issued = true
		return []store.AuditEntry{{
			When: now, Who: u.Login, What: "user.forgot.request", Whom: u.Login,
		}}, nil
	})
	if err != nil || !issued {
		return "", err
	}
	return raw, nil
}

// ForgotAsk records that the person asked the administrator to recover the
// account (s-auth-9): only where that can help — escrow is on and the
// account deposited its key. The administrator still needs the master
// password (S-10.5); the request is a line of the journal, not a recovery.
func (s *Service) ForgotAsk(ctx context.Context, loginOrEmail string) (asked bool, err error) {
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := forgotUser(st, loginOrEmail)
		if u == nil || !st.Settings.EscrowEnabled || !store.UserDeposited(u) {
			return nil, nil
		}
		asked = true
		return []store.AuditEntry{{
			When: now, Who: u.Login, What: "user.forgot.ask", Whom: u.Login,
		}}, nil
	})
	return asked && err == nil, err
}

func isWipeToken(t *store.SecretToken) bool {
	return t.Kind == tokenForgotWipe || t.Kind == tokenConsoleWipe
}

func (s *Service) ForgotWipeState(ctx context.Context, token string) (login string, step string, valid bool) {
	hash, err := hashToken(token)
	if err != nil {
		return "", "", false
	}
	snap := s.st.Snapshot()
	now := s.now()
	for i := range snap.Tokens {
		t := &snap.Tokens[i]
		if !isWipeToken(t) || t.Used || !now.Before(t.ExpiresAt) {
			continue
		}
		if !verifyHash(t.Hash, hash) {
			continue
		}
		u := snap.UserByID(t.UserID)
		if u == nil {
			continue
		}
		step := t.Step
		if step == "" {
			step = string(view.WipeConfirm)
		}
		return u.Login, step, true
	}
	return "", "", false
}

func (s *Service) ForgotConfirmWipe(ctx context.Context, token string) error {
	hash, err := hashToken(token)
	if err != nil {
		return ErrNotFound
	}
	now := s.now()
	var wiped string
	var endID string
	defer func() {
		if wiped != "" {
			s.devicesChanged(wiped)
		}
	}()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		for i := range st.Tokens {
			t := &st.Tokens[i]
			if !isWipeToken(t) || t.Used || !now.Before(t.ExpiresAt) || !verifyHash(t.Hash, hash) {
				continue
			}
			u := st.UserByID(t.UserID)
			if u == nil {
				continue
			}
			store.WipeAccount(st, u)
			store.NotePassword(u, now, "user.wipe", u.Login)
			wiped = u.ID
			endID = u.ID
			t.Step = string(view.WipePassword)
			return []store.AuditEntry{{
				When: now, Who: u.Login, What: "user.wipe", Whom: u.Login,
			}}, nil
		}
		return nil, ErrNotFound
	})
	if err != nil {
		return err
	}
	s.mgr.EndAccount(endID)
	return nil
}

// ForgotSetPassword is step two. Setting the password burns this token and
// every other outstanding wipe token of the person: an older link must not
// wipe the account a second time (S-10.4, "сгорает вместе с заданным
// паролем").
func (s *Service) ForgotSetPassword(ctx context.Context, token, password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}
	hash, err := hashToken(token)
	if err != nil {
		return ErrNotFound
	}
	now := s.now()
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		for i := range st.Tokens {
			t := &st.Tokens[i]
			if !isWipeToken(t) || t.Used || !now.Before(t.ExpiresAt) || !verifyHash(t.Hash, hash) {
				continue
			}
			if t.Step != string(view.WipePassword) {
				continue
			}
			u := st.UserByID(t.UserID)
			if u == nil {
				continue
			}
			if err := store.ApplyPassword(ctx, u, u.Login, password, st, now); err != nil {
				return nil, err
			}
			burnWipeTokens(st, u.ID)
			pruneTokens(st, now)
			store.NotePassword(u, now, "user.password.set", u.Login)
			return []store.AuditEntry{{
				When: now, Who: u.Login, What: "user.password.set", Whom: u.Login,
			}}, nil
		}
		return nil, ErrNotFound
	})
}

// IssueConsoleWipeLink creates a one-time console wipe link (S-10.4).
// Repeating the command issues a new secret; the previous one dies.
func (s *Service) IssueConsoleWipeLink(login string) (url string, err error) {
	login = normalizeLogin(login)
	snap := s.st.Snapshot()
	u := snap.UserByLogin(login)
	if u == nil {
		return "", ErrNotFound
	}
	raw, hash, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		pruneTokens(st, now)
		burnTokens(st, u.ID, tokenConsoleWipe)
		st.Tokens = append(st.Tokens, store.SecretToken{
			Kind: tokenConsoleWipe, Hash: hash, UserID: u.ID, Step: string(view.WipeConfirm),
			CreatedAt: now, ExpiresAt: now.Add(conf.ConsoleWipeLinkTTL),
		})
		return []store.AuditEntry{{
			When: now, Who: "console", What: "user.console.wipe", Whom: login,
		}}, nil
	})
	if err != nil {
		return "", err
	}
	return "/forgot/" + raw, nil
}

// DisableUser disables an account; refuses last admin (S-10.6).
func (s *Service) DisableUser(actorID, targetID string) error {
	defer s.devicesChanged(targetID) // the proxy forgets the keys it opened
	err := s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil {
			return nil, ErrNotFound
		}
		if u.Role == store.RoleAdmin && store.AdminCount(st) <= 1 {
			return nil, ErrLastAdmin
		}
		u.Disabled = true
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "user.disable", Whom: u.Login,
		}}, nil
	})
	if err != nil {
		return err
	}
	s.mgr.EndAccount(targetID)
	return nil
}

// EnableUser lets a disabled account sign in again (S-10.6, s-admin-12):
// its data was kept, so nothing else changes.
func (s *Service) EnableUser(actorID, targetID string) error {
	return s.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		u := st.UserByID(targetID)
		if u == nil {
			return nil, ErrNotFound
		}
		u.Disabled = false
		return []store.AuditEntry{{
			When: s.now(), Who: actorLogin(st, actorID), What: "user.enable", Whom: u.Login,
		}}, nil
	})
}

// actorLogin names the acting account in the journal. An unknown actor is
// recorded as "admin" so the entry still says who could have done it.
func actorLogin(st *store.State, actorID string) string {
	if a := st.UserByID(actorID); a != nil {
		return a.Login
	}
	return "admin"
}

// burnTokens marks every live token of one kind for one account as used.
func burnTokens(st *store.State, userID, kind string) {
	for i := range st.Tokens {
		t := &st.Tokens[i]
		if t.Kind == kind && t.UserID == userID {
			t.Used = true
		}
	}
}

// burnWipeTokens kills every outstanding forgot and console link of one
// account. Called whenever the account gets a password.
func burnWipeTokens(st *store.State, userID string) {
	burnTokens(st, userID, tokenForgotWipe)
	burnTokens(st, userID, tokenConsoleWipe)
}

// pruneTokens drops used and expired tokens. A dead token can never match
// again, and keeping it only grows the state file that every Mutate
// re-encodes and rewrites.
func pruneTokens(st *store.State, now time.Time) {
	kept := st.Tokens[:0]
	for _, t := range st.Tokens {
		if t.Used || !now.Before(t.ExpiresAt) {
			continue
		}
		kept = append(kept, t)
	}
	st.Tokens = kept
}
