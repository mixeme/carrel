package web_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"carrel.dev/carrel/server/internal/mailbox/mailboxtest"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// draftsHome is home's mailbox on a server that takes UID EXPUNGE, with its
// Sent and Drafts roles chosen and a signature of its own.
func draftsHome(t *testing.T) (*harness, *session.Session, *mailboxtest.Servers, string) {
	t.Helper()
	ms := mailboxtest.StartCaps(t, "mix@home.example", "secret", map[string][]imap.MailboxAttr{
		"Sent": {imap.MailboxAttrSent}, "Drafts": {imap.MailboxAttrDrafts}, "Trash": nil,
	}, imap.CapSet{imap.CapIMAP4rev2: {}})
	h, alice := homeConnected(t, ms)
	h.relayed()
	h.srv.MailProber().Dial = ms.Dial
	key, _ := alice.DataKey()
	blob, _ := h.users.Catalog(alice.AccountID(), key)
	id := ""
	for _, m := range blob.Mailboxes {
		if m.Label == "home" {
			id = m.ID
		}
	}
	if id == "" {
		t.Fatal("no home mailbox")
	}
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Folders.Sent = "Sent"
				b.Mailboxes[i].Folders.Drafts = "Drafts"
				b.Mailboxes[i].Signature = "Михаил Енученко"
			}
		}
	})
	return h, alice, ms, id
}

// draftUIDs are the letters of the Drafts folder, by UID.
func draftUIDs(t *testing.T, h *harness, sess *session.Session) []uint32 {
	t.Helper()
	page := decode[view.MailFolderPage](t, h.do(get("/app/mail/home/Drafts", sess)))
	var out []uint32
	for _, r := range page.Rows {
		uid, err := strconv.ParseUint(strings.TrimPrefix(r.Href, "/app/mail/home/Drafts/"), 10, 32)
		if err != nil {
			t.Fatalf("draft row %q: %v", r.Href, err)
		}
		out = append(out, uint32(uid))
	}
	return out
}

// M-7: «Save draft» puts the letter into the Drafts of its sender — the
// recipients, the topic, the text with the signature — and the foot says
// when. A second save is a new version: the old one goes after the new one
// is there, so the folder holds one letter.
func TestSaveDraftKeepsTheLetterInDrafts(t *testing.T) {
	h, alice, ms, id := draftsHome(t)
	sheet := decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	if actionOfSheet(sheet, "mail.draft") == nil || len(sheet.DraftNote) != 0 {
		t.Fatalf("the sheet: draft %+v note %+v", actionOfSheet(sheet, "mail.draft"), sheet.DraftNote)
	}
	// What a person who types above the signature sends back: the text as
	// the sheet showed it, with the words in front.
	sheet = decode[view.MailSheet](t, h.do(postForm("/app/mail/send?op=draft", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "cc": {"p.smirnov@example.org"}, "bcc": {"secret@example.org"},
		"subject": {"Тема"}, "text": {"Написано.\n\n" + letterValue(sheet, "text")},
	})))
	if len(sheet.DraftNote) != 2 || !strings.HasPrefix(string(sheet.DraftNote[0].Text), "Draft saved in home · Drafts at ") ||
		sheet.DraftNote[1].Mark != view.RunMono {
		t.Fatalf("the foot's line = %+v", sheet.DraftNote)
	}
	uids := draftUIDs(t, h, alice)
	if len(uids) != 1 {
		t.Fatalf("Drafts holds %v", uids)
	}
	raw := ms.Raw(t, "Drafts", uids[0])
	for _, want := range []string{"To: ann@example.org", "Cc: p.smirnov@example.org", "Bcc: secret@example.org", "Subject: "} {
		if !strings.Contains(raw, want) {
			t.Errorf("the draft lacks %q:\n%s", want, raw)
		}
	}
	// The text as it would go: what was written, then the mailbox's
	// signature under «-- ».
	if body := strings.ReplaceAll(textOf(t, raw), "\r\n", "\n"); !strings.Contains(body, "Написано.") ||
		!strings.Contains(body, "-- \nМихаил Енученко") {
		t.Errorf("the draft's text = %q", body)
	}
	if !hasFlag(ms.Flags(t, "Drafts", uids[0]), imap.FlagDraft) {
		t.Errorf("the draft is not marked: %v", ms.Flags(t, "Drafts", uids[0]))
	}

	// The second version: one letter again, the new text in it.
	sheet = decode[view.MailSheet](t, h.do(postForm("/app/mail/send?op=draft", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Написано заново.\n\n" + letterValue(sheet, "text")},
	})))
	again := draftUIDs(t, h, alice)
	if len(again) != 1 || again[0] == uids[0] {
		t.Fatalf("Drafts holds %v after the second save (was %v)", again, uids)
	}
	if body := textOf(t, ms.Raw(t, "Drafts", again[0])); !strings.Contains(body, "Написано заново") {
		t.Errorf("the new version is not in Drafts: %q", body)
	}
}

// M-7: closing a letter with text puts it into Drafts and closes the sheet;
// the letter it answers is not marked, nothing was sent.
func TestClosingWithTextSavesTheDraft(t *testing.T) {
	h, alice, ms, id := draftsHome(t)
	if rec := h.do(postForm("/app/mail/send?op=close", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Написано."},
	})); rec.Code != 303 {
		t.Fatalf("close: %d %s", rec.Code, rec.Body)
	}
	// Said once on the screen the sheet closed to, as a letter that went.
	if said := alice.Draft(session.DraftPageNotice); !strings.Contains(string(said), "The draft is saved in home · Drafts.") {
		t.Errorf("the screen under the letter does not say the draft is saved: %q", said)
	}
	uids := draftUIDs(t, h, alice)
	if len(uids) != 1 || !strings.Contains(textOf(t, ms.Raw(t, "Drafts", uids[0])), "Написано") {
		t.Fatalf("Drafts holds %v", uids)
	}
	if got := ms.Sent(); len(got) != 0 {
		t.Errorf("a draft was sent: %+v", got)
	}
}

