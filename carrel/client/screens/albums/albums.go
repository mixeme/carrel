// Package albums is the Albums section: the list of albums, /app/albums and
// /app/albums/{account}/{col} (frames s-album-15, -16), and one album
// with its three views, /app/albums/{account}/{col}/{uid} (s-album-1, -2, -3,
// -20, on paper -14). The album is a theme gathering materials of every kind
// from its collections; the links lead down to the materials and change
// nothing in them.
package albums

import (
	"slices"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// listMain is the ID of the main the filter narrows as one types (Typecase's
// note 185).
const listMain = "list-main"

// formRail is the ID of the page's rail form: its ticks submit it.
const formRail = "rail"

// The actions of the list and of the album whose buttons are drawn apart
// (s-album-15, -1: Print is of the third rank).
const (
	listPrintID  = "list.print"
	albumPrintID = "album.print"
)

// The screen's words (U-1.3) for the shell: the mark, the search, the rail;
// and what the choice of columns sends (C-6.4 Columns).
var (
	top = bind.TopWords{
		Brand:  w.Brand{Logo: &w.Logo{Label: "Carrel", ViewBox: "4.79 -31.36 291.08 116.63"}},
		Search: "Search everything…",
		NewKey: "n", SearchKey: "/",
		Theme: bind.ThemeWords{Label: "Theme", Auto: "Auto", Light: "Light", Dark: "Dark"},
		Keys:  bind.KeysWords{Label: "Keyboard shortcuts", Icon: "search", Key: "?", Sheet: "keys"},
		More:  w.Button{Icon: "chev", Title: "More to create"},
	}
	rail    = bind.RailWords{Form: formRail, Toggle: "toggle", None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom", External: "external"}
	columns = bind.ColumnWords{Name: "col", Reset: "default", Drag: "drag"}
	// moreToAdd is the arrow of Add (s-album-1, -20), as moreToCreate is
	// the arrow of New album.
	moreToAdd = w.Button{Icon: "chev", Title: "More to add"}
)

// The screen's words (U-1.3): the filter of the bar and its short form on
// a narrow bar (Typecase's note 207), the order of the rows, the word of a
// letter in the column of its kind (M-6; s-mailbox-21), the keys of a
// sheet's two answers.
const (
	filter      = "Filter by word"
	filterShort = "Filter"
	newestFirst = "newest first"
	letterWord  = "letter"
	enter       = "Enter"
	esc         = "Esc"
)

// List draws the list of albums (s-album-15, -16, -26) from its view model.
//
//   - The shell: the top bar; the rail of the section — the collections
//     where albums lie, the combined one first — with their ticks, the
//     foot with New album, Connect account and Subscribe to a feed.
//   - The head, snug over the list: the title, what is open and how many
//     albums (Subtitle), New album and Print (of the third rank) and, on
//     one place's list, «⋯» with the collection's menu (s-album-28). At
//     the first run the head has no actions (s-album-16).
//   - The notices under the head.
//   - The groups of the collection, each with its count, and the albums as
//     rows with columns: the mark of the theme, the name with the kind's
//     icon, how many materials, when it changed and where it lies.
//   - Nothing yet (Empty): why and what an album is, in the reading column,
//     with New album in halves.
func List(p *view.AlbumsPage) w.Shell {
	main := []w.MainPart{listHead(p)}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	for _, g := range p.Groups {
		rows := make([]w.ListRow, 0, len(g.Rows))
		for _, r := range g.Rows {
			// The row's own «⋯» (s-album-15; Typecase's task 344): the menu
			// of the album (r.Menu, s-album-17), a button at the row's end —
			// the name becomes the link then, as with a selection tick.
			var dots *w.Button
			if len(r.Menu) > 0 {
				dots = &w.Button{Icon: "dots", Small: true, Variant: w.ButtonPadX3, Title: "More"}
			}
			rows = append(rows, w.ColumnRow{
				Mark: w.Mark{Colour: string(r.Colour)},
				Href: r.Href,
				More: dots,
				Cells: []w.ColumnCell{
					{Column: w.ColumnName, Text: string(r.Title), Icon: "grid"},
					{Column: w.ColumnValue, Text: string(r.Materials)},
					{Column: w.ColumnDate, Text: string(r.Changed)},
					{Column: w.ColumnSource, Text: string(r.Stamp)},
				},
			})
		}
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: string(g.Rubric), Form: w.RubricInline}, Count: &w.Num{Value: g.Count}},
			w.List{Rows: rows})
	}
	if p.Empty != nil {
		main = append(main, w.Empty{Parts: noticeParts(*p.Empty, top.More), Column: true})
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// ListForms are the list's forms: the top bar's, the arrows of its actions,
// the rail's ticks, the rail foot's posting actions, the notices' and the
// empty state's.
func ListForms(p *view.AlbumsPage) []w.PostForm {
	out := bind.TopForms(p.Top)
	for _, a := range p.Actions {
		out = append(out, bind.MenuForms(a.Arrow)...)
	}
	out = append(out, bind.MenuForms(p.Menu)...)
	if f := bind.RailForm(p.Rail, formRail); f != nil {
		out = append(out, *f)
	}
	out = append(out, bind.FootForms(p.Rail)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	if p.Empty != nil {
		out = append(out, bind.NoticeForms([]view.Notice{*p.Empty})...)
	}
	return out
}

// railParts is the rail of the section: the navigation, the sources and
// tags, the foot.
func railParts(r view.Rail) []w.RailPart {
	parts := []w.RailPart{bind.Nav(r.Nav)}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// listHead is the list's head: the title, what is open, its actions (New
// album, Print of the third rank) and, on one place's list, «⋯» with the
// collection's menu (s-album-28, note 302).
func listHead(p *view.AlbumsPage) w.Head {
	h := w.Head{Pad: w.HeadSnug, Title: &w.HeadTitle{Text: string(p.Title)}}
	if p.Subtitle != "" {
		h.Subs = []w.HeadSub{{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}}}
	}
	var acts []w.ActsPart
	for _, a := range p.Actions {
		b := bind.Button(a, "")
		if a.ID == listPrintID {
			b.Tertiary = true
		}
		acts = append(acts, b)
	}
	if len(p.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: w.Button{Icon: "dots", Title: "More", Variant: w.ButtonPadX3},
			Menu:    w.Menu{Items: bind.MenuItems(p.Menu, rail.ReadOnly), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	if len(acts) > 0 {
		h.Acts = &w.Acts{Items: acts}
	}
	return h
}

// noticeParts are what an empty state says (C-6.2 Notice of Empty): the
// title bold, the body after it, then its buttons, a space between them; an
// action with an arrow is a split (New album, Add) with more its arrow.
func noticeParts(n view.Notice, more w.Button) []w.EmptyPart {
	var parts []w.EmptyPart
	if n.Title != "" {
		parts = append(parts, w.Strong(n.Title))
	}
	if n.Body != "" {
		body := string(n.Body)
		if len(parts) > 0 {
			body = " " + body
		}
		if len(n.Actions) > 0 {
			body += " "
		}
		parts = append(parts, w.Text(body))
	}
	for i, a := range n.Actions {
		if i > 0 {
			parts = append(parts, w.Text(" "))
		}
		b := bind.Button(a, a.ID)
		if len(a.Arrow) > 0 {
			parts = append(parts, bind.NewSplit(b, a.Arrow, rail.ReadOnly, more))
			continue
		}
		parts = append(parts, b)
	}
	return parts
}

// albumKindIcon is the mark beside a row's name in the by-date view, by the
// kind of the material: a letter's envelope and the kind's own icon.
func albumKindIcon(r view.AlbumItem) w.Icon {
	if r.Letter {
		return "mail"
	}
	switch r.Kind {
	case view.KindContact:
		return "con"
	case view.KindEvent:
		return "cal"
	case view.KindTask:
		return "task"
	case view.KindNote:
		return "note"
	case view.KindFile:
		return fileIcon(r)
	}
	return ""
}

// pictures are the extensions of a file's name that stand for a picture.
var pictures = []string{"png", "jpg", "jpeg", "gif", "webp", "svg", "PNG", "JPG", "JPEG", "GIF", "WEBP", "SVG"}

// fileIcon is the icon of a file's row: a folder keeps the folder icon, a
// picture the image's, any other file the document's (s-album-3).
func fileIcon(r view.AlbumItem) w.Icon {
	detail := string(r.Detail)
	if len(detail) >= 6 && detail[:6] == "folder" || len(r.Href) > 0 && r.Href[len(r.Href)-1] == '/' {
		return "file"
	}
	name := string(r.Title)
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] != '.' {
			continue
		}
		if slices.Contains(pictures, name[i+1:]) {
			return "img"
		}
		break
	}
	return "doc"
}
