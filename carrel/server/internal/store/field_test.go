package store

import (
	"testing"
	"time"
)

// Review 15.12.2026, step 5.1: the shell, the page's clock and the admin
// check each cloned the whole state (json.Marshal + json.Unmarshal) just to
// read one account's login, display settings or role. The field readers
// read under the lock without a clone: the state holds a 64 KiB blob here,
// and a clone of it shows in the allocations.
func TestFieldReadsDoNotCloneTheState(t *testing.T) {
	dir := t.TempDir()
	st, err := openStore(t, dir, testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now().UTC()
	blob := make([]byte, 64<<10)
	err = st.Mutate(func(s *State) ([]AuditEntry, error) {
		s.Users = []User{{
			ID:         "a-carol0001",
			Login:      "carol",
			Role:       RoleAdmin,
			CreatedAt:  when,
			WeekStart:  "sunday",
			Clock12:    true,
			SealedBlob: blob,
		}, {
			ID:        "a-dave00002",
			Login:     "dave",
			Role:      RoleUser,
			CreatedAt: when,
			Disabled:  true,
		}}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := st.LoginOf("a-carol0001"); got != "carol" {
		t.Errorf("LoginOf = %q, want carol", got)
	}
	if got := st.LoginOf("a-missing000"); got != "" {
		t.Errorf("LoginOf of a missing account = %q, want empty", got)
	}
	ws, h12 := st.TimePrefsOf("a-carol0001")
	if ws != "sunday" || !h12 {
		t.Errorf("TimePrefsOf = %q, %v, want sunday, true", ws, h12)
	}
	if ws, h12 := st.TimePrefsOf("a-dave00002"); ws != "" || h12 {
		t.Errorf("TimePrefsOf of the default account = %q, %v", ws, h12)
	}
	if !st.IsAdmin("a-carol0001") {
		t.Error("carol is an administrator")
	}
	if st.IsAdmin("a-dave00002") {
		t.Error("a disabled account is not an administrator")
	}
	if st.IsAdmin("a-missing000") {
		t.Error("a missing account is not an administrator")
	}

	// The clone of the state allocates with the blob's size; the field
	// reads must not clone: no more than a couple of allocations per call.
	snapAllocs := testing.AllocsPerRun(5, func() { _ = st.Snapshot() })
	readsAllocs := testing.AllocsPerRun(100, func() {
		_ = st.LoginOf("a-carol0001")
		_, _ = st.TimePrefsOf("a-carol0001")
		_ = st.IsAdmin("a-carol0001")
	})
	if readsAllocs > 4 {
		t.Errorf("field reads allocate %.0f per call, want ~0 (Snapshot: %.0f)", readsAllocs, snapAllocs)
	}
}
