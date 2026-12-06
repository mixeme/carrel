package web_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// letterWithFile is a letter with a file attached, base64 as it arrives.
func letterWithFile() string {
	return "From: Анна Ковалёва <a.kovaleva@example.org>\r\n" +
		"To: mix@home.example\r\nSubject: Вёрстка сборника\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=part\r\n\r\n" +
		"--part\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nПравки во вложении.\r\n" +
		"--part\r\nContent-Type: application/pdf; name=pravki.pdf\r\nContent-Disposition: attachment; filename=pravki.pdf\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--part--\r\n"
}

// M-8: an attachment of a letter goes into the files. The sheet offers the
// storages and folders, names the file by the rule of S-20 — the letter's
// day, its subject and the file's own name — and numbers it when that name
// is taken; the press streams the part into the folder and says so on the
// letter.
func TestAnAttachmentGoesIntoTheFiles(t *testing.T) {
	f, _ := letterFixture(t)
	h, sess := f.h, f.sess
	ms := connectHome(t, h, sess)
	ms.Append(t, "INBOX", letterWithFile(), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	rows := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/inbox", sess)))
	page := decode[view.MailLetterPage](t, h.do(get(rows.Rows[0].Href, sess)))
	href := attachmentAction(page.Attachments.Rows[0], "mail.attach.files")
	if href == "" {
		t.Fatalf("the file has no «Save to files»: %+v", page.Attachments.Rows)
	}
	sheet := decode[view.MailFilesSheet](t, h.do(get(href, sess)))
	if sheet.Title != "Save to files" || sheet.Icon != "i-file" || !strings.Contains(string(sheet.Aside), "pravki.pdf") {
		t.Fatalf("the sheet = %+v", sheet)
	}
	if len(sheet.Tree.Nodes) != 1 || sheet.Tree.Field != "to" || sheet.Tree.Chosen == "" {
		t.Fatalf("the tree = %+v", sheet.Tree)
	}
	want := "2026-12-06 Вёрстка сборника — pravki.pdf"
	if name := formRow(sheet.Form, "name"); name == nil || string(name.Value) != want || !name.ReadOnly || !name.Mono {
		t.Fatalf("the name = %+v (want %q)", name, want)
	}
	if save := sheet.Form.Actions[0]; save.ID != "mail.files.save" || !strings.HasPrefix(string(save.Label), "Save to ") {
		t.Errorf("the button = %+v", save)
	}

	rec := h.do(postForm(href, sess, url.Values{"to": {sheet.Tree.Chosen}}))
	if rec.Code != 303 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if body, ok := f.srv.File(filesDocs + want); !ok || !strings.HasPrefix(body, "%PDF-1.4") {
		t.Fatalf("the file in the storage = %q (%v)", body, ok)
	}
	if said := sess.Draft(session.DraftPageNotice); !strings.Contains(string(said), "Saved «"+want+"»") {
		t.Errorf("the letter does not say it was saved: %q", said)
	}

	// The second time the name is taken: the file gets a number, and the
	// sheet says why.
	sheet = decode[view.MailFilesSheet](t, h.do(get(href, sess)))
	numbered := "2026-12-06 Вёрстка сборника — pravki (2).pdf"
	if name := formRow(sheet.Form, "name"); string(name.Value) != numbered || len(name.HintRuns) != 2 ||
		name.HintRuns[0].Text != "(2)" || name.HintRuns[0].Mark != view.RunStrong {
		t.Fatalf("the numbered name = %+v", name)
	}
	if rec := h.do(postForm(href, sess, url.Values{"to": {sheet.Tree.Chosen}})); rec.Code != 303 {
		t.Fatalf("save again: %d %s", rec.Code, rec.Body)
	}
	if _, ok := f.srv.File(filesDocs + numbered); !ok {
		t.Fatal("the numbered file is not in the storage")
	}
	if _, ok := f.srv.File(filesDocs + want); !ok {
		t.Fatal("the first file was overwritten")
	}
}
