package web_test

import (
	"net/http"
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
)

// Review 15.12.2026, step 9: a refused trigger was written into the history
// of whatever job ?job= named, whatever secret came with it. A wrong secret
// sent to another job's address filled that job's history with refusals it
// never had. A refusal is written only for the job whose own secret was
// presented.
func TestAForeignJobIsNotWrittenInTheHistoryOfARefusal(t *testing.T) {
	f := backupFixture(t)
	first := saveJob(t, f, jobForm(f, sealed.BackupToWebDAV, "8", "pw"))
	second := saveJob(t, f, jobForm(f, sealed.BackupToWebDAV, "8", "pw"))
	// Both jobs have their trigger on, so both have a history to write in.
	issueTrigger(t, f, first)
	issueTrigger(t, f, second)
	refusals := func(job string) int { return len(f.h.users.BackupRefusals(f.sess.AccountID())[job]) }
	beforeFirst, beforeSecond := refusals(first.ID), refusals(second.ID)
	wrong := "cbk_" + strings39()

	// A wrong secret at another job's address: refused, and that job's
	// history is not touched.
	if rec := f.h.do(script(http.MethodPost, "/api/backup/run?job="+second.ID, wrong)); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong secret at another job: %d", rec.Code)
	}
	if after := refusals(second.ID); after != beforeSecond {
		t.Errorf("the second job's history grew from %d to %d on somebody's wrong secret", beforeSecond, after)
	}
	// The same wrong secret at the job's own address writes nothing either:
	// a refusal is written only when the job's own secret was presented
	// (the account disabled, the job gone).
	if rec := f.h.do(script(http.MethodPost, "/api/backup/run?job="+first.ID, wrong)); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong secret: %d", rec.Code)
	}
	if after := refusals(first.ID); after != beforeFirst {
		t.Errorf("a wrong secret was written in the job's history: %d refusals, want %d", after, beforeFirst)
	}
}

// strings39 is a secret-shaped string a hash never matches.
func strings39() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	out := make([]byte, 43)
	for i := range out {
		out[i] = alphabet[(i*7+3)%len(alphabet)]
	}
	return string(out)
}
