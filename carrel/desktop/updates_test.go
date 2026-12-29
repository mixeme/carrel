package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The list GitHub answers with: the product's own tag, two releases of the
// app, a draft, a pre-release.
const releasesList = `[
 {"tag_name":"v0.6.50","prerelease":false,"draft":false,"html_url":"https://github.com/mixeme/carrel/releases/tag/v0.6.50"},
 {"tag_name":"desktop-v0.1.31","prerelease":false,"draft":false,"html_url":"https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.31"},
 {"tag_name":"desktop-v0.1.34","prerelease":false,"draft":false,"html_url":"https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.34"},
 {"tag_name":"desktop-v0.1.33","prerelease":false,"draft":true,"html_url":"https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.33"},
 {"tag_name":"desktop-v0.2.0","prerelease":true,"draft":false,"html_url":"https://github.com/mixeme/carrel/releases/tag/desktop-v0.2.0"}
]`

// releasesServer answers as the API of the releases does, and keeps what it
// was asked.
type releasesAsked struct {
	n     atomic.Int64
	path  string
	query string
	agent string
}

func releasesServer(t *testing.T, status int, body string) (*httptest.Server, *releasesAsked) {
	t.Helper()
	asked := &releasesAsked{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.n.Add(1)
		asked.path, asked.query, asked.agent = r.URL.Path, r.URL.RawQuery, r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, asked
}

func sourceOf(srv *httptest.Server) updateSource {
	return updateSource{base: srv.URL, client: srv.Client()}
}

// D-8: the latest release of the app is the newest tag desktop-vX.Y.Z that
// is not a draft; a pre-release is the latest only when they are asked for.
// The product's own tags are not the app's.
func TestTheCheckReadsTheLatestReleaseOfTheApp(t *testing.T) {
	srv, asked := releasesServer(t, http.StatusOK, releasesList)
	got, found, err := sourceOf(srv).latest(false)
	if err != nil || !found {
		t.Fatalf("latest: %v, found %v", err, found)
	}
	if got.Version != "0.1.34" || got.URL != "https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.34" {
		t.Errorf("latest without pre-releases = %+v", got)
	}
	if got, _, err := sourceOf(srv).latest(true); err != nil || got.Version != "0.2.0" {
		t.Errorf("latest with pre-releases = %+v, %v", got, err)
	}
	if asked.path != "/repos/mixeme/carrel/releases" || asked.query != "per_page=30" {
		t.Errorf("asked %s?%s", asked.path, asked.query)
	}
	if !strings.HasPrefix(asked.agent, "Carrel desktop/") {
		t.Errorf("the app did not name itself: %q", asked.agent)
	}

	// No release of the app yet, and an answer that is not a list.
	srv, _ = releasesServer(t, http.StatusOK, `[{"tag_name":"v0.6.50","html_url":"https://github.com/mixeme/carrel/releases/tag/v0.6.50"}]`)
	if _, found, err := sourceOf(srv).latest(true); err != nil || found {
		t.Errorf("a repository without the app's releases: found %v, %v", found, err)
	}
	srv, _ = releasesServer(t, http.StatusOK, "not json")
	if _, _, err := sourceOf(srv).latest(false); err == nil {
		t.Error("an answer that is not a list was taken as one")
	}
	srv, _ = releasesServer(t, http.StatusForbidden, `{"message":"rate limit exceeded"}`)
	if _, _, err := sourceOf(srv).latest(false); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("a refused check: %v", err)
	}
}

