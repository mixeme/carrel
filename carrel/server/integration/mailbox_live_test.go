//go:build integration

package integration

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/view"
)

// M-3 live (the owner, 01.12.2026: «Да, добавь»): the test mailbox of the
// SoGo account — the one S-26's letters are delivered to — is connected
// through the dialog a person uses: the address typed and its servers
// looked for, Connect, the mailbox kept with reading and sending checked,
// the roles of its folders, then Disconnect by its sheet. Nothing is
// written on the mail server; what Carrel keeps goes with Disconnect, and
// with the test's end whatever happened.
func TestOwnMailboxConnectsLive(t *testing.T) {
	liveCredEnv()
	host, box, pass := os.Getenv("CARREL_IMAP_HOST"), os.Getenv("CARREL_IMAP_USER"), os.Getenv("CARREL_IMAP_PASS")
	if host == "" || box == "" || pass == "" {
		t.Skip("CARREL_IMAP_* required")
	}
	host, _, _ = strings.Cut(host, ":")
	t.Setenv("CARREL_MAILBOX_ENABLED", "true")
	app := newLiveApp(t)
	on := true
	if err := app.st.Mutate(func(st *store.State) ([]store.AuditEntry, error) {
		st.Settings.Mailboxes = &on
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	mailboxes := func() []sealed.Mailbox {
		key, _ := app.sess.DataKey()
		blob, _ := app.users.Catalog(app.sess.AccountID(), key)
		return blob.Mailboxes
	}
	t.Cleanup(func() {
		for _, m := range mailboxes() {
			app.post("/app/settings/mailboxes/"+url.PathEscape(m.ID)+"/disconnect", url.Values{})
		}
	})

	// The address typed: what discovery finds — SRV, autoconfig, or the
	// guesses of the domain — is said, whatever it is.
	dialog := liveDecode[view.MailboxPage](t, "the dialog", app.get("/app/settings/mailboxes/new?"+url.Values{"address": {box}}.Encode()))
	form := url.Values{"address": {box}, "label": {"live"}, "colour": {"#3f6e8c"}, "password": {pass}}
	found := false
	if dialog.Servers != nil {
		var lines []string
		for _, l := range dialog.Servers.Lines {
			lines = append(lines, string(l.Role)+" "+string(l.Address)+" "+string(l.Security))
			found = found || strings.HasPrefix(string(l.Address), host+":")
		}
		t.Logf("servers %s: %s", dialog.Servers.From, strings.Join(lines, "; "))
	}
	if !found {
		// What discovery offers is not the account's server: the servers
		// by hand, as a person would type them (s-mailbox-34).
		t.Logf("discovery did not name %s: the servers by hand", host)
		form.Set("servers", "manual")
		form.Set("imap.host", host)
		form.Set("imap.port", "993")
		form.Set("smtp.host", host)
		form.Set("smtp.port", "465")
	}

	// Connect: kept — a redirect to the question of folder roles or to
	// Connections, or the page that says sending does not work.
	rec := app.post("/app/settings/mailboxes/new", form)
	kept := mailboxes()
	if len(kept) != 1 {
		t.Fatalf("connect: %d, %d mailboxes kept:\n%s", rec.Code, len(kept), rec.Body.String())
	}
	m := kept[0]
	if m.IMAP.Host == "" || m.IMAP.Port != 993 && m.IMAP.Port != 143 {
		t.Errorf("IMAP kept = %+v", m.IMAP)
	}
	if m.SendRefused != "" || m.SMTP.Host == "" {
		t.Errorf("sending: server %+v, refused %q", m.SMTP, m.SendRefused)
	}
	t.Logf("kept: IMAP %s:%d, SMTP %s:%d, folders %+v", m.IMAP.Host, m.IMAP.Port, m.SMTP.Host, m.SMTP.Port, m.Folders)

	// The roles the server announced or the question of the rest.
	if loc := rec.Header().Get("Location"); strings.HasSuffix(loc, "/folders") {
		q := liveDecode[view.MailboxFoldersPage](t, "the question of roles", app.get(loc))
		t.Logf("asked: %s", q.Subtitle)
	}
	conns := liveDecode[view.ConnectionsPage](t, "connections", app.get("/app/settings/connections"))
	if len(conns.Mailboxes) != 1 || conns.Mailboxes[0].SendRefused {
		t.Fatalf("card = %+v", conns.Mailboxes)
	}
	for _, f := range conns.Mailboxes[0].Folders {
		t.Logf("role %s: %s (%s)", f.Role, f.Folder, f.How)
	}

	// Disconnect by its sheet (s-mailbox-38): the letters stay on the
	// server, the mailbox leaves Carrel.
	var disconnect *view.Action
	for i, a := range conns.Mailboxes[0].Actions {
		if a.ID == "mailbox.remove" {
			disconnect = &conns.Mailboxes[0].Actions[i]
		}
	}
	if disconnect == nil {
		t.Fatalf("no Disconnect: %+v", conns.Mailboxes[0].Actions)
	}
	sheet := liveDecode[view.ConnectionRemoveSheet](t, "the sheet", app.get(disconnect.Href))
	if !strings.HasPrefix(string(sheet.Warning), "Letters stay on ") {
		t.Errorf("sheet = %+v", sheet)
	}
	redirected(t, "disconnect", app.post(sheet.Actions[0].Href, url.Values{}))
	if left := mailboxes(); len(left) != 0 {
		t.Errorf("kept after Disconnect: %+v", left)
	}
}
