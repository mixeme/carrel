package web_test

import (
	"net/http"
	"net/http/httptest"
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
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// The albums section (C-5.10) on an instance of its own: one DAV account
// whose collections hold albums and the materials of all six kinds — an
// event, tasks, notes, a card — a file storage with a picture and a folder,
// and one mailbox with a letter. The day, the zone and the build are the
// frames' (fixture_test.go); the data is this section's alone.

var (
	albumAls      = davtest.CalendarHome + "als/"         // nextcloud · Альбомы
	albumDela     = davtest.CalendarHome + "dela/"        // nextcloud · Дела: tasks, no album
	albumRabota   = davtest.CalendarHome + "rabota/"      // nextcloud · Работа: no tasks yet
	albumLichnyj  = davtest.CalendarHome + "lichnyj/"     // nextcloud · Личный
	albumZapisi   = davtest.CalendarHome + "zapisi/"      // nextcloud · Записи
	albumDnevnik  = davtest.CalendarHome + "dnevnik/"     // nextcloud · Дневник
	albumKontakty = davtest.AddressBookHome + "kontakty/" // nextcloud · Контакты
	albumAlbumy   = davtest.CalendarHome + "albumy/"      // radicale · vps · Альбомы
	albumKomanda  = davtest.AddressBookHome + "komanda/"  // radicale · vps · Команда
)

const (
	albumEvent1 = "BEGIN:VEVENT\nUID:ev1\nDTSTAMP:20260805T090000Z\nDTSTART:20260815T083000Z\nDTEND:20260815T093000Z\nSUMMARY:Ретро спринта\nLOCATION:Переговорная 2\nORGANIZER;CN=Михаил Енученко:mailto:mix@example.org\nATTENDEE;CN=Анна Ковалёва;PARTSTAT=ACCEPTED:mailto:anna@example.org\nATTENDEE;CN=Пётр Смирнов;PARTSTAT=ACCEPTED:mailto:petr@example.org\nATTENDEE;CN=Алексей Смирнов;PARTSTAT=ACCEPTED:mailto:aleksey@example.org\nATTENDEE;CN=Артём Белов;PARTSTAT=ACCEPTED:mailto:artyom@example.org\nATTENDEE;CN=Мария Янковская;PARTSTAT=NEEDS-ACTION:mailto:maria@example.org\nEND:VEVENT"
	albumEvent2 = "BEGIN:VEVENT\nUID:ev2\nDTSTAMP:20260805T090000Z\nDTSTART:20260812T070000Z\nDTEND:20260812T080000Z\nSUMMARY:Синк-ап по релизу\nLOCATION:Переговорная 2\nORGANIZER;CN=Михаил Енученко:mailto:mix@example.org\nATTENDEE;CN=Анна Ковалёва;PARTSTAT=ACCEPTED:mailto:anna@example.org\nATTENDEE;CN=Пётр Смирнов;PARTSTAT=ACCEPTED:mailto:petr@example.org\nATTENDEE;CN=Артём Белов;PARTSTAT=NEEDS-ACTION:mailto:artyom@example.org\nEND:VEVENT"
	albumTask1  = "BEGIN:VTODO\nUID:t1\nDTSTAMP:20260801T090000Z\nSUMMARY:Продлить страховку\nDUE:20260830T090000Z\nSTATUS:NEEDS-ACTION\nEND:VTODO"
	albumTask2  = "BEGIN:VTODO\nUID:t2\nDTSTAMP:20260728T090000Z\nSUMMARY:Собрать чемодан\nDUE:20260812T070000Z\nSTATUS:NEEDS-ACTION\nEND:VTODO"
	albumTask3  = "BEGIN:VTODO\nUID:t3\nDTSTAMP:20260728T090000Z\nSUMMARY:Позвонить в типографию\nDUE:20260805T090000Z\nSTATUS:NEEDS-ACTION\nEND:VTODO"
	albumTask4  = "BEGIN:VTODO\nUID:t4\nDTSTAMP:20260803T100000Z\nSUMMARY:Проверить вёрстку\nDUE:20260803T100000Z\nSTATUS:COMPLETED\nCOMPLETED:20260803T100000Z\nEND:VTODO"
	albumNote1  = "BEGIN:VJOURNAL\nUID:n1\nDTSTAMP:20260804T090000Z\nDTSTART;VALUE=DATE:20260810\nSUMMARY:Заметка со встречи 10.08\nDESCRIPTION:Договорились заморозить ветку в среду.\nEND:VJOURNAL"
	albumNote2  = "BEGIN:VJOURNAL\nUID:n2\nDTSTAMP:20260730T090000Z\nDTSTART;VALUE=DATE:20260802\nSUMMARY:Что почитать про CRDT\nDESCRIPTION:Ссылки на статьи про совместное редактирование.\nEND:VJOURNAL"
	albumCard1  = "BEGIN:VCARD\nVERSION:4.0\nUID:card1\nFN:Анна Ковалёва\nTEL;TYPE=work:+7 912 445-10-88\nORG:Издательство «Слово»\nREV:20260820T090000Z\nEND:VCARD"
	albumCard2  = "BEGIN:VCARD\nVERSION:4.0\nUID:card2\nFN:Артём Белов\nTEL;TYPE=work:+7 903 114-22-05\nORG:Команда\nREV:20260818T090000Z\nEND:VCARD"
	albumCard3  = "BEGIN:VCARD\nVERSION:4.0\nUID:card3\nFN:Алексей Смирнов\nTEL;TYPE=work:+7 916 555-31-08\nORG:ИП Смирнов\nREV:20260825T090000Z\nEND:VCARD"
	// The album «Друзья»: a link of every kind, in a fixed order — the
	// mosaic's order is the album's. Its DUE is a month past: an album is no
	// task of the lists and no overdue task of the navigation either.
	albumDruzya = "BEGIN:VTODO\nUID:druzya\nDTSTAMP:20260809T120000Z\nLAST-MODIFIED:20260809T120000Z\nSUMMARY:Друзья\nX-CARREL-ALBUM-COLOR:#3f6e8c\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:/alice/files/Сканы/объект-1.jpg\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:urn:uuid:card1\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:urn:uuid:card2\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:urn:uuid:card3\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:mid:letter1@example.org\n" +
		"RELATED-TO;RELTYPE=CHILD:ev2\n" +
		"RELATED-TO;RELTYPE=CHILD:n1\n" +
		"RELATED-TO;RELTYPE=CHILD:t2\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:/alice/files/Сканы/плакат.png\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:/alice/files/Сканы/отчёт-июль.pdf\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:/alice/files/Сканы\n" +
		"RELATED-TO;RELTYPE=CHILD:t1\n" +
		"RELATED-TO;RELTYPE=CHILD:ev1\n" +
		"RELATED-TO;RELTYPE=CHILD;VALUE=URI:mid:letter2@example.org\n" +
		"RELATED-TO;RELTYPE=CHILD:n2\n" +
		"DUE:20260801T090000Z\nEND:VTODO"
	albumEmpty = "BEGIN:VTODO\nUID:empty\nDTSTAMP:20260808T100000Z\nLAST-MODIFIED:20260808T100000Z\nSUMMARY:Пустой\nX-CARREL-ALBUM-COLOR:#a05a2c\nEND:VTODO"
	albumTrip  = "BEGIN:VTODO\nUID:komandirovka\nDTSTAMP:20260807T090000Z\nLAST-MODIFIED:20260807T090000Z\nSUMMARY:Сканы к сборнику\nX-CARREL-ALBUM-COLOR:#4a6b52\nRELATED-TO;RELTYPE=CHILD:t3\nEND:VTODO"
	// The album «Поездки»: the third album of nextcloud's collection, as the
	// frame's list draws three in its first group (s-album-15).
	albumPoezdki = "BEGIN:VTODO\nUID:poezdki\nDTSTAMP:20260806T120000Z\nLAST-MODIFIED:20260806T120000Z\nSUMMARY:Поездки\nX-CARREL-ALBUM-COLOR:#8c6239\nRELATED-TO;RELTYPE=CHILD:t3\nEND:VTODO"
)

// albumLetter is the first letter of the album (s-album-1: two letters of
// September): its Message-ID is what the album's mid: link names, without
// the angle brackets the header keeps.
var albumLetter = "From: " + mimeWord("Анна Ковалёва") + " <a.kovaleva@example.org>\r\n" +
	"To: mix@home.example\r\n" +
	"Subject: " + mimeWord("Вёрстка сборника: правки и встреча в четверг") + "\r\n" +
	"Date: Thu, 24 Sep 2026 10:00:00 +0300\r\n" +
	"Message-ID: <letter1@example.org>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
	"Прислала правки к третьей вёрстке, они в PDF и отмечены жёлтым. Давай всё обсудим в четверг.\r\n"

// albumLetter2 is the second letter of the album: its Message-ID is what
// the album's second mid: link names.
var albumLetter2 = "From: " + mimeWord("Пётр Смирнов") + " <p.smirnov@example.org>\r\n" +
	"To: mix@home.example\r\n" +
	"Subject: " + mimeWord("Смета по второму этапу") + "\r\n" +
	"Date: Thu, 24 Sep 2026 10:00:00 +0300\r\n" +
	"Message-ID: <letter2@example.org>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
	"Во вложении смета, кровлю пересчитал по новым ценам, фасад без изменений.\r\n"

// albumBaseInstance is the instance of these fixtures: the day, the zone,
// the build and the name of the frames, one administrator signed in.
func albumBaseInstance(t *testing.T) (*harness, *session.Session) {
	t.Helper()
	h := newHarness(t)
	h.cfg.DAVSSRFAllowlist = "127.0.0.1"
	h.cfg.Timezone = mockupZone
	h.cfg.DAVloomPort = 8081
	h.rebuild()
	h.srv.SetClock(mockupNow(t))
	h.users.SetClock(mockupDayAt(t, mockupCreatedDay))
	h.srv.SetBuild(mockupVersion, mockupCommit)
	h.srv.SetPatience()
	h.admin("mix", "password123")
	h.users.SetClock(mockupNow(t))
	sess := h.login("mix", "password123")
	if rec := h.do(postForm("/admin/settings", sess, settingsForm(t, h, sess, map[string]string{
		"name": mockupInstance, "inviteTTL": "24", "idle": "2", "session": "7",
	}))); rec.Code != http.StatusSeeOther {
		t.Fatalf("name the instance: %d %s", rec.Code, rec.Body.String())
	}
	h.cfg.PublicURL = "https://" + mockupInstance
	return h, sess
}

// albumFixtureApp builds the album world of the fixtures: two DAV accounts
// as the frames label them — nextcloud, whose collections hold the albums
// «Друзья», «Поездки» and «Пустой», the tasks of «Дела», an empty «Работа»,
// two events, two notes and a card, and radicale · vps with a collection of
// its own named «Альбомы» and the book «Команда» — a file storage with a
// folder of three files, and one mailbox with two letters. The album
// «Друзья» holds the fifteen materials of the frames (s-album-1, -2, -3,
// -14). The rail of the section holds the two collections where albums lie;
// «Дела» and «Работа» hold no album, and are no places of it (s-album-15).
// Without albums the same instance is the first run of the section
// (s-album-16).
func albumFixtureApp(t *testing.T, withAlbums bool) *mockupApp {
	t.Helper()
	h, sess := albumBaseInstance(t)
	at := mockupNow(t)
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	srv.Clock = func() time.Time { return at }
	srv.AddCalendar(caldav.Calendar{Path: albumDela, Name: "Дела", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumRabota, Name: "Работа", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumAls, Name: "Альбомы", SupportedComponentSet: []string{"VTODO"}})
	srv.AddCalendar(caldav.Calendar{Path: albumLichnyj, Name: "Личный", SupportedComponentSet: []string{"VEVENT"}})
	srv.AddCalendar(caldav.Calendar{Path: albumZapisi, Name: "Записи", SupportedComponentSet: []string{"VJOURNAL"}})
	srv.AddCalendar(caldav.Calendar{Path: albumDnevnik, Name: "Дневник", SupportedComponentSet: []string{"VJOURNAL"}})
	srv.AddAddressBook(carddav.AddressBook{Path: albumKontakty, Name: "Контакты"})
	srv.Ranked = []string{albumDela, albumRabota, albumAls, albumLichnyj, albumZapisi, albumDnevnik, albumKontakty}
	srv.SetColour(albumDela, "#4a6b52")
	srv.SetColour(albumRabota, "#3f6e8c")
	srv.SetColour(albumAls, "#4a6b52")
	srv.SetColour(albumLichnyj, "#4a6b52")
	srv.SetColour(albumZapisi, "#6b4e7a")
	srv.SetColour(albumDnevnik, "#6b4e7a")
	srv.SetColour(albumKontakty, "#4a6b52")
	srv.Seed(albumKontakty+"card1.vcf", albumCard1)
	srv.Seed(albumLichnyj+"ev1.ics", ics(albumEvent1))
	srv.Seed(albumLichnyj+"ev2.ics", ics(albumEvent2))
	srv.Seed(albumZapisi+"n1.ics", ics(albumNote1))
	srv.Seed(albumDnevnik+"n2.ics", ics(albumNote2))
	srv.Seed(albumDela+"t1.ics", ics(albumTask1))
	srv.Seed(albumDela+"t2.ics", ics(albumTask2))
	srv.Seed(albumDela+"t3.ics", ics(albumTask3))
	srv.Seed(albumDela+"t4.ics", ics(albumTask4))
	rad := davtest.New(t)
	rad.Login, rad.Password = "alice", "secret"
	rad.Clock = func() time.Time { return at }
	rad.AddCalendar(caldav.Calendar{Path: albumAlbumy, Name: "Альбомы", SupportedComponentSet: []string{"VTODO"}})
	rad.AddAddressBook(carddav.AddressBook{Path: albumKomanda, Name: "Команда"})
	rad.Ranked = []string{albumAlbumy, albumKomanda}
	rad.SetColour(albumAlbumy, "#6b4e7a")
	rad.SetColour(albumKomanda, "#6b4e7a")
	rad.Seed(albumKomanda+"card2.vcf", albumCard2)
	rad.Seed(albumKomanda+"card3.vcf", albumCard3)
	if withAlbums {
		srv.Seed(albumAls+"druzya.ics", ics(albumDruzya))
		srv.Seed(albumAls+"empty.ics", ics(albumEmpty))
		srv.Seed(albumAls+"poezdki.ics", ics(albumPoezdki))
		rad.Seed(albumAlbumy+"komandirovka.ics", ics(albumTrip))
	}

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
	files.FolderCounts = true   // nextcloud counts a folder's members (SV-57)
	files.FolderModified = true // and says when a folder was last changed
	files.SeedFile(davtest.FileRoot+"Сканы/плакат.png", "\x89PNG\r\n\x1a\n"+strings.Repeat("cover", 300))
	files.SetModified(davtest.FileRoot+"Сканы/плакат.png", mockupDayAt(t, "2026-08-05 12:30"))
	files.SeedFile(davtest.FileRoot+"Сканы/объект-1.jpg", "\xff\xd8\xff"+strings.Repeat("photo", 300))
	files.SetModified(davtest.FileRoot+"Сканы/объект-1.jpg", mockupDayAt(t, "2026-07-28 12:30"))
	files.SeedFile(davtest.FileRoot+"Сканы/отчёт-июль.pdf", "%PDF-1.4\n"+strings.Repeat("a", 900))
	files.SetModified(davtest.FileRoot+"Сканы/отчёт-июль.pdf", mockupDayAt(t, "2026-07-20 10:00"))
	files.SetModified(davtest.FileRoot+"Сканы", mockupDayAt(t, "2026-07-12 11:05"))
	key, _ := sess.DataKey()
	filesID, err := h.users.AddConnection(sess.AccountID(), key, sealed.Connection{
		Label: "sftpgo · vps", Server: files.URL, Login: "alice", Password: "secret", FileRoot: files.URL,
	}, []sealed.Collection{{Path: davtest.FileRoot, Name: "Files", Kinds: []view.Kind{view.KindFile}}})
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := h.users.Catalog(sess.AccountID(), key)
	radID := ""
	for _, conn := range blob.Connections {
		if connLabelOf(conn) == "radicale · vps" {
			radID = conn.ID
		}
	}
	app := &mockupApp{h: h, sess: sess, byAccount: map[string]string{}, byPath: map[string]string{},
		servers: map[string]*davtest.Server{"nextcloud": srv, "radicale · vps": rad, "sftpgo · vps": files}}
	for _, conn := range blob.Connections {
		switch conn.ID {
		case filesID:
			app.byAccount[conn.ID] = "a-files"
		case radID:
			app.byAccount[conn.ID] = "a-rad"
		default:
			app.byAccount[conn.ID] = "a-nc"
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
	pick(view.KindContact, "kontakty", "komanda")
	pick(view.KindEvent, "lichnyj")
	pick(view.KindNote, "zapisi", "dnevnik")
	pick(view.KindTask, "als", "dela", "rabota", "albumy")

	// The letter's mailbox: one stand of home's, its folders the memory
	// server gives; the album's links ask the folders for the mid: alone.
	home, _ := mailboxWorld(t, app)
	letters := mailboxtest.Start(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{"Sent": nil, "Drafts": nil, "Trash": nil}, false)
	letters.Append(t, "INBOX", albumLetter, mockupDayAt(t, "2026-09-24 10:00"), imap.FlagSeen)
	letters.Append(t, "INBOX", albumLetter2, mockupDayAt(t, "2026-09-24 10:00"), imap.FlagSeen)
	home.IMAP = letters.IMAP
	if rec := h.do(postForm("/app/settings/mailboxes/new", sess, url.Values{
		"address": {"mix@home.example"}, "label": {"home"}, "colour": {"#a05a2c"}, "password": {"secret"},
	})); rec.Code != http.StatusSeeOther && rec.Code != http.StatusOK {
		t.Fatalf("connect mailbox: %d %s", rec.Code, rec.Body.String())
	}
	mailboxID(t, app, "home")
	return app
}

// albumRailRow finds a place of the albums rail by its connection and its
// name: two accounts hold a collection named «Альбомы» each.
func albumRailRow(t *testing.T, rail view.Rail, account, label string) (view.RailSection, view.SourceRow) {
	t.Helper()
	for _, sec := range rail.Sections {
		if string(sec.Account) != account {
			continue
		}
		for _, row := range sec.Rows {
			if string(row.Label) == label {
				return sec, row
			}
		}
	}
	t.Fatalf("no rail row %q of %q in %+v", label, account, rail.Sections)
	return view.RailSection{}, view.SourceRow{}
}

// albumRailHas says whether the albums rail holds a place of that name in
// that connection.
func albumRailHas(rail view.Rail, account, label string) bool {
	for _, sec := range rail.Sections {
		if string(sec.Account) != account {
			continue
		}
		for _, row := range sec.Rows {
			if string(row.Label) == label {
				return true
			}
		}
	}
	return false
}

// albumNowhereApp is an instance with nothing connected: New album has
// nowhere to keep anything (s-album-22).
func albumNowhereApp(t *testing.T) *mockupApp {
	t.Helper()
	h, sess := albumBaseInstance(t)
	return &mockupApp{h: h, sess: sess, byAccount: map[string]string{}, byPath: map[string]string{},
		servers: map[string]*davtest.Server{}}
}

// albumPlaceValue is «connection/collection» as the sheet's form posts it.
func albumPlaceValue(t *testing.T, app *mockupApp, slug string) string {
	t.Helper()
	key, _ := app.sess.DataKey()
	blob, _ := app.h.users.Catalog(app.sess.AccountID(), key)
	for _, c := range blob.Collections {
		if collectionSlugOf(c.Path) == slug {
			return c.AccountID + "/" + url.PathEscape(c.Path)
		}
	}
	t.Fatalf("the set has no %q", slug)
	return ""
}

// albumSettled reads an album's page and, while its fanout runs, waits for
// the poll and reads the page again.
func albumSettled(t *testing.T, app *mockupApp, href string) *httptest.ResponseRecorder {
	t.Helper()
	rec := app.h.do(get(href, app.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", href, rec.Code, rec.Body.String())
	}
	page := decode[view.AlbumPage](t, rec)
	if page.Poll == nil || !page.Poll.Running {
		return rec
	}
	waitPoll(t, app.h, app.sess, page.Poll.TaskID, nil)
	rec = app.h.do(get(href, app.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s after the poll: %d %s", href, rec.Code, rec.Body.String())
	}
	return rec
}

func albumReady(t *testing.T, app *mockupApp, href string) view.AlbumPage {
	t.Helper()
	return decode[view.AlbumPage](t, albumSettled(t, app, href))
}

// albumAgain asks the album's page with ?again=1, waits for the new fanout
// and reads the page at its plain address.
func albumAgain(t *testing.T, app *mockupApp, href string) view.AlbumPage {
	t.Helper()
	sep := "?"
	if strings.Contains(href, "?") {
		sep = "&"
	}
	rec := app.h.do(get(href+sep+"again=1", app.sess))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s again: %d %s", href, rec.Code, rec.Body.String())
	}
	page := decode[view.AlbumPage](t, rec)
	if page.Poll == nil {
		t.Fatalf("%s again started no poll", href)
	}
	waitPoll(t, app.h, app.sess, page.Poll.TaskID, nil)
	return decode[view.AlbumPage](t, app.h.do(get(href, app.sess)))
}

func navRowOf(t *testing.T, nav []view.NavRow, id string) view.NavRow {
	t.Helper()
	for _, r := range nav {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no nav row %q in %+v", id, nav)
	return view.NavRow{}
}

// The fixtures of the section (C-14.2): the lists, the album's three views
// and its paper, the empty album, the first run and the New album sheet.
func TestFixtureAlbums(t *testing.T) {
	app := albumFixtureApp(t, true)
	board := app.listPath(t, "albums", "als") + "/druzya"
	app.compare(t, "app-albums/normal.json", app.h.do(get("/app/albums", app.sess)))
	// Its paper (print-9; Typecase's note 295): the heading, the places read
	// and the foot that says how many are shown.
	app.compare(t, "app-albums/print.json", app.h.do(get(onPaper("/app/albums"), app.sess)))
	app.compare(t, "app-albums-one/normal.json", app.h.do(get(app.listPath(t, "albums", "als"), app.sess)))
	app.compare(t, "app-album/normal.json", albumSettled(t, app, board))
	app.compare(t, "app-album/mosaic.json", app.h.do(get(board+"?view=mosaic", app.sess)))
	app.compare(t, "app-album/date.json", app.h.do(get(board+"?view=date", app.sess)))
	// One material ticked in the list by date (s-album-10, Typecase's note 301):
	// the selection bar and the rows' ticks — the page's address with ?select=.
	// The task lies in the August group: the frame's list draws three rows,
	// and the shape check wants a group no shorter than that.
	sel := url.Values{"view": {"date"}, "select": {"record:t1"}}
	app.compare(t, "app-album/selected.json", app.h.do(get(board+"?"+sel.Encode(), app.sess)))
	app.compare(t, "app-album/print.json", app.h.do(get(board+"?print=1", app.sess)))
	app.compare(t, "app-album/empty.json", app.h.do(get(app.listPath(t, "albums", "als")+"/empty", app.sess)))
	app.compare(t, "app-albums-new/normal.json", app.h.do(get("/app/albums/new", app.sess)))

	empty := albumFixtureApp(t, false)
	empty.compare(t, "app-albums/empty.json", empty.h.do(get("/app/albums", empty.sess)))

	nowhere := albumNowhereApp(t)
	nowhere.compare(t, "app-albums-new/nowhere.json", nowhere.h.do(get("/app/albums/new", nowhere.sess)))
}

func taskTitles(p view.TasksPage) []string {
	var out []string
	for _, g := range p.Groups {
		for _, r := range g.Rows {
			out = append(out, string(r.Summary))
		}
	}
	slices.Sort(out)
	return out
}

func segmentTally(t *testing.T, actions []view.Action, id string) string {
	t.Helper()
	a := actionByID(actions, id)
	if a == nil {
		t.Fatalf("no action %q in %+v", id, actions)
	}
	return string(a.Tally)
}

// An album is a task with Carrel's own field, and it is no task of the lists:
// the rows and the counters of Tasks leave it out, while the collection
// stays in the rail and the navigation counts its albums (C-5.10).
func TestAlbumsStayOutOfTasks(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	page := combined(t, h, sess, "/app/tasks", func(p view.TasksPage) *view.PollBar { return p.Poll })
	if got, want := taskTitles(page), []string{"Позвонить в типографию", "Продлить страховку", "Собрать чемодан"}; !slices.Equal(got, want) {
		t.Errorf("open rows = %v, want %v", got, want)
	}
	for id, want := range map[string]string{"tasks.open": "3", "tasks.done": "1", "tasks.all": "4"} {
		if got := segmentTally(t, page.Bar.Segments, id); got != want {
			t.Errorf("%s = %s, want %s", id, got, want)
		}
	}
	for _, account := range []string{"nextcloud", "radicale · vps"} {
		_, als := albumRailRow(t, page.Rail, account, "Альбомы")
		if als.Count == nil || *als.Count != 0 {
			t.Errorf("rail row «Альбомы» of %s count = %v, want 0 (albums are no tasks)", account, als.Count)
		}
	}
	_, delaRow := railRow(t, page.Rail, "Дела")
	if delaRow.Count == nil || *delaRow.Count != 4 {
		t.Errorf("rail row «Дела» count = %v, want 4", delaRow.Count)
	}
	_, list := railRow(t, page.Rail, "Combined list")
	if list.Count == nil || *list.Count != 4 {
		t.Errorf("rail row «Combined list» count = %v, want 4", list.Count)
	}
	// The navigation of Tasks counts overdue tasks alone: «Позвонить в
	// типографию» is late, the album «Друзья» with its past DUE is not.
	if nav := navRowOf(t, page.Rail.Nav, "nav.tasks"); nav.Count == nil || *nav.Count != 1 {
		t.Errorf("nav.tasks count = %v, want 1", nav.Count)
	}

	// One list of tasks: the albums of «Альбомы» are no rows and no numbers;
	// the plain tasks of «Дела» stand as they were.
	one := decode[view.TasksPage](t, h.do(get(app.listPath(t, "tasks", "als"), sess)))
	if len(one.Groups) != 0 || one.Empty == nil {
		t.Errorf("«Альбомы» as a task list: groups %d, empty %v", len(one.Groups), one.Empty)
	}
	for id, want := range map[string]string{"tasks.open": "0", "tasks.done": "0", "tasks.all": "0"} {
		if got := segmentTally(t, one.Bar.Segments, id); got != want {
			t.Errorf("one place %s = %s, want %s", id, got, want)
		}
	}
	dela := decode[view.TasksPage](t, h.do(get(app.listPath(t, "tasks", "dela"), sess)))
	if got, want := taskTitles(dela), []string{"Позвонить в типографию", "Продлить страховку", "Собрать чемодан"}; !slices.Equal(got, want) {
		t.Errorf("«Дела» open rows = %v, want %v", got, want)
	}
	for id, want := range map[string]string{"tasks.open": "3", "tasks.done": "1", "tasks.all": "4"} {
		if got := segmentTally(t, dela.Bar.Segments, id); got != want {
			t.Errorf("«Дела» %s = %s, want %s", id, got, want)
		}
	}
	rad := decode[view.TasksPage](t, h.do(get(app.listPath(t, "tasks", "albumy"), sess)))
	if len(rad.Groups) != 0 || rad.Empty == nil {
		t.Errorf("«Альбомы» of radicale · vps as a task list: groups %d, empty %v", len(rad.Groups), rad.Empty)
	}
}

// The row of the navigation: Albums, i-grid, /app/albums, between Mail and
// Duplicates; its number is the albums the session has read — none before
// anything is read, 4 once the task lists are, 0 when they hold no album.
func TestAlbumNavRowAndCount(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	// Before any list is read the row stands without a number, as its
	// neighbours do in a session that has read nothing (s-dup-6).
	contacts := decode[view.ContactsListPage](t, h.do(get("/app/contacts", sess)))
	fresh := navRowOf(t, contacts.Rail.Nav, "nav.albums")
	if fresh.Label != "Albums" || fresh.Icon != "i-grid" || fresh.Href != "/app/albums" || fresh.Method != "GET" || !fresh.Enabled || fresh.On {
		t.Errorf("nav.albums = %+v", fresh.Action)
	}
	if fresh.Count != nil {
		t.Errorf("nav.albums before any read = %v, want no number", *fresh.Count)
	}
	var ids []string
	for _, r := range contacts.Rail.Nav {
		ids = append(ids, r.ID)
	}
	mail, albums, dups := slices.Index(ids, "nav.mail"), slices.Index(ids, "nav.albums"), slices.Index(ids, "nav.duplicates")
	if albums < 0 || mail < 0 || dups < 0 || !(mail < albums && albums < dups) {
		t.Errorf("nav order = %v: Albums stands between Mail and Duplicates", ids)
	}

	// Reading the task lists puts the albums of both places into the index:
	// the number of the row is 4, and the row is on on the section's page.
	tasks := combined(t, h, sess, "/app/tasks", func(p view.TasksPage) *view.PollBar { return p.Poll })
	if nav := navRowOf(t, tasks.Rail.Nav, "nav.albums"); nav.Count == nil || *nav.Count != 4 {
		t.Errorf("nav.albums after the task poll = %v, want 4", nav.Count)
	}
	list := decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	nav := navRowOf(t, list.Rail.Nav, "nav.albums")
	if !nav.On || nav.Count == nil || *nav.Count != 4 {
		t.Errorf("nav.albums on the section = %+v, count %v", nav.Action, nav.Count)
	}

	// The first run: the lists are read and hold no album — the row says 0
	// (s-album-16).
	first := albumFixtureApp(t, false)
	empty := decode[view.AlbumsPage](t, first.h.do(get("/app/albums", first.sess)))
	if nav := navRowOf(t, empty.Rail.Nav, "nav.albums"); nav.Count == nil || *nav.Count != 0 {
		t.Errorf("nav.albums on the first run = %v, want 0", nav.Count)
	}
}

// The ticks of the albums rail are the pseudo-kind album: the combined row
// never leaves the selection empty, a place flips, and the last ticked place
// cannot be ticked off; the search over ticked collections stays well.
func TestAlbumTicksAreAPseudoKind(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	if string(sealed.KindAlbum) != "album" {
		t.Fatalf("sealed.KindAlbum = %q", sealed.KindAlbum)
	}
	toggle := func(href string) {
		t.Helper()
		rec := h.do(postForm("/app/sources/albums", sess, url.Values{"toggle": {href}}))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/app/albums" {
			t.Fatalf("toggle %s: %d %q %s", href, rec.Code, rec.Header().Get("Location"), rec.Body.String())
		}
	}
	// The rail stands on the page: its places are the collections where
	// albums lie, as the section's read knows them.
	if rec := h.do(get("/app/albums", sess)); rec.Code != http.StatusOK {
		t.Fatalf("open the section: %d %s", rec.Code, rec.Body.String())
	}
	// All places are ticked by default and nothing is stored: the combined
	// row's tick cannot empty the selection.
	toggle("/app/albums")
	if got := selected(t, h, sess, sealed.KindAlbum); len(got) != 0 {
		t.Fatalf("selection after the combined toggle = %v, want nothing stored", got)
	}
	// A place flips: «Альбомы» of radicale · vps is ticked off, nextcloud's stays.
	albumy, als := app.listPath(t, "albums", "albumy"), app.listPath(t, "albums", "als")
	toggle(albumy)
	got := selected(t, h, sess, sealed.KindAlbum)
	if len(got) != 1 || !strings.HasSuffix(got[0], " "+albumAls) {
		t.Fatalf("selection after unticking the second place = %v", got)
	}
	// The last ticked place stays ticked: unticking «Альбомы» changes nothing.
	toggle(als)
	got = selected(t, h, sess, sealed.KindAlbum)
	if len(got) != 1 || !strings.HasSuffix(got[0], " "+albumAls) {
		t.Fatalf("selection after unticking the last place = %v", got)
	}
	// The combined row ticks every place again.
	toggle("/app/albums")
	if got = selected(t, h, sess, sealed.KindAlbum); len(got) != 2 {
		t.Fatalf("selection after ticking all = %v", got)
	}
	// The stored pseudo-kind is no kind of a collection: the task lists ask
	// their own collections and go on.
	list := decode[view.TasksPage](t, h.do(get(app.listPath(t, "tasks", "dela"), sess)))
	if got, want := taskTitles(list), []string{"Позвонить в типографию", "Продлить страховку", "Собрать чемодан"}; !slices.Equal(got, want) {
		t.Errorf("task list after album ticks = %v, want %v", got, want)
	}
	rail := decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	if len(rail.Groups) != 2 {
		t.Errorf("the combined list after the ticks has %d places, want 2", len(rail.Groups))
	}
	// «Дела» holds tasks and no album: it is no place of the rail.
	if albumRailHas(rail.Rail, "nextcloud", "Дела") {
		t.Errorf("«Дела» is a place of the rail: %+v", rail.Rail.Sections)
	}
}

// The lists of the section: the combined one over the ticked places, one
// place, the first run with nothing in it, and a place that did not answer.
func TestAlbumsListStates(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	page := decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	if page.Title != "Combined album" || page.Subtitle != "2 accounts · 2 collections · 4 albums" {
		t.Errorf("combined head = %q, %q", page.Title, page.Subtitle)
	}
	if page.Empty != nil {
		t.Errorf("combined list is empty: %+v", page.Empty)
	}
	if len(page.Groups) != 2 {
		t.Fatalf("combined groups = %d, want 2: %+v", len(page.Groups), page.Groups)
	}
	groups := map[string]view.AlbumGroup{}
	for _, g := range page.Groups {
		groups[string(g.Rubric)] = g
	}
	als := groups["nextcloud · Альбомы"]
	rad := groups["radicale · vps · Альбомы"]
	if als.Count != 3 || len(als.Rows) != 3 || rad.Count != 1 || len(rad.Rows) != 1 {
		t.Fatalf("groups: «Альбомы» %+v, radicale · vps %+v", als, rad)
	}
	rows := map[string]view.AlbumRow{}
	for _, r := range als.Rows {
		rows[r.UID] = r
	}
	druzya := rows["druzya"]
	if druzya.Href != app.listPath(t, "albums", "als")+"/druzya" || druzya.Colour != "#3f6e8c" ||
		druzya.Title != "Друзья" || druzya.Materials != "15 materials" || druzya.Changed != "9 August, 15:00" ||
		druzya.Stamp != "nextcloud · Альбомы" {
		t.Errorf("row «Друзья» = %+v", druzya)
	}
	if e := rows["empty"]; e.Title != "Пустой" || e.Materials != "0 materials" || e.Href != app.listPath(t, "albums", "als")+"/empty" {
		t.Errorf("row «Пустой» = %+v", e)
	}
	if p := rows["poezdki"]; p.Title != "Поездки" || p.Materials != "1 material" || p.Colour != "#8c6239" {
		t.Errorf("row «Поездки» = %+v", p)
	}
	if row := rad.Rows[0]; row.Title != "Сканы к сборнику" || row.Materials != "1 material" || row.Changed != "7 August, 12:00" ||
		row.Stamp != "radicale · vps · Альбомы" || row.Href != app.listPath(t, "albums", "albumy")+"/komandirovka" {
		t.Errorf("row «Командировка» = %+v", row)
	}
	if len(page.Actions) != 2 || actionByID(page.Actions, "album.new") == nil || actionByID(page.Actions, "list.print") == nil {
		t.Errorf("combined actions = %+v", page.Actions)
	}
	// The rail: the combined row, the two places, the tick form and the foot.
	_, comb := railRow(t, page.Rail, "Combined album")
	if comb.Tick != view.TickOn || comb.Count == nil || *comb.Count != 4 || comb.Href != "/app/albums" {
		t.Errorf("combined rail row = %+v", comb)
	}
	_, alsRow := albumRailRow(t, page.Rail, "nextcloud", "Альбомы")
	if alsRow.Tick != view.TickOn || alsRow.Count == nil || *alsRow.Count != 3 || alsRow.Href != app.listPath(t, "albums", "als") {
		t.Errorf("«Альбомы» rail row = %+v", alsRow)
	}
	_, radRow := albumRailRow(t, page.Rail, "radicale · vps", "Альбомы")
	if radRow.Tick != view.TickOn || radRow.Count == nil || *radRow.Count != 1 || radRow.Href != app.listPath(t, "albums", "albumy") {
		t.Errorf("«Альбомы» rail row of radicale · vps = %+v", radRow)
	}
	if albumRailHas(page.Rail, "nextcloud", "Дела") {
		t.Errorf("«Дела» holds no album and is a place of the rail: %+v", page.Rail.Sections)
	}
	if page.Rail.Ticks == nil || page.Rail.Ticks.Action != "/app/sources/albums" || page.Rail.Ticks.Method != "POST" {
		t.Errorf("rail ticks = %+v", page.Rail.Ticks)
	}
	if page.Rail.Note != "2 of 2 collections ticked" {
		t.Errorf("rail note = %q", page.Rail.Note)
	}
	foot := actionByID(page.Rail.Foot, "album.new")
	if foot == nil || foot.Target != "sheet" {
		t.Errorf("rail foot New album = %+v", foot)
	}

	// One place: its own albums, its own head — New album, Print of that
	// place and the collection's «⋯» (s-album-28, note 302).
	one := decode[view.AlbumsPage](t, h.do(get(app.listPath(t, "albums", "als"), sess)))
	if one.Title != "Альбомы" || one.Subtitle != "nextcloud · Альбомы · 3 albums" {
		t.Errorf("one place head = %q, %q", one.Title, one.Subtitle)
	}
	if len(one.Groups) != 1 || one.Groups[0].Rubric != "nextcloud · Альбомы" || one.Groups[0].Count != 3 {
		t.Errorf("one place groups = %+v", one.Groups)
	}
	if len(one.Actions) != 2 || actionByID(one.Actions, "album.new") == nil || actionByID(one.Actions, "list.print") == nil {
		t.Errorf("one place actions = %+v", one.Actions)
	}
	if _, row := railRow(t, one.Rail, "Альбомы"); !row.On {
		t.Errorf("one place rail row is not on: %+v", row)
	}
	if rec := h.do(get(app.listPath(t, "albums", "kontakty"), sess)); rec.Code != http.StatusNotFound {
		t.Errorf("a book as a place of albums: %d, want 404", rec.Code)
	}

	// The first run: no albums anywhere, the head without buttons and the
	// invitation with New album and its arrow.
	fresh := albumFixtureApp(t, false)
	empty := decode[view.AlbumsPage](t, fresh.h.do(get("/app/albums", fresh.sess)))
	if empty.Title != "Combined album" || empty.Subtitle != "2 accounts · 4 collections · 0 albums" {
		t.Errorf("first run head = %q, %q", empty.Title, empty.Subtitle)
	}
	if len(empty.Actions) != 0 || len(empty.Groups) != 0 || empty.Empty == nil {
		t.Fatalf("first run: actions %d, groups %d, empty %+v", len(empty.Actions), len(empty.Groups), empty.Empty)
	}
	if !strings.Contains(string(empty.Empty.Body), "No albums yet.") || !strings.Contains(string(empty.Empty.Body), "materials stay in their collections") {
		t.Errorf("first run text = %q", empty.Empty.Body)
	}
	if len(empty.Empty.Actions) != 1 || empty.Empty.Actions[0].ID != "album.new" || !empty.Empty.Actions[0].Primary || len(empty.Empty.Actions[0].Arrow) == 0 {
		t.Errorf("first run actions = %+v", empty.Empty.Actions)
	}
	if _, row := railRow(t, empty.Rail, "Combined album"); row.Tick != view.TickOn || row.Count == nil || *row.Count != 0 {
		t.Errorf("first run combined rail row = %+v", row)
	}
	if len(empty.Rail.Sections) != 1 {
		t.Errorf("first run rail holds places: %+v", empty.Rail.Sections)
	}

	// A place that did not answer is no part of the list; and as nothing
	// says it holds an album, it is no place of the rail either.
	down := albumFixtureApp(t, true)
	down.servers["radicale · vps"].RefuseAt("REPORT", albumAlbumy, http.StatusUnauthorized, "")
	dpage := decode[view.AlbumsPage](t, down.h.do(get("/app/albums", down.sess)))
	if len(dpage.Groups) != 1 || dpage.Groups[0].Rubric != "nextcloud · Альбомы" || dpage.Groups[0].Count != 3 {
		t.Errorf("list with a place down = %+v", dpage.Groups)
	}
	if albumRailHas(dpage.Rail, "radicale · vps", "Альбомы") {
		t.Errorf("the place that did not answer stands in the rail: %+v", dpage.Rail.Sections)
	}
	if _, good := albumRailRow(t, dpage.Rail, "nextcloud", "Альбомы"); good.State != view.CollectionOK {
		t.Errorf("rail row of the place that answered = %+v", good)
	}
}

// The New album sheet: the fields, the choice of a place, the refusal under
// the name — the record is written with Carrel's field and the answer leads
// to its page — and an instance with nowhere to keep albums.
func TestAlbumNewSheetAndCreate(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	valueAls, valueDela := albumPlaceValue(t, app, "als"), albumPlaceValue(t, app, "dela")

	sheet := decode[view.AlbumNewSheet](t, h.do(get("/app/albums/new", sess)))
	if sheet.Title != "New album" || sheet.ID != "new-album-sheet" || sheet.Empty != nil || sheet.Failure != nil {
		t.Errorf("sheet head = %q, %q, empty %+v, failure %+v", sheet.Title, sheet.ID, sheet.Empty, sheet.Failure)
	}
	if len(sheet.Servers) != 2 || sheet.Servers[0].Label != "nextcloud" || !sheet.Servers[0].On || !strings.Contains(sheet.Servers[0].Href, "/app/albums/new?on=") ||
		sheet.Servers[1].Label != "radicale · vps" || sheet.Servers[1].On || !strings.Contains(sheet.Servers[1].Href, "/app/albums/new?on=") {
		t.Errorf("servers = %+v", sheet.Servers)
	}
	if len(sheet.Where) != 2 || sheet.Where[0].Label != "In a CalDAV collection" || !sheet.Where[0].On || !sheet.Where[0].Enabled ||
		sheet.Where[1].Label != "In a folder on WebDAV" || sheet.Where[1].Enabled || sheet.Where[1].Reason == "" {
		t.Errorf("where = %+v", sheet.Where)
	}
	if sheet.Rubric != "In which collection" || sheet.Into == nil || sheet.Into.Field != "into" || len(sheet.Into.Options) != 3 {
		t.Fatalf("into = %+v", sheet.Into)
	}
	if sheet.Into.Options[0].Label != "Дела" || sheet.Into.Options[0].Value != valueDela ||
		sheet.Into.Options[1].Label != "Работа" || sheet.Into.Options[2].Label != "Альбомы" || sheet.Into.Options[2].Value != valueAls {
		t.Errorf("into options = %+v", sheet.Into.Options)
	}
	// Where albums already lie is the place a new one goes to (s-album-4).
	if !strings.Contains(sheet.Into.Chosen, "into="+url.QueryEscape(valueAls)) {
		t.Errorf("into chosen = %q, want the collection where albums lie", sheet.Into.Chosen)
	}
	if name := formRowOf(sheet.Form, "name"); name == nil || !name.Focus || !name.Required || name.Kind != view.InputText {
		t.Errorf("name row = %+v", name)
	}
	if colour := formRowOf(sheet.Form, "colour"); colour == nil || len(colour.Options) == 0 || colour.Hint == "" {
		t.Errorf("colour row = %+v", colour)
	}
	if csrf := formRowOf(sheet.Form, "_csrf"); csrf == nil || csrf.Value == "" {
		t.Errorf("csrf row = %+v", csrf)
	}
	create, cancel := actionByID(sheet.Actions, "album.create"), actionByID(sheet.Actions, "album.cancel")
	if create == nil || !create.Enabled || !create.Primary || create.Method != "POST" || cancel == nil || cancel.Href != "/app/albums" {
		t.Errorf("sheet actions = %+v", sheet.Actions)
	}

	// The server refuses the write (403): the same sheet with the reason,
	// what was typed kept, and no record written.
	before := len(app.servers["nextcloud"].Paths(albumAls))
	app.servers["nextcloud"].Refuse("PUT", http.StatusForbidden, "")
	rec := h.do(postForm("/app/albums/new", sess, url.Values{"name": {"Поездка"}, "colour": {"#6b4e7a"}, "into": {valueAls}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("refused create: %d", rec.Code)
	}
	refused := decode[view.AlbumNewSheet](t, rec)
	if refused.Failure == nil || refused.Failure.Body == "" {
		t.Fatalf("a refused write left no reason: %+v", refused)
	}
	if name := formRowOf(refused.Form, "name"); name == nil || name.Value != "Поездка" {
		t.Errorf("refusal lost the typed name: %+v", name)
	}
	if len(app.servers["nextcloud"].Paths(albumAls)) != before {
		t.Errorf("a refused write made a record")
	}
	app.servers["nextcloud"].Accept("PUT")

	// A place that holds no tasks is refused by the same sheet.
	badInto := albumPlaceValue(t, app, "kontakty")
	rec = h.do(postForm("/app/albums/new", sess, url.Values{"name": {"Поездка"}, "colour": {"#6b4e7a"}, "into": {badInto}}))
	if rec.Code != http.StatusOK || decode[view.AlbumNewSheet](t, rec).Failure == nil {
		t.Errorf("a book as a place: %d", rec.Code)
	}

	// Create: a VTODO with SUMMARY and X-CARREL-ALBUM-COLOR, and the answer
	// leads to the album's page.
	rec = h.do(postForm("/app/albums/new", sess, url.Values{"name": {"Поездка"}, "colour": {"#6b4e7a"}, "into": {valueAls}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	location := rec.Header().Get("Location")
	place := app.listPath(t, "albums", "als") + "/"
	if !strings.HasPrefix(location, place) {
		t.Fatalf("Location = %q, want under %q", location, place)
	}
	uid := strings.TrimPrefix(location, place)
	body, _, ok := app.servers["nextcloud"].Object(albumAls + uid + ".ics")
	if !ok {
		t.Fatalf("no record %s on the server", albumAls+uid+".ics")
	}
	mustContain(t, unfolded(body), "SUMMARY:Поездка", "X-CARREL-ALBUM-COLOR:#6b4e7a")
	created := decode[view.AlbumPage](t, h.do(get(location, sess)))
	if created.Title != "Поездка" || created.Subtitle != "album · 0 materials" || created.Colour != "#6b4e7a" || created.Empty == nil {
		t.Errorf("created album page = %+v", created)
	}
	list := decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	if list.Subtitle != "2 accounts · 2 collections · 5 albums" {
		t.Errorf("list after the create = %q", list.Subtitle)
	}

	// An album made in «Дела» makes that collection a place of the rail.
	rec = h.do(postForm("/app/albums/new", sess, url.Values{"name": {"Отпуск"}, "colour": {"#4a6b52"}, "into": {valueDela}}))
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), app.listPath(t, "albums", "dela")+"/") {
		t.Fatalf("create in «Дела»: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	list = decode[view.AlbumsPage](t, h.do(get("/app/albums", sess)))
	if list.Subtitle != "2 accounts · 3 collections · 6 albums" {
		t.Errorf("list after the create in «Дела» = %q", list.Subtitle)
	}
	if _, row := albumRailRow(t, list.Rail, "nextcloud", "Дела"); row.Count == nil || *row.Count != 1 || row.Tick != view.TickOn {
		t.Errorf("«Дела» rail row after the create = %+v", row)
	}

	// Nowhere to keep an album (s-album-22).
	nowhere := albumNowhereApp(t)
	ns := decode[view.AlbumNewSheet](t, nowhere.h.do(get("/app/albums/new", nowhere.sess)))
	if ns.Empty == nil || !strings.Contains(string(ns.Empty.Body), "There is nowhere to keep albums") || ns.Rubric != "" || len(ns.Servers) != 0 {
		t.Errorf("nowhere sheet = %+v", ns)
	}
	connect, cancel := actionByID(ns.Actions, "album.connect"), actionByID(ns.Actions, "album.cancel")
	if connect == nil || !connect.Primary || !connect.Enabled || connect.Href != "/app/settings/connections/new" || cancel == nil {
		t.Errorf("nowhere actions = %+v", ns.Actions)
	}
}

// The album's page: its materials of all six kinds, the three views, the
// paper by date, the empty album, the new fanout of ?again=1 and the 404s.
func TestAlbumPageMaterialsAndViews(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	href := app.listPath(t, "albums", "als") + "/druzya"
	page := albumReady(t, app, href)
	if page.Title != "Друзья" || page.Subtitle != "album · 15 materials" || page.Place != "nextcloud · Альбомы" || page.Colour != "#3f6e8c" {
		t.Errorf("head = %q, %q, %q, %q", page.Title, page.Subtitle, page.Place, page.Colour)
	}
	if page.Poll == nil || page.Poll.Running {
		t.Errorf("poll = %+v", page.Poll)
	}
	if page.Empty != nil {
		t.Errorf("empty notice with 15 materials: %+v", page.Empty)
	}
	add, edit, print := actionByID(page.Actions, "album.add"), actionByID(page.Actions, "album.edit"), actionByID(page.Actions, "album.print")
	if add == nil || !add.Enabled || add.Reason != "" || !add.Primary || add.Target != "sheet" || add.Href != href+"/add" || len(add.Arrow) != 6 {
		t.Errorf("Add = %+v", add)
	}
	if edit == nil || !edit.Enabled || edit.Reason != "" || edit.Target != "sheet" || edit.Href != href+"/edit" {
		t.Errorf("Edit = %+v", edit)
	}
	if print == nil || !print.Enabled || print.Href != href+"?print=1" {
		t.Errorf("Print = %+v", print)
	}
	var menu []string
	onMenu := map[string]bool{"album.arrange": true, "album.move": true, "album.copy": true, "album.delete": true}
	for _, m := range page.Menu {
		menu = append(menu, m.ID)
		// Export .ics and Publish a link come in a later step: off with
		// their reasons; the rest of the menu is on (step 2).
		if m.Enabled != onMenu[m.ID] || (m.Enabled && m.Reason != "") || (!m.Enabled && m.Reason == "") {
			t.Errorf("menu item %s = %+v", m.ID, m)
		}
	}
	if want := []string{"album.arrange", "album.move", "album.copy", "album.export", "publish", "album.delete"}; !slices.Equal(menu, want) {
		t.Errorf("menu = %v, want %v", menu, want)
	}
	if last := page.Menu[len(page.Menu)-1]; !last.Separator {
		t.Errorf("Delete album is not past the line: %+v", last)
	}
	if len(page.View) != 3 || page.View[0].ID != "album.view.board" || !page.View[0].On || page.View[1].On || page.View[2].On {
		t.Errorf("view segments = %+v", page.View)
	}
	if page.Board == nil || page.Mosaic != nil || page.Date != nil {
		t.Fatalf("board page = board %v, mosaic %v, date %v", page.Board != nil, page.Mosaic != nil, page.Date != nil)
	}
	// The board: a card a kind, in the frame's order, with the full count;
	// Files has more than the three faces and says «Show all».
	wantTitles := []string{"People", "Events", "Tasks", "Notes", "Files", "Mail"}
	wantIcons := []string{"i-con", "i-cal", "i-task", "i-note", "i-file", "i-mail"}
	wantCounts := []int{3, 2, 2, 2, 4, 2}
	if len(page.Board.Cards) != len(wantTitles) {
		t.Fatalf("board cards = %d, want %d: %+v", len(page.Board.Cards), len(wantTitles), page.Board.Cards)
	}
	var cards []view.AlbumBoardCard
	for i, c := range page.Board.Cards {
		if string(c.Title) != wantTitles[i] || c.Icon != wantIcons[i] || c.Count != wantCounts[i] {
			t.Errorf("card %d = %q %q %d, want %q %q %d", i, c.Title, c.Icon, c.Count, wantTitles[i], wantIcons[i], wantCounts[i])
		}
		if i != 4 && c.More != nil {
			t.Errorf("card %q has Show all with %d materials", c.Title, c.Count)
		}
		cards = append(cards, c)
	}
	if more := cards[4].More; more == nil || more.Label != "Show all" || !strings.Contains(more.Href, "view=date") || !strings.Contains(more.Href, "kind=files") {
		t.Errorf("Files Show all = %+v", more)
	}
	if len(cards[3].Items) != 2 || cards[3].Items[0].Title != "Заметка со встречи 10.08" || cards[3].Items[1].Title != "Что почитать про CRDT" {
		t.Errorf("Notes faces = %+v", cards[3].Items)
	}
	if len(cards[0].Items) != 3 || cards[0].Items[0].Title != "Алексей Смирнов" || cards[0].Items[0].Avatar == nil ||
		!strings.Contains(string(cards[0].Items[0].Detail), "555-31-08") || !strings.Contains(string(cards[0].Items[0].Detail), "ИП Смирнов") ||
		cards[0].Items[1].Title != "Анна Ковалёва" || !strings.Contains(string(cards[0].Items[1].Detail), "445-10-88") ||
		cards[0].Items[2].Title != "Артём Белов" || !strings.Contains(string(cards[0].Items[2].Detail), "114-22-05") {
		t.Errorf("People face = %+v", cards[0].Items)
	}
	if len(cards[1].Items) != 2 || cards[1].Items[0].Title != "Ретро спринта" || cards[1].Items[0].Day != "15" || cards[1].Items[0].Month != "Aug" ||
		!strings.Contains(string(cards[1].Items[0].Detail), "11:30") || !strings.Contains(string(cards[1].Items[0].Detail), "6 attendees") ||
		cards[1].Items[1].Title != "Синк-ап по релизу" || cards[1].Items[1].Day != "12" || !strings.Contains(string(cards[1].Items[1].Detail), "4 attendees") {
		t.Errorf("Events face = %+v", cards[1].Items)
	}
	var taskNames []string
	for _, it := range cards[2].Items {
		taskNames = append(taskNames, string(it.Title))
	}
	slices.Sort(taskNames)
	if !slices.Equal(taskNames, []string{"Продлить страховку", "Собрать чемодан"}) {
		t.Errorf("Tasks faces = %v", taskNames)
	}
	var fileNames []string
	for _, it := range cards[4].Items {
		fileNames = append(fileNames, string(it.Title))
		if it.Thumb == nil {
			t.Errorf("file %q has no thumb: %+v", it.Title, it)
		}
	}
	slices.Sort(fileNames)
	if !slices.Equal(fileNames, []string{"объект-1.jpg", "отчёт-июль.pdf", "плакат.png"}) {
		t.Errorf("Files faces = %v", fileNames)
	}
	for _, it := range cards[4].Items {
		switch it.Title {
		case "плакат.png", "объект-1.jpg":
			if !it.Fill || it.Thumb == nil || it.Thumb.Href == "" || !strings.Contains(string(it.Detail), "Сканы") {
				t.Errorf("picture face = %+v", it)
			}
		case "отчёт-июль.pdf":
			if it.Fill || it.Thumb == nil || !strings.Contains(string(it.Detail), "Сканы") {
				t.Errorf("document face = %+v", it)
			}
		}
	}
	if len(cards[5].Items) != 2 || !cards[5].Items[0].Letter || cards[5].Items[0].Kind != "" ||
		cards[5].Items[0].From != "Анна Ковалёва" || cards[5].Items[0].Topic != "Вёрстка сборника: правки и встреча в четверг" || cards[5].Items[0].Date == "" ||
		cards[5].Items[1].From != "Пётр Смирнов" || cards[5].Items[1].Topic != "Смета по второму этапу" {
		t.Errorf("Mail faces = %+v", cards[5].Items)
	}

	// The mosaic: a tile a material in the album's own order; the picture
	// fills its tile, the rest stand in half.
	mosaic := decode[view.AlbumPage](t, h.do(get(href+"?view=mosaic", sess)))
	if mosaic.Mosaic == nil || len(mosaic.Mosaic.Tiles) != 15 || mosaic.Board != nil || mosaic.Date != nil {
		t.Fatalf("mosaic = %+v", mosaic.Mosaic)
	}
	wantTileIcons := []string{"i-file", "i-user", "i-user", "i-user", "i-mail", "i-cal", "i-note", "i-task", "i-file", "i-file", "i-file", "i-task", "i-cal", "i-mail", "i-note"}
	wantHalf := []bool{false, false, false, false, false, false, false, false, false, true, true, false, false, false, false}
	// A letter's face carries the sender and the topic, not a Title (s-album-2).
	wantTileTitles := []string{"объект-1.jpg", "Анна Ковалёва", "Артём Белов", "Алексей Смирнов", "",
		"Синк-ап по релизу", "Заметка со встречи 10.08", "Собрать чемодан", "плакат.png", "отчёт-июль.pdf", "Сканы",
		"Продлить страховку", "Ретро спринта", "", "Что почитать про CRDT"}
	for i, tile := range mosaic.Mosaic.Tiles {
		if tile.Icon != wantTileIcons[i] || tile.Half != wantHalf[i] || string(tile.Item.Title) != wantTileTitles[i] {
			t.Errorf("tile %d = %q half=%v %q, want %q %v %q", i, tile.Icon, tile.Half, tile.Item.Title, wantTileIcons[i], wantHalf[i], wantTileTitles[i])
		}
	}
	if l := mosaic.Mosaic.Tiles[4].Item; !l.Letter || l.From != "Анна Ковалёва" || l.Topic != "Вёрстка сборника: правки и встреча в четверг" || l.Date == "" {
		t.Errorf("letter tile = %+v", l)
	}
	if l := mosaic.Mosaic.Tiles[13].Item; !l.Letter || l.From != "Пётр Смирнов" || l.Topic != "Смета по второму этапу" || l.Date == "" {
		t.Errorf("second letter tile = %+v", l)
	}

	// By date: the bar with the kinds and their counts, the rows by months.
	date := decode[view.AlbumPage](t, h.do(get(href+"?view=date", sess)))
	if date.Date == nil || date.Board != nil || date.Mosaic != nil {
		t.Fatalf("date page = %+v", date.Date)
	}
	wantTally := map[string]string{"album.kind.all": "15", "album.kind.contacts": "3", "album.kind.events": "2",
		"album.kind.tasks": "2", "album.kind.notes": "2", "album.kind.files": "4", "album.kind.mail": "2"}
	for id, want := range wantTally {
		if got := segmentTally(t, date.Date.Bar.Segments, id); got != want {
			t.Errorf("%s = %s, want %s", id, got, want)
		}
	}
	if all := actionByID(date.Date.Bar.Segments, "album.kind.all"); all == nil || !all.On {
		t.Errorf("All segment = %+v", all)
	}
	var rubrics []string
	total := 0
	for _, g := range date.Date.Groups {
		rubrics = append(rubrics, string(g.Rubric))
		total += len(g.Rows)
		if g.Count != len(g.Rows) {
			t.Errorf("group %q count %d with %d rows", g.Rubric, g.Count, len(g.Rows))
		}
		for _, r := range g.Rows {
			if r.Stamp == "" || r.Colour == "" {
				t.Errorf("row %q = %+v", r.Title, r)
			}
			// A folder's server names no last-modified: the material stands
			// without a date, as the timeline's undated do.
			if (string(g.Rubric) == "Without a date") != (r.When == "") {
				t.Errorf("row %q rubric %q when %q", r.Title, g.Rubric, r.When)
			}
			switch r.Title {
			case "Вёрстка сборника: правки и встреча в четверг":
				if !r.Letter || r.Kind != "" || r.Detail != "from Анна Ковалёва" || r.Stamp != "home · Inbox" {
					t.Errorf("letter row = %+v", r)
				}
			case "Смета по второму этапу":
				if !r.Letter || r.Detail != "from Пётр Смирнов" || r.Stamp != "home · Inbox" {
					t.Errorf("second letter row = %+v", r)
				}
			case "Собрать чемодан", "Продлить страховку":
				if r.Done || r.Detail != "not done" {
					t.Errorf("task row = %+v", r)
				}
			case "Сканы":
				if r.When != "12 Jul" || r.Detail != "folder · 3 items" {
					t.Errorf("folder row = %+v", r)
				}
			}
		}
	}
	if total != 15 || !slices.Contains(rubrics, "September 2026") || !slices.Contains(rubrics, "August 2026") || !slices.Contains(rubrics, "July 2026") {
		t.Errorf("date groups = %v with %d rows", rubrics, total)
	}
	notes := decode[view.AlbumPage](t, h.do(get(href+"?view=date&kind=notes", sess)))
	nrows := 0
	for _, g := range notes.Date.Groups {
		nrows += len(g.Rows)
		for _, r := range g.Rows {
			if r.Kind != view.KindNote {
				t.Errorf("kind=notes shows %q of kind %q", r.Title, r.Kind)
			}
		}
	}
	if nrows != 2 || actionByID(notes.Date.Bar.Segments, "album.kind.notes") == nil || !actionByID(notes.Date.Bar.Segments, "album.kind.notes").On {
		t.Errorf("kind=notes rows = %d", nrows)
	}
	sifted := decode[view.AlbumPage](t, h.do(get(href+"?view=date&filter=анна", sess)))
	srows := 0
	for _, g := range sifted.Date.Groups {
		srows += len(g.Rows)
	}
	if srows != 2 {
		t.Errorf("filter «анна» rows = %d, want 2 (the card and the letter)", srows)
	}

	// The paper of the album is its list by date, with the head, what
	// answered and the foot.
	paper := decode[view.AlbumPage](t, h.do(get(href+"?print=1", sess)))
	src := string(paper.Print.Sources)
	if paper.Date == nil || !paper.Print.Paper || paper.Print.Heading != "Друзья · 15 materials" ||
		!strings.Contains(src, "nextcloud · ") || !strings.Contains(src, "Альбомы") ||
		!strings.Contains(src, "home · Inbox") || !strings.Contains(src, "sftpgo · vps · Files") ||
		!strings.HasPrefix(string(paper.Print.Foot), "Carrel · album · Друзья · captured ") ||
		!strings.HasSuffix(string(paper.Print.Foot), "15 of 15 shown") {
		t.Errorf("paper = %+v", paper.Print)
	}

	// The empty album: the notice with Add on, the head without Add.
	emptyHref := app.listPath(t, "albums", "als") + "/empty"
	empty := decode[view.AlbumPage](t, h.do(get(emptyHref, sess)))
	if empty.Title != "Пустой" || empty.Subtitle != "album · 0 materials" || empty.Poll != nil || empty.Empty == nil {
		t.Fatalf("empty album = %q, %q, poll %+v, empty %+v", empty.Title, empty.Subtitle, empty.Poll, empty.Empty)
	}
	if empty.Empty.Body != "No materials in this album yet." || len(empty.Empty.Actions) != 1 {
		t.Errorf("empty notice = %+v", empty.Empty)
	}
	if a := empty.Empty.Actions[0]; a.ID != "album.add" || !a.Enabled || a.Reason != "" || len(a.Arrow) == 0 {
		t.Errorf("empty Add = %+v", a)
	}
	if actionByID(empty.Actions, "album.add") != nil || actionByID(empty.Actions, "album.edit") == nil || actionByID(empty.Actions, "album.print") == nil {
		t.Errorf("empty head actions = %+v", empty.Actions)
	}

	// 404: a task without Carrel's field, a foreign UID, and a place that
	// does not hold tasks.
	for _, path := range []string{
		app.listPath(t, "albums", "als") + "/t1",
		app.listPath(t, "albums", "als") + "/nope",
		app.listPath(t, "albums", "dela") + "/t1",
		app.listPath(t, "albums", "kontakty") + "/card1",
	} {
		if rec := h.do(get(path, sess)); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, rec.Code)
		}
	}

	// ?again=1 asks the servers anew: the material changed on the server
	// stands on the page after it, while the plain address keeps the
	// snapshot it had.
	changed := "BEGIN:VEVENT\nUID:ev1\nDTSTAMP:20260805T090000Z\nDTSTART:20260815T080000Z\nDTEND:20260806T090000Z\nSUMMARY:Ретро спринта перенесено\nLOCATION:Переговорная 3\nEND:VEVENT"
	app.servers["nextcloud"].Seed(albumLichnyj+"ev1.ics", ics(changed))
	kept := decode[view.AlbumPage](t, h.do(get(href, sess)))
	if got := boardTitles(kept); !slices.Contains(got, "Ретро спринта") {
		t.Errorf("plain address reread the server: %v", got)
	}
	again := albumAgain(t, app, href)
	if got := boardTitles(again); !slices.Contains(got, "Ретро спринта перенесено") || slices.Contains(got, "Ретро спринта") {
		t.Errorf("?again=1 page = %v", got)
	}
}

// The Columns of an album's list by date (s-album-3): the menu posts to the
// album's own address, the choice is this browser's, and the answer is the
// album's page with its query kept.
func TestAlbumDateColumns(t *testing.T) {
	app := albumFixtureApp(t, true)
	h, sess := app.h, app.sess
	href := app.listPath(t, "albums", "als") + "/druzya"
	page := albumReady(t, app, href+"?view=date")
	if page.Date == nil || page.Date.Bar.Columns == nil {
		t.Fatalf("the list by date has no Columns: %+v", page.Date)
	}
	menu := page.Date.Bar.Columns
	if got := formPath(menu); got != href+"/columns" {
		t.Errorf("the menu posts to %q, want %q", got, href+"/columns")
	}
	if got := columnsOn(menu); strings.Join(got, " ") != "title date kind source" {
		t.Errorf("columns on by default = %q", got)
	}
	back, cookie := postColumns(t, h, sess, href+"/columns?view=date&kind=notes", []string{"date", "source"})
	if back != href+"?view=date&kind=notes" || len(cookie) != 1 || cookie[0].Name != "carrel_cols_albums" {
		t.Fatalf("the choice leads to %q with %+v", back, cookie)
	}
	req := get(href+"?view=date", sess)
	for _, c := range cookie {
		req.AddCookie(c)
	}
	after := decode[view.AlbumPage](t, h.do(req))
	if after.Date == nil || after.Date.Bar.Columns == nil {
		t.Fatalf("the list by date after the choice: %+v", after.Date)
	}
	if got := columnsOn(after.Date.Bar.Columns); strings.Join(got, " ") != "title date source" {
		t.Errorf("columns on after the choice = %q, want title date source", got)
	}
}

func boardTitles(p view.AlbumPage) []string {
	var out []string
	if p.Board == nil {
		return out
	}
	for _, c := range p.Board.Cards {
		for _, it := range c.Items {
			out = append(out, string(it.Title))
		}
	}
	return out
}

// The head of one place (s-album-28, note 302): New album, Print of that
// place and the collection's «⋯» — Rename and colour, Move and Copy to
// another server, Delete on the server…, each sheet leading back to the
// place's list. The paper of one place is the same paper as the combined
// list's, its own albums alone.
func TestAlbumPlaceHeadIsTheFrame(t *testing.T) {
	app := albumFixtureApp(t, true)
	place := app.listPath(t, "albums", "als")
	page := decode[view.AlbumsPage](t, app.h.do(get(place, app.sess)))
	if len(page.Actions) != 2 {
		t.Fatalf("one place actions = %+v", page.Actions)
	}
	if a := actionByID(page.Actions, "album.new"); a == nil || !a.Primary || a.Icon != "i-plus" {
		t.Errorf("New album = %+v", a)
	}
	if pr := actionByID(page.Actions, "list.print"); pr == nil || pr.Href != place+"?print=1" || pr.Icon != "i-print" || pr.Method != "GET" || !pr.Enabled {
		t.Errorf("Print = %+v", pr)
	}
	var ids []string
	for _, m := range page.Menu {
		ids = append(ids, m.ID)
	}
	if want := []string{"collection.rename", "collection.move", "collection.copy", "collection.delete"}; !slices.Equal(ids, want) {
		t.Fatalf("collection menu = %v, want %v", ids, want)
	}
	account, col, _ := strings.Cut(strings.TrimPrefix(place, "/app/albums/"), "/")
	col, _ = url.PathUnescape(col)
	wantPath := map[string]string{
		"collection.rename": "/app/collections/rename",
		"collection.move":   "/app/collections/move",
		"collection.copy":   "/app/collections/move",
		"collection.delete": "/app/collections/delete",
	}
	wantIcon := map[string]string{
		"collection.rename": "i-pencil",
		"collection.move":   "i-move",
		"collection.copy":   "i-dup",
		"collection.delete": "i-trash",
	}
	for _, m := range page.Menu {
		u, err := url.Parse(m.Href)
		if err != nil || u.Path != wantPath[m.ID] || m.Method != "GET" || !m.Enabled || m.Icon != wantIcon[m.ID] {
			t.Errorf("menu item %s = %+v (%v)", m.ID, m.Action, err)
			continue
		}
		q := u.Query()
		if q.Get("a") != account || q.Get("c") != col || q.Get("back") != place {
			t.Errorf("menu item %s query = %v, want a=%s c=%s back=%s", m.ID, q, account, col, place)
		}
	}
	last := page.Menu[len(page.Menu)-1]
	if !last.Separator || !last.Danger || last.Label != "Delete on the server…" {
		t.Errorf("Delete on the server… = %+v", last)
	}
	if page.Menu[0].Label != "Rename and colour" || page.Menu[1].Label != "Move to another server" || page.Menu[2].Label != "Copy to another server" {
		t.Errorf("collection menu labels = %q, %q, %q", page.Menu[0].Label, page.Menu[1].Label, page.Menu[2].Label)
	}
	if page.Print.Heading != "Albums · Альбомы" || page.Print.Sources != "nextcloud · Альбомы" ||
		!strings.Contains(string(page.Print.Foot), "Carrel · albums · 3 albums") || !strings.Contains(string(page.Print.Foot), "3 of 3 shown") {
		t.Errorf("one place paper = %+v", page.Print)
	}
	paper := decode[view.AlbumsPage](t, app.h.do(get(place+"?print=1", app.sess)))
	if !paper.Print.Paper || paper.Print.Heading != "Albums · Альбомы" || len(paper.Groups) != 1 {
		t.Errorf("one place on paper = %+v", paper.Print)
	}
}
