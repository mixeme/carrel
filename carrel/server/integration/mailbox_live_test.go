//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	cmail "carrel.dev/carrel/server/internal/mail"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/view"
)

// liveMailbox is one real mailbox the live set connects through the dialog
// a person uses: the test box of the SoGo account (M-3 live, the owner
// 01.12.2026: «Да, добавь») and the owner's own mailboxes (25.12.2026:
// «личные почтовые ящики тоже в тесты включай»). Nothing is written on the
// mail server; what Carrel keeps goes with Disconnect, and with the test's
// end whatever happened.
type liveMailbox struct {
	name string
	// address and password are the variables live_creds.go fills from
	// credentials.txt.
	address, password string
	// imap and smtp are the hosts the mailbox is known by: discovery is asked
	// for them, and they are typed by hand when it does not name them.
	imap, smtp string
	// own says the mailbox is the owner's own, not the test box: it sends
	// letters in TestOwnMailboxSendsLive.
	own bool
}

// liveMailboxes are the mailboxes of the live set, read after liveCredEnv.
func liveMailboxes() []liveMailbox {
	host := os.Getenv("CARREL_IMAP_HOST")
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return []liveMailbox{
		{name: "SoGo", address: "CARREL_IMAP_USER", password: "CARREL_IMAP_PASS", imap: host, smtp: host},
		{name: "Yandex", address: "CARREL_YANDEX_MAIL_USER", password: "CARREL_YANDEX_MAIL_PASS", imap: "imap.yandex.ru", smtp: "smtp.yandex.ru", own: true},
		{name: "Mail.ru", address: "CARREL_MAILRU_MAIL_USER", password: "CARREL_MAILRU_MAIL_PASS", imap: "imap.mail.ru", smtp: "smtp.mail.ru", own: true},
		{name: "Google", address: "CARREL_GOOGLE_MAIL_USER", password: "CARREL_GOOGLE_MAIL_PASS", imap: "imap.gmail.com", smtp: "smtp.gmail.com", own: true},
		{name: "iCloud", address: "CARREL_ICLOUD_MAIL_USER", password: "CARREL_ICLOUD_MAIL_PASS", imap: "imap.mail.me.com", smtp: "smtp.mail.me.com", own: true},
	}
}

// Every mailbox is connected the way a person connects it: the address typed
// and its servers looked for, Connect, the mailbox kept with reading and
// sending checked, the roles of its folders, then Disconnect by its sheet.
func TestOwnMailboxConnectsLive(t *testing.T) {
	liveCredEnv()
	any := false
	for _, m := range liveMailboxes() {
		address, pass := os.Getenv(m.address), os.Getenv(m.password)
		if address == "" || pass == "" {
			t.Logf("%s: %s and %s are required", m.name, m.address, m.password)
			continue
		}
		any = true
		t.Run(m.name, func(t *testing.T) {
			app, _ := connectLiveMailbox(t, m, address, pass)
			disconnectLiveMailbox(t, app)
		})
	}
	if !any {
		t.Skip("no mailbox of the live set has credentials")
	}
}

