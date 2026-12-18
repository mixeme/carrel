package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/internal/user"
	"carrel.dev/carrel/server/render"
	"carrel.dev/carrel/server/view"
)

type adminEscrowFlash struct {
	formErr    string
	masterErr  string
	recoverErr string
	// recoverSelf: the refusal is the login's, said under Account
	// (s-admin-35), not under the last field.
	recoverSelf bool
	result      *view.IssuedPassword
}

func (s *Server) getSettingsEscrow(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	page := s.buildEscrowPage(r, sess, "")
	s.writePage(w, r, http.StatusOK, page)
}

// postSettingsEscrow deposits or withdraws. The deposit sheet (account-2)
// carries the password: it opens the same unlock window as every release
// of a secret (S-10.7), under the same buckets, and deposits at once.
// Without a password the window has to be open already. Withdrawal asks no
// password — it releases nothing — and comes from its own sheet.
func (s *Server) postSettingsEscrow(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	action := r.FormValue("action")
	switch action {
	case "deposit":
		if password := r.FormValue("password"); password != "" {
			start := time.Now()
			if !s.limit.allowLogin(sess.Login(), s.clientIP(r), start) {
				s.depositRefused(w, r, sess, tooManyAttempts)
				return
			}
			if !s.users.Unlock(r.Context(), sess.AccountID(), password) {
				constantTimeDelay(start, 300*time.Millisecond)
				s.depositRefused(w, r, sess, "Password is wrong.")
				return
			}
			sess.SetUnlockUntil(s.now().Add(s.cfg.UnlockTTL))
		}
		if sess.UnlockUntil(s.now()) == nil {
			s.depositRefused(w, r, sess, "Confirm your password first.")
			return
		}
		key, ok := sess.DataKey()
		if !ok {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := s.users.DepositEscrow(sess.AccountID(), key); err != nil {
			s.depositRefused(w, r, sess, string(formError(err)))
			return
		}
	case "withdraw":
		if err := s.users.WithdrawEscrow(sess.AccountID()); err != nil {
			page := s.buildEscrowPage(r, sess, string(formError(err)))
			s.writePage(w, r, http.StatusOK, page)
			return
		}
	}
	s.redirect(w, r, "/app/settings/escrow")
}

// depositRefused answers the deposit sheet with its error: the sheet again
// when it was asked as one, the escrow page with it otherwise.
func (s *Server) depositRefused(w http.ResponseWriter, r *http.Request, sess *session.Session, errText string) {
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, s.depositSheet(sess, text(errText)), nil)
		return
	}
	s.writePage(w, r, http.StatusOK, s.buildEscrowPage(r, sess, errText))
}

// getEscrowDeposit is «Deposit my key» over Account (account-2): what
// happens, and who is pressing.
func (s *Server) getEscrowDeposit(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	snap := s.store.Snapshot()
	if u := snap.UserByID(sess.AccountID()); u == nil || !store.EscrowActive(&snap) || store.UserDeposited(u) || store.SoleAdmin(&snap, u) {
		s.notFound(w, r)
		return
	}
	sheet := s.depositSheet(sess, "")
	sheet.Under = s.underOf(r, "", "/app/settings/account") // account-2 (Лс29)
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// getEscrowWithdraw is the sheet before the deposited copy is destroyed
// (account-7 opens it, account-11 draws it): nothing is taken away until its
// button.
func (s *Server) getEscrowWithdraw(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireLogin(w, r)
	if !ok {
		return
	}
	snap := s.store.Snapshot()
	if u := snap.UserByID(sess.AccountID()); u == nil || !store.UserDeposited(u) {
		s.notFound(w, r)
		return
	}
	sheet := view.EscrowWithdrawSheet{
		// What is pressed is what happens: the title is the button
		// (account-11), and the one warning says what will be no more.
		Title:   "Withdraw my deposited key",
		Warning: escrowWithdrawSheetNote,
		Form: s.plainForm("/app/settings/escrow", "POST", csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: "withdraw"}),
		Actions: []view.Action{
			{ID: "escrow.withdraw", Label: "Withdraw my deposited key", Method: "POST", Danger: true, Enabled: true,
				Href: s.postQuery("/app/settings/escrow", url.Values{"action": {"withdraw"}})},
			{ID: "escrow.withdraw.cancel", Label: "Cancel", Href: s.route("/app/settings/account"), Method: "GET", Enabled: true},
		},
		Under: s.underOf(r, "", "/app/settings/account"), // account-11 (Лс29)
	}
	if render.WantsFragment(r) {
		_ = s.render.Fragment(w, r, http.StatusOK, render.TargetSheet, sheet, nil)
		return
	}
	s.writePage(w, r, http.StatusOK, sheet)
}

