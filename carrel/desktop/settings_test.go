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

// The quiet hours (D-5.4) are the app's setting too: two ends of a day as
// «22:00» and «08:00», read back, and empty when unset.
func TestQuietHoursAreASetting(t *testing.T) {
	dir := t.TempDir()
	s := loadSettings(dir)
	if s.QuietFrom != "" || s.QuietTo != "" {
		t.Errorf("a fresh app has quiet hours %q–%q", s.QuietFrom, s.QuietTo)
	}
	s.QuietFrom, s.QuietTo = "22:00", "08:00"
	if err := saveSettings(dir, s); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(dir); got.QuietFrom != "22:00" || got.QuietTo != "08:00" {
		t.Errorf("quiet hours read back as %q–%q", got.QuietFrom, got.QuietTo)
	}
}

// A tray tick flips what the file holds now, not what it held at start: the
// settings page may have saved it meanwhile (it writes desktop.json too).
func TestATrayTickFlipsTheSavedValue(t *testing.T) {
	dir := t.TempDir()
	if err := saveSettings(dir, appSettings{CloseToTray: true}); err != nil {
		t.Fatal(err)
	}
	// The page saves «hide to tray» off while the app runs.
	if err := saveSettings(dir, appSettings{CloseToTray: false}); err != nil {
		t.Fatal(err)
	}
	// The tick reads the file, flips it and saves: it goes on, not off.
	got, err := flipSetting(dir, func(s *appSettings) *bool { return &s.CloseToTray })
	if err != nil {
		t.Fatal(err)
	}
	if !got || !loadSettings(dir).CloseToTray {
		t.Error("the tick flipped the copy from start, not the saved value")
	}
}
