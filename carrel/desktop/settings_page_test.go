package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The app's settings page (desktop-13) is the app's own, served by its proxy:
// Wails has no text field, so a small HTML form is where an address or the
// quiet hours are typed. GET shows what is set; POST saves it.
func TestTheAppSettingsPageReadsAndSaves(t *testing.T) {
	dir := t.TempDir()
	if err := saveSettings(dir, appSettings{CloseToTray: true, QuietFrom: "22:00", QuietTo: "08:00"}); err != nil {
		t.Fatal(err)
	}
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()

	page := getText(t, p.addr+"app-settings")
	for _, want := range []string{"Application settings", "Closing the window hides to the tray", "22:00", "08:00", `name="server"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not show %q:\n%s", want, page)
		}
	}

	form := url.Values{
		"server":            {"http://carrel.example.org:8090/"},
		"useSaved":          {"on"},
		"quietFrom":         {"23:30"},
		"showReminderTitle": {"on"},
		"certPin":           {"AB:CD:EF"},
	}
	resp := postForm(t, p.addr+"app-settings", form)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	got := loadSettings(dir)
	if got.Server != "http://carrel.example.org:8090/" || !got.UseSaved || got.QuietFrom != "23:30" || got.QuietTo != "" || !got.ShowReminderTitle {
		t.Errorf("saved = %+v", got)
	}
	// The confirmed fingerprint is saved as the pin compares it: no colons.
	if got.CertPin != "abcdef" {
		t.Errorf("certPin saved as %q, want abcdef", got.CertPin)
	}
	if got.CloseToTray {
		t.Error("a tick left out of the form stayed on: an unticked box sends nothing")
	}

	// The page reads back what was saved.
	page = getText(t, p.addr+"app-settings")
	if !strings.Contains(page, "http://carrel.example.org:8090/") || !strings.Contains(page, "23:30") {
		t.Errorf("the page does not read back the saved settings:\n%s", page)
	}
}

// A POST from another site is refused: the page is on the loopback, and any
// page a browser opens could post to it otherwise.
func TestTheAppSettingsPageRefusesAForeignOrigin(t *testing.T) {
	dir := t.TempDir()
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	req, _ := http.NewRequest(http.MethodPost, p.addr+"app-settings", strings.NewReader("server=http%3A%2F%2Fevil.example%2F"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign origin answered %d", resp.StatusCode)
	}
	if got := loadSettings(dir); got.Server != "" {
		t.Errorf("a foreign origin changed the settings: %+v", got)
	}
}

// «Start at sign-in» (desktop-13) is the system's registration, not a line of
// desktop.json: the page shows it as the system says, and a Save changes it
// only when the tick differs.
func TestTheSettingsPageSetsStartAtSignIn(t *testing.T) {
	dir := t.TempDir()
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	a := &fakeAutostart{}
	p.autostart = a
	var told []bool
	p.onAutostartChanged = func(on bool) { told = append(told, on) }

	page := getText(t, p.addr+"app-settings")
	if !strings.Contains(page, `name="startAtSignIn"`) || strings.Contains(page, `name="startAtSignIn" checked`) {
		t.Errorf("an unregistered app's page does not show the tick off:\n%s", page)
	}

	form := url.Values{"startAtSignIn": {"on"}, "closeToTray": {"on"}}
	if resp := postForm(t, p.addr+"app-settings", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if !a.on || len(told) != 1 || !told[0] {
		t.Errorf("turned on: registration %v, tray told %v", a.on, told)
	}
	if page := getText(t, p.addr+"app-settings"); !strings.Contains(page, `name="startAtSignIn" checked`) {
		t.Errorf("the page does not read the registration back:\n%s", page)
	}

	// Saving again with the same tick asks the system nothing.
	before := a.set
	if resp := postForm(t, p.addr+"app-settings", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if a.set != before {
		t.Errorf("an unchanged tick was set %d times", a.set-before)
	}

	// Unticked, it is turned off again.
	if resp := postForm(t, p.addr+"app-settings", url.Values{"closeToTray": {"on"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if a.on || len(told) != 2 || told[1] {
		t.Errorf("turned off: registration %v, tray told %v", a.on, told)
	}
}

// «Global note shortcut» (desktop-13) is saved in desktop.json, and the
// registration moves only when the key differs: the page saves other fields
// too, and a key the system already holds would be refused.
func TestTheSettingsPageMovesTheGlobalKey(t *testing.T) {
	dir := t.TempDir()
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	var moved []string
	p.onGlobalKeyChanged = func(k string) { moved = append(moved, k) }

	// A fresh app shows the default, and saving another field moves nothing.
	if page := getText(t, p.addr+"app-settings"); !strings.Contains(page, `name="globalKey" value="Ctrl+Shift+N"`) {
		t.Errorf("the page does not show the default key:\n%s", page)
	}
	if resp := postForm(t, p.addr+"app-settings", url.Values{"closeToTray": {"on"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if len(moved) != 0 {
		t.Errorf("an unchanged key was moved: %v", moved)
	}

	if resp := postForm(t, p.addr+"app-settings", url.Values{"globalKey": {"Ctrl+Alt+N"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if got := loadSettings(dir).globalKey(); got != "Ctrl+Alt+N" || len(moved) != 1 || moved[0] != "Ctrl+Alt+N" {
		t.Errorf("saved %q, moved %v", got, moved)
	}
	if page := getText(t, p.addr+"app-settings"); !strings.Contains(page, `name="globalKey" value="Ctrl+Alt+N"`) {
		t.Errorf("the page does not read the key back:\n%s", page)
	}
}

func getText(t *testing.T, at string) string {
	t.Helper()
	resp, err := http.Get(at)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d", at, resp.StatusCode)
	}
	return b.String()
}

func postForm(t *testing.T, at string, form url.Values) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.PostForm(at, form)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}
