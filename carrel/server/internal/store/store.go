package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"carrel.dev/carrel/server/internal/crypt"
)

// Store holds the encrypted instance state (S-3).
type Store struct {
	mu        sync.RWMutex
	path      string
	serverKey [crypt.KeyLen]byte
	state     State
	firstRun  bool
	writeFn   func(path string, data []byte) error
	snapshots atomic.Int64
	revision  atomic.Int64
	// lockFile holds the state's advisory lock while this store is open
	// (lock.go): one process writes a state at a time.
	lockFile *os.File
}

// FailWrites makes every later write of the state answer err, as a full
// disk or a refused file would; nil writes again. A seam for the tests of
// callers: what they answer when the state is not saved.
func (s *Store) FailWrites(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.writeFn = atomicWrite
		return
	}
	s.writeFn = func(string, []byte) error { return err }
}

// Open loads state.enc or enters first-run mode when the file is absent.
// It holds the state's lock until the store is closed: a second process on
// the same volume gets ErrInUse instead of writing over it (finding 49).
func Open(dataDir string, serverKey [crypt.KeyLen]byte) (*Store, error) {
	held, err := lock(dataDir)
	if err != nil {
		return nil, err
	}
	st, err := openAt(filepath.Join(dataDir, StateFile), serverKey, atomicWrite)
	if err != nil {
		held.Close()
		return nil, err
	}
	st.lockFile = held
	return st, nil
}

func openAt(path string, serverKey [crypt.KeyLen]byte, write func(string, []byte) error) (*Store, error) {
	st := &Store{
		path:      path,
		serverKey: serverKey,
		writeFn:   write,
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			st.firstRun = true
			st.state = emptyState()
			return st, nil
		}
		return nil, err
	}
	_, state, err := decodeFile(data, serverKey)
	if err != nil {
		return nil, err
	}
	st.state = state
	return st, nil
}

// FirstRun reports whether the volume had no state file when opened.
func (s *Store) FirstRun() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.firstRun
}

// Snapshot returns a copy of the current state.
func (s *Store) Snapshot() State {
	s.snapshots.Add(1)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.clone()
}

// Snapshots is how many clones of the state this store handed out. A seam
// for the tests of callers: a page that takes one per item shows here
// (review 15.12.2026, finding 31).
func (s *Store) Snapshots() int { return int(s.snapshots.Load()) }

// Revision is a number that grows with every saved change of the state. A
// reader that keeps what it read for a while compares it to know the state
// has moved on (review 15.12.2026, finding 5: a catalog held for one
// request must not outlive a write made during it).
func (s *Store) Revision() int64 { return s.revision.Load() }

// ConnectionCount returns how many DAV connections an account has without
// opening the sealed blob (S-3).
func (s *Store) ConnectionCount(accountID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.state.userByID(accountID)
	if u == nil {
		return 0
	}
	return u.ConnCount
}

// LoginOf is an account's login, and "" for an account that is not there.
// It reads under the lock without a clone of the state: the shell's first
// line asked for it, and a clone of a state with big blobs cost more than
// the line (review 15.12.2026, finding 5).
func (s *Store) LoginOf(accountID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.state.userByID(accountID)
	if u == nil {
		return ""
	}
	return u.Login
}

// TimePrefsOf is an account's C-10 display settings as stored: the first
// day of the week ("sunday", "saturday"; empty is Monday) and the 12-hour
// clock. Both are empty for an account that is not there; the caller fills
// the defaults.
func (s *Store) TimePrefsOf(accountID string) (weekStart string, clock12 bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.state.userByID(accountID)
	if u == nil {
		return "", false
	}
	return u.WeekStart, u.Clock12
}

// IsAdmin reports a live administrator account: not disabled, the role
// admin. It reads under the lock without a clone, as the two above.
func (s *Store) IsAdmin(accountID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.state.userByID(accountID)
	return u != nil && u.Role == RoleAdmin && !u.Disabled
}

// Mutate applies fn to a copy of the state and persists atomically. On any
// error the in-memory state and audit log stay unchanged — a failed write does
// not leave a journal line behind (S-3).
func (s *Store) Mutate(fn func(*State) ([]AuditEntry, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	entries, err := fn(&next)
	if err != nil {
		return err
	}
	if err := validateStateKDF(&next); err != nil {
		return err
	}
	for _, e := range entries {
		if err := validateAudit(e); err != nil {
			return err
		}
		next.Audit = append(next.Audit, e)
	}
	trimAudit(&next.Audit)

	payload, err := encodeFile(FormatVersion, s.serverKey, next)
	if err != nil {
		return err
	}
	if err := s.writeFn(s.path, payload); err != nil {
		return err
	}
	s.state = next
	s.firstRun = false
	s.revision.Add(1)
	return nil
}

// SealBackupKey seals a data key for one backup job's external trigger.
func (s *Store) SealBackupKey(jobID string, dataKey [crypt.KeyLen]byte) ([]byte, error) {
	return crypt.SealBackupKey(s.serverKey, jobID, dataKey)
}

// OpenBackupKey opens a backup job's key envelope.
func (s *Store) OpenBackupKey(jobID string, envelope []byte) ([crypt.KeyLen]byte, error) {
	return crypt.OpenBackupKey(s.serverKey, jobID, envelope)
}

// SealLink seals a published link's envelope under the server key (S-25).
func (s *Store) SealLink(hash, plaintext []byte) ([]byte, error) {
	return crypt.SealLink(s.serverKey, hash, plaintext)
}

// OpenLink opens a published link's envelope.
func (s *Store) OpenLink(hash, ciphertext []byte) ([]byte, error) {
	return crypt.OpenLink(s.serverKey, hash, ciphertext)
}