func connectLiveMailbox(t *testing.T, m liveMailbox, address, pass string) (*liveApp, sealed.Mailbox) {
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
		for _, box := range mailboxes() {
			app.post("/app/settings/mailboxes/"+url.PathEscape(box.ID)+"/disconnect", url.Values{})
		}
	})

	// The address typed: what discovery finds — SRV, autoconfig, or the
	// guesses of the domain — is said, whatever it is.
	dialog := liveDecode[view.MailboxPage](t, "the dialog", app.get("/app/settings/mailboxes/new?"+url.Values{"address": {address}}.Encode()))
	form := url.Values{"address": {address}, "label": {"live"}, "colour": {"#3f6e8c"}, "password": {pass}}
	found := false
	if dialog.Servers != nil {
		var lines []string
		for _, l := range dialog.Servers.Lines {
			lines = append(lines, string(l.Role)+" "+string(l.Address)+" "+string(l.Security))
			found = found || strings.HasPrefix(string(l.Address), m.imap+":")
		}
		t.Logf("servers %s: %s", dialog.Servers.From, strings.Join(lines, "; "))
	}
	if !found {
		// What discovery offers is not the account's server: the servers
		// by hand, as a person would type them (s-mailbox-34).
		t.Logf("discovery did not name %s: the servers by hand", m.imap)
		form.Set("servers", "manual")
		form.Set("imap.host", m.imap)
		form.Set("imap.port", "993")
		form.Set("smtp.host", m.smtp)
		form.Set("smtp.port", "465")
	}

	// Connect: kept — a redirect to the question of folder roles or to
	// Connections, or the page that says sending does not work.
	rec := app.post("/app/settings/mailboxes/new", form)
	kept := mailboxes()
	if len(kept) != 1 {
		t.Fatalf("connect: %d, %d mailboxes kept: %s", rec.Code, len(kept), refusal(rec.Body.Bytes()))
	}
	box := kept[0]
	if box.IMAP.Host == "" || box.IMAP.Port != 993 && box.IMAP.Port != 143 {
		t.Errorf("IMAP kept = %+v", box.IMAP)
	}
	if box.SendRefused != "" || box.SMTP.Host == "" {
		t.Errorf("sending: server %+v, refused %q, trace %q", box.SMTP, box.SendRefused, box.SendTrace)
	}
	t.Logf("kept: IMAP %s:%d, SMTP %s:%d, folders %+v", box.IMAP.Host, box.IMAP.Port, box.SMTP.Host, box.SMTP.Port, box.Folders)

	// The roles the server announced or the question of the rest: answered
	// as a person answers it — Save with what the question offers — so the
	// card then says who named each folder. Nothing of it reaches the mail
	// server: the roles live in Carrel's own record of the mailbox.
	if loc := rec.Header().Get("Location"); strings.HasSuffix(loc, "/folders") {
		q := liveDecode[view.MailboxFoldersPage](t, "the question of roles", app.get(loc))
		t.Logf("asked: %s", q.Subtitle)
		answer := url.Values{}
		var offered []string
		for _, set := range q.Form.Sets {
			for _, row := range set.Rows {
				if row.Kind != view.InputSelect {
					continue
				}
				answer.Set(row.Name, string(row.Value))
				offered = append(offered, string(row.Label)+"="+string(row.Value)+" ("+string(row.Hint)+")")
			}
		}
		t.Logf("offered: %s", strings.Join(offered, "; "))
		redirected(t, "the answer of roles", app.post(q.Form.Action, answer))
	}
	conns := liveDecode[view.ConnectionsPage](t, "connections", app.get("/app/settings/connections"))
	if len(conns.Mailboxes) != 1 || conns.Mailboxes[0].SendRefused {
		t.Fatalf("card = %+v", conns.Mailboxes)
	}
	for _, f := range conns.Mailboxes[0].Folders {
		t.Logf("role %s: %s (%s)", f.Role, f.Folder, f.How)
	}
	return app, box
}

// disconnectLiveMailbox takes the mailbox off by its sheet (s-mailbox-38):
// the letters stay on the server, the mailbox leaves Carrel.
func disconnectLiveMailbox(t *testing.T, app *liveApp) {
	t.Helper()
	conns := liveDecode[view.ConnectionsPage](t, "connections", app.get("/app/settings/connections"))
	if len(conns.Mailboxes) != 1 {
		t.Fatalf("card = %+v", conns.Mailboxes)
	}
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
	key, _ := app.sess.DataKey()
	blob, _ := app.users.Catalog(app.sess.AccountID(), key)
	if len(blob.Mailboxes) != 0 {
		t.Errorf("kept after Disconnect: %+v", blob.Mailboxes)
	}
}

