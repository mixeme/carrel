package web_test

// The profile the review of 30.11.2026 asks for (server.md: «Профилирование
// до оптимизаций»): big books and calendars, the combined lists and search,
// import, export and the walks of file collections — what they cost in DAV
// requests, time and allocations. These numbers are the baseline an
// optimization must beat; nothing here is tuned itself.
//
//	go test ./internal/web/ -run=^$ -bench=Profile -benchmem
//
// Every run reports dav-reqs/op — the requests the server made to the
// world's DAV server (davtest.Requests) per operation — beside the usual
// ns/op and allocs/op. The flows that read (a list and its poll, a search,
// an import) measure the whole cycle, so the count is the read's; a zip or
// an export measures what it asks of the server behind it.
//
// The import and the export grow the book they write to — run them with
// -benchtime=3x or so, and read the numbers as one-shot costs.

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
	"github.com/emersion/go-webdav/caldav"
	"github.com/emersion/go-webdav/carddav"
)

// The sizes of the worlds: a book and a calendar of two thousand records —
// a person's own address book and calendar, not a toy — a tree of a thousand
// files, and a file or a record set of five hundred in an operation that
// takes or hands over many at once.
const (
	profileBook = 2000
	profileCal  = 2000
	profileTree = 1000
	profileTake = 500
	profileZip  = 200
)

// profileCard is one card of a person of the set.
func profileCard(i int) string {
	return fmt.Sprintf("BEGIN:VCARD\r\nVERSION:3.0\r\nUID:p%d\r\nFN:Person %d\r\n"+
		"N:%d;Person;;;\r\nEMAIL:p%d@example.org\r\nTEL:+1 555 010%d\r\n"+
		"ORG:Workshop %d\r\nTITLE:Tester\r\nBDAY:1980-01-%02d\r\n"+
		"CATEGORIES:work,set\r\nREV:20260101T100000Z\r\nEND:VCARD\r\n",
		i, i, i, i, i%10, i%50, 1+i%28)
}

// profileEvent is one event of the set, in its own VCALENDAR — go-ical
// answers 500 to a document whose top level is not VCALENDAR, and a world
// that seeded a bare VEVENT measured the error page.
func profileEvent(i int) string {
	day := 1 + i%28
	return fmt.Sprintf("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-://Carrel//test//EN\r\n"+
		"BEGIN:VEVENT\r\nUID:e%d\r\nDTSTAMP:20260101T000000Z\r\n"+
		"SUMMARY:Meeting %d\r\nDTSTART;TZID=Europe/Berlin:202603%02dT090000\r\n"+
		"DTEND;TZID=Europe/Berlin:202603%02dT100000\r\n"+
		"LOCATION:Room %d\r\nATTENDEE:mailto:p%d@example.org\r\nEND:VEVENT\r\n"+
		"END:VCALENDAR\r\n",
		i, i, day, day, i%20, i)
}

// profileTask is one task of the set: its due day is a month gone by, so the
// nav's Tasks number counts it as late (overdueCount).
func profileTask(i int) string {
	day := 1 + i%28
	return fmt.Sprintf("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-://Carrel//test//EN\r\n"+
		"BEGIN:VTODO\r\nUID:t%d\r\nDTSTAMP:20260101T000000Z\r\n"+
		"SUMMARY:Task %d\r\nDUE;VALUE=DATE:202603%02d\r\n"+
		"STATUS:NEEDS-ACTION\r\nEND:VTODO\r\n"+
		"END:VCALENDAR\r\n",
		i, i, day)
}

// profileBookWorld is a book of n cards on its own server, connected and
// ticked as a person's is.
func profileBookWorld(b *testing.B, n int) (davFixture, *davtest.Server) {
	b.Helper()
	srv := davtest.New(b)
	srv.Login, srv.Password = "alice", "secret"
	book := davtest.AddressBookHome + "people/"
	srv.AddAddressBook(carddav.AddressBook{Path: book, Name: "People"})
	for i := range n {
		srv.Seed(fmt.Sprintf("%s%d.vcf", book, i), profileCard(i))
	}
	f := connectFixture(b, srv, book, nil)
	// A world does in a second what a person does in an hour (SetPatience):
	// the measurement must not race the session's rate buckets — its poll
	// loop alone walks past them many times over.
	f.h.srv.SetPatience()
	tickRail(b, f.h, f.sess, "contacts", f.path("contacts"))
	return f, srv
}

