package web_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// The world of the Add to album sheet (Typecase note 300, task 350; s-album-9):
// the album «Друзья» of the frames and everything the sheet finds outside it —
// exactly five materials of four kinds. The world is its own: the page of the
// album has other collections and other materials, and its fixtures must not
// move. The tree is the catalog's: every ticked collection of each connection,
// every live file storage, the folders of the mailbox after the connections;
// the unticked «Дни рождения» and the two subscriptions are not in it, and a
// source with no finding stays in place.

var (
	albumRabochee   = davtest.CalendarHome + "rabochee/"       // nextcloud · Рабочее
	albumArhiv      = davtest.AddressBookHome + "arhiv/"       // nextcloud · Архив
	albumProekty    = davtest.CalendarHome + "proekty/"        // radicale · vps · Проекты
	albumDezhurstva = davtest.CalendarHome + "dezhurstva/"     // radicale · vps · Дежурства
	albumObshchij   = davtest.CalendarHome + "obshchij/"       // baikal · Общий (401)
	albumDniRozhden = davtest.CalendarHome + "dni-rozhdeniya/" // nextcloud · Дни рождения (unticked)
)

const (
	albumEvent3 = "BEGIN:VEVENT\nUID:vstrecha\nDTSTAMP:20260805T090000Z\nDTSTART:20260926T080000Z\nDTEND:20260926T090000Z\nSUMMARY:Встреча в издательстве\nLOCATION:Тверская 12\nORGANIZER;CN=Михаил Енученко:mailto:mix@example.org\nEND:VEVENT"
	albumEvent4 = "BEGIN:VEVENT\nUID:dokumenty\nDTSTAMP:20260805T090000Z\nDTSTART:20260811T150000Z\nDTEND:20260811T160000Z\nSUMMARY:Забрать документы\nLOCATION:МЦС\\, Мытищи 13\nORGANIZER;CN=Михаил Енученко:mailto:mix@example.org\nEND:VEVENT"
	albumNote3  = "BEGIN:VJOURNAL\nUID:remont\nDTSTAMP:20260804T090000Z\nDTSTART;VALUE=DATE:20260809\nSUMMARY:Ремонт: что осталось\nDESCRIPTION:Что доделать после переезда.\nEND:VJOURNAL"
)

// albumLetter3 is the letter of the sheet's world outside the album: the
// September newsletter of the book fair.
var albumLetter3 = "From: " + mimeWord("Книжная ярмарка") + " <fair@example.org>\r\n" +
	"To: mix@home.example\r\n" +
	"Subject: " + mimeWord("Сентябрьская рассылка: сорок новинок осени") + "\r\n" +
	"Date: Wed, 23 Sep 2026 10:00:00 +0300\r\n" +
	"Message-ID: <letter3@example.org>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
	"Сорок новинок осени — в подборке издательства.\r\n"

