package user

// The sign-in secret of D-1.3 / S-27.2: a password sign-in hands out a secret
// under which the server keeps a wrapper of the data key, so a session can be
// opened again after the process restarted and the session's memory is gone.
// Written red on the code of 14.12.2026 (C-16).

import (
	"context"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/store"
)

func TestSignInSecretOpensWithoutPassword(t *testing.T) {
	f := newFixture(t)
	id := f.setupAdmin(t)
	ctx := context.Background()
	_, dataKey, _, ok := f.svc.Authenticate(ctx, "admin", "password123")
	if !ok {
		t.Fatal("the password does not open the data key")
	}

	secretID, secret, expires, err := f.svc.IssueSignInSecret(ctx, id, dataKey, "Carrel desktop · Windows", store.SignInFromApp)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if secret == "" || !strings.HasPrefix(secret, secretID+".") {
		t.Fatalf("secret %q does not name its record %q", secret, secretID)
	}
	if !expires.After(f.now) {
		t.Errorf("expires %v is not after now %v", expires, f.now)
	}
	// The state holds the wrapper, never the secret.
	for _, u := range f.st.Snapshot().Users {
		for _, rec := range u.SignInSecrets {
			if rec.ID == secretID && strings.Contains(secretID+"."+strings.TrimPrefix(secret, secretID+"."), string(rec.WrappedKey)) {
				t.Error("the state holds the secret itself")
			}
		}
	}

	got, ok := f.svc.UnlockSignIn(ctx, secret)
	if !ok || got.UserID != id || got.DataKey != dataKey || got.Name != "Carrel desktop · Windows" || got.Login != "admin" || got.SecretID != secretID {
		t.Fatalf("unlock: %+v %v", got, ok)
	}
	if _, ok := f.svc.UnlockSignIn(ctx, secretID+".AAAA"); ok {
		t.Error("a wrong secret opened")
	}
	if _, ok := f.svc.UnlockSignIn(ctx, "nonsense"); ok {
		t.Error("a malformed secret opened")
	}

	// The journal names the issue and the use, and neither carries the secret.
	var sawIssue, sawUse bool
	for _, e := range f.st.Snapshot().Audit {
		if strings.Contains(e.Detail, secret) || strings.Contains(e.Detail, secretID+".") {
			t.Error("the journal holds the secret")
		}
		switch e.What {
		case "signin.issue":
			sawIssue = sawIssue || e.Whom == secretID
		case "signin.use":
			sawUse = sawUse || e.Whom == secretID
		}
	}
	if !sawIssue || !sawUse {
		t.Errorf("journal: issue %v, use %v", sawIssue, sawUse)
	}

	// Revoked, it opens nothing; the record is gone.
	if err := f.svc.RevokeSignInSecret(id, secretID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, ok := f.svc.UnlockSignIn(ctx, secret); ok {
		t.Error("a revoked secret opened")
	}
}

func TestSignInSecretExpiresAndRotates(t *testing.T) {
	f := newFixture(t)
	id := f.setupAdmin(t)
	ctx := context.Background()
	_, dataKey, _, _ := f.svc.Authenticate(ctx, "admin", "password123")

	secretID, secret, expires, err := f.svc.IssueSignInSecret(ctx, id, dataKey, "Firefox · Windows", store.SignInFromBrowser)
	if err != nil {
		t.Fatal(err)
	}

	// The browser gets a secret it has not used before; the old one is dead at
	// once, and the record stays for the new one.
	next, err := f.svc.RotateSignInSecret(ctx, secretID, dataKey)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if next == secret {
		t.Error("rotation handed back the same secret")
	}
	rec, live := f.svc.SignInSecretOf(id, secretID)
	if !live || !rec.ExpiresAt.Equal(expires) {
		t.Errorf("rotation moved the expiry: %+v", rec)
	}
	if got, ok := f.svc.UnlockSignIn(ctx, next); !ok || got.SecretID != secretID {
		t.Fatalf("the rotated-in secret did not open: %v", ok)
	}

	// A rotated-out secret coming back later is a stolen one (S-27.2): the
	// record is revoked and the journal names it. Right after the rotation it
	// is taken for the other tab of one browser instead (finding 55, E) — see
	// signin_race_test.go.
	f.advance(signInRaceWindow + time.Second)
	if _, ok := f.svc.UnlockSignIn(ctx, secret); ok {
		t.Error("the rotated-out secret opened")
	}
	if _, live := f.svc.SignInSecretOf(id, secretID); live {
		t.Error("a stale secret left its record standing")
	}
	var stale bool
	for _, e := range f.st.Snapshot().Audit {
		if e.What == "signin.stale" && e.Whom == secretID {
			stale = true
		}
	}
	if !stale {
		t.Error("the stale secret left no line in the journal")
	}

	// Past its day, a live record opens nothing and goes.
	secretID, secret, _, err = f.svc.IssueSignInSecret(ctx, id, dataKey, "Firefox · Windows", store.SignInFromBrowser)
	if err != nil {
		t.Fatal(err)
	}
	f.advance(conf.SignInSecretTTL + time.Second)
	if _, ok := f.svc.UnlockSignIn(ctx, secret); ok {
		t.Error("an expired secret opened")
	}
	if _, live := f.svc.SignInSecretOf(id, secretID); live {
		t.Error("an expired record stayed")
	}
}

func TestSignInSecretDiesWithTheCredentials(t *testing.T) {
	f := newFixture(t)
	id := f.setupAdmin(t)
	ctx := context.Background()
	_, dataKey, _, _ := f.svc.Authenticate(ctx, "admin", "password123")
	_, secret, _, err := f.svc.IssueSignInSecret(ctx, id, dataKey, "Carrel desktop · Linux", store.SignInFromApp)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		if u := st.UserByID(id); u != nil {
			store.WipeAccount(st, u)
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.svc.UnlockSignIn(ctx, secret); ok {
		t.Error("a secret opened after the credentials were wiped")
	}
}