// escrowWithdrawNote is the line beside the withdraw button (account-4, note
// 81 of Typecase); escrowWithdrawSheetNote is the sheet's whole warning
// (account-11, note 135).
const (
	escrowWithdrawNote      view.Text = "Then nobody can recover the account."
	escrowWithdrawSheetNote view.Text = "Then nobody can recover this account, you included."
)

// depositSheet is the unlock sheet with the deposit's purpose and button
// (account-2): the password it asks opens the one window of S-10.7.
func (s *Server) depositSheet(sess *session.Session, errText view.Text) view.UnlockSheet {
	sheet := view.UnlockSheet{
		Purpose: "Deposit my key", For: view.UnlockForDeposit,
		// What the deposit hands over, in alarm before the field (account-2).
		Alert: "With the escrow master password, an administrator will be able to decrypt the DAV credentials you save here, and through them your records. You can withdraw the copy later from Account.",
		Form: focused(withPrimary(s.plainForm("/app/settings/escrow", "POST",
			csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: "deposit"},
			view.FormRow{Name: "password", Label: "Your Carrel password", Kind: view.InputPassword, Required: true, Error: errText},
		), "escrow.deposit", "Deposit my key",
			view.Action{ID: "escrow.deposit.cancel", Label: "Cancel", Href: s.route("/app/settings/account"), Method: "GET", Enabled: true}), "password"),
	}
	return sheet
}

// escrowStatus is Key escrow as the person sees it: on the account page in
// the words of account-1 and account-7, on its own page in those of
// account-4. The deposit and the last recovery are two values, not one.
func (s *Server) escrowStatus(sess *session.Session, u *store.User, onAccount bool) view.EscrowStatus {
	snap := s.store.Snapshot()
	active := store.EscrowActive(&snap)
	status := view.EscrowStatus{Active: active, Note: "Key escrow is disabled on this instance.", Actions: []view.Action{}}
	if u != nil && store.UserDeposited(u) {
		tf := s.timeFor(sess)
		status.Covered = true
		status.By = "administrator with master password"
		if u.EscrowDepositedAt != nil {
			status.Deposited = view.When(tf.dayKey(*u.EscrowDepositedAt))
			status.Badge = &view.Badge{Label: text("deposited " + string(status.Deposited)), Role: view.BadgeAlert}
		}
		status.LastRecovery = "never"
		if u.EscrowLastRecovery != nil {
			status.LastRecovery = view.When(tf.dayKey(*u.EscrowLastRecovery))
		}
		// Each recovery a line of its own, when and who (account-16,
		// Typecase's note 99): the password's history keeps them.
		for _, e := range u.PasswordEvents {
			if e.What == "escrow.recover" {
				status.Recoveries = append(status.Recoveries, view.EscrowRecovery{
					At: view.When(tf.dayKey(e.When) + " " + tf.clock(e.When)), Who: text(e.Who + ", administrator: the password was reset")})
			}
		}
		if len(status.Recoveries) > 0 {
			status.LastRecovery = ""
		}
		status.Note = "With the escrow master password, an administrator can decrypt the DAV credentials you save here, and through them your records."
		if onAccount {
			status.Note = "If you lose your password, an administrator with the escrow master password can recover the account and read the DAV credentials you save here."
		}
		status.ActionNote = escrowWithdrawNote
		status.Actions = []view.Action{{
			ID: "escrow.withdraw", Label: "Withdraw my deposited key", Danger: true,
			Href: s.route("/app/settings/escrow/withdraw"), Method: "GET", Enabled: true,
		}}
		return status
	}
	if !active {
		return status
	}
	// The escrow page says what a deposit gives and what it costs before
	// its button (account-12).
	status.Note = "With a copy, an administrator with the escrow master password can recover this account if you lose your password, and read the DAV credentials you save here. You can withdraw it at any time."
	if onAccount {
		status.Note = "No copy of your data key is deposited: if you lose your password, nobody can recover the account."
	}
	status.Actions = []view.Action{{
		ID: "escrow.deposit", Label: "Deposit my key",
		Href: s.route("/app/settings/escrow/deposit"), Method: "GET", Enabled: true,
	}}
	// The only administrator: nobody could recover the copy, so there is
	// none to make — off with its reason (the owner, 24.11.2026).
	if store.SoleAdmin(&snap, u) {
		status.Actions[0].Enabled, status.Actions[0].Reason = false, formError(user.ErrSoleAdminDeposit)
	}
	return status
}

