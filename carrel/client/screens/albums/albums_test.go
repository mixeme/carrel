package albums_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/albums"
	"carrel.dev/carrel/server/view"
)

// A list of albums draws the head with its actions, the groups of the
// collection with their rows (the album's own columns), and the rail's
// navigation.
func TestListDrawsGroupsRowsAndActions(t *testing.T) {
	three := 3
	p := &view.AlbumsPage{
		Shell: view.Shell{
			Title: "Combined album",
			Rail: view.Rail{Nav: []view.NavRow{
				{Action: view.Action{ID: "nav.albums", Label: "Albums", Icon: "i-grid", Href: "/app/albums", Method: "GET", Enabled: true, On: true}, Count: &three},
			}},
		},
		Subtitle: "2 accounts · 2 collections · 3 albums",
		Actions: []view.Action{
			{ID: "album.new", Label: "New album", Icon: "i-plus", Method: "GET", Href: "/app/albums/new", Primary: true, Enabled: true, Target: "sheet"},
			{ID: "list.print", Label: "Print", Icon: "i-print", Method: "GET", Href: "/app/albums?print=1", Enabled: true},
		},
		Groups: []view.AlbumGroup{{
			Rubric: "nextcloud · Альбомы",
			Count:  2,
			Rows: []view.AlbumRow{
				{Href: "/app/albums/a-nc/als/druzya", UID: "druzya", Colour: "#3f6e8c", Title: "Друзья", Materials: "11 materials", Changed: "9 August, 15:00", Stamp: "nextcloud · Альбомы"},
				{Href: "/app/albums/a-nc/als/empty", UID: "empty", Colour: "#a05a2c", Title: "Пустой", Materials: "0 materials", Changed: "8 August, 13:00", Stamp: "nextcloud · Альбомы"},
			},
		}},
	}
	html := albums.List(p).Render()
	for _, want := range []string{
		"tc-head tc-head--snug",
		"Combined album",
		"2 accounts · 2 collections · 3 albums",
		"tc-acts",
		"tc-btn is-primary",
		"New album",
		"tc-btn is-3rd",
		"Print",
		"tc-list__group",
		"tc-rubric",
		"nextcloud · Альбомы",
		"tc-num",
		"tc-row tc-row--cols",
		"tc-mark",
		"tc-col--name",
		"#i-grid",
		"Друзья",
		"11 materials",
		"tc-col--value",
		"tc-col--date",
		"9 August, 15:00",
		"tc-col--source",
		"tc-nav",
		"tc-nav__item",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the list has no %q:\n%s", want, html)
		}
	}
}

