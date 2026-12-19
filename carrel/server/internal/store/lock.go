package store

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrInUse is Open's answer when another process already holds the state's
// lock: the server is running on this data directory.
var ErrInUse = errors.New("store: the state is open in another process (the server is running?)")

// LockFile is the name of the advisory lock beside state.enc. It is an
// empty file: the lock is held on its handle, and the operating system
// drops it when the process ends, however it ends.
const LockFile = "carrel.lock"

// lock takes the state's lock for the life of the store (review 15.12.2026,
// finding 49; owner's decision of 19.12.2026: a lock, not an API). The
// second opener refuses instead of writing an old copy over the file.
func lock(dataDir string) (*os.File, error) {
	f, err := openLockFile(filepath.Join(dataDir, LockFile))
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		if errors.Is(err, errLocked) {
			return nil, ErrInUse
		}
		return nil, err
	}
	return f, nil
}

func (s *Store) unlock() {
	if s.lockFile != nil {
		unlockFile(s.lockFile)
		s.lockFile.Close()
		s.lockFile = nil
	}
}

// Close releases the state's lock. The server holds it for its whole life
// and need not call it; a test that opens the same directory twice does.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unlock()
	return nil
}