func (s *Server) buildEscrowPage(r *http.Request, sess *session.Session, errText string) view.EscrowPage {
	snap := s.store.Snapshot()
	u := snap.UserByID(sess.AccountID())
	page := view.EscrowPage{
		Shell:  s.settingsShell(sess, "Key escrow", "/app/settings/account", "/app/settings/escrow"),
		Status: s.escrowStatus(sess, u, false),
	}
	if u != nil && store.UserDeposited(u) {
		page.Subtitle = "A copy of your key on this server"
	}
	// The link to the password's history, always shown once it was given
	// (Ад40): withdrawing the copy does not take it away.
	if u != nil && u.PasswordLog != "" {
		page.PasswordLink = &view.PasswordLink{
			Address: text(s.absURL(r, "/password-history/"+u.PasswordLog)),
			Copy:    view.Action{ID: "escrow.history.copy", Label: "Copy", Icon: "i-dup", Method: "GET", Enabled: true},
			Note:    "Keep it: it shows what was done to your password, even when you cannot sign in.",
		}
	}
	if store.EscrowActive(&snap) && u != nil && !store.UserDeposited(u) {
		page.Subtitle, page.Rubric = "No copy of your data key is deposited", "What a deposit does"
		// The sheet stands on the page only when a deposit came back
		// refused without scripts (Нс14): opened, it is its own answer
		// (account-2, …/escrow/deposit), and account-12 draws the page
		// without it.
		if errText != "" {
			sheet := s.depositSheet(sess, text(errText))
			page.Confirm = &sheet
		}
	}
	if errText != "" && page.Confirm == nil {
		// Any other refusal — a withdraw that did not go — is said over the
		// page, not left without a word (review 15.12.2026, finding 59).
		page.Notices = append(page.Notices, view.Notice{Role: view.NoticeAlert, Body: text(errText)})
	}
	return page
}

func (s *Server) getAdminEscrow(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	page := s.buildAdminEscrowPage(sess, adminEscrowFlash{})
	s.writePage(w, r, http.StatusOK, page)
}

func (s *Server) postAdminEscrow(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	action := r.FormValue("action")
	var flash adminEscrowFlash
	switch action {
	case "enable":
		err := s.users.EnableEscrow(ctx, sess.AccountID(),
			r.FormValue("master"), r.FormValue("master2"))
		if err != nil {
			flash.formErr = string(formError(err))
		}
	case "policy":
		cover := r.FormValue("coverNew") == "on" || r.FormValue("coverNew") == "true"
		if err := s.users.SetEscrowCoverNew(sess.AccountID(), cover); err != nil {
			flash.formErr = string(formError(err))
		}
	case "master":
		err := s.users.ChangeEscrowMaster(ctx, sess.AccountID(),
			r.FormValue("current"), r.FormValue("master"), r.FormValue("master2"))
		if err != nil {
			flash.masterErr = string(formError(err))
		}
	case "recover":
		login := r.FormValue("login")
		if !s.limit.allowLogin(login, s.clientIP(r), time.Now()) {
			// The page again with the refusal at the master password (Ад39),
			// not a bare 429: nothing was recovered, and why.
			flash.recoverErr = "Nothing was recovered. " + tooManyAttempts
			s.writePage(w, r, http.StatusTooManyRequests, s.buildAdminEscrowPage(sess, flash))
			return
		}
		temp, err := s.users.RecoverEscrow(ctx, sess.AccountID(), login, r.FormValue("master"), r.FormValue("temp"))
		if errors.Is(err, user.ErrRecoverSelf) {
			// Nobody recovers themselves (the owner, 24.11.2026): signed in,
			// one changes one's password.
			flash.recoverErr = "You are signed in as " + sess.Login() + ": change your password on Account."
			flash.recoverSelf = true
		} else if err != nil {
			flash.recoverErr = string(formError(err))
		} else {
			mailed := s.sendEscrowRecoveryMail(r, login, sess.Login())
			// The temporary password as a reset issues it (Ад34; s-admin-14),
			// and whether the person was told.
			flash.result = &view.IssuedPassword{
				Login:    text(login),
				Password: text(temp),
				Copy:     view.Action{ID: "admin.escrow.copy", Label: "Copy", Icon: "i-dup", Method: "GET", Primary: true, Enabled: true},
				Message:  join("The account of ", strongRun(login), " is recovered."),
				Note:     s.escrowRecoveryMailedStatus(login, mailed),
				Done:     view.Action{ID: "admin.escrow.done", Label: "Done", Href: s.route("/admin/escrow"), Method: "GET", Enabled: true},
			}
			page := s.buildAdminEscrowPage(sess, flash)
			s.writePage(w, r, http.StatusOK, page)
			return
		}
	default:
		flash.formErr = "Unknown action."
	}
	if flash.formErr != "" || flash.masterErr != "" || flash.recoverErr != "" {
		page := s.buildAdminEscrowPage(sess, flash)
		s.writePage(w, r, http.StatusOK, page)
		return
	}
	s.redirect(w, r, "/admin/escrow")
}