// albumAddSheetApp builds the world of the Add to album sheet (s-album-9,
// note 300): nextcloud with the nine collections of the frame's tree, the
// unticked «Дни рождения», radicale · vps with Проекты, Дежурства and Команда,
// sftpgo · vps with Files, baikal with Общий refusing with 401, the home
// mailbox with Inbox, Sent and Archive, and the two subscriptions. The album
// «Друзья» holds its fifteen materials; the sheet finds the five others:
// two events, a letter, a note and the file смета.pdf in 2026-07.
func albumAddSheetApp(t *testing.T) *mockupApp {
	t.Helper()
	h, sess := albumBaseInstance(t)
	at := mockupNow(t)
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	srv.Clock = func() time.Time { return at }
	srv.AddCalendar(caldav.Calendar{Path: albumDela, Name: "Дела", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumRabota, Name: "Работа", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumDniRozhden, Name: "Дни рождения", SupportedComponentSet: []string{"VEVENT"}})
	srv.AddCalendar(caldav.Calendar{Path: albumAls, Name: "Альбомы", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumLichnyj, Name: "Личный", SupportedComponentSet: []string{"VEVENT"}})
	srv.AddCalendar(caldav.Calendar{Path: albumZapisi, Name: "Записи", SupportedComponentSet: []string{"VJOURNAL"}})
	srv.AddCalendar(caldav.Calendar{Path: albumRabochee, Name: "Рабочее", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumDnevnik, Name: "Дневник", SupportedComponentSet: []string{"VJOURNAL"}})
	srv.AddAddressBook(carddav.AddressBook{Path: albumKontakty, Name: "Контакты"})
	srv.AddAddressBook(carddav.AddressBook{Path: albumArhiv, Name: "Архив"})
	srv.Ranked = []string{albumDela, albumRabota, albumDniRozhden, albumAls, albumLichnyj, albumZapisi, albumRabochee, albumDnevnik, albumKontakty, albumArhiv}
	srv.SetColour(albumDela, "#4a6b52")
	srv.SetColour(albumRabota, "#3f6e8c")
	srv.SetColour(albumDniRozhden, "#a05a2c")
	srv.SetColour(albumAls, "#4a6b52")
	srv.SetColour(albumLichnyj, "#4a6b52")
	srv.SetColour(albumZapisi, "#4a6b52")
	srv.SetColour(albumRabochee, "#3f6e8c")
	srv.SetColour(albumDnevnik, "#6b4e7a")
	srv.SetColour(albumKontakty, "#4a6b52")
	srv.SetColour(albumArhiv, "#a05a2c")
	srv.Seed(albumKontakty+"card1.vcf", albumCard1)
	srv.Seed(albumLichnyj+"ev1.ics", ics(albumEvent1))
	srv.Seed(albumLichnyj+"ev2.ics", ics(albumEvent2))
	srv.Seed(albumLichnyj+"vstrecha.ics", ics(albumEvent3))
	srv.Seed(albumLichnyj+"dokumenty.ics", ics(albumEvent4))
	srv.Seed(albumZapisi+"n1.ics", ics(albumNote1))
	srv.Seed(albumZapisi+"remont.ics", ics(albumNote3))
	srv.Seed(albumDnevnik+"n2.ics", ics(albumNote2))
	srv.Seed(albumDela+"t1.ics", ics(albumTask1))
	srv.Seed(albumDela+"t2.ics", ics(albumTask2))
	srv.Seed(albumAls+"druzya.ics", ics(albumDruzya))
	rad := davtest.New(t)
	rad.Login, rad.Password = "alice", "secret"
	rad.Clock = func() time.Time { return at }
	rad.AddCalendar(caldav.Calendar{Path: albumProekty, Name: "Проекты", SupportedComponentSet: []string{"VEVENT"}})
	rad.AddCalendar(caldav.Calendar{Path: albumDezhurstva, Name: "Дежурства", SupportedComponentSet: []string{"VEVENT"}})
	rad.AddAddressBook(carddav.AddressBook{Path: albumKomanda, Name: "Команда"})
	rad.Ranked = []string{albumProekty, albumDezhurstva, albumKomanda}
	rad.SetColour(albumProekty, "#6b4e7a")
	rad.SetColour(albumDezhurstva, "#8c6239")
	rad.SetColour(albumKomanda, "#6b4e7a")
	rad.Seed(albumKomanda+"card2.vcf", albumCard2)
	rad.Seed(albumKomanda+"card3.vcf", albumCard3)

	for _, c := range []struct {
		label string
		serve *davtest.Server
	}{{"nextcloud", srv}, {"radicale · vps", rad}} {
		if rec := h.do(postForm("/app/settings/connections", sess, url.Values{
			"label": {c.label}, "server": {c.serve.URL}, "login": {"alice"}, "password": {"secret"},
		})); rec.Code != http.StatusSeeOther {
			t.Fatalf("connect %s: %d %s", c.label, rec.Code, rec.Body.String())
		}
	}
	editBlob(t, h, sess, func(b *sealed.Blob) { b.Selected = nil })

	files := davtest.New(t)
	files.Login, files.Password = "alice", "secret"
	files.Clock = func() time.Time { return at }
	files.FolderCounts = true
	files.FolderModified = true
	files.SeedFile(davtest.FileRoot+"Сканы/плакат.png", "\x89PNG\r\n\x1a\n"+strings.Repeat("cover", 300))
	files.Grow(davtest.FileRoot+"Сканы/плакат.png", 1887437)
	files.SetModified(davtest.FileRoot+"Сканы/плакат.png", mockupDayAt(t, "2026-08-05 12:30"))
	files.SeedFile(davtest.FileRoot+"Сканы/объект-1.jpg", "\xff\xd8\xff"+strings.Repeat("photo", 300))
	files.Grow(davtest.FileRoot+"Сканы/объект-1.jpg", 2202010)
	files.SetModified(davtest.FileRoot+"Сканы/объект-1.jpg", mockupDayAt(t, "2026-07-28 12:30"))
	files.SeedFile(davtest.FileRoot+"Сканы/отчёт-июль.pdf", "%PDF-1.4\n"+strings.Repeat("a", 900))
	files.Grow(davtest.FileRoot+"Сканы/отчёт-июль.pdf", 245760)
	files.SetModified(davtest.FileRoot+"Сканы/отчёт-июль.pdf", mockupDayAt(t, "2026-07-20 10:00"))
	files.SetModified(davtest.FileRoot+"Сканы", mockupDayAt(t, "2026-07-12 11:05"))
	files.SeedFile(davtest.FileRoot+"2026-07/смета.pdf", "%PDF-1.4\n"+strings.Repeat("b", 900))
	files.Grow(davtest.FileRoot+"2026-07/смета.pdf", 1258291)
	files.SetModified(davtest.FileRoot+"2026-07/смета.pdf", mockupDayAt(t, "2026-07-08 10:15"))
	files.SetModified(davtest.FileRoot+"2026-07", mockupDayAt(t, "2026-07-08 10:15"))
	key, _ := sess.DataKey()
	filesID, err := h.users.AddConnection(sess.AccountID(), key, sealed.Connection{
		Label: "sftpgo · vps", Server: files.URL, Login: "alice", Password: "secret", FileRoot: files.URL,
	}, []sealed.Collection{{Path: davtest.FileRoot, Name: "Files", Colour: "#4a6b52", Kinds: []view.Kind{view.KindFile}}})
	if err != nil {
		t.Fatal(err)
	}

	baik := davtest.New(t)
	baik.Login, baik.Password = "alice", "secret"
	baik.Clock = func() time.Time { return at }
	baik.AddCalendar(caldav.Calendar{Path: albumObshchij, Name: "Общий", SupportedComponentSet: []string{"VEVENT"}})
	baik.Ranked = []string{albumObshchij}
	baik.SetColour(albumObshchij, "#9a9280")
	if rec := h.do(postForm("/app/settings/connections", sess, url.Values{
		"label": {"baikal"}, "server": {baik.URL}, "login": {"alice"}, "password": {"secret"},
	})); rec.Code != http.StatusSeeOther {
		t.Fatalf("connect baikal: %d %s", rec.Code, rec.Body.String())
	}
	baik.RefuseAt("REPORT", albumObshchij, http.StatusUnauthorized, "")

	editBlob(t, h, sess, func(b *sealed.Blob) {
		b.Subscriptions = []sealed.Subscription{
			{ID: "f-holidays", URL: "https://feeds.example/ru-holidays.ics", Name: "Праздники РФ", Colour: "#8c6239", Kinds: []view.Kind{view.KindEvent}},
			{ID: "f-league", URL: "https://league.example/season.ics", Name: "Расписание лиги", Colour: "#6b4e7a", Kinds: []view.Kind{view.KindEvent}},
		}
	})
	blob, _ := h.users.Catalog(sess.AccountID(), key)
	radID := ""
	for _, conn := range blob.Connections {
		if connLabelOf(conn) == "radicale · vps" {
			radID = conn.ID
		}
	}
	app := &mockupApp{h: h, sess: sess, byAccount: map[string]string{}, byPath: map[string]string{},
		servers: map[string]*davtest.Server{"nextcloud": srv, "radicale · vps": rad, "sftpgo · vps": files, "baikal": baik}}
	for _, conn := range blob.Connections {
		switch conn.ID {
		case filesID:
			app.byAccount[conn.ID] = "a-files"
		case radID:
			app.byAccount[conn.ID] = "a-rad"
		default:
			if connLabelOf(conn) == "baikal" {
				app.byAccount[conn.ID] = "a-baikal"
			} else {
				app.byAccount[conn.ID] = "a-nc"
			}
		}
	}
	for _, c := range blob.Collections {
		app.byPath[url.PathEscape(c.Path)] = collectionSlugOf(c.Path)
	}
	pick := func(k view.Kind, slugs ...string) {
		var picks []sealed.Selection
		for _, c := range blob.Collections {
			if slices.Contains(slugs, collectionSlugOf(c.Path)) && c.Has(k) {
				picks = append(picks, sealed.Selection{Kind: k, AccountID: c.AccountID, Path: c.Path})
			}
		}
		if err := h.users.SetSelection(sess.AccountID(), key, k, picks); err != nil {
			t.Fatal(err)
		}
	}
	pick(view.KindContact, "kontakty", "arhiv", "komanda")
	pick(view.KindEvent, "lichnyj", "proekty", "dezhurstva", "obshchij")
	pick(view.KindNote, "zapisi", "dnevnik")
	pick(view.KindTask, "dela", "rabota", "als", "rabochee")

	home, _ := mailboxWorld(t, app)
	letters := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Sent": {imap.MailboxAttrSent}, "Archive": {imap.MailboxAttrArchive},
	}, false)
	letters.Append(t, "INBOX", albumLetter, mockupDayAt(t, "2026-09-24 10:00"), imap.FlagSeen)
	letters.Append(t, "INBOX", albumLetter2, mockupDayAt(t, "2026-09-24 10:00"), imap.FlagSeen)
	letters.Append(t, "INBOX", albumLetter3, mockupDayAt(t, "2026-09-23 10:00"), imap.FlagSeen)
	home.IMAP = letters.IMAP
	if rec := h.do(postForm("/app/settings/mailboxes/new", sess, url.Values{
		"address": {"mix@home.example"}, "label": {"home"}, "colour": {"#a05a2c"}, "password": {"secret"},
	})); rec.Code != http.StatusSeeOther && rec.Code != http.StatusOK {
		t.Fatalf("connect mailbox: %d %s", rec.Code, rec.Body.String())
	}
	editBlob(t, h, sess, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].Label == "home" {
				b.Mailboxes[i].Folders.Sent = "Sent"
				b.Mailboxes[i].Folders.Archive = "Archive"
			}
		}
	})
	mailboxID(t, app, "home")
	return app
}

