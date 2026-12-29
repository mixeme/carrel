// Updates (D-8, the group «Updates» of frame desktop-13): what the app knows
// about the releases and what it says of them. The releases are the ones of
// the repository on GitHub (owner's decision of 27.12.2026, «пока»): the app's
// own are tagged desktop-vX.Y.Z, the product's tags (v0.6.50) are the server's
// and are not read.
//
// Nothing here goes online by itself: the check is made when the page's «Check
// now» is pressed, or by the background watcher when «Check for updates
// automatically» is on. With the tick off there is no request at all (D-8:
// «выключенная проверка — не „не показывать“, а не обращаться»).
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// releasesAPI and releasesRepo are where the releases are.
	releasesAPI  = "https://api.github.com"
	releasesRepo = "mixeme/carrel"
	// desktopTag is the prefix of the app's own release tags.
	desktopTag = "desktop-v"
	// updateFile keeps what the last check found, beside desktop.json. It is
	// not a setting: the settings page saves the settings while a check runs.
	updateFile = "update-check.json"
	// recheckAfter is how long a background check waits after the last one.
	recheckAfter = 6 * time.Hour
)

// updateSource reads the list of releases.
type updateSource struct {
	base   string // https://api.github.com
	client *http.Client
}

// releaseInfo is one release of the app.
type releaseInfo struct {
	Version string // «0.9.0», the tag without its prefix
	URL     string // the release's page
}

