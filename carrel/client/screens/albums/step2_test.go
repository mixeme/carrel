package albums_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/albums"
	"carrel.dev/carrel/server/view"
)

// Edit album: the pencil, the album in the head, the name with the focus,
// the palette with its hint small and dusty, and Save with Enter, Cancel
// with Esc.
func TestEditSheetDrawsFieldsAndFoot(t *testing.T) {
	p := &view.AlbumEditSheet{
		Title:   "Edit album",
		Subject: "nextcloud · Альбомы / Друзья",
		Form: view.Form{Action: "/app/albums/a-nc/als/druzya/edit", Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{
			{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"},
			{Kind: view.InputText, Name: "name", Label: "Name", Value: "Друзья", Focus: true, Required: true},
			{Kind: view.InputRadio, Name: "colour", Label: "Colour", Value: "#3f6e8c",
				Hint: "The mark goes on the album's row in the rail and its name line.",
				Options: []view.Option{
					{Value: "#4a6b52", Label: "#4a6b52"},
					{Value: "#3f6e8c", Label: "#3f6e8c", Selected: true},
				}},
		}}}},
		Actions: []view.Action{
			{ID: "album.edit.save", Label: "Save", Method: "POST", Primary: true, Submits: true, Enabled: true, CSRF: "csrf"},
			{ID: "album.edit.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true},
		},
	}
	html := albums.Edit(p).Render()
	for _, want := range []string{
		"<form",
		"tc-sheet tc-sheet--w480",
		`action="/app/albums/a-nc/als/druzya/edit"`,
		`method="post"`,
		"tc-ico--accent",
		"#i-pencil",
		"Edit album",
		"tc-dim tc-dim--t11-5 tc-dim--wrap tc-push",
		"nextcloud · Альбомы / Друзья",
		`name="name"`,
		"is-focus",
		"Друзья",
		"tc-field__swatches",
		"tc-field__swatch",
		`name="colour"`,
		"tc-field__hint tc-field__hint--t11-dusty",
		"The mark goes on the album&#39;s row in the rail and its name line.",
		`type="submit"`,
		"Save",
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the edit sheet has no %q:\n%s", want, html)
		}
	}
}

// Move and copy: the album in the head, the rubric, the collections as
// radios — the one it is in off and saying why, the chosen one on with its
// server — and Move or Copy with Enter, Cancel with Esc.
func TestPlaceSheetDrawsTargetsAndAnswer(t *testing.T) {
	p := &view.AlbumPlaceSheet{
		Title:   "Copy album",
		Copy:    true,
		Subject: "Друзья · from nextcloud · Альбомы",
		Rubric:  "Write into",
		Target: view.TargetPicker{
			Field:  "to",
			Chosen: "/app/albums/a-nc/als/druzya/copy?to=a-rad%2Falbumy",
			Options: []view.TargetOption{
				{ID: "/app/albums/a-nc/als/druzya/copy?to=a-nc%2Fals", Label: "nextcloud · Альбомы", Stamp: "nextcloud", Value: "a-nc/als", Colour: "#4a6b52", Here: true, ReadOnly: true, Reason: "already there"},
				{ID: "/app/albums/a-nc/als/druzya/copy?to=a-rad%2Falbumy", Href: "/app/albums/a-nc/als/druzya/copy?to=a-rad%2Falbumy", Label: "radicale · vps · Альбомы", Stamp: "radicale · vps", Value: "a-rad/albumy", Colour: "#6b4e7a"},
			},
		},
		Form: view.Form{Action: "/app/albums/a-nc/als/druzya/copy", Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}}},
		Actions: []view.Action{
			{ID: "album.copy.confirm", Label: "Copy", Method: "POST", Primary: true, Submits: true, Enabled: true, CSRF: "csrf"},
			{ID: "album.copy.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true},
		},
	}
	html := albums.Place(p).Render()
	for _, want := range []string{
		"tc-sheet tc-sheet--w520",
		"#i-dup",
		"Copy album",
		"Друзья · from nextcloud · Альбомы",
		"tc-rubric",
		"Write into",
		"tc-tree",
		`type="radio"`,
		`name="to"`,
		`value="a-nc/als"`,
		"disabled",
		"tc-tree__row--op-55",
		"already there",
		"tc-mono tc-mono--t10-dusty tc-push",
		"radicale · vps · Альбомы",
		"checked",
		`type="submit"`,
		"Copy",
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the copy sheet has no %q:\n%s", want, html)
		}
	}
	move := *p
	move.Title, move.Copy = "Move album", false
	mhtml := albums.Place(&move).Render()
	if !strings.Contains(mhtml, "#i-move") || strings.Contains(mhtml, "#i-dup") {
		t.Errorf("the move sheet does not draw the move icon:\n%s", mhtml)
	}
}