// escrowRecoveryMailedStatus is the line beside Copy: whether the person was
// told by letter, and when not, why.
func (s *Server) escrowRecoveryMailedStatus(login string, sent bool) view.Text {
	switch {
	case sent:
		return text("They are told by letter; hand the password over yourself.")
	case !s.mailConfigured():
		return text(s.mailOffReason("No letter went: mail is not configured.") + " Tell them yourself.")
	case s.users.ConfirmedAddress(login) == "":
		// By name, beside the password of that name (s-admin-30).
		return text("No letter went: " + login + " has no confirmed address. Tell them yourself.")
	}
	return text("The letter did not go. Tell them yourself.")
}

func (s *Server) buildAdminEscrowPage(sess *session.Session, flash adminEscrowFlash) view.AdminEscrowPage {
	snap := s.store.Snapshot()
	enabled := store.EscrowActive(&snap)
	page := view.AdminEscrowPage{
		Shell:   s.withRail(s.buildShell(sess, "Key escrow"), s.adminRail(sess, "/admin/escrow")),
		Enabled: enabled,
		// s-admin-6 writes it as it stands in the product, without a title.
		Warning: view.Notice{
			Role: view.NoticeAlert,
			Body: text("Key escrow is a way in, not a backup: with the master password an administrator can decrypt a covered user’s DAV credentials, and through them their records. Covered users are told so, and every recovery is shown to them."),
		},
		Result:  flash.result,
		Covered: []view.EscrowCoverRow{},
	}
	legend := func(f *view.Form, name view.Text) {
		if len(f.Sets) > 0 {
			f.Sets[0].Legend = name
		}
	}
	if enabled {
		page.Form = withSubmit(s.plainForm("/admin/escrow", "POST",
			csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: text("policy")},
			view.FormRow{Name: "coverNew", Label: "New accounts are covered", Kind: view.InputCheck,
				Value: text(boolStr(snap.Settings.EscrowCoverNewUsers)),
				Hint:  "Copies already taken stay: only their owners delete them."},
		), "escrow.policy.save", "Save")
		legend(&page.Form, "Policy")
		if flash.formErr != "" {
			page.Form.Sets[0].Rows[len(page.Form.Sets[0].Rows)-1].Error = text(flash.formErr)
		}
		page.Master = withSubmit(s.plainForm("/admin/escrow", "POST",
			csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: text("master")},
			view.FormRow{Name: "current", Label: "Current", Kind: view.InputPassword, Required: true},
			view.FormRow{Name: "master", Label: "New", Kind: view.InputPassword, Required: true},
			view.FormRow{Name: "master2", Label: "Repeat", Kind: view.InputPassword, Required: true,
				Hint: "The deposited copies stay as they are: nobody has to opt in again."},
		), "escrow.master.change", "Change")
		legend(&page.Master, "Master password")
		if flash.masterErr != "" {
			// The master change's refusal stands at the field it concerns:
			// the current password, else the new one (review 15.12.2026,
			// finding 60).
			at := len(page.Master.Sets[0].Rows) - 1
			for i, row := range page.Master.Sets[0].Rows {
				if row.Name == "current" {
					at = i
				}
			}
			page.Master.Sets[0].Rows[at].Error = text(flash.masterErr)
		}
		// The temporary password is offered, and the administrator may type
		// another: it is what they hand over (s-admin-6).
		page.Recover = withSubmit(s.plainForm("/admin/escrow", "POST",
			csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: text("recover")},
			view.FormRow{Name: "login", Label: "Account", Kind: view.InputText, Required: true},
			view.FormRow{Name: "master", Label: "Master password", Kind: view.InputPassword, Required: true},
			view.FormRow{Name: "temp", Label: "Temporary password for the user", Kind: view.InputText, Required: true, Mono: true,
				Value: text(s.users.SuggestPassword()),
				Hint:  "Connections survive a recovery. The user sees it in their password history, and gets a letter when mail can reach them."},
		), "escrow.recover", "Recover")
		page.Recover.Actions[0].Danger = true
		legend(&page.Recover, "Recover an account")
		if flash.recoverErr != "" {
			// The refusal stands at what is wrong: the login for a self
			// recovery, else the master password — not the temporary
			// password a person is about to hand over (review 15.12.2026,
			// finding 60).
			at := len(page.Recover.Sets[0].Rows) - 1
			for i, row := range page.Recover.Sets[0].Rows {
				if row.Name == "master" {
					at = i
				}
			}
			if flash.recoverSelf {
				for i, row := range page.Recover.Sets[0].Rows {
					if row.Name == "login" {
						at = i
						// The login stays typed, as the frame draws it.
						page.Recover.Sets[0].Rows[i].Value = text(sess.Login())
						page.Recover.Sets[0].Rows[i].Focus = true
					}
				}
			}
			page.Recover.Sets[0].Rows[at].Error = text(flash.recoverErr)
		}
	} else {
		page.Form = withSubmit(s.plainForm("/admin/escrow", "POST",
			csrfField(sess),
			view.FormRow{Name: "action", Kind: view.InputHidden, Value: text("enable")},
			view.FormRow{Name: "master", Label: "Master password", Kind: view.InputPassword, Required: true,
				Hint: text("If you lose this password, deposited keys cannot be opened. This is not backup.")},
			view.FormRow{Name: "master2", Label: "Repeat", Kind: view.InputPassword, Required: true},
		), "escrow.enable", "Turn on key escrow")
		page.Form.Actions[0].Primary = true // s-admin-31
		if flash.formErr != "" {
			page.Form.Sets[0].Rows[len(page.Form.Sets[0].Rows)-1].Error = text(flash.formErr)
		}
		// The scheme off says so under the title (s-admin-31).
		page.Subtitle = "Off"
		return page
	}
	// Whom the master password opens: every account of the Users list,
	// the ones it does not open too — an administrator need not be covered
	// by their own scheme, and that is to be seen (s-admin-6).
	// The ones it opens first, the rest after them (s-admin-6), each in
	// the order of the list.
	tf := s.timeFor(sess)
	var rest []view.EscrowCoverRow
	for _, u := range snap.Users {
		if len(u.LoginHash) == 0 && u.Disabled {
			continue
		}
		row := view.EscrowCoverRow{Login: text(u.Login), Deposited: "no", LastRecovery: "—"}
		if store.UserDeposited(&u) {
			page.Opens++
			row.Covered, row.Deposited, row.LastRecovery = true, "", "never"
			if u.EscrowDepositedAt != nil {
				row.Deposited = view.When(tf.dayKey(*u.EscrowDepositedAt))
			}
			if u.EscrowLastRecovery != nil {
				row.Recovered = true
				row.LastRecovery = view.When(tf.dayKey(*u.EscrowLastRecovery) + " " + tf.clock(*u.EscrowLastRecovery))
			}
			page.Covered = append(page.Covered, row)
			continue
		}
		rest = append(rest, row)
	}
	page.Covered = append(page.Covered, rest...)
	accounts := "accounts"
	if len(page.Covered) == 1 {
		accounts = "account"
	}
	page.Subtitle = text(fmt.Sprintf("%d of %d %s open with the master password", page.Opens, len(page.Covered), accounts))
	return page
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return ""
}