// The folders of a mailbox (s-mailbox-40…-45) on the test box: New folder
// makes one, the sheet of the rename renames it, the sheets of the move and
// of the copy carry it with the folder inside it, the sheet of the deletion
// takes a copy away — as a person does it, through the sheets. Whatever
// happens, the folders this test made are taken off the server at its end.
func TestOwnMailboxFoldersLive(t *testing.T) {
	liveCredEnv()
	host, box, boxPass := os.Getenv("CARREL_IMAP_HOST"), os.Getenv("CARREL_IMAP_USER"), os.Getenv("CARREL_IMAP_PASS")
	if host == "" || box == "" || boxPass == "" {
		t.Skip("CARREL_IMAP_* required: the test box")
	}
	host, _, _ = strings.Cut(host, ":")
	app, _ := connectLiveMailbox(t, liveMailbox{name: "SoGo", imap: host, smtp: host}, box, boxPass)
	if im, err := dialIMAP(host, box, boxPass); err == nil {
		sweepLiveFolders(t, im)
		im.close()
	}

	tag := make([]byte, 6)
	_, _ = rand.Read(tag)
	name := "carrel-live-" + hex.EncodeToString(tag)
	renamed := name + "-renamed"
	inner := name + "-inner"
	into := name + "-into"
	defer func() {
		im, err := dialIMAP(host, box, boxPass)
		if err != nil {
			t.Logf("cleanup: %v", err)
			return
		}
		defer im.close()
		// The folders inside go first: a server may refuse to delete a
		// folder that holds them.
		for _, n := range []string{into + "/" + renamed + "/" + inner, into + "/" + renamed, renamed + "/" + inner, renamed, into, name} {
			if _, err := im.cmd(`DELETE "` + n + `"`); err != nil {
				t.Logf("cleanup of %s: %v", n, err)
			}
		}
	}()

	// New folder: the form of the sheet makes it, the folder's page stands.
	redirected(t, "new folder", app.post("/app/mail/newfolder?mailbox=live&back=%2Fapp%2Fmail", url.Values{"name": {name}}))
	page := liveDecode[view.MailFolderPage](t, "the folder", app.get("/app/mail/live/"+url.PathEscape(name)))
	if string(page.Title) != name {
		t.Fatalf("the folder made = %q, want %q", page.Title, name)
	}

	// The sheet of the rename: the folder is under the new name.
	sheet := liveDecode[view.FileOpSheet](t, "the rename sheet", app.get(menuHref(page.Menu, "mail.folder.rename")))
	rec := app.post(sheet.Form.Action, url.Values{"name": {renamed}})
	redirected(t, "rename", rec)
	if loc := rec.Header().Get("Location"); loc != "/app/mail/live/"+url.PathEscape(renamed) {
		t.Errorf("the rename led to %q", loc)
	}
	page = liveDecode[view.MailFolderPage](t, "the renamed folder", app.get("/app/mail/live/"+url.PathEscape(renamed)))

	// A folder inside it, and a folder to put it in (s-mailbox-40).
	redirected(t, "new folder inside", app.post("/app/mail/newfolder?mailbox=live&back=%2Fapp%2Fmail&folder="+url.QueryEscape(renamed), url.Values{"name": {inner}}))
	redirected(t, "new folder to put it in", app.post("/app/mail/newfolder?mailbox=live&back=%2Fapp%2Fmail", url.Values{"name": {into}}))

	// The sheet of the move (s-mailbox-44): the folder is inside the other
	// one, the folder it holds with it.
	move := liveDecode[view.MailFolderMoveSheet](t, "the move sheet", app.get(menuHref(page.Menu, "mail.folder.move")))
	rec = app.post(move.Form.Action, url.Values{"to": {"live/" + into}})
	redirected(t, "move", rec)
	if loc := rec.Header().Get("Location"); loc != "/app/mail/live/"+url.PathEscape(into+"/"+renamed) {
		t.Errorf("the move led to %q", loc)
	}
	moved := liveDecode[view.MailFolderPage](t, "the moved folder", app.get("/app/mail/live/"+url.PathEscape(into+"/"+renamed)))
	liveDecode[view.MailFolderPage](t, "the folder inside it", app.get("/app/mail/live/"+url.PathEscape(into+"/"+renamed+"/"+inner)))
	im, err := dialIMAP(host, box, boxPass)
	if err != nil {
		t.Fatalf("imap: %v", err)
	}
	defer im.close()
	names := listFolders(t, im)
	for _, n := range []string{into + "/" + renamed, into + "/" + renamed + "/" + inner} {
		if !slices.Contains(names, n) {
			t.Errorf("no folder %s after the move: %v", n, names)
		}
	}
	if slices.Contains(names, renamed) {
		t.Errorf("the folder is still at the top level after the move: %v", names)
	}

	// The sheet of the copy (s-mailbox-45): a copy at the top level, the
	// moved folder as it was.
	copySheet := liveDecode[view.MailFolderMoveSheet](t, "the copy sheet", app.get(menuHref(moved.Menu, "mail.folder.copy")))
	rec = app.post(copySheet.Form.Action, url.Values{"to": {"live"}})
	redirected(t, "copy", rec)
	if loc := rec.Header().Get("Location"); loc != "/app/mail/live/"+url.PathEscape(renamed) {
		t.Errorf("the copy led to %q", loc)
	}
	names = listFolders(t, im)
	for _, n := range []string{renamed, renamed + "/" + inner, into + "/" + renamed, into + "/" + renamed + "/" + inner} {
		if !slices.Contains(names, n) {
			t.Errorf("no folder %s after the copy: %v", n, names)
		}
	}

	// The copy holds a folder inside: its sheet's button does not delete it —
	// the page of the copy answers with the refusal, and both folders are on
	// the server (a folder that holds a folder is not deleted with it).
	page = liveDecode[view.MailFolderPage](t, "the copy", app.get("/app/mail/live/"+url.PathEscape(renamed)))
	del := liveFolderDeleteSheet(t, app, "the deletion sheet", page)
	rec = app.post(del.Form.Action, url.Values{})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "not deleted") {
		t.Fatalf("delete the copy with the folder inside it: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	names = listFolders(t, im)
	for _, n := range []string{renamed, renamed + "/" + inner} {
		if !slices.Contains(names, n) {
			t.Fatalf("the folder %s is gone from the server: %v", n, names)
		}
	}
	// The folder inside, open on the connection: its page, the sheet from the
	// page's menu, the button — and the copy's page answers afterwards (a
	// server may close the connection with the folder it had open).
	inside := liveDecode[view.MailFolderPage](t, "the folder inside", app.get("/app/mail/live/"+url.PathEscape(renamed+"/"+inner)))
	innerDel := liveFolderDeleteSheet(t, app, "the deletion sheet of the folder inside", inside)
	redirected(t, "delete the folder inside", app.post(innerDel.Form.Action, url.Values{}))
	page = liveDecode[view.MailFolderPage](t, "the copy", app.get("/app/mail/live/"+url.PathEscape(renamed)))
	if page.NotRead {
		t.Fatalf("the copy is not read after the folder inside it was deleted: %+v", page.Notices)
	}
	// The copy itself, open as well.
	del = liveFolderDeleteSheet(t, app, "the deletion sheet", page)
	redirected(t, "delete", app.post(del.Form.Action, url.Values{}))
	names = listFolders(t, im)
	for _, n := range []string{name, renamed, renamed + "/" + inner} {
		if slices.Contains(names, n) {
			t.Errorf("the folder %s is still on the server: %v", n, names)
		}
	}
}

// liveFolderDeleteSheet is the sheet of a folder's deletion the page's menu asks
// for.
func liveFolderDeleteSheet(t *testing.T, app *liveApp, step string, page view.MailFolderPage) view.MailDeleteSheet {
	t.Helper()
	return liveFolderDeleteSheetAt(t, app, step, menuHref(page.Menu, "mail.folder.delete"))
}

// liveFolderDeleteSheetAt is the sheet of a folder's deletion at an address,
// as a page answers it.
func liveFolderDeleteSheetAt(t *testing.T, app *liveApp, step, href string) view.MailDeleteSheet {
	t.Helper()
	body := liveSheetAnswer(t, step, app.get(href))
	var sheet view.MailDeleteSheet
	if err := json.Unmarshal(body, &sheet); err != nil || sheet.Form.Action == "" {
		t.Fatalf("%s is not a sheet:\n%s", step, liveSheetText(body))
	}
	return sheet
}

// liveFolderDeleteFragment is the sheet of a folder's deletion at an address,
// as the live layer asks for it: the fragment of the sheet's zone, without
// the page under it.
func liveFolderDeleteFragment(t *testing.T, app *liveApp, step, href string) view.MailDeleteSheet {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, href, nil)
	req.Header.Set("Carrel-View", "fragment")
	req.Header.Set("Carrel-Target", "sheet")
	req.AddCookie(&http.Cookie{Name: "carrel_sid", Value: app.sess.ID()})
	rec := httptest.NewRecorder()
	app.srv.Handler().ServeHTTP(rec, req)
	body := liveSheetAnswer(t, step, rec)
	var answer struct {
		Body view.MailDeleteSheet `json:"body"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Body.Form.Action == "" {
		t.Fatalf("%s is not a sheet:\n%s", step, liveSheetText(body))
	}
	return answer.Body
}

// liveSheetAnswer is the body of a sheet's answer: 200, or the test fails
// with what came.
func liveSheetAnswer(t *testing.T, step string, rec *httptest.ResponseRecorder) []byte {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("%s: status %d:\n%s", step, rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

// liveSheetText is the beginning of a body that is not a sheet.
func liveSheetText(body []byte) string {
	if len(body) > 3000 {
		return string(body[:3000])
	}
	return string(body)
}

// sweepLiveFolders takes off the test box the folders earlier runs of the
// folder test left: its own names, the folders inside them first.
func sweepLiveFolders(t *testing.T, im *imapConn) {
	t.Helper()
	var left []string
	for _, n := range listFolders(t, im) {
		if strings.HasPrefix(n, "carrel-live-") {
			left = append(left, n)
		}
	}
	slices.SortFunc(left, func(a, b string) int { return strings.Count(b, "/") - strings.Count(a, "/") })
	for _, n := range left {
		if _, err := im.cmd(`DELETE "` + n + `"`); err != nil {
			t.Logf("sweep of %s: %v", n, err)
			continue
		}
		t.Logf("swept %s", n)
	}
}

// listFolders are the folder names the server lists, as it writes them.
func listFolders(t *testing.T, im *imapConn) []string {
	t.Helper()
	lines, err := im.cmd(`LIST "" "*"`)
	if err != nil {
		t.Fatalf("LIST: %v", err)
	}
	var out []string
	for _, l := range lines {
		m := listLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		name := m[2]
		if strings.HasPrefix(name, `"`) && strings.HasSuffix(name, `"`) && len(name) >= 2 {
			name = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(name[1 : len(name)-1])
		}
		out = append(out, name)
	}
	return out
}

// menuHref is the address of a folder's menu item, by its id.
func menuHref(menu []view.MenuItem, id string) string {
	for _, it := range menu {
		if it.ID == id {
			return it.Href
		}
	}
	return ""
}

// refusal is what the dialog said when Connect kept nothing, in a line or
// two: the notice, the field's error and the trace of what was tried. The
// whole page is the view model of the shell — hundreds of lines of it.
func refusal(body []byte) string {
	var page view.MailboxPage
	if err := json.Unmarshal(body, &page); err != nil {
		return string(body)
	}
	var said []string
	for _, n := range page.Notices {
		said = append(said, string(n.Title)+" "+string(n.Body))
	}
	if page.Form != nil {
		for _, set := range page.Form.Sets {
			for _, row := range set.Rows {
				if row.Error != "" {
					said = append(said, string(row.Error))
				}
			}
		}
	}
	if page.Trace != nil {
		for _, st := range page.Trace.Steps {
			said = append(said, string(st.Name)+": "+string(st.Detail))
		}
	}
	if len(said) == 0 {
		return string(body)
	}
	return strings.Join(said, " — ")
}

// The refusal of a connect is a line, not the page: what the notice says,
// what the field says and what the server answered.
func TestRefusalSaysWhy(t *testing.T) {
	body := []byte(`{"notices":[{"role":"alert","title":"Could not connect.","body":"Nothing was saved."}],` +
		`"form":{"sets":[{"rows":[{"name":"password","error":"The server refused the login and password."}]}]},` +
		`"trace":{"steps":[{"name":"imap.mail.me.com:993","state":"ok","detail":"TLS · certificate matches"},` +
		`{"name":"LOGIN","state":"fail","detail":"NO Authentication Failed"}],"ok":false}}`)
	got := refusal(body)
	for _, want := range []string{"Could not connect.", "The server refused the login and password.", "NO Authentication Failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("refusal = %q, want it to say %q", got, want)
		}
	}
	if len(got) > 600 {
		t.Errorf("refusal is %d characters: the whole page again", len(got))
	}
}

// The owner's own mailboxes send letters (25.12.2026: «Отправку писем от
// личных ящиков включить»): each writes through its own SMTP, as Carrel
// keeps it, to the test box of the SoGo account. The letter is found there
// and deleted, and so is the copy the sender's server put into its Sent.
func TestOwnMailboxSendsLive(t *testing.T) {
	liveCredEnv()
	host, box, boxPass := os.Getenv("CARREL_IMAP_HOST"), os.Getenv("CARREL_IMAP_USER"), os.Getenv("CARREL_IMAP_PASS")
	if host == "" || box == "" || boxPass == "" {
		t.Skip("CARREL_IMAP_* required: the test box the letters go to")
	}
	host, _, _ = strings.Cut(host, ":")
	any := false
	for _, m := range liveMailboxes() {
		address, pass := os.Getenv(m.address), os.Getenv(m.password)
		if !m.own {
			continue
		}
		if address == "" || pass == "" {
			t.Logf("%s: %s and %s are required", m.name, m.address, m.password)
			continue
		}
		any = true
		t.Run(m.name, func(t *testing.T) { sendLiveLetter(t, m, address, pass, host, box, boxPass) })
	}
	if !any {
		t.Skip("no mailbox of the owner's own has credentials")
	}
}

func sendLiveLetter(t *testing.T, m liveMailbox, address, pass, host, box, boxPass string) {
	app, kept := connectLiveMailbox(t, m, address, pass)
	tag := make([]byte, 6)
	_, _ = rand.Read(tag)
	token := "carrel-live-" + hex.EncodeToString(tag)
	relay := cmail.Relay{
		Host: kept.SMTP.Host, Port: kept.SMTP.Port, Security: mailSecurity(kept.SMTP.Security),
		Username: kept.Login, Password: pass, From: kept.Address, FromName: "Carrel",
	}
	data, err := cmail.Build(relay, cmail.Message{To: []string{box}, ReplyTo: "reply@example.org", Sender: "Live check",
		Subject: "Проверка " + token, Text: "Письмо живой проверки отправки.\n" + token,
		Attachments: []cmail.Attachment{{Name: "check.txt", Type: "text/plain", Data: []byte(token)}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// The test box is opened before the letter goes: what earlier runs left
	// in it is swept first.
	im, err := dialIMAP(host, box, boxPass)
	if err != nil {
		t.Fatalf("imap: %v", err)
	}
	defer func() {
		if im != nil {
			im.close()
		}
	}()
	sweepLiveLetters(t, im, kept.Address)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	reply, err := cmail.Send(ctx, relay, []string{box}, data)
	if err != nil {
		t.Fatalf("%s did not take the letter (From %s): %v", kept.SMTP.Host, kept.Address, err)
	}
	t.Logf("smtp %s: %s", kept.SMTP.Host, reply)

	wait := 15 * time.Minute
	if end, ok := t.Deadline(); ok && time.Until(end)-time.Minute < wait {
		wait = time.Until(end) - time.Minute
	}
	im, uid := awaitLiveLetter(t, im, host, box, boxPass, token, wait)
	if uid == "" {
		t.Fatalf("the letter did not arrive in %v (the server said %q); the next run sweeps it when it comes", wait.Round(time.Second), reply)
	}
	header, err := im.cmd("UID FETCH " + uid + " BODY.PEEK[HEADER.FIELDS (FROM REPLY-TO)]")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(header, "\n")
	if !strings.Contains(joined, "reply@example.org") || !strings.Contains(joined, kept.Address) || !strings.Contains(joined, "via Carrel") {
		t.Errorf("headers as delivered:\n%s", joined)
	}
	if err := im.remove([]string{uid}); err != nil {
		t.Errorf("the letter %s stays in the test box: %v", token, err)
	}
	im.close()
	im = nil

	removeOwnLetters(t, kept, pass)
	disconnectLiveMailbox(t, app)
}

// removeOwnLetters takes the test's own letters out of the mailbox that
// sent them: the server keeps a copy of what goes out, and the box is a
// person's to read. The folders are the ones the server itself names for
// the roles — Sent, All, Trash — as it writes them: a folder's name is
// modified UTF-7 on the wire, and the name the dialog shows is not what
// SELECT takes. Only letters of the last two days are looked at, and only
// those whose sender is the mailbox and whose subject is this test's own
// go: a search by subject misses a letter whose subject is encoded, so
// every recent letter is read by its header.
func removeOwnLetters(t *testing.T, box sealed.Mailbox, pass string) {
	t.Helper()
	im, err := dialIMAP(box.IMAP.Host, box.Login, pass)
	if err != nil {
		t.Errorf("the sender's mailbox does not open to clear what it sent (%v)", err)
		return
	}
	defer im.close()
	folders, err := roleFolders(im)
	if err != nil {
		t.Errorf("the sender's mailbox does not list its folders (%v)", err)
		return
	}
	since := time.Now().AddDate(0, 0, -1).Format("2-Jan-2006")
	for _, role := range []string{`\sent`, `\all`, `\trash`} {
		name, ok := folders[role]
		if !ok {
			continue
		}
		if _, err := im.cmd("SELECT " + quoteIMAP(name)); err != nil {
			t.Errorf("%s %q does not open (%v)", role, name, err)
			continue
		}
		lines, err := im.cmd("UID SEARCH SINCE " + since)
		if err != nil {
			t.Errorf("%s %q: search (%v)", role, name, err)
			continue
		}
		var ours []string
		for _, uid := range searched(lines) {
			header, err := im.cmd("UID FETCH " + uid + " BODY.PEEK[HEADER.FIELDS (FROM SUBJECT)]")
			if err != nil {
				t.Errorf("%s %q: fetch %s (%v)", role, name, uid, err)
				break
			}
			msg, err := netmail.ReadMessage(strings.NewReader(fetchedHeader(header) + "\r\n"))
			if err != nil {
				continue
			}
			subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
			sender, _ := msg.Header.AddressList("From")
			if err != nil || len(sender) != 1 || !strings.EqualFold(sender[0].Address, box.Address) || !liveLetter.MatchString(subject) {
				continue
			}
			ours = append(ours, uid)
		}
		if len(ours) == 0 {
			t.Logf("%s %q holds none of the test's letters", role, name)
			continue
		}
		if err := im.remove(ours); err != nil {
			t.Errorf("%s %q: %d of the test's letters stay (%v)", role, name, len(ours), err)
			continue
		}
		t.Logf("took %d of the test's letters out of %s %q", len(ours), role, name)
	}
}

// listLine is one LIST answer: its attributes and its folder's name, as
// the server writes it — quoted or bare.
var listLine = regexp.MustCompile(`^\* LIST \(([^)]*)\) (?:"[^"]*"|NIL) (.+)$`)

// roleFolders is what LIST says of the folders of the roles the cleanup
// looks in, by the names as the server writes them.
func roleFolders(im *imapConn) (map[string]string, error) {
	lines, err := im.cmd(`LIST "" "*" RETURN (SPECIAL-USE)`)
	if err != nil {
		// A server that does not know the extension lists without it.
		if lines, err = im.cmd(`LIST "" "*"`); err != nil {
			return nil, err
		}
	}
	out := map[string]string{}
	for _, l := range lines {
		m := listLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		name := m[2]
		if strings.HasPrefix(name, `"`) && strings.HasSuffix(name, `"`) && len(name) >= 2 {
			name = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(name[1 : len(name)-1])
		}
		for _, attr := range strings.Fields(m[1]) {
			switch strings.ToLower(attr) {
			case `\sent`, `\all`, `\trash`:
				out[strings.ToLower(attr)] = name
			}
		}
	}
	return out, nil
}

// mailSecurity is the security of a kept mail server as internal/mail names it.
func mailSecurity(s string) string {
	switch s {
	case sealed.MailSTARTTLS:
		return cmail.StartTLS
	case sealed.MailPlain:
		return cmail.None
	}
	return cmail.TLS
}