// M-7, s-mailbox-32: a mailbox without a Drafts folder has no «Save draft»,
// and closing a letter with text asks first and says why. The relay's own
// words stay (s-mail-15).
func TestClosingWithoutDraftsAsks(t *testing.T) {
	h, alice, _, id := draftsHome(t)
	editBlob(t, h, alice, func(b *sealed.Blob) {
		for i := range b.Mailboxes {
			if b.Mailboxes[i].ID == id {
				b.Mailboxes[i].Folders.Drafts = ""
			}
		}
	})
	sheet := decode[view.MailSheet](t, h.do(get("/app/mail/compose", alice)))
	if actionOfSheet(sheet, "mail.draft") != nil {
		t.Fatalf("a draft button without a Drafts folder: %+v", actionOfSheet(sheet, "mail.draft"))
	}
	rec := h.do(postForm("/app/mail/send?op=close", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Написано."},
	}))
	if rec.Code != 200 {
		t.Fatalf("close: %d %s", rec.Code, rec.Body)
	}
	closeSheet := decode[view.MailCloseSheet](t, rec)
	said := runsText(closeSheet.Warning)
	if !strings.Contains(said, "home has no Drafts folder: closing loses the text.") {
		t.Errorf("the question = %q", said)
	}
	// The relay says its own words.
	h.cfg.MailEnabled = true
	rec = h.do(postForm("/app/mail/send?op=close", alice, url.Values{
		"from": {"relay"}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Написано."},
	}))
	if said := runsText(decode[view.MailCloseSheet](t, rec).Warning); !strings.Contains(said, "Carrel keeps no drafts: closing loses the text.") {
		t.Errorf("the relay's question = %q", said)
	}
}

// M-7: a letter of the Drafts folder opens in the sheet — its recipients,
// topic and text — and sending it takes it out of Drafts.
func TestADraftOfTheFolderOpensInTheSheet(t *testing.T) {
	h, alice, ms, id := draftsHome(t)
	if rec := h.do(postForm("/app/mail/send?op=draft", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "cc": {"p.smirnov@example.org"}, "bcc": {"secret@example.org"},
		"subject": {"Тема"}, "text": {"Написано."},
	})); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	uids := draftUIDs(t, h, alice)
	if len(uids) != 1 {
		t.Fatalf("Drafts holds %v", uids)
	}
	rec := h.do(get("/app/mail/home/Drafts/"+strconv.FormatUint(uint64(uids[0]), 10), alice))
	if rec.Code != 303 || !strings.Contains(rec.Header().Get("Location"), "draft=1") {
		t.Fatalf("a draft opened as a letter: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	sheet := decode[view.MailSheet](t, h.do(get(rec.Header().Get("Location"), alice)))
	if got := letterToValues(sheet); len(got) != 1 || got[0] != "ann@example.org" {
		t.Errorf("to = %v", got)
	}
	if cc := formRow(sheet.Form, "cc"); cc == nil || len(cc.Options) != 1 || cc.Options[0].Value != "p.smirnov@example.org" {
		t.Errorf("cc = %+v", cc)
	}
	if bcc := formRow(sheet.Form, "bcc"); bcc == nil || len(bcc.Options) != 1 || bcc.Options[0].Value != "secret@example.org" {
		t.Errorf("bcc = %+v", bcc)
	}
	if got := letterValue(sheet, "subject"); got != "Тема" {
		t.Errorf("subject = %q", got)
	}
	if got := letterValue(sheet, "text"); !strings.Contains(got, "Написано.") || !strings.Contains(got, "-- ") {
		t.Errorf("text = %q", got)
	}
	if len(sheet.DraftNote) != 2 {
		t.Errorf("the foot's line = %+v", sheet.DraftNote)
	}
	// Sent, it leaves Drafts.
	if rec := h.do(postForm("/app/mail/send", alice, url.Values{"from": {id}})); rec.Code != 303 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	if got := ms.Sent(); len(got) != 1 || !strings.Contains(got[0].Data, "To: ann@example.org") {
		t.Fatalf("letters = %+v", got)
	}
	if left := draftUIDs(t, h, alice); len(left) != 0 {
		t.Errorf("the draft stayed after the letter went: %v", left)
	}
}

// M-7: «Close and lose the text» throws the saved draft away too.
func TestDiscardingDropsTheSavedDraft(t *testing.T) {
	h, alice, _, id := draftsHome(t)
	if rec := h.do(postForm("/app/mail/send?op=draft", alice, url.Values{
		"from": {id}, "to": {"ann@example.org"}, "subject": {"Тема"}, "text": {"Написано."},
	})); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if rec := h.do(postForm("/app/mail/send?op=discard", alice, url.Values{"from": {id}})); rec.Code != 303 {
		t.Fatalf("discard: %d %s", rec.Code, rec.Body)
	}
	if left := draftUIDs(t, h, alice); len(left) != 0 {
		t.Errorf("the draft stayed: %v", left)
	}
}

// actionOfSheet is the sheet's button by its id, or nil.
func actionOfSheet(sheet view.MailSheet, id string) *view.Action {
	for i, a := range sheet.Form.Actions {
		if a.ID == id {
			return &sheet.Form.Actions[i]
		}
	}
	return nil
}

func hasFlag(flags []imap.Flag, want imap.Flag) bool {
	for _, f := range flags {
		if f == want {
			return true
		}
	}
	return false
}