// Delete album: the bin in alarm, what goes in alarm, what stays, the solid
// danger button with no Enter, Cancel with Esc.
func TestDeleteSheetDrawsWarningAndDanger(t *testing.T) {
	p := &view.AlbumDeleteSheet{
		Title:   "Delete album",
		Subject: "nextcloud · Альбомы / Друзья",
		Warning: "The album goes with its 15 links. Carrel keeps no copy: this cannot be undone.",
		Note:    "The materials stay in their collections.",
		Form:    view.Form{Action: "/app/albums/a-nc/als/druzya/delete", Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}}},
		Actions: []view.Action{
			{ID: "album.delete.confirm", Label: "Delete", Method: "POST", Danger: true, Submits: true, Enabled: true, CSRF: "csrf"},
			{ID: "album.delete.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true},
		},
	}
	html := albums.Delete(p).Render()
	for _, want := range []string{
		"tc-sheet tc-sheet--w480",
		"tc-ico--danger",
		"#i-trash",
		"Delete album",
		"nextcloud · Альбомы / Друзья",
		"tc-msg is-alert tc-msg--flush",
		"The album goes with its 15 links. Carrel keeps no copy: this cannot be undone.",
		"tc-msg tc-msg--flush",
		"The materials stay in their collections.",
		"tc-btn is-danger-solid",
		"Delete",
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the delete sheet has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, ">Enter<") {
		t.Errorf("the delete sheet draws Enter:\n%s", html)
	}
}

// Add to album: the plus, the filter as a GET form of its own, the picker
// with the source tree on the left and Found on the right, rows of By date
// with a checkbox under «add», and Add off with why until something is
// ticked.
func TestAddSheetDrawsPickerTicksAndFoot(t *testing.T) {
	p := &view.AlbumAddSheet{
		Title: "Add to album",
		Filter: view.Form{Action: "/app/albums/a-nc/als/druzya/add", Method: "GET", Sets: []view.FieldSet{{Rows: []view.FormRow{
			{Kind: view.InputText, Name: "q", Label: "Filter by word"},
		}}}},
		Rail: []view.AlbumSourceRow{
			{Label: "All", Href: "/app/albums/a-nc/als/druzya/add", On: true},
			{Label: "nextcloud", Head: true, Icon: "i-server"},
			{Label: "Дела", Href: "/app/albums/a-nc/als/druzya/add?c=col%3Aa-nc%3Adela", Colour: "#4a6b52", Depth: 1},
			{Label: "home", Head: true, Icon: "i-mail"},
			{Label: "Inbox", Href: "/app/albums/a-nc/als/druzya/add?c=mail%3Am-home%3AINBOX", Colour: "#a05a2c", Depth: 1},
		},
		Groups: []view.AlbumAddGroup{{
			Rubric: "Found", Count: 2,
			Rows: []view.AlbumAddRow{
				{Value: "record:t3", Item: view.AlbumItem{Kind: view.KindTask, Colour: "#4a6b52", When: "5 Aug", Title: "Позвонить в типографию", Detail: "not done", Stamp: "nextcloud · Дела", Href: "/app/tasks/a-nc/dela/t3"}},
				{Value: "record:t4", Ticked: true, Item: view.AlbumItem{Kind: view.KindTask, Colour: "#4a6b52", When: "3 Aug", Title: "Проверить вёрстку", Detail: "done", Done: true, Stamp: "nextcloud · Дела", Href: "/app/tasks/a-nc/dela/t4"}},
			},
		}},
		Form: view.Form{Action: "/app/albums/a-nc/als/druzya/add", Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}}},
		Actions: []view.Action{
			{ID: "album.add.confirm", Label: "Add", Method: "POST", Primary: true, Submits: true, Enabled: false, Reason: "Tick the materials to add.", CSRF: "csrf"},
			{ID: "album.add.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true},
		},
	}
	html := albums.Add(p).Render()
	for _, want := range []string{
		"tc-sheet tc-sheet--w900",
		"tc-ico--accent",
		"#i-plus",
		"Add to album",
		`class="tc-in is-ph tc-in--t12-w200 tc-push"`,
		`form="album-add-filter"`,
		`name="q"`,
		"Filter by word",
		"Filter",
		"tc-sheet__pick",
		"tc-tree tc-tree--padx",
		"is-multi",
		"All",
		"#i-server",
		"#i-mail",
		"tc-tree__row--padl22",
		"Дела",
		"Inbox",
		"tc-list__group",
		"Found",
		"tc-num",
		"tc-row tc-row--find",
		"tc-tickrow__tick is-off",
		`type="checkbox"`,
		`name="add"`,
		`value="record:t3"`,
		`aria-label="Позвонить в типографию"`,
		`value="record:t4"`,
		"checked",
		"#i-task",
		"tc-btn is-primary",
		"disabled",
		`title="Tick the materials to add."`,
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the add sheet has no %q:\n%s", want, html)
		}
	}
	forms := albums.AddForms(p)
	if len(forms) != 1 || forms[0].ID != "album-add-filter" || forms[0].Action != "/app/albums/a-nc/als/druzya/add" || forms[0].Method != "get" {
		t.Errorf("the filter's form is wrong: %+v", forms)
	}
	picked := *p
	picked.Actions = append([]view.Action(nil), p.Actions...)
	picked.Actions[0].Enabled, picked.Actions[0].Reason, picked.Actions[0].Label = true, "", "Add 2"
	ph := albums.Add(&picked).Render()
	for _, want := range []string{`type="submit"`, "Add 2"} {
		if !strings.Contains(ph, want) {
			t.Errorf("the picked add sheet has no %q:\n%s", want, ph)
		}
	}
	if strings.Contains(ph, "disabled") {
		t.Errorf("the picked add sheet's button is off:\n%s", ph)
	}
}

