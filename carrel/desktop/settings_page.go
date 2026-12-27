// The app's settings page (frame desktop-13): what the web version does not
// have. Wails draws no text field, so the app serves a small HTML form from
// its own proxy at /app-settings: GET shows what desktop.json holds, POST
// saves it. This file is the page and its form; where the settings live is
// settings.go.
package main

import (
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// appSettingsPath is the page's address on the proxy.
const appSettingsPath = "/app-settings"

// serveAppSettings answers the settings page: GET the form, POST the saved
// form back to the page the person came from, and GET .../check the check of
// an instance's address (D-2).
func (s *appProxy) serveAppSettings(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == appSettingsPath+"/check" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		addr := strings.TrimSpace(r.URL.Query().Get("addr"))
		if addr == "" {
			_, _ = w.Write([]byte("no address to check.\n"))
			return true
		}
		got, err := checkInstance(addr)
		if err != nil {
			_, _ = w.Write([]byte(err.Error() + "\n"))
			return true
		}
		_, _ = w.Write([]byte(checkSentence(addr, got) + "\n"))
		return true
	}
	if r.URL.Path == appSettingsPath+"/updates/check" {
		s.serveUpdateCheck(w, r)
		return true
	}
	if r.URL.Path == appSettingsPath+"/updates/open" {
		s.serveUpdateOpen(w, r)
		return true
	}
	if r.URL.Path != appSettingsPath {
		return false
	}
	dir := s.dataDir
	if r.Method == http.MethodPost {
		// A page of the loopback is reachable from any page a browser has
		// open: a POST from another site is refused, not saved.
		if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return true
		}
		_ = r.ParseForm()
		form := r.PostForm
		set := loadSettings(dir)
		set.Server = strings.TrimSpace(form.Get("server"))
		set.UseSaved = form.Get("useSaved") != ""
		set.CloseToTray = form.Get("closeToTray") != ""
		set.QuietFrom = strings.TrimSpace(form.Get("quietFrom"))
		set.QuietTo = strings.TrimSpace(form.Get("quietTo"))
		set.ShowReminderTitle = form.Get("showReminderTitle") != ""
		set.CheckUpdates = form.Get("checkUpdates") != ""
		set.InstallOnClose = form.Get("installOnClose") != ""
		set.IncludePrereleases = form.Get("includePrereleases") != ""
		// The confirmed fingerprint, as typed or copied from the check: the
		// pin keeps it without colons (pinned_tls.go). Empty clears it.
		set.CertPin = normalisePin(form.Get("certPin"))
		// The global key, as Wails names accelerators. An empty field keeps
		// the default; a key the system refuses is said by the callback, and
		// the saved line is what was typed.
		oldKey := set.globalKey()
		set.GlobalKey = strings.TrimSpace(form.Get("globalKey"))
		if err := saveSettings(dir, set); err != nil {
			http.Error(w, "could not save the settings", http.StatusInternalServerError)
			return true
		}
		// The registration moves only when the key differs: the page may have
		// saved another field.
		if key := set.globalKey(); key != oldKey && s.onGlobalKeyChanged != nil {
			s.onGlobalKeyChanged(key)
		}
		// A tick of the updates turned on is a reason to look at the releases
		// now; the watcher itself decides whether it is time (D-8).
		if set.CheckUpdates && s.onUpdateSettingsChanged != nil {
			s.onUpdateSettingsChanged()
		}
		// «Start at sign-in» is the system's registration, not desktop.json:
		// changed only when the tick differs from what the system says.
		if a := s.autostart; a != nil && !s.portable && autostartOn(a) != (form.Get("startAtSignIn") != "") {
			if err := setAutostart(a, form.Get("startAtSignIn") != ""); err != nil {
				slog.Warn("carrel-desktop: start at sign-in was not changed: " + err.Error())
			} else if s.onAutostartChanged != nil {
				s.onAutostartChanged(autostartOn(a))
			}
		}
		http.Redirect(w, r, appSettingsPath, http.StatusSeeOther)
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(settingsPageHTML(loadSettings(dir), s.autostart, settingsPageInfo{
		installed:  installedPair(s.status),
		updateHint: updateHintHTML(loadUpdateState(dir), s.appVersion, time.Now()),
		portable:   s.portable,
		appDir:     s.appDir,
		exeName:    s.exeName,
	})))
	return true
}

// sameOrigin tells whether a POST's Origin is this proxy's own.
func sameOrigin(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

// sameSite tells whether a request comes from the app's own page. A page of
// another site must not make the app go online (D-8: with the ticks clear it
// does not) and must not open a browser window: these are GETs, which any
// page may cause, so the browser's own word about where the request came from
// is what is asked.
func sameSite(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none", "":
	default:
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r) {
		return false
	}
	return true
}

