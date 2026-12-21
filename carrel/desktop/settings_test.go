package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The app's own settings (desktop-13) are kept beside its data, in a small
// JSON file: a missing file is every default, a saved one is read back, and a
// broken one is the defaults again rather than a crash.
func TestAppSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()

	s := loadSettings(dir)
	if !s.CloseToTray {
		t.Error("a fresh app does not hide to the tray on close")
	}

	s.CloseToTray = false
	if err := saveSettings(dir, s); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(dir); got.CloseToTray {
		t.Error("the saved setting was not read back")
	}

	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte("{nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(dir); !got.CloseToTray {
		t.Error("a broken file is not the defaults")
	}
}
