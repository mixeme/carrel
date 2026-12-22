package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"carrel.dev/carrel/server/view"
)

// The menu of the account says who is signed in and where, before it offers
// anything (s-account-1). Two instances — the one at home and the one at
// work — look alike everywhere else on the screen.
func TestTheAccountMenuSaysWhoIsSignedInAndWhere(t *testing.T) {
	h := newHarness(t)
	h.admin("mix", "password123")
	sess := h.login("mix", "password123")
	h.do(postForm("/admin/settings", sess, settingsForm(t, h, sess, map[string]string{
		"name": "carrel.example", "inviteTTL": "24", "idle": "2", "session": "7",
	})))

	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", sess)))
	if got := page.Top.Signed; string(got.Login) != "mix" || string(got.Instance) != "carrel.example" {
		t.Errorf("signed in as %+v, want mix on carrel.example", got)
	}
}

// What the menu offers, in the order of the frame: Settings, Administration
// for an administrator, and Sign out past the line. Theme and Keyboard
// shortcuts are the client's — they have no route and no server behind them.
func TestTheAccountMenuOffersSettingsAdministrationAndSignOut(t *testing.T) {
	h := newHarness(t)
	adminID := h.admin("mix", "password123")
	h.invite(adminID, "bob", "bobpass123")

	admin := h.login("mix", "password123")
	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", admin)))
	var ids []string
	for _, it := range page.Top.User {
		ids = append(ids, it.ID)
	}
	if want := []string{"user.settings", "user.admin", "user.logout"}; !equalStrings(ids, want) {
		t.Fatalf("the administrator's menu = %v, want %v", ids, want)
	}
	if out := page.Top.User[2]; !out.Separator || out.Method != "POST" || out.Href != "/logout" {
		t.Errorf("sign out = %+v", out)
	}

	plain := h.login("bob", "bobpass123")
	page = decode[view.AccountPage](t, h.do(get("/app/settings/account", plain)))
	ids = nil
	for _, it := range page.Top.User {
		ids = append(ids, it.ID)
	}
	if want := []string{"user.settings", "user.logout"}; !equalStrings(ids, want) {
		t.Fatalf("a person who is not an administrator sees %v, want %v", ids, want)
	}
}

// The app's own settings are a line of the account menu only in the app's
// window (D-1.2): the page belongs to the app's proxy, and a browser could
// not open it. The app's session is the one its User-Agent made, also when a
// remembered secret revived it.
func TestTheAppSettingsLineIsOnlyInTheAppsMenu(t *testing.T) {
	h := newHarness(t)
	h.admin("mix", "password123")
	appUA := "Carrel desktop/0.1.25 (windows)"

	req := h.anonPostForm("/login", "/login", url.Values{"login": {"mix"}, "password": {"password123"}})
	req.Header.Set("User-Agent", appUA)
	rec := h.do(req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sign in from the app: %d", rec.Code)
	}
	var sid *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "carrel_sid" || c.Name == "__Host-carrel_sid" {
			sid = c
		}
	}
	if sid == nil {
		t.Fatal("no session from the app's sign-in")
	}
	sess, _ := h.mgr.Get(sid.Value)

	page := decode[view.AccountPage](t, h.do(get("/app/settings/account", sess)))
	var ids []string
	for _, it := range page.Top.User {
		ids = append(ids, it.ID)
	}
	if want := []string{"user.settings", "user.app", "user.admin", "user.logout"}; !equalStrings(ids, want) {
		t.Fatalf("the app's menu = %v, want %v", ids, want)
	}
	if it := page.Top.User[1]; it.Href != "/app-settings" || it.Method != "GET" {
		t.Errorf("application settings = %+v", it)
	}

	// The remembered secret, not the password: still the app's session.
	remember := rememberOf(rec)
	if remember == nil {
		t.Fatal("the app got no secret")
	}
	req = get("/app/settings/account", nil)
	req.AddCookie(remember)
	req.Header.Set("User-Agent", appUA)
	page = decode[view.AccountPage](t, h.do(req))
	ids = nil
	for _, it := range page.Top.User {
		ids = append(ids, it.ID)
	}
	if !equalStrings(ids, []string{"user.settings", "user.app", "user.admin", "user.logout"}) {
		t.Fatalf("the menu of a revived app session = %v", ids)
	}

	// A browser's session has no such line: the page is not its to open.
	browser := h.login("mix", "password123")
	page = decode[view.AccountPage](t, h.do(get("/app/settings/account", browser)))
	ids = nil
	for _, it := range page.Top.User {
		ids = append(ids, it.ID)
	}
	if want := []string{"user.settings", "user.admin", "user.logout"}; !equalStrings(ids, want) {
		t.Fatalf("a browser's menu = %v, want %v", ids, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