// What stands beside «Check now» (frames desktop-13, -23…-25): «Last checked
// 2 hours ago: 0.8.0 was the latest.» A version newer than the app's is the
// one state that stands out — accent words and the button to the release; what
// was never checked, or is not a release, is said in dim words.
func TestTheHintSaysWhenAndWhatTheCheckFound(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	page := "https://github.com/mixeme/carrel/releases/tag/desktop-v0.9.0"
	for _, tc := range []struct {
		name string
		st   updateState
		want []string
		not  []string
	}{
		{"never", updateState{}, []string{"Not checked yet."}, []string{"Last checked"}},
		{"latest", updateState{CheckedAt: now.Add(-2 * time.Hour), Latest: "0.8.0", URL: page},
			[]string{"Last checked 2 hours ago:", "0.8.0", "was the latest."}, []string{"Open the release"}},
		{"newer", updateState{CheckedAt: now.Add(-30 * time.Second), Latest: "0.9.0", URL: page},
			[]string{"Last checked just now:", "0.9.0", "is available.", "/app-settings/updates/open"}, nil},
		{"newer, page of another site", updateState{CheckedAt: now, Latest: "0.9.0", URL: "https://evil.example/mixeme/carrel/releases/x"},
			[]string{"is available."}, []string{"Open the release"}},
		{"none", updateState{CheckedAt: now.Add(-25 * time.Hour)}, []string{"Last checked yesterday:", "no release of the app was found."}, nil},
		{"an app without a number", updateState{CheckedAt: now.Add(-90 * time.Minute), Latest: "0.9.0", URL: page},
			[]string{"Last checked 1 hour ago:", "was the latest."}, []string{"is available"}},
	} {
		app := "0.8.0"
		if tc.name == "an app without a number" {
			app = "dev"
		}
		got := updateHintHTML(tc.st, app, now)
		face := updateDimStyle
		if strings.HasPrefix(tc.name, "newer") {
			face = updateAccentStyle
		}
		if !strings.Contains(got, face) {
			t.Errorf("%s: the hint is not in its face: %s", tc.name, got)
		}
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the hint does not say %q: %s", tc.name, want, got)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(got, not) {
				t.Errorf("%s: the hint says %q: %s", tc.name, not, got)
			}
		}
	}
}