// First run: the head has no actions and the page says what an album is in
// the reading column, with New album in halves.
func TestListEmptyDrawsSplitInColumn(t *testing.T) {
	p := &view.AlbumsPage{
		Shell:    view.Shell{Title: "Combined album"},
		Subtitle: "2 accounts · 3 collections · 0 albums",
		Empty: &view.Notice{
			Body: "No albums yet. New album gathers people, events, tasks, notes, folders and letters from your collections into one theme — the materials stay in their collections.",
			Actions: []view.Action{{
				ID: "album.new", Label: "New album", Icon: "i-plus", Method: "GET", Href: "/app/albums/new", Primary: true, Enabled: true, Target: "sheet",
				Arrow: []view.MenuItem{{Action: view.Action{ID: "new.contacts", Label: "Contact", Icon: "i-con", Method: "GET", Href: "/app/contacts/quick", Enabled: true, Target: "sheet"}}},
			}},
		},
	}
	html := albums.List(p).Render()
	for _, want := range []string{
		"tc-empty tc-empty--max580",
		"No albums yet.",
		"tc-split",
		"New album",
		`title="More to create"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the empty list has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "tc-list__group") {
		t.Errorf("the empty list draws groups:\n%s", html)
	}
	if strings.Contains(html, "tc-acts") {
		t.Errorf("the empty list draws actions in its head:\n%s", html)
	}
}

// The list's forms: the rail's ticks, the foot's posting actions, the
// notices and the empty state's action.
func TestListFormsCoverRailAndNotices(t *testing.T) {
	p := &view.AlbumsPage{
		Shell: view.Shell{
			Rail: view.Rail{Ticks: &view.Form{
				Action: "/app/sources/albums", Method: "POST",
				Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}},
			}},
			Notices: []view.Notice{{Body: "n", Actions: []view.Action{
				{ID: "notice.retry", Label: "Retry", Method: "POST", Href: "/retry", Enabled: true, CSRF: "csrf"},
			}}},
		},
	}
	forms := albums.ListForms(p)
	byID := map[string]string{}
	for _, f := range forms {
		byID[f.ID] = f.Action
	}
	if byID["rail"] != "/app/sources/albums" {
		t.Errorf("the rail form is missing: %+v", forms)
	}
	if byID["notice.retry"] != "/retry" {
		t.Errorf("the notice's form is missing: %+v", forms)
	}
}

// The New album sheet: a form with the plus, the choice of connection in
// its head, where to keep it, the collections tree with radio nodes, the
// name, the palette, and the foot with Create, Enter, Cancel and Esc.
func TestNewSheetDrawsFieldsTreeAndFoot(t *testing.T) {
	p := &view.AlbumNewSheet{
		Title: "New album",
		ID:    "new-album-sheet",
		Servers: []view.FileServer{
			{Label: "nextcloud", Href: "/app/albums/new?on=a-nc", On: true},
			{Label: "radicale · vps", Href: "/app/albums/new?on=a-rad"},
		},
		Where: []view.Action{
			{ID: "album.where.caldav", Label: "In a CalDAV collection", Method: "GET", Href: "/app/albums/new?on=a-nc", Enabled: true, On: true, Target: "sheet"},
			{ID: "album.where.webdav", Label: "In a folder on WebDAV", Method: "GET", Href: "/app/albums/new?on=a-nc", Enabled: false, Reason: "Keeping an album in a WebDAV folder comes in the next step.", Target: "sheet"},
		},
		Rubric: "In which collection",
		Into: &view.TargetPicker{
			Field:  "into",
			Chosen: "/app/albums/new?into=a-nc%2Fals&on=a-nc",
			Options: []view.TargetOption{
				{ID: "/app/albums/new?into=a-nc%2Fals&on=a-nc", Href: "/app/albums/new?into=a-nc%2Fals&on=a-nc", Label: "Альбомы", Stamp: "nextcloud", Value: "a-nc/als", Colour: "#3f6e8c"},
				{ID: "/app/albums/new?into=a-nc%2Fdela&on=a-nc", Href: "/app/albums/new?into=a-nc%2Fdela&on=a-nc", Label: "Дела", Stamp: "nextcloud", Value: "a-nc/dela", Colour: "#4a6b52"},
			},
		},
		Form: view.Form{
			Action: "/app/albums/new", Method: "POST",
			Sets: []view.FieldSet{{Rows: []view.FormRow{
				{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"},
				{Kind: view.InputText, Name: "name", Label: "Name", Focus: true, Required: true},
				{Kind: view.InputRadio, Name: "colour", Label: "Colour",
					Hint: "The mark goes on the album's row in the rail and its name line.",
					Options: []view.Option{
						{Value: "#4a6b52", Label: "#4a6b52", Selected: true},
						{Value: "#3f6e8c", Label: "#3f6e8c"},
					}},
			}}},
		},
		Actions: []view.Action{
			{ID: "album.create", Label: "Create", Method: "POST", Href: "/app/albums/new?into=a-nc%2Fals&on=a-nc", Primary: true, Enabled: true, CSRF: "csrf", Target: "sheet"},
			{ID: "album.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums", Enabled: true},
		},
	}
	html := albums.Sheet(p).Render()
	for _, want := range []string{
		"<form",
		"tc-sheet tc-sheet--w480",
		`id="new-album-sheet"`,
		`action="/app/albums/new"`,
		`method="post"`,
		"tc-ico--accent",
		"#i-plus",
		"New album",
		"tc-drop tc-push",
		"tc-in is-pick tc-in--t12-w240",
		"tc-menu is-pop is-right tc-menu--w290",
		`data-tc-swap="new-album-sheet"`,
		"Where to keep it",
		"tc-seg tc-seg--start",
		"In a CalDAV collection",
		"In a folder on WebDAV",
		"tc-rubric",
		"In which collection",
		"tc-tree",
		`name="into"`,
		`type="radio"`,
		`value="a-nc/als"`,
		`data-tc-href="/app/albums/new?into=a-nc%2Fals&amp;on=a-nc"`,
		"checked",
		"Альбомы",
		"Дела",
		`name="name"`,
		"is-focus",
		"tc-field__swatches",
		"tc-field__swatch",
		`name="colour"`,
		"tc-field__hint tc-field__hint--t11-dusty",
		"The mark goes on the album&#39;s row in the rail and its name line.",
		`type="submit"`,
		"Create",
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the sheet has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "tc-msg") {
		t.Errorf("a sheet with fields draws a message:\n%s", html)
	}
}

// Nowhere to keep albums: no form, the reason, Connect account with Enter
// and Cancel with Esc.
func TestNewSheetEmptyOffersConnection(t *testing.T) {
	p := &view.AlbumNewSheet{
		Title: "New album",
		ID:    "new-album-sheet",
		Empty: &view.Notice{Body: "There is nowhere to keep albums: connect an account that holds tasks or files first."},
		Actions: []view.Action{
			{ID: "album.connect", Label: "Connect account", Icon: "i-server", Method: "GET", Href: "/app/settings/connections/new", Primary: true, Enabled: true},
			{ID: "album.cancel", Label: "Cancel", Method: "GET", Href: "/app/albums", Enabled: true},
		},
	}
	html := albums.Sheet(p).Render()
	for _, want := range []string{
		"tc-sheet tc-sheet--w480",
		"tc-msg tc-msg--flush",
		"There is nowhere to keep albums: connect an account that holds tasks or files first.",
		"tc-btn is-primary",
		`href="/app/settings/connections/new"`,
		"#i-server",
		"Connect account",
		`<kbd class="tc-kbd">Enter</kbd>`,
		"Cancel",
		`<kbd class="tc-kbd">Esc</kbd>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the sheet has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<form") {
		t.Errorf("a sheet with nowhere to keep albums is a form:\n%s", html)
	}
	if strings.Contains(html, "tc-field") {
		t.Errorf("a sheet with nowhere to keep albums draws fields:\n%s", html)
	}
}

