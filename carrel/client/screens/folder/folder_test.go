package folder_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/folder"
	"carrel.dev/carrel/server/view"
)

// Д-10 (states-34): a folder nobody can write to draws its Upload as a plain
// disabled button, as every other switched-off action. A trigger that is a
// details' summary carries no disabled look — the browser paints :disabled
// only on form controls — and opens its menu on a press: a disabled trigger
// is never a summary.
func TestUploadOfAReadOnlyFolderIsAPlainDisabledButton(t *testing.T) {
	readOnly := "Public is read-only."
	page := &view.FilesPage{
		ReadOnly: true,
		Count:    "2 items",
		Bar: view.ListBar{Actions: []view.Action{{
			ID:      "file.upload",
			Label:   "Upload",
			Icon:    "upload",
			Method:  "POST",
			Primary: true,
			Enabled: false,
			Reason:  view.Text(readOnly),
			File:    "file",
			Arrow: []view.MenuItem{
				{Action: view.Action{ID: "file.upload", Label: "Files", Method: "POST", File: "file", Enabled: false, Reason: view.Text(readOnly)}},
				{Action: view.Action{ID: "file.upload.folder", Label: "Folder", Method: "POST", File: "file", Enabled: false, Reason: view.Text(readOnly)}},
			},
		}}},
		Rows: []view.FileRow{{Name: "notes.txt"}},
	}
	html := folder.Screen(page).Render()
	if !strings.Contains(html, `<button class="tc-btn is-primary" type="button" title="`+readOnly+`" disabled>`) {
		t.Errorf("Upload is not the frame's plain disabled button:\n%s", html)
	}
	if strings.Contains(html, `<summary class="tc-btn is-primary"`) {
		t.Errorf("a disabled trigger opened as a summary:\n%s", html)
	}
}

// s-files-5: a tile is a tick of the folder's selection form, as a row of the
// table is: the checkbox goes with a bulk action, and a ticked tile stands
// selected.
func TestATileIsATickOfTheSelectionForm(t *testing.T) {
	page := &view.FilesPage{
		View:        view.FileTiles,
		SelectField: "item",
		Rows: []view.FileRow{
			{Name: "whiteboard.jpg", Selected: true},
			{Name: "архив", IsDir: true},
		},
	}
	html := folder.Screen(page).Render()
	want := `<input class="tc-tile__box" type="checkbox" form="files-sel" name="item" value="whiteboard.jpg" aria-label="Pick whiteboard.jpg" checked>`
	if !strings.Contains(html, want) {
		t.Errorf("the ticked tile is not a tick of the selection form:\n%s", html)
	}
	if !strings.Contains(html, `value="архив"`) {
		t.Errorf("the folder tile sends nothing:\n%s", html)
	}
}