// The Add to album sheet on the world of s-album-9 (note 300): the tree is
// the catalog's, in the frame's order and colours, and the sheet finds the
// frame's five materials of four kinds. «Дни рождения» and the two
// subscriptions are not in the tree; the refused «Общий» and the sources with
// no finding stay in it.
func TestAlbumAddSheetWorld(t *testing.T) {
	app := albumAddSheetApp(t)
	h, sess := app.h, app.sess
	board := albumSheetsBoard(t, app)
	address := board + "/add"
	sheet := decode[view.AlbumAddSheet](t, h.do(get(address, sess)))

	wantTree := []struct {
		label  string
		colour string
		head   bool
		icon   string
	}{
		{label: "All"},
		{label: "nextcloud", head: true, icon: "i-server"},
		{label: "Дела", colour: "#4a6b52"},
		{label: "Работа", colour: "#3f6e8c"},
		{label: "Альбомы", colour: "#4a6b52"},
		{label: "Личный", colour: "#4a6b52"},
		{label: "Записи", colour: "#4a6b52"},
		{label: "Рабочее", colour: "#3f6e8c"},
		{label: "Дневник", colour: "#6b4e7a"},
		{label: "Контакты", colour: "#4a6b52"},
		{label: "Архив", colour: "#a05a2c"},
		{label: "radicale · vps", head: true, icon: "i-server"},
		{label: "Проекты", colour: "#6b4e7a"},
		{label: "Дежурства", colour: "#8c6239"},
		{label: "Команда", colour: "#6b4e7a"},
		{label: "sftpgo · vps", head: true, icon: "i-server"},
		{label: "Files", colour: "#4a6b52"},
		{label: "baikal", head: true, icon: "i-server"},
		{label: "Общий", colour: "#9a9280"},
		{label: "home", head: true, icon: "i-mail"},
		{label: "Inbox", colour: "#a05a2c"},
		{label: "Sent", colour: "#a05a2c"},
		{label: "Archive", colour: "#a05a2c"},
	}
	if len(sheet.Rail) != len(wantTree) {
		t.Fatalf("rail rows = %d, want %d: %+v", len(sheet.Rail), len(wantTree), sheet.Rail)
	}
	for i, want := range wantTree {
		r := sheet.Rail[i]
		if string(r.Label) != want.label || string(r.Colour) != want.colour || r.Head != want.head || r.Icon != want.icon {
			t.Errorf("rail[%d] = %+v, want label %q colour %q head %v icon %q", i, r, want.label, want.colour, want.head, want.icon)
		}
		if !want.head && i > 0 && (r.Depth != 1 || r.Href == "") {
			t.Errorf("rail[%d] (%s) = %+v: a source under its head", i, want.label, r)
		}
	}
	for _, hidden := range []string{"Дни рождения", "Праздники РФ", "Расписание лиги"} {
		for _, r := range sheet.Rail {
			if string(r.Label) == hidden {
				t.Errorf("rail holds %q, which is unticked", hidden)
			}
		}
	}

	if len(sheet.Groups) != 1 || sheet.Groups[0].Rubric != "Found" || sheet.Groups[0].Count != 5 || len(sheet.Groups[0].Rows) != 5 {
		t.Fatalf("groups = %+v", sheet.Groups)
	}
	wantRows := []struct {
		value, title, kind, stamp, colour, when, detail string
	}{
		{"record:vstrecha", "Встреча в издательстве", "event", "nextcloud · Личный", "#4a6b52", "26 Sep", "11:00 · Тверская 12 · 1 attendee"},
		{"letter:letter3@example.org", "Сентябрьская рассылка: сорок новинок осени", "", "home · Inbox", "#a05a2c", "23 Sep", "from Книжная ярмарка"},
		{"record:dokumenty", "Забрать документы", "event", "nextcloud · Личный", "#4a6b52", "11 Aug", "18:00 · МЦС, Мытищи 13 · 1 attendee"},
		{"record:remont", "Ремонт: что осталось", "note", "nextcloud · Записи", "#4a6b52", "9 Aug", "Что доделать после переезда."},
		{"file:/alice/files/2026-07/смета.pdf", "смета.pdf", "file", "sftpgo · vps · Files", "#4a6b52", "8 Jul", "1.2 MB · 2026-07"},
	}
	for i, want := range wantRows {
		r := sheet.Groups[0].Rows[i]
		it := r.Item
		if r.Value != want.value || r.Ticked || string(it.Title) != want.title || string(it.Kind) != want.kind ||
			string(it.Stamp) != want.stamp || string(it.Colour) != want.colour || string(it.When) != want.when ||
			string(it.Detail) != want.detail || it.Href == "" {
			t.Errorf("row[%d] = value %q ticked %v item %+v, want %+v", i, r.Value, r.Ticked, it, want)
		}
	}
	if r := sheet.Groups[0].Rows[1]; !r.Item.Letter || r.Item.Href == "" || !strings.Contains(string(r.Item.Href), "/app/mail/home/inbox/") {
		t.Errorf("letter row = %+v", r.Item)
	}

	// Two rows ticked, as the frame draws: «Забрать документы» and «Ремонт:
	// что осталось».
	picked := decode[view.AlbumAddSheet](t, h.do(get(address+"?add=record:dokumenty&add=record:remont", sess)))
	if len(picked.Groups) != 1 || len(picked.Groups[0].Rows) != 5 ||
		!picked.Groups[0].Rows[2].Ticked || !picked.Groups[0].Rows[3].Ticked {
		t.Errorf("picked rows = %+v", picked.Groups)
	}
	if a := actionByID(picked.Actions, "album.add.confirm"); a == nil || !a.Enabled || a.Label != "Add 2" {
		t.Errorf("picked Add = %+v", a)
	}

	// A source with no finding: the tree is the catalog's, not the result's.
	code := albumAddCode(t, app, "proekty")
	empty := decode[view.AlbumAddSheet](t, h.do(get(address+albumAddQuery(code, ""), sess)))
	if len(empty.Rail) != len(wantTree) || !empty.Rail[12].On || len(empty.Groups) != 1 || empty.Groups[0].Count != 0 {
		t.Errorf("source with no finding: rail %d rows, on %+v, groups %+v", len(empty.Rail), empty.Rail, empty.Groups)
	}
}
