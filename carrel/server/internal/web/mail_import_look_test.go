package web_test

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-webdav/carddav"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// letterWithCard is a letter with a .vcf attached: the card of Ada, the one
// the book already holds (s-mailbox-9, M-8).
func letterWithCard(fn, email string) string {
	card := strings.Join([]string{
		"BEGIN:VCARD", "VERSION:3.0", "UID:from-letter", "FN:" + fn, "EMAIL:" + email, "END:VCARD", "",
	}, "\r\n")
	return "From: ann@example.org\r\nTo: mix@home.example\r\nSubject: Контакт\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=part\r\n\r\n" +
		"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nКарточка во вложении.\r\n" +
		"--part\r\nContent-Type: text/vcard; name=ada.vcf\r\nContent-Disposition: attachment; filename=ada.vcf\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte(card)) + "\r\n--part--\r\n"
}

// S-16 at the sheet of a letter's .vcf (s-mailbox-9): the card the file
// brings is compared with what the session has read of the book — the
// sheet says a like card is already there, and its tick links the two when
// the import writes, without a single request of its own.
func TestTheVcfSheetFindsACardAlreadyInTheBook(t *testing.T) {
	srv := searchServer(t)
	srv.AddAddressBook(carddav.AddressBook{Path: searchBook, Name: "People"})
	// Ada is here under an identity of her own, with the address the letter
	// brings: the like card of S-16, found by the address and the name.
	srv.Seed(searchBook+"ada.vcf", "BEGIN:VCARD\nVERSION:4.0\nUID:ada\nFN:Ada Lovelace\nEMAIL:ada@example.com\nEND:VCARD\n")
	f := connectFixture(t, srv, searchBook, func(h *harness) { h.cfg.MailEnabled = true })
	h, sess := f.h, f.sess
	tickAll(t, h, sess, sealed.Collection{AccountID: f.id, Path: filesDocs, Name: "Docs", Kinds: []view.Kind{view.KindFile}})
	// The book's list is read: the comparison has what the session knows, and
	// that is all it uses.
	if rec := h.do(get(f.path("contacts"), sess)); rec.Code != 200 {
		t.Fatalf("the book's list: %d %s", rec.Code, rec.Body)
	}
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", letterWithCard("Ada Lovelace", "ada@example.com"), time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.book")
	if href == "" {
		t.Fatalf("the .vcf has no «Add to address book»: %+v", page.Attachments.Rows)
	}
	asked := len(srv.Requests())
	sheet := decode[view.MailImportSheet](t, h.do(get(href, sess)))
	if n := len(srv.Requests()) - asked; n != 0 {
		t.Errorf("the sheet asked the servers %d times: S-16 finds duplicates on the fly only", n)
	}
	if sheet.Look == nil {
		t.Fatalf("no like card found: %+v", sheet.Fields)
	}
	if note := saidRuns(sheet.Look.Note); !strings.Contains(note, "Ada Lovelace is already in People — same email") {
		t.Errorf("the note = %q", note)
	}
	if sheet.Look.Link.Name != "link" || sheet.Look.Link.Kind != view.InputCheck || sheet.Look.Link.Label != "Link the new contact to it" {
		t.Errorf("the tick = %+v", sheet.Look.Link)
	}
	if sheet.Look.Link.Value != "ada" {
		t.Errorf("the tick carries %q, want the card's UID", sheet.Look.Link.Value)
	}

	// The press with the tick: the import writes the card and links it with
	// the one here — the decision of S-16, kept in the blob, nothing on the
	// servers changed by it.
	rec := h.do(postForm(href, sess, url.Values{"into": {sheet.Into.Chosen}, "link": {"ada"}}))
	if rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	report := decode[view.ImportPage](t, rec)
	if report.Report == nil || report.Report.Created != 1 || report.Report.LinkFailed != "" {
		t.Fatalf("the report = %+v", report.Report)
	}
	key, _ := sess.DataKey()
	blob, ok := h.users.Catalog(sess.AccountID(), key)
	if !ok {
		t.Fatal("no catalog")
	}
	if len(blob.Duplicates.Linked) != 1 {
		t.Fatalf("linked groups = %+v", blob.Duplicates.Linked)
	}
	group := blob.Duplicates.Linked[0]
	if group.Kind != view.KindContact || len(group.Members) != 2 {
		t.Fatalf("the group = %+v", group)
	}
	want := map[string]bool{"ada": true}
	for _, m := range group.Members {
		want[m.UID] = true
	}
	for uid := range want {
		if !want[uid] {
			t.Errorf("the group does not hold %q: %+v", uid, group.Members)
		}
	}
	// One member is the card of the book, the other the one just written:
	// the server gave it an identity of its own.
	var kept, made string
	for _, m := range group.Members {
		if m.UID == "ada" {
			kept = m.UID
		} else {
			made = m.UID
		}
	}
	if kept == "" || made == "" {
		t.Fatalf("the group = %+v", group.Members)
	}

	// Without the tick nothing links: the same import answers a report alone.
	g := connectFixture(t, srv, searchBook, func(h *harness) { h.cfg.MailEnabled = true })
	if rec := g.h.do(get(g.path("contacts"), g.sess)); rec.Code != 200 {
		t.Fatalf("the book's list: %d", rec.Code)
	}
	gms := connectHome(t, g.h, g.sess)
	gms.Append(t, "INBOX", letterWithCard("Ada Lovelace", "ada@example.com"), time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	grows := decode[view.MailFolderPage](t, g.h.do(get("/app/mail/home/inbox", g.sess)))
	gpage := decode[view.MailLetterPage](t, g.h.do(get(grows.Rows[0].Href, g.sess)))
	ghref := attachmentAction(gpage.Attachments.Rows[0], "mail.attach.book")
	gsheet := decode[view.MailImportSheet](t, g.h.do(get(ghref, g.sess)))
	if rec := g.h.do(postForm(ghref, g.sess, url.Values{"into": {gsheet.Into.Chosen}})); rec.Code != 200 {
		t.Fatalf("import: %d", rec.Code)
	}
	gkey, _ := g.sess.DataKey()
	gblob, _ := g.h.users.Catalog(g.sess.AccountID(), gkey)
	if len(gblob.Duplicates.Linked) != 0 {
		t.Errorf("a link without the tick: %+v", gblob.Duplicates.Linked)
	}
}