// D-8, the group «Updates» of frame desktop-13: the three ticks of the frame
// and the result of the last check beside «Check now»; the versions stand in
// the window's status line (note 289). Save keeps the ticks; «Check now» works
// whatever the ticks say; the hint about the signature is not shown, since
// nothing is downloaded.
func TestTheUpdatesGroupReadsSavesAndChecks(t *testing.T) {
	dir := t.TempDir()
	srv, asked := releasesServer(t, http.StatusOK, releasesList)
	p, err := startProxy("http://127.0.0.1:1/", "app 0.1.33 · server 0.6.50 · local http://127.0.0.1:8090/ · data C:\\data", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	p.appVersion = "0.1.33"
	p.updates = sourceOf(srv)

	page := getText(t, p.addr+"app-settings")
	for _, want := range []string{
		"Check now", "Not checked yet.",
		`name="checkUpdates"`, `name="installOnClose"`, `name="includePrereleases"`,
		"Check for updates automatically", "Install when I close the app", "Include pre-releases",
		"With these clear, the app does not look for a new release.",
		"In local mode this updates the server too; when the server runs elsewhere, the app only.",
		// The window's status line is on the app's own page too.
		`app 0.1.33 · server 0.6.50 · local http://127.0.0.1:8090/ · data C:\data`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not show %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "Installed") {
		t.Error("the group still has «Installed»: the versions stand in the status line")
	}
	if strings.Contains(page, "signature") {
		t.Error("the page promises a check of the signature that is not made")
	}
	for _, name := range []string{"checkUpdates", "installOnClose", "includePrereleases"} {
		if strings.Contains(page, `name="`+name+`" checked`) {
			t.Errorf("%s is on in a fresh app", name)
		}
	}

	// «Check now» with every tick clear: the newest release is newer than the
	// app, and the page says so from then on.
	frag := getText(t, p.addr+"app-settings/updates/check")
	if !strings.Contains(frag, ">0.1.34</span> is available") || !strings.Contains(frag, "/app-settings/updates/open") ||
		!strings.Contains(frag, updateAccentStyle) || !strings.Contains(frag, updatePrimaryStyle) {
		t.Errorf("the check's answer: %s", frag)
	}
	if asked.n.Load() != 1 {
		t.Errorf("the check asked %d times", asked.n.Load())
	}
	page = getText(t, p.addr+"app-settings")
	if !strings.Contains(page, "Last checked just now:") || !strings.Contains(page, ">0.1.34</span> is available") {
		t.Errorf("the page does not show what the check found:\n%s", page)
	}
	if st := loadUpdateState(dir); st.Latest != "0.1.34" || st.Announced != "0.1.34" {
		t.Errorf("the check was not kept: %+v", st)
	}

	// The ticks are saved, and read back.
	form := url.Values{"checkUpdates": {"on"}, "installOnClose": {"on"}, "includePrereleases": {"on"}}
	if resp := postForm(t, p.addr+"app-settings", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	got := loadSettings(dir)
	if !got.CheckUpdates || !got.InstallOnClose || !got.IncludePrereleases {
		t.Errorf("saved = %+v", got)
	}
	page = getText(t, p.addr+"app-settings")
	for _, name := range []string{"checkUpdates", "installOnClose", "includePrereleases"} {
		if !strings.Contains(page, `name="`+name+`" checked`) {
			t.Errorf("%s is not read back", name)
		}
	}
	// With pre-releases on, the latest is the pre-release; asked with «back»
	// the check returns to the page, which shows it.
	if resp := getStatus(t, p.addr+"app-settings/updates/check?back=1"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("a check with back answered %d", resp.StatusCode)
	}
	if page := getText(t, p.addr+"app-settings"); !strings.Contains(page, ">0.2.0</span> is available") {
		t.Errorf("the page does not show the pre-release:\n%s", page)
	}

	// Unticked, they are off again.
	if resp := postForm(t, p.addr+"app-settings", url.Values{}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", resp.StatusCode)
	}
	if got := loadSettings(dir); got.CheckUpdates || got.InstallOnClose || got.IncludePrereleases {
		t.Errorf("saved = %+v", got)
	}
}

// The check that did not answer (frame desktop-26): the reason as it came, in
// the alert's tone, beside the button that repeats it; nothing is kept.
func TestTheCheckThatDidNotAnswerIsSaidInAlert(t *testing.T) {
	dir := t.TempDir()
	srv, _ := releasesServer(t, http.StatusForbidden, `{"message":"rate limit exceeded"}`)
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	p.updates = sourceOf(srv)

	frag := getText(t, p.addr+"app-settings/updates/check")
	if !strings.Contains(frag, "The check did not answer: 403 Forbidden.") || !strings.Contains(frag, updateAlertStyle) {
		t.Errorf("the refused check's answer: %s", frag)
	}
	if page := getText(t, p.addr+"app-settings"); !strings.Contains(page, "Not checked yet.") {
		t.Errorf("a refused check changed what the page says:\n%s", page)
	}
}

// The page is on the loopback, where any page a browser has open could reach
// it: a page of another site must not make the app go online (D-8: with the
// ticks clear it does not) and must not open a browser.
func TestAnotherSiteCannotMakeTheAppCheckOrOpen(t *testing.T) {
	dir := t.TempDir()
	srv, asked := releasesServer(t, http.StatusOK, releasesList)
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	p.updates = sourceOf(srv)
	var opened []string
	p.onOpenExternal = func(at string) { opened = append(opened, at) }
	if err := saveUpdateState(dir, updateState{
		CheckedAt: time.Now(),
		Latest:    "0.1.34",
		URL:       "https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.34",
	}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"app-settings/updates/check", "app-settings/updates/check?back=1", "app-settings/updates/open"} {
		for _, header := range [][2]string{{"Sec-Fetch-Site", "cross-site"}, {"Origin", "http://evil.example"}} {
			req, _ := http.NewRequest(http.MethodGet, p.addr+path, nil)
			req.Header.Set(header[0], header[1])
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("%s with %s answered %d", path, header[0], resp.StatusCode)
			}
		}
	}
	if asked.n.Load() != 0 {
		t.Errorf("another site made the app ask for the releases %d times", asked.n.Load())
	}
	if len(opened) != 0 {
		t.Errorf("another site made the app open %v", opened)
	}
}

// The link to the release opens in the system's browser, and only a page of
// this repository's releases is ever opened, whatever the file holds.
func TestTheReleaseLinkOpensInTheSystemBrowser(t *testing.T) {
	dir := t.TempDir()
	p, err := startProxy("http://127.0.0.1:1/", "", "", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.stop() }()
	var opened []string
	p.onOpenExternal = func(at string) { opened = append(opened, at) }

	if resp := getStatus(t, p.addr+"app-settings/updates/open"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("nothing found yet: %d", resp.StatusCode)
	}
	for _, at := range []string{
		"https://evil.example/mixeme/carrel/releases/x",
		"http://github.com/mixeme/carrel/releases/tag/desktop-v0.1.34",
		"https://github.com/other/carrel/releases/tag/desktop-v0.1.34",
	} {
		if err := saveUpdateState(dir, updateState{CheckedAt: time.Now(), Latest: "0.1.34", URL: at}); err != nil {
			t.Fatal(err)
		}
		if resp := getStatus(t, p.addr+"app-settings/updates/open"); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s was answered %d", at, resp.StatusCode)
		}
	}
	if len(opened) != 0 {
		t.Fatalf("opened %v", opened)
	}

	page := "https://github.com/mixeme/carrel/releases/tag/desktop-v0.1.34"
	if err := saveUpdateState(dir, updateState{CheckedAt: time.Now(), Latest: "0.1.34", URL: page}); err != nil {
		t.Fatal(err)
	}
	if resp := getStatus(t, p.addr+"app-settings/updates/open"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("the release's page: %d", resp.StatusCode)
	}
	if len(opened) != 1 || opened[0] != page {
		t.Errorf("opened %v", opened)
	}
}

