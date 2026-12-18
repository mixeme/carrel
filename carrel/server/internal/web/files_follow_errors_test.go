package web_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 19 (finding 32): afterPlaced threw away the errors
// of FollowPublishedFiles and SetAttachmentFolder and ignored live — a folder
// renamed while the setting could not be saved left the attachment folder
// at the old path, and the queue row still said done with no word. The error
// is now written into the queue row's note.
func TestARenameThatCannotMoveTheAttachmentFolderSaysSo(t *testing.T) {
	f := filesFixture(t, true)
	f.srv.SeedFile(filesDocs+"carrel/attachments/a.pdf", "pdf")
	key, _ := f.sess.DataKey()
	if err := f.h.users.SetAttachmentFolder(f.sess.AccountID(), key, sealed.AttachmentFolder{AccountID: f.id, Path: filesDocs, Folder: []string{"carrel", "attachments"}}); err != nil {
		t.Fatal(err)
	}
	ren := opSheetOf(t, f, "rename", []string{"carrel"})
	f.h.st.FailWrites(errors.New("disk full"))
	rec := f.h.do(postForm(confirmHref(t, ren), f.sess, url.Values{"name": {"store"}}))
	f.h.st.FailWrites(nil)
	_ = rec
	page := decode[view.FilesPage](t, f.h.do(get(f.at(""), f.sess)))
	queueNote := ""
	if page.Queue != nil {
		queueNote = string(page.Queue.Note)
	}
	row := queueRow(t, page.Queue, "store")
	if !strings.Contains(queueNote, "store: ") || !strings.Contains(strings.ToLower(queueNote), "attachment") {
		t.Errorf("the rename with a failed setting says nothing: row %+v, queue note %q", row, queueNote)
	}
	if got := catalogOf(t, f).Attachments; got == nil || got.Folder[0] != "carrel" {
		t.Errorf("attachments = %+v, want still carrel", got)
	}
}
