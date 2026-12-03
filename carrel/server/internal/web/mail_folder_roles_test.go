package web

import (
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
)

// A special folder suggested only by its name still opens under that name:
// there is no configured role whose empty name could replace it (M-3).
func TestFolderKeyKeepsAnUnconfiguredSpecialName(t *testing.T) {
	t.Parallel()
	var m sealed.Mailbox
	for _, name := range []string{"Archive", "Архив", "Junk", "Spam"} {
		if got := folderKey(m, name); got != name {
			t.Errorf("folderKey(%q) = %q", name, got)
		}
	}
}