// D-8: «выключенная проверка — не „не показывать“, а не обращаться». With the
// tick off nothing is asked; with it on the app asks at its times and says
// once, by a notification, that a newer version is there.
func TestTheBackgroundCheckGoesOnlineOnlyWhenItIsAsked(t *testing.T) {
	srv, asked := releasesServer(t, http.StatusOK, releasesList)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	out := &fakeNotifier{}
	watch := func(dir, app string) updateWatcher {
		return updateWatcher{checker: updateChecker{dir: dir, source: sourceOf(srv), version: app, now: clock}, out: out}
	}

	dir := t.TempDir()
	if err := saveSettings(dir, appSettings{}); err != nil {
		t.Fatal(err)
	}
	w := watch(dir, "0.1.33")
	w.once()
	if asked.n.Load() != 0 || len(out.shown) != 0 {
		t.Fatalf("with the tick off: asked %d, said %v", asked.n.Load(), out.shown)
	}

	if err := saveSettings(dir, appSettings{CheckUpdates: true}); err != nil {
		t.Fatal(err)
	}
	w.once()
	if asked.n.Load() != 1 || len(out.shown) != 1 || !strings.Contains(out.shown[0], "0.1.34") {
		t.Fatalf("with the tick on: asked %d, said %v", asked.n.Load(), out.shown)
	}
	// An hour later the last check is recent: nothing is asked.
	now = now.Add(time.Hour)
	w.once()
	if asked.n.Load() != 1 {
		t.Errorf("an hour later: asked %d", asked.n.Load())
	}
	// Six hours after the first check: asked again, the same version is not
	// said twice.
	now = now.Add(6 * time.Hour)
	w.once()
	if asked.n.Load() != 2 || len(out.shown) != 1 {
		t.Errorf("seven hours later: asked %d, said %v", asked.n.Load(), out.shown)
	}

	// An app that is not behind is told nothing.
	dir = t.TempDir()
	if err := saveSettings(dir, appSettings{CheckUpdates: true}); err != nil {
		t.Fatal(err)
	}
	watch(dir, "0.1.34").once()
	if asked.n.Load() != 3 || len(out.shown) != 1 {
		t.Errorf("an app that is up to date: asked %d, said %v", asked.n.Load(), out.shown)
	}

	// A version the page has already shown is not announced again.
	dir = t.TempDir()
	if err := saveSettings(dir, appSettings{CheckUpdates: true}); err != nil {
		t.Fatal(err)
	}
	c := updateChecker{dir: dir, source: sourceOf(srv), version: "0.1.33", now: clock}
	if st, err := c.check(); err != nil || !c.newer(st) {
		t.Fatalf("the page's check: %+v, %v", st, err)
	} else {
		c.said(st)
	}
	now = now.Add(7 * time.Hour)
	watch(dir, "0.1.33").once()
	if asked.n.Load() != 5 || len(out.shown) != 1 {
		t.Errorf("a version already seen: asked %d, said %v", asked.n.Load(), out.shown)
	}

	// A check that does not answer says nothing and keeps what was known.
	bad, _ := releasesServer(t, http.StatusForbidden, `{}`)
	dir = t.TempDir()
	if err := saveSettings(dir, appSettings{CheckUpdates: true}); err != nil {
		t.Fatal(err)
	}
	updateWatcher{checker: updateChecker{dir: dir, source: sourceOf(bad), version: "0.1.33", now: clock}, out: out}.once()
	if len(out.shown) != 1 || !loadUpdateState(dir).CheckedAt.IsZero() {
		t.Errorf("a refused check: said %v, kept %+v", out.shown, loadUpdateState(dir))
	}
}

func getStatus(t *testing.T, at string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(at)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}