// profileCalWorld is a calendar of n events, connected and ticked.
func profileCalWorld(b *testing.B, n int) (davFixture, *davtest.Server) {
	b.Helper()
	srv := davtest.New(b)
	srv.Login, srv.Password = "alice", "secret"
	cal := davtest.CalendarHome + "work/"
	srv.AddCalendar(caldav.Calendar{Path: cal, Name: "Work"})
	for i := range n {
		srv.Seed(fmt.Sprintf("%s%d.ics", cal, i), profileEvent(i))
	}
	f := connectFixture(b, srv, cal, nil)
	f.h.srv.SetPatience()
	// The events are of March 2026; the screens read that month as now, so
	// the window a page opens is not an empty one (SetClock).
	f.h.srv.SetClock(time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC))
	tickRail(b, f.h, f.sess, "calendar", f.path("calendar"))
	return f, srv
}

// profileTaskWorld is a list of n tasks on its own server, connected and
// ticked as a person's is.
func profileTaskWorld(b *testing.B, n int) (davFixture, *davtest.Server) {
	b.Helper()
	srv := davtest.New(b)
	srv.Login, srv.Password = "alice", "secret"
	list := davtest.CalendarHome + "work/"
	srv.AddCalendar(caldav.Calendar{Path: list, Name: "Work"})
	for i := range n {
		srv.Seed(fmt.Sprintf("%s%d.ics", list, i), profileTask(i))
	}
	f := connectFixture(b, srv, list, nil)
	f.h.srv.SetPatience()
	f.h.srv.SetClock(time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC))
	tickRail(b, f.h, f.sess, "tasks", f.path("tasks"))
	return f, srv
}

// profileFilesWorld is a storage of n files spread over folders three deep.
func profileFilesWorld(b *testing.B, n int) (davFixture, *davtest.Server) {
	b.Helper()
	srv := davtest.New(b)
	srv.Login, srv.Password = "alice", "secret"
	for i := range n {
		folder := fmt.Sprintf("%s%02d/%02d/", filesDocs, i%40, i%10)
		srv.SeedFolder(folder)
		srv.SeedFile(fmt.Sprintf("%sfile-%04d.txt", folder, i), strings.Repeat("x", 64))
	}
	f := connectFixture(b, srv, filesDocs, nil)
	f.h.srv.SetPatience()
	docs := sealed.Collection{AccountID: f.id, Path: filesDocs, Name: "Docs", Kinds: []view.Kind{view.KindFile}}
	tickAll(b, f.h, f.sess, docs)
	return f, srv
}

// davReqs is how many requests the world's server has seen.
func davReqs(srv *davtest.Server) float64 { return float64(len(srv.Requests())) }

// profileAction finds the address of an action by its ID.
func profileAction(t testing.TB, actions []view.Action, id string) string {
	t.Helper()
	for _, a := range actions {
		if a.ID == id {
			return a.Href
		}
	}
	t.Fatalf("no action %q in %+v", id, actions)
	return ""
}

