package web_test

import (
	"errors"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 59): when WithdrawEscrow failed,
// buildEscrowPage got the error text, but showed it only when escrow was
// active and no key was deposited — the person still deposited, so the page
// looked as before with no reason. The error now stands in the notices.
func TestWithdrawEscrowFailureIsShown(t *testing.T) {
	h := newHarness(t)
	const master = "sixteen-char-pass!"
	h.enableEscrow("alice", "password123", master)
	snap := h.st.Snapshot()
	h.invite(snap.UserByLogin("alice").ID, "bob", "bobpass123")
	bob := h.login("bob", "bobpass123")
	key, _ := bob.DataKey()
	if err := h.users.DepositEscrow(bob.AccountID(), key); err != nil {
		t.Fatalf("deposit: %v", err)
	}
	sheet := decode[view.EscrowWithdrawSheet](t, h.do(get("/app/settings/escrow/withdraw", bob)))
	h.st.FailWrites(errors.New("disk full"))
	rec := h.do(postForm(actionHref(t, sheet.Actions, "escrow.withdraw"), bob, formFields(sheet.Form)))
	h.st.FailWrites(nil)
	if rec.Code != 200 {
		t.Fatalf("withdraw refused: %d, want the page", rec.Code)
	}
	page := decode[view.EscrowPage](t, rec)
	found := false
	for _, n := range page.Notices {
		found = true
		if n.Role != view.NoticeAlert {
			t.Errorf("notice role = %q", n.Role)
		}
	}
	if !found {
		t.Errorf("the failed withdraw is not said: %+v", page.Notices)
	}
}

// Review 15.12.2026, step 19 (finding 60): a failed recovery put its error on
// the last row of the form — the temporary password — or on login only for
// recoverSelf. A wrong master password now stands under its own field.
func TestAdminEscrowRecoverErrorStandsAtTheMasterField(t *testing.T) {
	h := newHarness(t)
	const master = "sixteen-char-pass!"
	h.enableEscrow("alice", "password123", master)
	alice := h.login("alice", "password123")
	snap := h.st.Snapshot()
	h.invite(snap.UserByLogin("alice").ID, "bob", "bobpass123")
	rec := h.do(postForm("/admin/escrow", alice, url.Values{"action": {"recover"}, "login": {"bob"}, "master": {"wrong-master-password!"}}))
	if rec.Code != 200 {
		t.Fatalf("recover wrong master: %d", rec.Code)
	}
	page := decode[view.AdminEscrowPage](t, rec)
	if len(page.Recover.Sets) == 0 {
		t.Fatal("no recover form")
	}
	rows := page.Recover.Sets[0].Rows
	for _, r := range rows {
		if r.Name == "master" && r.Error == "" {
			t.Errorf("error not at master: %+v", rows)
		}
		if r.Name == "temp" && r.Error != "" {
			t.Errorf("error at the temporary password: %+v", r)
		}
		if r.Name == "login" && r.Error != "" {
			t.Errorf("error at login without recoverSelf: %+v", r)
		}
	}
}
