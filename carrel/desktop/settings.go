// The app's own settings (frame desktop-13: what the web version does not
// have). They live beside the app's data as a small JSON file; the product's
// settings stay in the product.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// settingsFile is the name under the app's directory.
const settingsFile = "desktop.json"

// appSettings are the app's own choices, as the frame lists them.
type appSettings struct {
	// CloseToTray is «Closing the window hides to the tray»: on, a close
	// hides the window; off, it ends the program, as a window does.
	CloseToTray bool `json:"closeToTray"`
	// Server is the address of the instance the app was last switched to
	// (D-2), «http://host:port/»; empty is the local server beside the app.
	// The switcher in the tray sets it, and the next start opens it.
	Server string `json:"server,omitempty"`
	// UseSaved chooses Server over the local server at the next start.
	UseSaved bool `json:"useSaved,omitempty"`
	// ShowReminderTitle is «показывать название на заблокированном экране»
	// (D-5.4): off by default, since a notification is read by whoever sees
	// the screen.
	ShowReminderTitle bool `json:"showReminderTitle,omitempty"`
	// QuietFrom and QuietTo are the quiet hours, «22:00» and «08:00»: what
	// comes due between them waits for their end (D-5.4). Empty is none.
	QuietFrom string `json:"quietFrom,omitempty"`
	QuietTo   string `json:"quietTo,omitempty"`
	// CertPin is the SHA-256 of the one certificate the person confirmed for
	// a self-signed instance (frame desktop-13): the proxy trusts it and
	// nothing else. Empty is no pin, and then no self-signed instance is
	// reached.
	CertPin string `json:"certPin,omitempty"`
	// GlobalKey is the global shortcut of the quick note (frame desktop-13,
	// «Global note shortcut»), as Wails names accelerators: «Ctrl+Shift+N».
	// Empty is the default, defaultGlobalKey.
	GlobalKey string `json:"globalKey,omitempty"`
	// CheckUpdates is «Check for updates automatically» (D-8, frame
	// desktop-13): off by default. Off, the app does not ask for the releases
	// at all; the page's «Check now» works either way.
	CheckUpdates bool `json:"checkUpdates,omitempty"`
	// InstallOnClose is «Install when I close the app» (D-8, frame
	// desktop-13): off by default. The first release does not download or
	// install anything — it is updated by its installer — so the choice is
	// kept for the release that does (owner's decision of 27.12.2026).
	InstallOnClose bool `json:"installOnClose,omitempty"`
	// IncludePrereleases is «Include pre-releases» (frame desktop-13): off by
	// default, and then a pre-release is not the latest.
	IncludePrereleases bool `json:"includePrereleases,omitempty"`
}

// defaultGlobalKey is the note's global shortcut when none is chosen: the one
// the frame names.
const defaultGlobalKey = "Ctrl+Shift+N"

// globalKey is the shortcut in force: the chosen one, or the default.
func (s appSettings) globalKey() string {
	if s.GlobalKey == "" {
		return defaultGlobalKey
	}
	return s.GlobalKey
}

// defaultSettings is what a fresh app has: the window lives in the tray.
func defaultSettings() appSettings { return appSettings{CloseToTray: true} }

// loadSettings reads the app's settings from dir; a missing or broken file is
// the defaults (a setting is never a reason the app does not start).
func loadSettings(dir string) appSettings {
	data, err := os.ReadFile(filepath.Join(dir, settingsFile))
	if err != nil {
		return defaultSettings()
	}
	s := defaultSettings()
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings()
	}
	return s
}

// saveSettings writes them whole, as a small file replaced atomically.
func saveSettings(dir string, s appSettings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, settingsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// flipSetting flips one setting as the file holds it now, saves it and
// returns the new value. A tray tick goes through it: the settings page may
// have saved the file since the app started, and a tick that flipped the
// copy from start would undo the page's choice.
func flipSetting(dir string, field func(*appSettings) *bool) (bool, error) {
	s := loadSettings(dir)
	if field(&s) == nil {
		return false, nil
	}
	*field(&s) = !*field(&s)
	return *field(&s), saveSettings(dir, s)
}
