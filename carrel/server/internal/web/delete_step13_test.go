package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/internal/davtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// attachTwoCalendars is one server with two calendars of tasks, the event
// e2 in both, and the attachment folder — the ground of finding 22: a record
// whose copy lives in another calendar and whose file is ticked on the sheet.
func attachTwoCalendars(t *testing.T) (davFixture, string) {
	t.Helper()
	srv := davtest.New(t)
	srv.Login, srv.Password = "alice", "secret"
	work := davtest.CalendarHome + "work/"
	other := davtest.CalendarHome + "other/"
	srv.AddCalendar(caldav.Calendar{Path: work, Name: "Work"})
	srv.AddCalendar(caldav.Calendar{Path: other, Name: "Other"})
	body := attachEvent("e2", "Review", "")
	srv.Seed(work+"e2.ics", body)
	srv.Seed(other+"e2.ics", body)
	srv.SeedFolder(attachFiles)
	srv.SeedFile(attachFiles+"carrel/agenda.pdf", "%PDF agenda")
	f := connectFixture(t, srv, work, nil)
	editBlob(t, f.h, f.sess, func(b *sealed.Blob) {
		b.Collections = append(b.Collections, sealed.Collection{
			AccountID: f.id, Path: attachFiles, Name: "Docs", Kinds: []view.Kind{view.KindFile},
		})
		b.Attachments = &sealed.AttachmentFolder{AccountID: f.id, Path: attachFiles, Folder: []string{"carrel"}}
	})
	// The event links the file.
	body = strings.Replace(body, "END:VEVENT",
		"ATTACH;FMTTYPE=application/pdf:"+srv.URL+attachFiles+"carrel/agenda.pdf\r\nEND:VEVENT", 1)
	srv.Seed(work+"e2.ics", body)
	srv.Seed(other+"e2.ics", body)
	return f, work
}

// Review 15.12.2026, step 13 (finding 22): the sheet deleted the ticked
// files and copies first, then the record itself; a 412 on the record left
// the file gone and said «Changed elsewhere, so nothing was deleted». The
// check of the plan: the record's DELETE answers 412 after the file was
// ticked — the file must stay, or the text must name what went.
func TestARefusedRecordDeleteTouchesNothing(t *testing.T) {
	f, work := attachTwoCalendars(t)

	del := actionHref(t, eventAt(t, f, "e2").Actions, "record.delete")
	sheet := decode[view.RecordDeleteSheet](t, f.h.do(postForm(del, f.sess, url.Values{})))
	tick := formRow(sheet.Form, "attachment")
	if tick == nil || len(tick.Options) == 0 {
		t.Fatalf("the sheet has no tick for the file: %+v", sheet.Attachments)
	}
	form := formFields(sheet.Form)
	form.Set("sheet", "1")
	form.Set("attachment", tick.Options[0].Value)
	// The record itself is refused as changed elsewhere; the file is ticked
	// beside it.
	f.srv.RefuseAt("DELETE", work+"e2.ics", http.StatusPreconditionFailed, "")
	defer f.srv.Accept("DELETE")

	rec := f.h.do(postForm(sheet.Form.Action, f.sess, form))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := f.srv.File(attachFiles + "carrel/agenda.pdf"); !ok {
		t.Error("the ticked file was deleted before the record's own DELETE was refused")
	}
	if _, _, ok := f.srv.Object(work + "e2.ics"); !ok {
		t.Error("the event was deleted though its DELETE was refused")
	}
	page := decode[view.EventPage](t, rec)
	if !hasNotice(page.Notices, "Changed elsewhere, so nothing was deleted") {
		t.Errorf("notices = %+v", page.Notices)
	}
}