// Arrange album: the rubric, rows of By date with a drag handle and a
// hidden «m» carrying each row's value in order, no ticks, and Apply with
// Enter, Cancel with Esc.
func TestArrangeSheetDrawsDragRowsAndApply(t *testing.T) {
	p := &view.AlbumArrangeSheet{
		Title:   "Arrange album",
		Subject: "nextcloud · Альбомы / Друзья",
		Rubric:  "In this order",
		Rows: []view.AlbumArrangeRow{
			{Value: "file:/alice/files/Сканы/объект-1.jpg", Item: view.AlbumItem{Kind: view.KindFile, Colour: "#a05a2c", When: "28 Jul", Title: "объект-1.jpg", Detail: "1.5 KB · Сканы", Stamp: "sftpgo · vps · Files", Href: "/app/files/a-files/files/x"}},
			{Value: "card:card1", Item: view.AlbumItem{Kind: view.KindContact, Colour: "#4a6b52", When: "20 Aug", Title: "Анна Ковалёва", Detail: "+7 912 445-10-88", Stamp: "nextcloud · Контакты", Href: "/app/contacts/a-nc/kontakty/card1"}},
			{Value: "letter:letter1@example.org", Item: view.AlbumItem{Letter: true, Colour: "#a05a2c", When: "24 Sep", Title: "Вёрстка сборника", Detail: "from Анна Ковалёва", Stamp: "home · Inbox", Href: "/app/mail/home/inbox/1"}},
		},
		Form: view.Form{Action: "/app/albums/a-nc/als/druzya/arrange", Method: "POST", Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}}},
		Actions: []view.Action{
			{ID: "album.arrange.apply", Label: "Apply", Method: "POST", Primary: true, Submits: true, Enabled: true, CSRF: "csrf"},
			{ID: "album.arrange.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true},
		},
	}
	html := albums.Arrange(p).Render()
	for _, want := range []string{
		"tc-sheet tc-sheet--w900",
		"tc-ico--accent",
		"#i-drag",
		"Arrange album",
		"nextcloud · Альбомы / Друзья",
		"tc-rubric",
		"In this order",
		"tc-row__drag",
		`type="hidden"`,
		`name="m"`,
		`value="file:/alice/files/Сканы/объект-1.jpg"`,
		`value="card:card1"`,
		`value="letter:letter1@example.org"`,
		"#i-img",
		"#i-con",
		"#i-mail",
		">letter<",
		"Apply",
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the arrange sheet has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "tc-tickrow__tick") {
		t.Errorf("the arrange sheet draws ticks:\n%s", html)
	}
	if i, j := strings.Index(html, `value="card:card1"`), strings.Index(html, `value="letter:letter1@example.org"`); i < 0 || j < i {
		t.Errorf("the arrange rows are out of order:\n%s", html)
	}
}