// serveUpdateCheck is the page's «Check now» (D-8): it works whatever the
// ticks say. It reads the releases, keeps what it found and answers the hint
// line; asked with «back» it returns to the page, which then shows it.
func (s *appProxy) serveUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !sameSite(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	checker := updateChecker{dir: s.dataDir, source: s.updates, version: s.appVersion}
	st, err := checker.check()
	if err == nil && checker.newer(st) {
		// The page is about to show it: no notification for it later.
		checker.said(st)
	}
	if r.URL.Query().Has("back") {
		http.Redirect(w, r, appSettingsPath, http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		_, _ = w.Write([]byte("The check did not answer: " + html.EscapeString(err.Error()) + "."))
		return
	}
	_, _ = w.Write([]byte(updateHintHTML(st, s.appVersion, time.Now())))
}

// serveUpdateOpen opens the page of the release the last check found, in the
// system's browser: the app's window is not a browser, and a link followed
// inside it would leave the app for a site that knows nothing of it.
func (s *appProxy) serveUpdateOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !sameSite(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	at := loadUpdateState(s.dataDir).URL
	if s.onOpenExternal == nil || !releasePage(at) {
		http.Error(w, "there is no release to open", http.StatusNotFound)
		return
	}
	s.onOpenExternal(at)
	http.Redirect(w, r, appSettingsPath, http.StatusSeeOther)
}

// installedPair is the frame's «Installed»: both versions, as the status line
// has them. A proxy without a line (a test's) names the app's number with an
// unknown server.
func installedPair(status string) string {
	if parts := strings.Split(status, " · "); len(parts) >= 2 {
		return parts[0] + " · " + parts[1]
	}
	return "app " + version + " · server unknown"
}

// settingsPageInfo is what the page says beyond the settings themselves.
type settingsPageInfo struct {
	installed  string // the pair of versions, «Installed»
	updateHint string // the line under it: what the last check found
	portable   bool   // a copy that keeps everything beside itself (D-7)
	appDir     string // its folder
	exeName    string // the app's file in it
}

// settingsPageHTML is the page: the frame's groups that are the app's, each
// as a labelled field, and one Save. a is the system's autostart registration
// for «Start at sign-in», or nil where the page does not offer it.
func settingsPageHTML(s appSettings, a autostart, info settingsPageInfo) string {
	esc := html.EscapeString
	tick := func(name, label string, on bool) string {
		checked := ""
		if on {
			checked = " checked"
		}
		return `<label style="display:block;margin:0 0 6px;"><input type="checkbox" name="` + name + `"` + checked + `> ` + esc(label) + `</label>`
	}
	field := func(name, label, value, placeholder string) string {
		return `<label style="display:block;margin:12px 0 4px;">` + esc(label) + `</label>` +
			`<input type="text" name="` + name + `" value="` + esc(value) + `" placeholder="` + esc(placeholder) + `" style="width:100%;max-width:460px;font:14px/1.4 monospace;padding:4px 6px;border:.5px solid #c9c4b4;background:#fff;">`
	}
	h := func(title string) string {
		return `<h2 style="font-size:15px;margin:28px 0 8px;">` + esc(title) + `</h2>`
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Application settings</title></head>` +
		`<body style="margin:0;font:14px/1.5 system-ui,sans-serif;color:#2f2b22;background:#f6f4ee;">` +
		`<main style="max-width:640px;margin:8vh auto;padding:0 24px;">` +
		`<h1 style="font-size:20px;margin:0 0 4px;">Application settings</h1>` +
		// The window has no navigation of its own: the way back is a link.
		`<p style="margin:0 0 4px;"><a href="/" style="color:#2f2b22;">Back to Carrel</a></p>` +
		`<p style="margin:0;color:#5a5648;">What the web version does not have. Account and collection settings are inside, in Settings.</p>` +
		`<form method="post" action="` + appSettingsPath + `">` +
		// A portable copy says first where everything is (frame desktop-4).
		portableBlock(info) +
		h("Connection") +
		field("server", "Instance address", s.Server, "http://host:8090/") +
		// The check of that address (D-2): the answer is what answered, not
		// «could not connect». A GET of its own, outside the form's Save.
		`<p style="margin:6px 0 6px;"><a href="#" onclick="checkInstance(); return false;" style="color:#2f2b22;">Check</a> ` +
		`<span id="check-answer" style="color:#5a5648;"></span></p>` +
		`<script>function checkInstance(){` +
		`var a=document.querySelector('input[name=server]').value;` +
		`var o=document.getElementById('check-answer');o.textContent='checking…';` +
		`fetch('` + appSettingsPath + `/check?addr='+encodeURIComponent(a)).then(function(r){return r.text()})` +
		`.then(function(t){o.textContent=t.trim()}).catch(function(e){o.textContent='the check did not run: '+e});}` +
		`</script>` +
		tick("useSaved", "Use the saved instance instead of the local server (at the next start)", s.UseSaved) +
		// The one certificate a self-signed instance is trusted by (the frame's
		// line): typed or pasted from the Check above, saved without colons.
		field("certPin", "Confirmed certificate fingerprint (SHA-256)", s.CertPin, "the check above shows it") +
		// The sign-out is the product's own (its POST carries the session's
		// CSRF token, which the app's proxy does not have): the page leads to
		// it where it lives, as the frame draws the group.
		`<p style="margin:8px 0 6px;">Signed in as this window's session. ` +
		`<a href="/app/settings/account" style="color:#2f2b22;">Sign out…</a></p>` +
		`<p style="margin:0;color:#5a5648;">Nothing is deleted: the app returns to the first screen.</p>` +
		h("Behaviour") +
		// «Start at sign-in» is the system's registration, so the page reads
		// and sets it directly; it is not in desktop.json.
		func() string {
			if info.portable {
				// There is nowhere to register it without leaving a trace
				// outside the folder (D-7).
				return `<label style="display:block;margin:0 0 6px;"><input type="checkbox" disabled> <span style="color:#8a8474;">Start at sign-in — not available in a portable copy</span></label>`
			}
			if a == nil {
				return ""
			}
			return tick("startAtSignIn", "Start at sign-in", autostartOn(a))
		}() +
		tick("closeToTray", "Closing the window hides to the tray", s.CloseToTray) +
		field("globalKey", "Global note shortcut", s.globalKey(), defaultGlobalKey) +
		`<p style="margin:0 0 6px;color:#5a5648;">The note opens on the screen the pointer is on; the main window comes back where it was left.</p>` +
		h("Reminders") +
		field("quietFrom", "Quiet hours, from", s.QuietFrom, "22:00") +
		field("quietTo", "Quiet hours, to", s.QuietTo, "08:00") +
		tick("showReminderTitle", "Show the record's title in a notification (on a locked screen others read it)", s.ShowReminderTitle) +
		// Updates (D-8): what is installed, the check that works whatever the
		// ticks say, and the three ticks of the frame. The frame's hint about
		// the signature is not shown: nothing is downloaded in the first
		// release, and the hint would promise a check that is not made
		// (owner's decision of 27.12.2026).
		h("Updates") +
		`<label style="display:block;margin:12px 0 4px;">Installed</label>` +
		`<span style="display:flex;gap:8px;align-items:center;">` +
		`<input type="text" readonly value="` + esc(info.installed) + `" style="font:14px/1.4 monospace;padding:4px 6px;border:.5px solid #c9c4b4;background:#fff;">` +
		`<a href="` + appSettingsPath + `/updates/check?back=1" onclick="checkUpdates(); return false;" style="color:#2f2b22;">Check now</a></span>` +
		`<p id="update-answer" style="margin:6px 0 6px;color:#5a5648;">` + info.updateHint + `</p>` +
		`<script>function checkUpdates(){` +
		`var o=document.getElementById('update-answer');o.textContent='checking…';` +
		`fetch('` + appSettingsPath + `/updates/check').then(function(r){return r.text()})` +
		`.then(function(t){o.innerHTML=t}).catch(function(e){o.textContent='the check did not run: '+e});}` +
		`</script>` +
		tick("checkUpdates", "Check for updates automatically", s.CheckUpdates) +
		tick("installOnClose", "Install when I close the app", s.InstallOnClose) +
		tick("includePrereleases", "Include pre-releases", s.IncludePrereleases) +
		`<p style="margin:6px 0;color:#5a5648;">With these clear, the app does not go online.</p>` +
		`<p style="margin:0 0 6px;color:#5a5648;">In local mode this updates the server too; with your own server, the app only.</p>` +
		portableUpdateLine(info) +
		portableMessage(info) +
		`<div style="margin:28px 0 0;"><button type="submit" style="font:14px system-ui,sans-serif;padding:6px 14px;border:.5px solid #8a8474;background:#efece4;">Save</button></div>` +
		`</form></main></body></html>`
}

// portableBlock is what a portable copy says of itself first (frame
// desktop-4): where everything is. An installed copy says nothing.
func portableBlock(info settingsPageInfo) string {
	if !info.portable {
		return ""
	}
	return `<label style="display:block;margin:12px 0 4px;">Everything lives here</label>` +
		`<input type="text" readonly value="` + html.EscapeString(info.appDir+" — app, "+info.exeName+", "+filepath.Join("data", "state.enc")) + `" style="width:100%;max-width:460px;font:14px/1.4 monospace;padding:4px 6px;border:.5px solid #c9c4b4;background:#fff;">` +
		`<p style="margin:6px 0;color:#5a5648;">The same folder on any computer: plug the stick in, run, sign in. In this mode the data folder always sits next to the app.</p>`
}

// portableUpdateLine says how a portable copy is updated (frame desktop-4):
// the files in its folder are replaced, so the folder has to be writable. The
// frame's next sentence — a read-only medium offers the download instead —
// belongs to the release that downloads; there is nothing to download yet.
func portableUpdateLine(info settingsPageInfo) string {
	if !info.portable {
		return ""
	}
	return `<p style="margin:0 0 6px;color:#5a5648;">In a portable copy an update replaces the files in this folder; the folder has to be writable.</p>`
}

// portableMessage is the frame's last word: what a portable copy is.
func portableMessage(info settingsPageInfo) string {
	if !info.portable {
		return ""
	}
	return `<p style="margin:20px 0 0;padding:8px 10px;background:#efece4;border:.5px solid #c9c4b4;">A portable copy is a full Carrel, local or remote as usual.</p>`
}
