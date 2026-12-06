package web_test

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-webdav/caldav"

	"carrel.dev/carrel/server/view"
)

// letterWithInvite is a letter with an invitation attached: one event, its
// place and its organiser (s-mailbox-9).
func letterWithInvite() string {
	invite := strings.Join([]string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Slovo//Calendar//RU", "METHOD:REQUEST", "BEGIN:VEVENT",
		"UID:meeting-2026-09-26@slovo.example", "DTSTAMP:20260924T071200Z", "DTSTART:20260926T080000Z", "DTEND:20260926T090000Z",
		"SUMMARY:Встреча в издательстве", `LOCATION:Тверская 12\, стр. 3\, Москва\, 123001\, Россия`,
		"ORGANIZER;CN=Анна Ковалёва:mailto:a.kovaleva@example.org", "END:VEVENT", "END:VCALENDAR", "",
	}, "\r\n")
	return "From: Анна Ковалёва <a.kovaleva@example.org>\r\n" +
		"To: mix@home.example\r\nSubject: Встреча в издательстве\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=part\r\n\r\n" +
		"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nПриглашение во вложении.\r\n" +
		"--part\r\nContent-Type: text/calendar; name=meeting.ics\r\nContent-Disposition: attachment; filename=meeting.ics\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte(invite)) + "\r\n--part--\r\n"
}

// attachmentAction is the action of an attachment's row by its id, "" when
// the row does not carry it.
func attachmentAction(row view.MailAttachmentRow, id string) string {
	for _, a := range row.Actions {
		if a.ID == id {
			return a.Href
		}
	}
	return ""
}

// M-8: the .ics of a letter goes into a calendar by the import of S-19, the
// source being the attachment. The sheet shows what the file carries, the
// calendars to choose from and that no answer goes to the organiser; the
// import's own report answers the press.
func TestAnAttachmentGoesIntoACalendar(t *testing.T) {
	srv := searchServer(t)
	srv.AddCalendar(caldav.Calendar{Path: searchWork, Name: "Work", SupportedComponentSet: []string{"VEVENT"}})
	f := connectFixture(t, srv, searchWork, nil)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", letterWithInvite(), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	if len(page.Attachments.Rows) != 1 {
		t.Fatalf("attachments = %+v", page.Attachments.Rows)
	}
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.calendar")
	if href == "" {
		t.Fatalf("the .ics has no «Add to calendar»: %+v", page.Attachments.Rows[0])
	}
	sheet := decode[view.MailImportSheet](t, h.do(get(href, sess)))
	if sheet.Title != "Add to calendar" || sheet.Icon != "i-cal" || !strings.Contains(string(sheet.Aside), "1 event") {
		t.Fatalf("the sheet = %+v", sheet)
	}
	labels := map[string]view.Field{}
	for _, fld := range sheet.Fields {
		labels[string(fld.Label)] = fld
	}
	if labels["Event"].Value != "Встреча в издательстве" || !strings.Contains(string(labels["When"].Value), "2026-09-26") ||
		!strings.Contains(string(labels["Where"].Value), "Тверская 12") ||
		labels["Organiser"].Value != "Анна Ковалёва" || labels["Organiser"].Aside != "a.kovaleva@example.org" {
		t.Fatalf("the fields = %+v", sheet.Fields)
	}
	if len(sheet.Into.Options) != 1 || sheet.Into.Options[0].Label != "Work" || sheet.Into.Field != "into" ||
		sheet.Into.Chosen != sheet.Into.Options[0].Value {
		t.Fatalf("the calendars = %+v", sheet.Into)
	}
	if !strings.Contains(saidRuns(sheet.Note), "Анна Ковалёва gets no answer from Carrel") {
		t.Errorf("the note = %q", saidRuns(sheet.Note))
	}
	if add := sheet.Form.Actions[0]; add.ID != "mail.import.add" || add.Label != "Add to Work" || !add.Primary {
		t.Errorf("the button = %+v", add)
	}

	// The press: the import of S-19 writes the event and reports it.
	rec := h.do(postForm(href, sess, url.Values{"into": {sheet.Into.Chosen}}))
	if rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	report := decode[view.ImportPage](t, rec)
	if report.Report == nil || report.Report.Created != 1 || report.Report.Skipped != 0 || report.Report.Failed != 0 {
		t.Fatalf("the report = %+v", report.Report)
	}
	// The second time the same letter is imported: the event is already
	// there, and the import says so instead of writing it twice.
	rec = h.do(postForm(href, sess, url.Values{"into": {sheet.Into.Chosen}}))
	again := decode[view.ImportPage](t, rec)
	if again.Report == nil || again.Report.Created != 0 || again.Report.Here != 1 {
		t.Fatalf("the second report = %+v", again.Report)
	}
}

// M-8: a letter's attachment of any other kind has no import to offer, and
// a mailbox without a calendar none either.
func TestAnAttachmentOfAnotherKindHasNoImport(t *testing.T) {
	srv := searchServer(t)
	f := connectFixture(t, srv, searchBook, nil)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Файл\r\nMIME-Version: 1.0\r\n"+
		"Content-Type: multipart/mixed; boundary=part\r\n\r\n--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nТекст.\r\n"+
		"--part\r\nContent-Type: application/pdf; name=pravki.pdf\r\nContent-Disposition: attachment; filename=pravki.pdf\r\n\r\n%PDF-1.4\r\n--part--\r\n",
		time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	if page.Attachments == nil || len(page.Attachments.Rows) != 1 || len(page.Attachments.Rows[0].Actions) != 0 {
		t.Fatalf("the row = %+v", page.Attachments)
	}
}

// M-8: the .vcf of a letter goes into an address book by the same import:
// the card's name and address stand on the sheet, and the book takes it.
func TestAnAttachmentGoesIntoAnAddressBook(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", "From: ann@example.org\r\nSubject: Контакт\r\nMIME-Version: 1.0\r\n"+
		"Content-Type: multipart/mixed; boundary=part\r\n\r\n--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nКарточка во вложении.\r\n"+
		"--part\r\nContent-Type: text/vcard; name=petr.vcf\r\nContent-Disposition: attachment; filename=petr.vcf\r\n\r\n"+
		"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:petr-1\r\nFN:Пётр Смирнов\r\nEMAIL:petr@example.org\r\nEND:VCARD\r\n--part--\r\n",
		time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.book")
	if href == "" {
		t.Fatalf("the .vcf has no «Add to address book»: %+v", page.Attachments.Rows)
	}
	sheet := decode[view.MailImportSheet](t, h.do(get(href, sess)))
	if sheet.Title != "Add to address book" || sheet.Icon != "i-con" || len(sheet.Fields) != 2 ||
		sheet.Fields[0].Value != "Пётр Смирнов" || sheet.Fields[1].Value != "petr@example.org" {
		t.Fatalf("the sheet = %+v", sheet)
	}
	if len(sheet.Note) != 0 {
		t.Errorf("a card has nobody to answer: %q", saidRuns(sheet.Note))
	}
	rec := h.do(postForm(href, sess, url.Values{"into": {sheet.Into.Chosen}}))
	if rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if report := decode[view.ImportPage](t, rec).Report; report == nil || report.Created != 1 {
		t.Fatalf("the report = %+v", report)
	}
}
