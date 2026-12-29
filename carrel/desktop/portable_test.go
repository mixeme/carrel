package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// D-7: a copy with portable.txt beside it keeps its data in the folder it
// runs from and writes nothing to the profile; any other copy is installed.
func TestAPortableCopyKeepsItsDataBesideItself(t *testing.T) {
	t.Setenv("CARREL_DESKTOP_DATA_DIR", "")
	app := t.TempDir()
	want, err := installedDataDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, portable, err := dataDirIn(app)
	if err != nil || portable || dir != want {
		t.Fatalf("an installed copy: %q, portable %v, %v", dir, portable, err)
	}
	if err := os.WriteFile(filepath.Join(app, portableMarker), []byte("portable\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, portable, err = dataDirIn(app)
	if err != nil || !portable || dir != filepath.Join(app, "data") {
		t.Fatalf("a portable copy: %q, portable %v, %v", dir, portable, err)
	}
	// A developer's own directory is the copy's directory, and not portable.
	t.Setenv("CARREL_DESKTOP_DATA_DIR", filepath.Join(app, "elsewhere"))
	if dir, portable, _ := dataDirIn(app); portable || dir != filepath.Join(app, "elsewhere") {
		t.Errorf("with CARREL_DESKTOP_DATA_DIR: %q, portable %v", dir, portable)
	}
}

// The status line of a portable copy names the folder (frame desktop-4).
func TestTheStatusLineOfAPortableCopy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.6.50"}`))
	}))
	defer srv.Close()
	folder := filepath.Join("E:", "Carrel")
	line := statusLine("0.1.35", srv.URL, true, filepath.Join(folder, "data"), true)
	if !strings.Contains(line, "app 0.1.35 · server 0.6.50 · portable "+folder) || strings.Contains(line, "local") {
		t.Errorf("portable line = %q", line)
	}
	line = statusLine("0.1.35", srv.URL, true, filepath.Join("C:", "Users", "mix", "Carrel"), false)
	if !strings.Contains(line, "local "+srv.URL) {
		t.Errorf("installed line = %q", line)
	}
}

// Frame desktop-4: the settings page of a portable copy says where
// everything is, offers no «Start at sign-in» and says how it is updated.
func TestTheSettingsPageOfAPortableCopy(t *testing.T) {
	dir := t.TempDir()
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	a := &fakeAutostart{}
	p.autostart = a

	// An installed copy says nothing of it, and offers the tick.
	page := getText(t, p.addr+"app-settings")
	if strings.Contains(page, "portable copy") || strings.Contains(page, "Everything lives here") {
		t.Errorf("an installed copy's page speaks of portable:\n%s", page)
	}
	if !strings.Contains(page, `name="startAtSignIn"`) {
		t.Errorf("an installed copy's page has no «Start at sign-in»:\n%s", page)
	}

	p.portable = true
	p.appDir = filepath.Join("E:", "Carrel")
	p.exeName = "carrel.exe"
	page = getText(t, p.addr+"app-settings")
	for _, want := range []string{
		"Everything lives here",
		`value="` + p.appDir + " — app, carrel.exe, " + filepath.Join("data", "state.enc") + `"`,
		"The same folder on any computer: plug the stick in, run, sign in.",
		"Start at sign-in — not available in a portable copy",
		"In a portable copy an update replaces the files in this folder; the folder has to be writable.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the portable page does not show %q:\n%s", want, page)
		}
	}
	// The frame of 28.12.2026 (note 289) ends with the hints: the old last
	// word about what a portable copy is is gone.
	if strings.Contains(page, "A portable copy is a full Carrel") {
		t.Error("the portable page still ends with the old word about itself")
	}
	if strings.Contains(page, `name="startAtSignIn"`) {
		t.Error("the portable page offers «Start at sign-in»")
	}

	// A Save with the tick in the form asks the system nothing.
	form := url.Values{"startAtSignIn": {"on"}, "closeToTray": {"on"}}
	if resp := postForm(t, p.addr+"app-settings", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if a.set != 0 || a.on {
		t.Errorf("a portable copy changed the system's registration: %d times, on %v", a.set, a.on)
	}
}

// D-7: the sign-in secret of a portable copy stays in the process; the OS
// keychain is outside the folder.
func TestAPortableCopyKeepsTheSecretInTheProcessOnly(t *testing.T) {
	old := secretStore
	t.Cleanup(func() { secretStore = old })
	secretStore = memoryStore()
	if got := loadSecret(); got != "" {
		t.Fatalf("a fresh copy has %q", got)
	}
	if err := saveSecret("abc"); err != nil || loadSecret() != "abc" {
		t.Fatalf("saved: %v, read %q", err, loadSecret())
	}
	if err := dropSecret(); err != nil || loadSecret() != "" {
		t.Fatalf("dropped: %v, read %q", err, loadSecret())
	}
}

// A portable copy runs beside an installed one: they are not one application.
func TestTheInstanceOfAPortableCopyIsItsOwn(t *testing.T) {
	if instanceID(true) == instanceID(false) {
		t.Error("a portable copy and an installed one share one lock")
	}
}

// The table of the installer frames (desktop-3, desktop-4) names where an
// installed copy keeps its data on Windows: %LOCALAPPDATA%\Carrel\data.
func TestAnInstalledCopyKeepsItsDataWhereTheFramesSay(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the table is Windows'")
	}
	t.Setenv("LOCALAPPDATA", filepath.Join("C:", "Users", "mix", "AppData", "Local"))
	want := filepath.Join("C:", "Users", "mix", "AppData", "Local", "Carrel", "data")
	if got, err := installedDataDir(); err != nil || got != want {
		t.Errorf("installed data dir = %q, %v; want %q", got, err, want)
	}
}