// BenchmarkProfileBookList reads a big address book through the combined
// list: the page and the poll that reads the book (Dav3-список и его чтение).
func BenchmarkProfileBookList(b *testing.B) {
	f, srv := profileBookWorld(b, profileBook)
	list := f.path("contacts")
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		page := decode[view.ContactsListPage](b, f.h.do(get("/app/contacts", f.sess)))
		if page.Poll != nil && page.Poll.TaskID != "" {
			waitPoll(b, f.h, f.sess, page.Poll.TaskID, nil)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
	_ = list
}

// BenchmarkProfileSearch searches the big book (сводный поиск).
func BenchmarkProfileSearch(b *testing.B) {
	f, srv := profileBookWorld(b, profileBook)
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		page := decode[view.SearchPage](b, f.h.do(get("/app/search?q=Person", f.sess)))
		if page.Poll.TaskID != "" {
			waitPoll(b, f.h, f.sess, page.Poll.TaskID, nil)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileCalendarList reads a big calendar the same way (список
// календаря и его чтение).
func BenchmarkProfileCalendarList(b *testing.B) {
	f, srv := profileCalWorld(b, profileCal)
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		page := decode[view.AgendaPage](b, f.h.do(get(f.path("calendar")+"?view=month", f.sess)))
		if page.Poll != nil && page.Poll.TaskID != "" {
			waitPoll(b, f.h, f.sess, page.Poll.TaskID, nil)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileTaskList reads a big task list the same way (список задач
// и его чтение) — with the nav's Tasks number, which counts the late ones
// of every ticked list (overdueCount).
func BenchmarkProfileTaskList(b *testing.B) {
	f, srv := profileTaskWorld(b, profileCal)
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		page := decode[view.TasksPage](b, f.h.do(get(f.path("tasks"), f.sess)))
		if page.Poll != nil && page.Poll.TaskID != "" {
			waitPoll(b, f.h, f.sess, page.Poll.TaskID, nil)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileImport takes a file of many cards through the wizard:
// the preview and the write (импорт). Every pass takes its own records —
// the same ones would answer «already here» and write nothing.
func BenchmarkProfileImport(b *testing.B) {
	f, srv := profileBookWorld(b, profileBook)
	b.ResetTimer()
	before := davReqs(srv)
	for i := 0; b.Loop(); i++ {
		var cards strings.Builder
		for j := range profileTake {
			cards.WriteString(profileCard(profileBook + i*profileTake + j))
		}
		page := decode[view.ImportPage](b, f.h.do(get(f.path("contacts")+"/import", f.sess)))
		page = decode[view.ImportPage](b, f.h.do(importRequest(
			profileAction(b, page.Actions, "import.choose"), f.sess, false, "set.vcf", []byte(cards.String()))))
		decode[view.ImportPage](b, f.h.do(postForm(
			profileAction(b, page.Actions, "import.run"), f.sess, url.Values{})))
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileExport hands over the whole book as one .vcf (экспорт).
func BenchmarkProfileExport(b *testing.B) {
	f, srv := profileBookWorld(b, profileBook)
	page := decode[view.ContactsListPage](b, f.h.do(get("/app/contacts", f.sess)))
	if page.Poll != nil && page.Poll.TaskID != "" {
		waitPoll(b, f.h, f.sess, page.Poll.TaskID, nil)
	}
	href := profileAction(b, page.Bar.Actions, "collection.export")
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		if rec := f.h.do(get(href, f.sess)); rec.Code != http.StatusOK {
			b.Fatalf("export: %d", rec.Code)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileFolderZip streams a folder of many files as one zip
// (архив папки): the folder's page names its download, and the download
// walks the folder and writes the zip.
func BenchmarkProfileFolderZip(b *testing.B) {
	f, srv := profileFilesWorld(b, profileZip)
	folder := "/app/files/" + f.id + "/" + url.PathEscape(filesDocs) + "/" +
		url.PathEscape("00") + "/" + url.PathEscape("00") + "/"
	page := decode[view.FilesPage](b, f.h.do(get(folder, f.sess)))
	href := profileAction(b, page.Bar.Actions, "file.download")
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		if rec := f.h.do(postForm(href, f.sess, url.Values{})); rec.Code != http.StatusOK {
			b.Fatalf("zip: %d", rec.Code)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}

// BenchmarkProfileFilesTree walks a wide tree of folders: the page of the
// storage with its tree and the listing (обход файлового хранилища).
func BenchmarkProfileFilesTree(b *testing.B) {
	f, srv := profileFilesWorld(b, profileTree)
	at := "/app/files/" + f.id + "/" + url.PathEscape(filesDocs) + "/"
	b.ResetTimer()
	before := davReqs(srv)
	for b.Loop() {
		if rec := f.h.do(get(at, f.sess)); rec.Code != http.StatusOK {
			b.Fatalf("files: %d", rec.Code)
		}
	}
	b.ReportMetric((davReqs(srv)-before)/float64(b.N), "dav-reqs/op")
}
