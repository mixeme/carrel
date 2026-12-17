package user_test

import (
	"context"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/user"
)

// Review 15.12.2026, step 4: EndAccount ran inside st.Mutate, so ending a
// person's sessions — and closing their mailbox connections through the
// session's OnEnd — held the instance's state lock. Disabling a person whose
// session had a connected mailbox locked every other request for the time
// the mail pool takes to close the connections. The check: while OnEnd is
// blocked, Snapshot has to return — Mutate must be done before EndAccount.
func TestDisableUserDoesNotHoldTheStateWhileSessionsEnd(t *testing.T) {
	svc, st, mgr := testServiceWithMgr(t)
	ctx := context.Background()
	if err := svc.SetupFirstAdmin(ctx, "alice", "password123"); err != nil {
		t.Fatal(err)
	}
	adminID, _, _, ok := svc.Authenticate(ctx, "alice", "password123")
	if !ok {
		t.Fatal("admin auth")
	}
	secret, err := svc.CreateInvite(adminID, "bob", "bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CompleteInvite(ctx, secret, "bobpass12"); err != nil {
		t.Fatal(err)
	}
	snap := st.Snapshot()
	bob := snap.UserByLogin("bob")
	if bob == nil {
		t.Fatal("no bob")
	}
	bobID, dataKey, _, ok := svc.Authenticate(ctx, "bob", "bobpass12")
	if !ok {
		t.Fatal("bob auth")
	}
	sess, err := mgr.Create(bobID, "bob", dataKey)
	if err != nil {
		t.Fatal(err)
	}
	// A session's OnEnd stands for closing its mailbox connections: it takes
	// long, and the test holds it until the state has been asked.
	started := make(chan struct{})
	release := make(chan struct{})
	sess.OnEnd("mailboxes", func() {
		close(started)
		<-release
	})
	done := make(chan error, 1)
	go func() { done <- svc.DisableUser(adminID, bob.ID) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the session's end never started")
	}
	snapDone := make(chan struct{})
	go func() {
		_ = st.Snapshot()
		close(snapDone)
	}()
	select {
	case <-snapDone:
	case <-time.After(500 * time.Millisecond):
		close(release)
		t.Fatal("Snapshot waits while the session is ending: the state lock is held inside Mutate")
	}
	close(release)
	if err := <-done; err != nil && err != user.ErrNotFound {
		t.Fatalf("DisableUser: %v", err)
	}
	if _, ok := mgr.Get(sess.ID()); ok {
		t.Error("the session is still alive after DisableUser")
	}
}
