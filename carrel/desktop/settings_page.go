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
	"strings"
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
		// «Start at sign-in» is the system's registration, not desktop.json:
		// changed only when the tick differs from what the system says.
		if a := s.autostart; a != nil && autostartOn(a) != (form.Get("startAtSignIn") != "") {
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
	_, _ = w.Write([]byte(settingsPageHTML(loadSettings(dir), s.autostart)))
	return true
}

// sameOrigin tells whether a POST's Origin is this proxy's own.
func sameOrigin(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

// settingsPageHTML is the page: the frame's groups that are the app's, each
// as a labelled field, and one Save. What is not here (updates) is not the
// app's to set yet. a is the system's autostart registration for «Start at
// sign-in», or nil where the page does not offer it.
func settingsPageHTML(s appSettings, a autostart) string {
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
		`<div style="margin:28px 0 0;"><button type="submit" style="font:14px system-ui,sans-serif;padding:6px 14px;border:.5px solid #8a8474;background:#efece4;">Save</button></div>` +
		`</form></main></body></html>`
}