// latest is one read of the releases: the newest one that is not a draft, and
// not a pre-release unless they are asked for. A tag that is not the app's, or
// a number that is not one, is not a release of the app. found is false when
// the repository has none yet.
func (s updateSource) latest(withPre bool) (releaseInfo, bool, error) {
	if s.client == nil || s.base == "" {
		return releaseInfo{}, false, fmt.Errorf("there is no address of releases")
	}
	req, err := http.NewRequest(http.MethodGet, strings.TrimSuffix(s.base, "/")+"/repos/"+releasesRepo+"/releases?per_page=30", nil)
	if err != nil {
		return releaseInfo{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", appUserAgent())
	resp, err := s.client.Do(req)
	if err != nil {
		return releaseInfo{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, false, fmt.Errorf("%s", resp.Status)
	}
	var list []struct {
		TagName    string `json:"tag_name"`
		Prerelease bool   `json:"prerelease"`
		Draft      bool   `json:"draft"`
		HTMLURL    string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&list); err != nil {
		return releaseInfo{}, false, fmt.Errorf("the answer was not a list of releases")
	}
	var best releaseInfo
	found := false
	for _, r := range list {
		if r.Draft || (r.Prerelease && !withPre) {
			continue
		}
		v, ok := strings.CutPrefix(r.TagName, desktopTag)
		if !ok {
			continue
		}
		if _, ok := versionParts(v); !ok {
			continue
		}
		if !found {
			best, found = releaseInfo{Version: v, URL: r.HTMLURL}, true
			continue
		}
		if cmp, ok := compareVersions(v, best.Version); ok && cmp > 0 {
			best = releaseInfo{Version: v, URL: r.HTMLURL}
		}
	}
	return best, found, nil
}

// updateState is what the last check found.
type updateState struct {
	// CheckedAt is when; zero is never checked.
	CheckedAt time.Time `json:"checkedAt"`
	// Latest is the newest version found then, empty when there is none.
	Latest string `json:"latest,omitempty"`
	// URL is that release's page.
	URL string `json:"url,omitempty"`
	// Announced is the version already said to the person: a notification is
	// shown once for a version, not on every check.
	Announced string `json:"announced,omitempty"`
}

// loadUpdateState reads it; a missing or broken file is never checked.
func loadUpdateState(dir string) updateState {
	var st updateState
	data, err := os.ReadFile(filepath.Join(dir, updateFile))
	if err != nil {
		return updateState{}
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return updateState{}
	}
	return st
}

// saveUpdateState writes it whole, replaced atomically.
func saveUpdateState(dir string, st updateState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, updateFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// updateChecker makes one check and remembers it.
type updateChecker struct {
	dir     string
	source  updateSource
	version string           // the app's own number
	now     func() time.Time // nil is time.Now
}

func (c updateChecker) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// check reads the releases once — pre-releases as the settings say — and
// remembers what it found. A check that did not answer changes nothing: the
// state stays what the last good check left, and the error is the caller's to
// show.
func (c updateChecker) check() (updateState, error) {
	st := loadUpdateState(c.dir)
	rel, found, err := c.source.latest(loadSettings(c.dir).IncludePrereleases)
	if err != nil {
		return st, err
	}
	st.CheckedAt = c.clock()
	st.Latest, st.URL = "", ""
	if found {
		st.Latest, st.URL = rel.Version, rel.URL
	}
	if err := saveUpdateState(c.dir, st); err != nil {
		// The answer is still the answer; that it was not kept is in the log.
		slog.Warn("carrel-desktop: the check was not saved: " + err.Error())
	}
	return st, nil
}

// newer tells whether what was found is newer than the app itself. An app
// without a number («dev») is never told it is behind.
func (c updateChecker) newer(st updateState) bool {
	cmp, ok := compareVersions(st.Latest, c.version)
	return ok && cmp > 0
}

// said marks the version found as announced: the page showed it, or the
// notification did.
func (c updateChecker) said(st updateState) {
	if st.Announced == st.Latest {
		return
	}
	st.Announced = st.Latest
	if err := saveUpdateState(c.dir, st); err != nil {
		slog.Warn("carrel-desktop: the check was not saved: " + err.Error())
	}
}

// updateWatcher is the background check (D-8: «проверяет в фоне и говорит, что
// вышло новое»).
type updateWatcher struct {
	checker updateChecker
	out     notifier
}

// once is one turn: with «Check for updates automatically» off nothing is
// asked at all; with it on, the releases are read when the last check is older
// than recheckAfter, and a version newer than the app's is said once, by a
// system notification.
func (w updateWatcher) once() {
	if !loadSettings(w.checker.dir).CheckUpdates {
		return
	}
	if st := loadUpdateState(w.checker.dir); !st.CheckedAt.IsZero() &&
		w.checker.clock().Sub(st.CheckedAt) < recheckAfter {
		return
	}
	st, err := w.checker.check()
	if err != nil {
		slog.Debug("carrel-desktop: releases not read: " + err.Error())
		return
	}
	if !w.checker.newer(st) || st.Announced == st.Latest {
		return
	}
	if w.out != nil {
		_ = w.out.Send("Carrel", "Carrel "+st.Latest+" is available. Open Application settings to see it.")
	}
	w.checker.said(st)
}

// The faces of the check's result in the app's own page (frames desktop-23…-26):
// dim words, the accent for a newer release, the alert's tone for a check that
// did not answer. The colours are the mockup's.
const (
	updateDimStyle     = `color:#56503F;`
	updateAccentStyle  = `color:#4A6B52;`
	updateAlertStyle   = `color:#A84232;`
	updateButtonStyle  = `display:inline-block;padding:2px 8px;border:.5px solid #8a8474;background:#efece4;color:#17211C;text-decoration:none;border-radius:3px;`
	updatePrimaryStyle = `display:inline-block;padding:2px 8px;border:.5px solid #4A6B52;background:#4A6B52;color:#FFFDF7;text-decoration:none;border-radius:3px;`
)

// updateHintHTML is what stands beside «Check now» (frames desktop-13, -23…-25):
// when the last check was and what it found. A version newer than the app's is
// the one state that stands out — accent words and the button to the release's
// page; the app does not install it (D-8: the first release is updated by its
// installer).
func updateHintHTML(st updateState, appVersion string, now time.Time) string {
	if st.CheckedAt.IsZero() {
		return `<span style="` + updateDimStyle + `">Not checked yet.</span>`
	}
	head := "Last checked " + agoText(now.Sub(st.CheckedAt)) + ": "
	if st.Latest == "" {
		return `<span style="` + updateDimStyle + `">` + head + "no release of the app was found.</span>"
	}
	ver := `<span style="font-family:monospace;">` + html.EscapeString(st.Latest) + `</span>`
	if cmp, ok := compareVersions(st.Latest, appVersion); ok && cmp > 0 {
		hint := `<span style="` + updateAccentStyle + `">` + head + ver + " is available.</span>"
		if releasePage(st.URL) {
			hint += ` <a href="` + appSettingsPath + `/updates/open" style="` + updatePrimaryStyle + `">Open the release</a>`
		}
		return hint
	}
	return `<span style="` + updateDimStyle + `">` + head + ver + " was the latest.</span>"
}

// updateFailureHTML is the check that did not answer (frame desktop-26): the
// reason as it came, in the alert's tone, beside the button that repeats it.
func updateFailureHTML(err error) string {
	return `<span style="` + updateAlertStyle + `">The check did not answer: ` + html.EscapeString(err.Error()) + `.</span>`
}

// releasePage tells whether a URL is a page of this repository's releases:
// only such a one is ever opened, whatever the file holds.
func releasePage(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil &&
		strings.HasPrefix(u.Path, "/"+releasesRepo+"/releases/")
}

// agoText is how long ago a check was, in the words of the frame («2 hours
// ago»). A time in the future (the clock moved) is «just now».
func agoText(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	default:
		days := int(d.Hours() / 24)
		if days == 1 {
			return "yesterday"
		}
		return fmt.Sprintf("%d days ago", days)
	}
}
