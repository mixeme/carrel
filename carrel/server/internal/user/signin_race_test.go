package user

import (
	"context"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/store"
)

// Review 15.12.2026, finding 55; owner's decision of 20.12.2026 (E): a
// rotated-out browser secret that comes back within the race window after a
// rotation is a second tab of one browser, not a theft. It opens nothing and
// hands out nothing, but the record stands and the journal stays quiet. Past
// the window the old rule returns: the record is revoked and a line says why.
func TestAStaleSecretRightAfterARotationIsARace(t *testing.T) {
	f := newFixture(t)
	id := f.setupAdmin(t)
	ctx := context.Background()
	_, dataKey, _, _ := f.svc.Authenticate(ctx, "admin", "password123")

	_, secret, _, err := f.svc.IssueSignInSecret(ctx, id, dataKey, "Firefox · Windows", store.SignInFromBrowser)
	if err != nil {
		t.Fatal(err)
	}
	secretID, _, _ := splitSignInSecret(secret)
	next, err := f.svc.RotateSignInSecret(ctx, secretID, dataKey)
	if err != nil {
		t.Fatal(err)
	}

	// The second tab brings the old secret at once.
	if _, ok := f.svc.UnlockSignIn(ctx, secret); ok {
		t.Error("the rotated-out secret opened a session")
	}
	if _, live := f.svc.SignInSecretOf(id, secretID); !live {
		t.Error("a race revoked the browser's record")
	}
	for _, e := range f.st.Snapshot().Audit {
		if e.What == "signin.stale" {
			t.Errorf("a race wrote a theft line: %+v", e)
		}
	}
	// The new secret still opens: the winner's cookie works.
	if got, ok := f.svc.UnlockSignIn(ctx, next); !ok || got.SecretID != secretID {
		t.Fatalf("the rotated-in secret did not open after a race: %v", ok)
	}

	// Past the window, the old secret is a theft again. A fresh record for
	// that, so the window is measured from its own rotation.
	_, secret2, _, err := f.svc.IssueSignInSecret(ctx, id, dataKey, "Firefox · Windows", store.SignInFromBrowser)
	if err != nil {
		t.Fatal(err)
	}
	id2, _, _ := splitSignInSecret(secret2)
	if _, err := f.svc.RotateSignInSecret(ctx, id2, dataKey); err != nil {
		t.Fatal(err)
	}
	f.advance(signInRaceWindow + time.Second)
	if _, ok := f.svc.UnlockSignIn(ctx, secret2); ok {
		t.Error("the old secret opened past the window")
	}
	if _, live := f.svc.SignInSecretOf(id, id2); live {
		t.Error("a stale secret past the window left its record standing")
	}
	var stale bool
	for _, e := range f.st.Snapshot().Audit {
		if e.What == "signin.stale" && e.Whom == id2 {
			stale = true
		}
	}
	if !stale {
		t.Error("the stale secret past the window left no line in the journal")
	}
}
