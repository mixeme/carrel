package web_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 39): the attachment folder is made on
// the first attachment. If the person named it in settings before ever
// attaching a file to a record, it does not exist on the server; Save to
// files chose it by default, List answered 404, and the letter said «The
// folder did not answer». The folder is made before List, as a record's
// attachment does.
func TestSavingAnAttachmentCreatesTheMissingFolder(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	key, _ := sess.DataKey()
	if err := h.users.SetAttachmentFolder(sess.AccountID(), key, sealed.AttachmentFolder{AccountID: f.id, Path: filesDocs, Folder: []string{"carrel", "attachments"}}); err != nil {
		t.Fatal(err)
	}
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", letterWithFile(), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.files")
	if href == "" {
		t.Fatalf("the file has no «Save to files»: %+v", page.Attachments.Rows)
	}
	rec := h.do(get(href, sess))
	if rec.Code != 200 {
		t.Fatalf("the sheet with a missing folder: %d, want 200: %s", rec.Code, rec.Body)
	}
	sheet := decode[view.MailFilesSheet](t, rec)
	if said := sess.Draft(session.DraftPageWarning); len(said) > 0 {
		t.Fatalf("the missing folder was treated as a dead server: %q", said)
	}
	rec = h.do(postForm(href, sess, url.Values{"to": {sheet.Tree.Chosen}}))
	if rec.Code != 303 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if said := sess.Draft(session.DraftPageWarning); len(said) > 0 {
		t.Fatalf("the attachment was not saved: %q", said)
	}
	want := "2026-12-06 Вёрстка сборника — pravki.pdf"
	if body, ok := f.srv.File(filesDocs + "carrel/attachments/" + want); !ok || !strings.HasPrefix(body, "%PDF-1.4") {
		t.Errorf("the file in the storage = %q (%v), want carrel/attachments/%s", body, ok, want)
	}
}