// The album's head with its step-2 actions and menu: Add in halves with its
// arrow, Edit, Print of the third rank, and the menu's Arrange, Move, Copy
// on, Export and Publish off with why, Delete album in the danger's colour.
func TestAlbumHeadDrawsStep2ActionsAndMenu(t *testing.T) {
	p := &view.AlbumPage{
		Shell:    view.Shell{Title: "Друзья"},
		Subtitle: "album · 15 materials",
		Place:    "nextcloud · Альбомы",
		Colour:   "#3f6e8c",
		Actions: []view.Action{
			{ID: "album.add", Label: "Add", Icon: "i-plus", Method: "GET", Href: "/app/albums/a-nc/als/druzya/add", Primary: true, Enabled: true, Target: "sheet",
				Arrow: []view.MenuItem{
					{Action: view.Action{ID: "album.add.contact", Label: "Contact", Icon: "i-con", Method: "GET", Enabled: false, Reason: "Creating material from an album comes in the next step."}},
					{Action: view.Action{ID: "album.add.upload", Label: "Upload file", Icon: "i-upload", Method: "GET", Enabled: false, Reason: "Creating material from an album comes in the next step."}, Separator: true},
				}},
			{ID: "album.edit", Label: "Edit", Icon: "i-pencil", Method: "GET", Href: "/app/albums/a-nc/als/druzya/edit", Enabled: true, Target: "sheet"},
			{ID: "album.print", Label: "Print", Icon: "i-print", Method: "GET", Href: "/app/albums/a-nc/als/druzya?print=1", Enabled: true},
		},
		Menu: []view.MenuItem{
			{Action: view.Action{ID: "album.arrange", Label: "Arrange", Icon: "i-drag", Method: "GET", Href: "/app/albums/a-nc/als/druzya/arrange", Enabled: true, Target: "sheet"}},
			{Action: view.Action{ID: "album.move", Label: "Move", Icon: "i-move", Method: "GET", Href: "/app/albums/a-nc/als/druzya/move", Enabled: true, Target: "sheet"}},
			{Action: view.Action{ID: "album.copy", Label: "Copy", Icon: "i-dup", Method: "GET", Href: "/app/albums/a-nc/als/druzya/copy", Enabled: true, Target: "sheet"}},
			{Action: view.Action{ID: "album.export", Label: "Export", Icon: "i-export", Method: "GET", Enabled: false, Reason: "Exporting an album comes in the next step."}, Aside: ".ics"},
			{Action: view.Action{ID: "publish", Label: "Publish a link", Icon: "i-link", Method: "GET", Href: "/app/publish?a=a-nc&c=als", Enabled: false, Reason: "Publishing an album comes in the next step.", Target: "sheet"}},
			{Action: view.Action{ID: "album.delete", Label: "Delete album", Icon: "i-trash", Method: "GET", Href: "/app/albums/a-nc/als/druzya/delete", Enabled: true, Danger: true, Target: "sheet"}, Separator: true},
		},
	}
	html := albums.Album(p).Render()
	for _, want := range []string{
		"tc-split",
		`title="More to add"`,
		"Add",
		"Edit",
		"tc-btn is-3rd",
		"Print",
		"tc-drop",
		`title="More"`,
		"tc-menu is-pop is-right tc-menu--w212",
		"Arrange",
		"Move",
		"Copy",
		"Export",
		`tc-dim">.ics</span>`,
		"Publish a link",
		"Delete album",
		"tc-menu__item--danger",
		"Creating material from an album comes in the next step.",
		"Exporting an album comes in the next step.",
		"Publishing an album comes in the next step.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the album has no %q:\n%s", want, html)
		}
	}
}