// passwordWords are what the history of a password says of each thing done
// to it (Ад40).
var passwordWords = map[string]string{
	"escrow.recover":    "Opened with the master password; a temporary password set",
	"user.reset":        "Reset by an administrator: the account emptied, a temporary password set",
	"password.change":   "Password changed",
	"user.wipe":         "Account reset by the Forgot password link: everything in it erased",
	"user.password.set": "New password set after that reset",
}

// getPasswordHistory is the history of one account's password by its
// permanent link (the owner's decision of 16.10.2026, Ад40): no sign-in,
// nothing but what was done to the password, when and by whom.
func (s *Server) getPasswordHistory(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if !s.limit.allowAnon(s.clientIP(r), start) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	login, events, ok := s.users.PasswordHistory(r.PathValue("token"))
	if !ok {
		s.tokenNotFound(w, r, start)
		return
	}
	tf := timeFmt{now: s.now(), tz: s.tz()}
	page := view.PasswordHistoryPage{Plain: view.Plain{Title: text("Password history of " + login),
		// The title says whose and what (s-auth-15): the line says the zone.
		Lede: line("Times are " + s.tz().String() + ".")}}
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		page.Rows = append(page.Rows, view.PasswordHistoryRow{When: tf.numStamp(e.When), What: text(passwordWords[e.What]), Who: text(e.Who)})
	}
	if len(page.Rows) == 0 {
		page.Empty = "Nothing has been done to this password."
	}
	s.writePage(w, r, http.StatusOK, page)
}