// The album on the board: the head with its place and menu, the switch of
// views, and the cards of kinds with their faces.
func TestAlbumBoardShowsHeadBarAndFaces(t *testing.T) {
	p := &view.AlbumPage{
		Shell:    view.Shell{Title: "Друзья"},
		Subtitle: "album · 11 materials",
		Place:    "nextcloud · Альбомы",
		Colour:   "#3f6e8c",
		Actions: []view.Action{
			{ID: "album.add", Label: "Add", Icon: "i-plus", Method: "GET", Href: "/app/albums/a-nc/als/druzya/add", Primary: true, Enabled: false, Reason: "Adding materials to an album comes in the next step.", Target: "sheet",
				Arrow: []view.MenuItem{{Action: view.Action{ID: "album.add.contact", Label: "Contact", Icon: "i-con", Method: "GET", Enabled: false, Reason: "Creating material from an album comes in the next step."}}}},
			{ID: "album.edit", Label: "Edit", Icon: "i-pencil", Method: "GET", Href: "/app/albums/a-nc/als/druzya/edit", Enabled: false, Reason: "Editing an album comes in the next step.", Target: "sheet"},
			{ID: "album.print", Label: "Print", Icon: "i-print", Method: "GET", Href: "/app/albums/a-nc/als/druzya?print=1", Enabled: true},
		},
		Menu: []view.MenuItem{
			{Action: view.Action{ID: "album.arrange", Label: "Arrange", Icon: "i-drag", Method: "GET", Href: "/app/albums/a-nc/als/druzya/arrange", Enabled: false, Reason: "Arranging materials comes in the next step.", Target: "sheet"}},
			{Action: view.Action{ID: "album.export", Label: "Export", Icon: "i-export", Method: "GET", Enabled: false, Reason: "Exporting an album comes in the next step."}, Aside: ".ics"},
			{Action: view.Action{ID: "album.delete", Label: "Delete album", Icon: "i-trash", Method: "GET", Href: "/app/albums/a-nc/als/druzya/delete", Danger: true, Enabled: false, Reason: "Deleting an album comes in the next step.", Target: "sheet"}, Separator: true},
		},
		View: []view.Action{
			{ID: "album.view.board", Label: "Board", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=board", Enabled: true, On: true},
			{ID: "album.view.mosaic", Label: "Mosaic", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=mosaic", Enabled: true},
			{ID: "album.view.date", Label: "By date", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date", Enabled: true},
		},
		Board: &view.AlbumBoard{Cards: []view.AlbumBoardCard{
			{Icon: "i-con", Title: "People", Count: 1, Items: []view.AlbumMaterial{
				{Kind: view.KindContact, Colour: "#4a6b52", Title: "Анна Ковалёва", Detail: "+7 495 123-45-67 · Издательство «Слово»", Avatar: &view.Avatar{Initials: "АК"}},
			}},
			{Icon: "i-cal", Title: "Events", Count: 1, Items: []view.AlbumMaterial{
				{Kind: view.KindEvent, Colour: "#4a6b52", Day: "6", Month: "Aug", Title: "Встреча в издательстве", Detail: "11:00 · Издательство «Слово» · 3 attendees"},
			}},
			{Icon: "i-task", Title: "Tasks", Count: 2, Items: []view.AlbumMaterial{
				{Kind: view.KindTask, Colour: "#4a6b52", Title: "Смета по второму этапу", Detail: "12 Aug 12:00 · Дела"},
			}},
			{Icon: "i-note", Title: "Notes", Count: 4,
				More: &view.Action{ID: "album.more.notes", Label: "Show all", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date&kind=notes", Enabled: true},
				Items: []view.AlbumMaterial{
					{Kind: view.KindNote, Colour: "#6b4e7a", Title: "Правки к третьей вёрстке", Text: "Прислала правки к третьей вёрстке: съехали подписи к иллюстрациям."},
				}},
			{Icon: "i-file", Title: "Files", Count: 2, Items: []view.AlbumMaterial{
				{Kind: view.KindFile, Colour: "#a05a2c", Title: "Обложка.png", Detail: "1.5 KB · Files", Fill: true, Thumb: &view.Thumb{Href: "/app/files/a-files/files/download/%D0%9E%D0%B1%D0%BB%D0%BE%D0%B6%D0%BA%D0%B0.png?thumb=1", Icon: "i-img"}},
				{Kind: view.KindFile, Colour: "#a05a2c", Title: "Сметы", Detail: "2 items", Thumb: &view.Thumb{Icon: "i-file"}},
			}},
			{Icon: "i-mail", Title: "Mail", Count: 1, Items: []view.AlbumMaterial{
				{Letter: true, Colour: "#a05a2c", From: "Анна Ковалёва", Date: "2026-08-04", Topic: "Правки к сборнику", Text: "Прислала правки."},
			}},
		}},
	}
	html := albums.Album(p).Render()
	for _, want := range []string{
		"tc-head",
		"tc-head__title",
		"Друзья",
		"album · 11 materials",
		"tc-mark tc-mark--h11",
		"nextcloud · Альбомы",
		"tc-acts",
		"tc-split",
		"Add",
		`title="More to add"`,
		"Edit",
		"tc-btn is-3rd",
		"Print",
		"tc-drop",
		"tc-menu is-pop is-right tc-menu--w212",
		"Arrange",
		"Export",
		`<span class="tc-dim">.ics</span>`,
		"tc-menu__sep",
		"tc-menu__item--danger",
		"Delete album",
		"tc-bar",
		"tc-seg",
		"tc-seg__opt",
		"Board",
		"Mosaic",
		"By date",
		"tc-board",
		"tc-board__card",
		"tc-board__title",
		"People",
		"tc-board__count",
		"tc-board__more",
		"Show all",
		"tc-face tc-face--people",
		"tc-face__chip",
		"tc-avatar",
		"Анна Ковалёва",
		"tc-face__event",
		"tc-face__daynum",
		"Aug",
		"tc-face__check",
		"tc-face__box",
		"tc-face__note",
		"tc-face__text",
		"tc-face__thumbs",
		"tc-face__thumb",
		"tc-thumb__img",
		"tc-face__letter",
		"tc-face__from",
		"tc-face__topic",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the album has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "tc-face__thumb--fill") {
		t.Errorf("the board's thumbnails take the whole tile:\n%s", html)
	}
	if strings.Contains(html, "tc-mosaic") {
		t.Errorf("the album on the board draws a mosaic:\n%s", html)
	}
}

// An empty album keeps its bar and draws the empty state in the reading
// column with Add in halves; the board's empty list is not drawn.
func TestAlbumEmptyDrawsAddInColumn(t *testing.T) {
	p := &view.AlbumPage{
		Shell:    view.Shell{Title: "Пустой"},
		Subtitle: "album · 0 materials",
		Place:    "nextcloud · Альбомы",
		Colour:   "#a05a2c",
		View: []view.Action{
			{ID: "album.view.board", Label: "Board", Method: "GET", Href: "/app/albums/a-nc/als/empty?view=board", Enabled: true, On: true},
			{ID: "album.view.mosaic", Label: "Mosaic", Method: "GET", Href: "/app/albums/a-nc/als/empty?view=mosaic", Enabled: true},
			{ID: "album.view.date", Label: "By date", Method: "GET", Href: "/app/albums/a-nc/als/empty?view=date", Enabled: true},
		},
		Board: &view.AlbumBoard{},
		Empty: &view.Notice{
			Body: "No materials in this album yet.",
			Actions: []view.Action{{
				ID: "album.add", Label: "Add", Icon: "i-plus", Method: "GET", Href: "/app/albums/a-nc/als/empty/add", Primary: true, Enabled: false, Reason: "Adding materials to an album comes in the next step.", Target: "sheet",
				Arrow: []view.MenuItem{{Action: view.Action{ID: "album.add.contact", Label: "Contact", Icon: "i-con", Method: "GET", Enabled: false, Reason: "Creating material from an album comes in the next step."}}},
			}},
		},
	}
	html := albums.Album(p).Render()
	for _, want := range []string{
		"tc-bar",
		"tc-empty tc-empty--max580",
		"No materials in this album yet.",
		"tc-split",
		"Add",
		`title="More to add"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the empty album has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "tc-board") {
		t.Errorf("the empty album draws a board:\n%s", html)
	}
}

// The mosaic: each material its tile with the kind's icon in the corner; a
// picture takes the whole tile, a folder a half tile inside the row of
// thumbnails, a person his chip.
func TestAlbumMosaicDrawsTiles(t *testing.T) {
	p := &view.AlbumPage{
		Shell: view.Shell{Title: "Друзья"},
		View: []view.Action{
			{ID: "album.view.board", Label: "Board", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=board", Enabled: true},
			{ID: "album.view.mosaic", Label: "Mosaic", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=mosaic", Enabled: true, On: true},
			{ID: "album.view.date", Label: "By date", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date", Enabled: true},
		},
		Mosaic: &view.AlbumMosaic{Tiles: []view.AlbumMosaicTile{
			{Icon: "i-file", Item: view.AlbumMaterial{Kind: view.KindFile, Colour: "#a05a2c", Title: "Обложка.png", Detail: "1.5 KB · Files", Fill: true, Thumb: &view.Thumb{Href: "/thumb", Icon: "i-img"}}},
			{Icon: "i-file", Half: true, Item: view.AlbumMaterial{Kind: view.KindFile, Colour: "#a05a2c", Title: "Сметы", Detail: "2 items", Thumb: &view.Thumb{Icon: "i-file"}}},
			{Icon: "i-user", Half: true, Item: view.AlbumMaterial{Kind: view.KindContact, Colour: "#4a6b52", Title: "Анна Ковалёва", Detail: "+7 495 123-45-67", Avatar: &view.Avatar{Initials: "АК"}}},
			{Icon: "i-mail", Half: true, Item: view.AlbumMaterial{Letter: true, Colour: "#a05a2c", From: "Анна Ковалёва", Date: "2026-08-04", Topic: "Правки к сборнику", Text: "Прислала правки."}},
		}},
	}
	html := albums.Album(p).Render()
	for _, want := range []string{
		"tc-mosaic",
		"tc-mosaic__tile",
		"tc-mosaic__kind",
		"#i-file",
		"tc-mosaic__tile--half",
		"tc-face__thumb tc-face__thumb--fill",
		"tc-face__thumbs",
		"tc-face__chip",
		"tc-face__letter",
		"tc-bar",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the mosaic has no %q:\n%s", want, html)
		}
	}
	if strings.Index(html, "tc-face__thumb tc-face__thumb--fill") > strings.Index(html, "tc-face__thumbs") {
		t.Errorf("the picture's thumb stands inside the row of thumbnails:\n%s", html)
	}
}

// By date: the wide bar (views, filter narrowing list-main, range, folds
// of kinds, newest first) and the months of FindRow rows with the kind's
// icon and word.
func TestAlbumDateDrawsBarAndRows(t *testing.T) {
	p := &view.AlbumPage{
		Shell:    view.Shell{Title: "Друзья"},
		Subtitle: "album · 11 materials",
		Place:    "nextcloud · Альбомы",
		Colour:   "#3f6e8c",
		View: []view.Action{
			{ID: "album.view.board", Label: "Board", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=board", Enabled: true},
			{ID: "album.view.mosaic", Label: "Mosaic", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=mosaic", Enabled: true},
			{ID: "album.view.date", Label: "By date", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date", Enabled: true, On: true},
		},
		Date: &view.AlbumDate{
			Bar: view.ListBar{
				FilterForm: &view.Form{Action: "/app/albums/a-nc/als/druzya", Method: "GET", Sets: []view.FieldSet{{Rows: []view.FormRow{
					{Kind: view.InputHidden, Name: "view", Value: "date"},
					{Kind: view.InputText, Name: "filter", Label: "Filter by word"},
				}}}},
				Segments: []view.Action{
					{ID: "album.kind.all", Label: "All", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date", Enabled: true, On: true, Tally: "11"},
					{ID: "album.kind.tasks", Label: "Tasks", Method: "GET", Href: "/app/albums/a-nc/als/druzya?view=date&kind=tasks", Enabled: true, Tally: "2"},
				},
			},
			Range: view.Range{
				From: "10 August 2025", To: "10 November 2026",
				Form: &view.Form{Action: "/app/albums/a-nc/als/druzya", Method: "GET",
					Sets: []view.FieldSet{{Rows: []view.FormRow{
						{Kind: view.InputText, Name: "from", Label: "From", Mono: true, Numeric: true, Value: "10.08.2025"},
						{Kind: view.InputText, Name: "to", Label: "To", Mono: true, Numeric: true, Value: "10.11.2026"},
						{Kind: view.InputHidden, Name: "view", Value: "date"},
					}}},
					Actions: []view.Action{{ID: "range.show", Label: "Show", Method: "GET", Href: "/app/albums/a-nc/als/druzya", Enabled: true}}},
			},
			Groups: []view.AlbumDateGroup{{
				Rubric: "August 2026", Count: 4,
				Rows: []view.AlbumItem{
					{Colour: "#4a6b52", When: "12 Aug", Kind: view.KindTask, Title: "Смета по второму этапу", Detail: "not done", Stamp: "nextcloud · Дела", Href: "/app/tasks/a-nc/dela/t1"},
					{Colour: "#4a6b52", When: "6 Aug", Kind: view.KindEvent, Title: "Встреча в издательстве", Detail: "11:00 · Издательство «Слово»", Stamp: "nextcloud · Личный", Href: "/app/calendar/a-nc/lichnyj/ev1"},
					{Colour: "#a05a2c", When: "5 Aug", Kind: view.KindFile, Title: "Обложка.png", Detail: "1.5 KB · Files", Stamp: "sftpgo · vps · Files", Href: "/app/files/a-files/files/%D0%9E%D0%B1%D0%BB%D0%BE%D0%B6%D0%BA%D0%B0.png"},
					{Colour: "#a05a2c", When: "4 Aug", Letter: true, Title: "Правки к сборнику", Detail: "from Анна Ковалёва", Stamp: "home · Inbox", Href: "/app/mail/home/inbox/1"},
					{Colour: "#a05a2c", Kind: view.KindFile, Title: "Сметы", Detail: "folder · 2 items", Stamp: "sftpgo · vps · Files", Href: "/app/files/a-files/files/%D0%A1%D0%BC%D0%B5%D1%82%D1%8B/"},
				},
			}},
		},
	}
	html := albums.Album(p).Render()
	for _, want := range []string{
		"tc-bar tc-bar--wide",
		"tc-seg__opt",
		"By date",
		"tc-in--h26-w200",
		`data-tc-swap="list-main"`,
		`name="filter"`,
		"Filter by word",
		"Filter",
		"tc-range",
		`name="from"`,
		"10.08.2025",
		`name="to"`,
		"10.11.2026",
		"Show",
		"tc-segfold",
		"tc-segfold__pick",
		"All 11",
		"Tasks 2",
		"tc-bar__right is-2nd",
		"newest first",
		`id="list-main"`,
		"tc-list__group",
		"August 2026",
		"tc-row tc-row--find",
		"tc-mono tc-row__lead",
		"12 Aug",
		"#i-task",
		"Смета по второму этапу",
		"tc-row__caption",
		">task<",
		"#i-cal",
		"#i-img",
		"#i-mail",
		">letter<",
		"#i-file",
		"Сметы",
		"nextcloud · Дела",
		`href="/app/tasks/a-nc/dela/t1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the album by date has no %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "Columns") {
		t.Errorf("the bar draws Columns its fixture has not:\n%s", html)
	}
	if strings.Contains(html, "tc-board") || strings.Contains(html, "tc-mosaic") {
		t.Errorf("the album by date draws another view:\n%s", html)
	}
}

// On paper: the heading, what it was printed from, the months, the rows —
// a task with its tick, the kind's word and the source in the line under
// the name — and the foot.
func TestPaperDrawsRubricsRowsAndTicks(t *testing.T) {
	p := &view.AlbumPage{
		Shell: view.Shell{
			Title: "Друзья",
			Print: view.Print{
				Paper:   true,
				Title:   "Друзья",
				Heading: "Друзья · 11 materials",
				Sources: "sftpgo · vps · Files · nextcloud · Контакты, Личный, Записи, Альбомы, Дела",
				Foot:    "Carrel · album · Друзья · captured 2026-08-10 17:04 · 11 of 11 shown",
			},
		},
		Date: &view.AlbumDate{Groups: []view.AlbumDateGroup{
			{Rubric: "August 2026", Count: 3, Rows: []view.AlbumItem{
				{When: "12 Aug", Kind: view.KindTask, Title: "Смета по второму этапу", Detail: "not done", Stamp: "nextcloud · Дела"},
				{When: "3 Aug", Kind: view.KindTask, Title: "Проверить вёрстку", Detail: "done", Done: true, Stamp: "nextcloud · Дела"},
				{When: "4 Aug", Letter: true, Title: "Правки к сборнику", Detail: "from Анна Ковалёва", Stamp: "home · Inbox"},
			}},
			{Rubric: "Without a date", Count: 1, Rows: []view.AlbumItem{
				{Kind: view.KindFile, Title: "Сметы", Detail: "folder · 2 items", Stamp: "sftpgo · vps · Files"},
			}},
		}},
	}
	html := albums.Paper(p).Render()
	for _, want := range []string{
		"tc-print__h1",
		"Друзья · 11 materials",
		"tc-print__sources",
		"sftpgo · vps · Files · nextcloud · Контакты, Личный, Записи, Альбомы, Дела",
		"tc-print__rub",
		"August 2026",
		"Without a date",
		"tc-print__row",
		"tc-mono tc-mono--f-mono",
		"12 Aug",
		"Смета по второму этапу",
		`aria-label="Not done"`,
		`aria-label="Done"`,
		"from Анна Ковалёва · letter · home · Inbox",
		"folder · 2 items · file · sftpgo · vps · Files",
		"tc-print__foot",
		"Carrel · album · Друзья · captured 2026-08-10 17:04 · 11 of 11 shown",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the paper has no %q:\n%s", want, html)
		}
	}
	if n := strings.Count(html, "tc-print__tick"); n != 2 {
		t.Errorf("the paper draws %d ticks, want 2 (the two tasks):\n%s", n, html)
	}
}

// The album's forms: the rail's ticks, the menu's posting items, the
// notices' actions.
func TestAlbumFormsCoverRailMenuAndNotices(t *testing.T) {
	p := &view.AlbumPage{
		Shell: view.Shell{
			Rail: view.Rail{Ticks: &view.Form{
				Action: "/app/sources/albums", Method: "POST",
				Sets: []view.FieldSet{{Rows: []view.FormRow{{Kind: view.InputHidden, Name: "_csrf", Value: "csrf"}}}},
			}},
			Notices: []view.Notice{{Body: "n", Actions: []view.Action{
				{ID: "notice.retry", Label: "Retry", Method: "POST", Href: "/retry", Enabled: true, CSRF: "csrf"},
			}}},
		},
		Menu: []view.MenuItem{
			{Action: view.Action{ID: "album.delete", Label: "Delete album", Icon: "i-trash", Method: "POST", Href: "/app/albums/a-nc/als/druzya/delete", Enabled: true, CSRF: "csrf", Target: "sheet"}},
		},
	}
	forms := albums.AlbumForms(p)
	byID := map[string]string{}
	for _, f := range forms {
		byID[f.ID] = f.Action
	}
	if byID["rail"] != "/app/sources/albums" {
		t.Errorf("the rail form is missing: %+v", forms)
	}
	if byID["album.delete"] != "/app/albums/a-nc/als/druzya/delete" {
		t.Errorf("the menu item's form is missing: %+v", forms)
	}
	if byID["notice.retry"] != "/retry" {
		t.Errorf("the notice's form is missing: %+v", forms)
	}
}

// The head of one place (s-album-28, note 302): New album, Print of the third
// rank and the collection's «⋯» — Rename and colour, Move and Copy to another
// server, and under a line Delete on the server… in the danger's colour. A
// menu item that posts brings its form to the page's end.
func TestListHeadDrawsPrintAndCollectionMenu(t *testing.T) {
	p := &view.AlbumsPage{
		Shell:    view.Shell{Title: "Альбомы"},
		Subtitle: "nextcloud · Альбомы · 3 albums",
		Actions: []view.Action{
			{ID: "album.new", Label: "New album", Icon: "i-plus", Method: "GET", Href: "/app/albums/new", Primary: true, Enabled: true},
			{ID: "list.print", Label: "Print", Icon: "i-print", Method: "GET", Href: "/app/albums/a-nc/als?print=1", Enabled: true},
		},
		Menu: []view.MenuItem{
			{Action: view.Action{ID: "collection.rename", Label: "Rename and colour", Icon: "i-pencil", Method: "GET", Href: "/app/collections/rename?c=als", Enabled: true}},
			{Action: view.Action{ID: "collection.move", Label: "Move to another server", Icon: "i-move", Method: "GET", Href: "/app/collections/move?copying=false", Enabled: true}},
			{Action: view.Action{ID: "collection.copy", Label: "Copy to another server", Icon: "i-dup", Method: "GET", Href: "/app/collections/move?copying=true", Enabled: true}},
			{Action: view.Action{ID: "collection.delete", Label: "Delete on the server…", Icon: "i-trash", Method: "GET", Href: "/app/collections/delete?c=als", Danger: true, Enabled: true}, Separator: true},
		},
	}
	html := albums.List(p).Render()
	for _, want := range []string{
		"tc-head tc-head--snug",
		"Альбомы",
		"nextcloud · Альбомы · 3 albums",
		"tc-acts",
		"New album",
		"tc-btn is-3rd",
		"Print",
		"tc-drop",
		`title="More"`,
		"tc-btn--padx3",
		"tc-menu is-pop is-right tc-menu--w212",
		"Rename and colour",
		"Move to another server",
		"Copy to another server",
		"tc-menu__sep",
		"tc-menu__item--danger",
		"Delete on the server…",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the list head has no %q:\n%s", want, html)
		}
	}
	p.Menu = append(p.Menu, view.MenuItem{Action: view.Action{ID: "collection.post", Label: "Rename", Method: "POST", Href: "/app/collections/rename", Enabled: true, CSRF: "csrf"}})
	byID := map[string]string{}
	for _, f := range albums.ListForms(p) {
		byID[f.ID] = f.Action
	}
	if byID["collection.post"] != "/app/collections/rename" {
		t.Errorf("the menu item's form is missing: %+v", albums.ListForms(p))
	}
}
