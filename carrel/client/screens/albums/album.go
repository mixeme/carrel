package albums

import (
	"slices"
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The selection of the list by date (Typecase's notes 292, 293; s-album-10):
// the form its ticks belong to, the button that ticks them all and the word
// after the count.
const (
	formSelect  = "album-sel"
	selectAllID = "album.select.all"
	selected    = " selected"
)

// Album draws one album (s-album-1, -2, -3, -20) from its view model.
//
//   - The shell: the top bar; the rail of the section, its sources and
//     foot.
//   - The head: the title, «album · 15 materials» (Subtitle), the mark of
//     the collection and where it lies (Colour, Place); the actions — Add
//     in halves (its arrow «More to add»), Edit, Print of the third rank —
//     and «⋯» with the album's menu (Arrange, Move, Copy, Export .ics,
//     Publish a link, a rule, Delete album).
//   - The notices under the head.
//   - The selection bar while materials are chosen in the list by date
//     (s-album-10): how many, Remove from album, Select all and Clear
//     selection.
//   - The bar: Board · Mosaic · By date (View); by date it is the wide bar
//     of the timeline — Filter by word narrowing list-main, the range of
//     dates, the folds of kinds, Columns with its menu of a form, «⋯» and
//     «newest first».
//   - The poll's bar while it runs or a source did not answer (Runbar).
//   - The body by the view: the board — cards of kinds with their faces;
//     the mosaic — a tile for each material; by date — the months with
//     their count and rows of FindRow; an empty album — the empty state in
//     the reading column with Add in halves.
func Album(p *view.AlbumPage) w.Shell {
	main := []w.MainPart{albumHead(p)}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	// The bar of the materials chosen (s-album-10): the frame draws it with
	// a selection alone.
	if p.Date != nil && p.Date.Select != nil && p.Date.Selected > 0 {
		main = append(main, albumSelection(p))
	}
	if b, ok := albumBar(p); ok {
		main = append(main, b)
	}
	if r, ok := Poll(p); ok {
		main = append(main, r)
	}
	switch {
	case p.Empty != nil:
		main = append(main, w.Empty{Parts: noticeParts(*p.Empty, moreToAdd), Column: true})
	case p.Board != nil:
		main = append(main, albumBoard(p.Board))
	case p.Mosaic != nil:
		main = append(main, albumMosaic(p.Mosaic))
	case p.Date != nil:
		main = append(main, albumDate(p.Date)...)
	}
	t := bind.Top(p.Top, top)
	body := w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}
	if p.Date != nil {
		body.Main.ID = bind.MainID(p.Date.Bar.FilterForm, listMain)
	}
	return w.Shell{Top: &t, Body: body}
}

// Poll is the album's poll bar as the screen draws it: it stays after the
// poll ended clean, saying what it gathered (s-album-1).
func Poll(p *view.AlbumPage) (w.Runbar, bool) {
	if r := bind.Polled(p.Poll); r != nil {
		return *r, true
	}
	return w.Runbar{}, false
}

// AlbumForms are the album's forms: the top bar's, the arrows of its
// actions, its menu's, the rail's ticks, the rail foot's posting actions,
// the poll's retries, the notices' and the empty state's, and the form the
// ticks and the buttons of the selection send (s-album-10).
func AlbumForms(p *view.AlbumPage) []w.PostForm {
	out := bind.TopForms(p.Top)
	if p.Date != nil && p.Date.Select != nil {
		out = append(out, bind.PostForm(*p.Date.Select, formSelect))
	}
	for _, a := range p.Actions {
		out = append(out, bind.MenuForms(a.Arrow)...)
	}
	out = append(out, bind.MenuForms(p.Menu)...)
	if f := bind.RailForm(p.Rail, formRail); f != nil {
		out = append(out, *f)
	}
	out = append(out, bind.FootForms(p.Rail)...)
	out = append(out, bind.PollForms(p.Poll)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	if p.Empty != nil {
		out = append(out, bind.NoticeForms([]view.Notice{*p.Empty})...)
	}
	return out
}

// albumHead is the album's head: the title, what it holds, the mark of its
// collection and where it lies; the actions, Add in halves, and «⋯» with
// the album's menu.
func albumHead(p *view.AlbumPage) w.Head {
	h := w.Head{Title: &w.HeadTitle{Text: string(p.Title)}}
	var subs []w.HeadSub
	if p.Subtitle != "" {
		subs = append(subs, w.HeadSub{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}})
	}
	if p.Place != "" {
		subs = append(subs, w.HeadSub{Parts: []w.HeadSubPart{
			w.Mark{Colour: string(p.Colour), Size: w.MarkH11},
			w.Text(string(p.Place)),
		}})
	}
	if len(subs) > 0 {
		h.Subs = subs
	}
	var acts []w.ActsPart
	for _, a := range p.Actions {
		b := bind.Button(a, "")
		if a.ID == albumPrintID {
			b.Tertiary = true
		}
		if len(a.Arrow) > 0 {
			acts = append(acts, bind.NewSplit(b, a.Arrow, rail.ReadOnly, moreToAdd))
			continue
		}
		acts = append(acts, b)
	}
	if len(p.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: w.Button{Icon: "dots", Title: "More"},
			Menu:    w.Menu{Items: bind.MenuItems(p.Menu, rail.ReadOnly), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	if len(acts) > 0 {
		h.Acts = &w.Acts{Items: acts}
	}
	return h
}

// albumBar is the bar over the album: the switch of views; by date the wide
// bar of the timeline with the filter, the range, the folds of kinds, the
// columns and the order. false when there is nothing in it.
func albumBar(p *view.AlbumPage) (w.Bar, bool) {
	views := w.Seg{}
	for _, a := range p.View {
		views.Options = append(views.Options, bind.SegOption(a))
	}
	if p.Date == nil {
		if len(views.Options) == 0 {
			return w.Bar{}, false
		}
		return w.Bar{Items: []w.BarPart{views}}, true
	}
	b := p.Date.Bar
	var items []w.BarPart
	if len(views.Options) > 0 {
		items = append(items, views)
	}
	if b.FilterForm != nil {
		f := bind.Narrows(bind.Filter(b, filter, filterShort), listMain)
		f.Variant = w.FilterH26W200
		items = append(items, f)
	}
	if f := p.Date.Range.Form; f != nil {
		rng := w.Range{Action: f.Action, Hidden: bind.Hidden(*f)}
		rows := bind.Rows(*f)
		if len(rows) > 0 {
			rng.From = bind.Input(rows[0])
		}
		if len(rows) > 1 {
			rng.To = bind.Input(rows[1])
		}
		for _, a := range f.Actions {
			rng.Show = bind.Submit(a)
		}
		items = append(items, rng)
	}
	if len(b.Segments) > 0 {
		kinds := w.Seg{}
		for _, a := range b.Segments {
			kinds.Options = append(kinds.Options, bind.SegOption(a))
		}
		items = append(items, w.SegFold{Seg: kinds})
	}
	if c := b.Columns; c != nil {
		cols := bind.Columns(*c, columns)
		trigger := cols.Trigger.(w.Button)
		trigger.Secondary = true
		cols.Trigger, cols.Menu.Pop = trigger, w.MenuUnder
		items = append(items, cols)
		// «⋯» holds the twin of Columns leaving the bar as it narrows
		// (components-19, Typecase's task 112: s-contacts-7, s-album-3).
		items = append(items, w.Drop{
			Trigger: w.Button{Icon: "dots", Title: "More"},
			More:    true,
			Menu:    w.Menu{Items: []w.MenuPart{w.MenuItem{Icon: bind.Icon(c.Icon), Label: string(c.Label)}}, Pop: w.MenuUnderEnd, Inline: true},
		})
	}
	if len(items) == 0 {
		return w.Bar{}, false
	}
	return w.Bar{
		Items:   items,
		Right:   &w.BarRight{Items: []w.BarPart{w.Mono{Text: newestFirst}}, Secondary: true},
		Variant: w.BarWide,
	}, true
}

// albumBoard is the board: a card of a kind with its icon, name, count and
// the face of its materials, «Show all» where the face holds only the
// latest; the people's chips stand in a row, the files in a row of
// thumbnails.
func albumBoard(b *view.AlbumBoard) w.Board {
	board := w.Board{}
	for _, c := range b.Cards {
		card := w.BoardCard{Icon: bind.Icon(c.Icon), Title: string(c.Title), Count: c.Count, Face: cardFace(c.Icon, c.Items)}
		if c.More != nil {
			card.More, card.Href = string(c.More.Label), c.More.Href
		}
		board.Cards = append(board.Cards, card)
	}
	return board
}

// cardFace is the face of a board's card: the people's chips in a row, the
// files in a row of thumbnails, the rest a face of its own kind.
func cardFace(icon string, items []view.AlbumMaterial) w.Faces {
	switch icon {
	case "i-con":
		return w.Faces{People: true, Items: faces(items)}
	case "i-file":
		var thumbs []w.FaceThumb
		for _, m := range items {
			thumbs = append(thumbs, albumThumb(m, false))
		}
		return w.Faces{Items: []w.FacePart{w.FaceThumbs{Items: thumbs}}}
	}
	return w.Faces{Items: faces(items)}
}

// albumMosaic is the mosaic: a tile for each material with the kind's icon
// in its corner; a picture alone takes the whole tile, another file stands
// at half width in the row of thumbnails.
func albumMosaic(mo *view.AlbumMosaic) w.Mosaic {
	out := w.Mosaic{}
	for _, t := range mo.Tiles {
		out.Tiles = append(out.Tiles, w.MosaicTile{Kind: bind.Icon(t.Icon), Half: t.Half, Face: tileFace(t.Item)})
	}
	return out
}

// tileFace is the face of a mosaic's tile: a file takes the whole tile when
// it is a picture (Fill), else it stands in the row of thumbnails; any
// other material in the face of its kind.
func tileFace(m view.AlbumMaterial) w.Faces {
	if m.Kind == view.KindFile {
		if m.Fill {
			return w.Faces{Items: []w.FacePart{albumThumb(m, true)}}
		}
		return w.Faces{Items: []w.FacePart{w.FaceThumbs{Items: []w.FaceThumb{albumThumb(m, false)}}}}
	}
	return w.Faces{Items: []w.FacePart{albumFace(m)}}
}

// faces are the materials in the face of their kinds.
func faces(items []view.AlbumMaterial) []w.FacePart {
	out := make([]w.FacePart, 0, len(items))
	for _, m := range items {
		out = append(out, albumFace(m))
	}
	return out
}

// materialMark is the mark of the collection a material lies in, as the
// faces draw it: 11 px beside the name.
func materialMark(m view.AlbumMaterial) *w.Mark {
	return &w.Mark{Colour: string(m.Colour), Size: w.MarkH11}
}

// albumFace is a material in the face of its kind: a letter with whom,
// when, its subject and the beginning of the text; a person's chip, an
// event's day, a task's box, a note's text; a file its thumbnail.
func albumFace(m view.AlbumMaterial) w.FacePart {
	mark := materialMark(m)
	switch {
	case m.Letter:
		return w.FaceLetter{Mark: mark, From: string(m.From), Date: string(m.Date), Topic: string(m.Topic), Text: string(m.Text)}
	case m.Kind == view.KindContact:
		var avatar w.Avatar
		if m.Avatar != nil {
			avatar = bind.Avatar(*m.Avatar)
		}
		return w.FaceChip{Avatar: avatar, Mark: mark, Title: string(m.Title), Detail: string(m.Detail)}
	case m.Kind == view.KindEvent:
		return w.FaceEvent{Day: string(m.Day), Month: string(m.Month), Mark: mark, Title: string(m.Title), Detail: string(m.Detail)}
	case m.Kind == view.KindTask:
		return w.FaceCheck{Mark: mark, Title: string(m.Title), Detail: string(m.Detail)}
	case m.Kind == view.KindNote:
		return w.FaceText{Mark: mark, Title: string(m.Title), Text: string(m.Text)}
	}
	return albumThumb(m, false)
}

// albumThumb is a file's face: its thumbnail — the picture where there is
// one, the kind's icon otherwise —, the collection's mark, the name and
// what stands under it; fill takes the whole tile of a mosaic.
func albumThumb(m view.AlbumMaterial, fill bool) w.FaceThumb {
	var thumb w.Thumb
	if m.Thumb != nil {
		thumb = w.Thumb{Icon: bind.Icon(m.Thumb.Icon), Src: m.Thumb.Href, Alt: string(m.Title)}
	}
	return w.FaceThumb{Thumb: thumb, Mark: materialMark(m), Title: string(m.Title), Detail: string(m.Detail), Fill: fill}
}

// The columns of the album's list by date (s-album-3): the title always
// first, what the material is busy with after it and not a column of the
// menu, then date, kind and source — by the person's choice.
var (
	albumColumns = []string{"title", "date", "kind", "source"}
	albumCells   = map[string]w.Column{
		"title": w.ColumnName, "date": w.ColumnDate, "kind": w.ColumnKind, "source": w.ColumnSource,
	}
)

// chosen are the columns a person chose for the list by date, by ID in their
// order (Columns.Items on); nil while they are the frame's own.
func chosen(c *view.Columns) []string {
	if c == nil {
		return nil
	}
	var on []string
	for _, it := range c.Items {
		if it.On {
			on = append(on, it.ID)
		}
	}
	if slices.Equal(on, albumColumns) {
		return nil
	}
	return on
}

// columnRow is a material in the columns a person chose: the mark, a cell
// for each column in their order, what it is busy with (ColumnDetail)
// always right after the title, leading to the material; selecting, it
// carries the tick of the list by date (s-album-10).
func columnRow(r view.AlbumItem, shown []string, d *view.AlbumDate) w.ColumnRow {
	c := w.ColumnRow{Mark: w.Mark{Colour: string(r.Colour)}, Href: r.Href}
	if d.Select != nil {
		c.Pick = &w.TickBox{Ticked: tickOf(r.Selected), Send: w.Send{Of: formSelect, Name: d.SelectField, Value: r.Value}}
		c.On = r.Selected
	}
	detail := w.ColumnCell{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(r.Detail)}}
	what := string(r.Kind)
	if r.Letter {
		what = letterWord
	}
	for _, id := range shown {
		col, ok := albumCells[id]
		if !ok {
			continue
		}
		cell := w.ColumnCell{Column: col}
		switch col {
		case w.ColumnName:
			cell.Text, cell.Icon = string(r.Title), albumKindIcon(r)
		case w.ColumnDate:
			cell.Text = or(string(r.When))
		case w.ColumnKind:
			cell.Text = what
		case w.ColumnSource:
			cell.Text = string(r.Stamp)
		}
		c.Cells = append(c.Cells, cell)
		if col == w.ColumnName {
			c.Cells = append(c.Cells, detail)
		}
	}
	return c
}

// albumSelection is the bar of the materials chosen in the list by date
// (s-album-10): how many, the operations of its bar in the frame's order —
// each a button of the selection form —, and on the right Select all and
// Clear selection.
func albumSelection(p *view.AlbumPage) w.Bar {
	items := []w.BarPart{w.BarSep{}}
	for _, a := range p.Date.Bar.Actions {
		items = append(items, albumSelectionButton(a))
	}
	b := w.Bar{Items: items, Count: &w.BarCount{Text: strconv.Itoa(p.Date.Selected) + selected}, Variant: w.BarSelection}
	if p.Date.Select != nil && len(p.Date.Select.Actions) > 0 {
		b.Right = &w.BarRight{}
		for _, a := range p.Date.Select.Actions {
			c := bind.Button(a, formSelect)
			c.Small, c.Title, c.ScriptOnly = true, string(a.Label), a.ID == selectAllID
			b.Right.Items = append(b.Right.Items, c)
		}
	}
	return b
}

// albumSelectionButton is an operation of the selection bar as its frame
// draws it: a button of the selection form sending it — no address of its
// own —, its label not folded.
func albumSelectionButton(a view.Action) w.Button {
	b := bind.Button(a, formSelect)
	if a.Submits && a.Enabled {
		b.Form, b.To = formSelect, ""
	}
	return b
}

// tickOf is the state of a row's tick: on or off.
func tickOf(on bool) w.Ticked {
	if on {
		return w.TickedOn
	}
	return w.TickedOff
}

// or is a cell's words, the dash for an empty one.
func or(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// albumDate is the by-date view: the months with their count and rows of
// FindRow — the mark of the collection, the day, the name with the kind's
// icon, what it is busy with, its kind in a word and where it lies; in the
// columns a person chose, a cell for each. Selecting (Select), a row carries
// the tick that sends its value with the selection form, its title words
// and the row itself not a link (s-album-10).
func albumDate(d *view.AlbumDate) []w.MainPart {
	var out []w.MainPart
	shown := chosen(d.Bar.Columns)
	for _, g := range d.Groups {
		rows := make([]w.ListRow, 0, len(g.Rows))
		for _, r := range g.Rows {
			if shown != nil {
				rows = append(rows, columnRow(r, shown, d))
				continue
			}
			what := string(r.Kind)
			if r.Letter {
				what = letterWord
			}
			row := w.FindRow{
				Mark:   w.Mark{Colour: string(r.Colour)},
				Date:   string(r.When),
				Icon:   albumKindIcon(r),
				Title:  []w.Inline{w.Text(r.Title)},
				Detail: []w.Inline{w.Text(r.Detail)},
				What:   what,
				Source: string(r.Stamp),
				Href:   r.Href,
			}
			if d.Select != nil {
				row.Ticked = w.TickOf(tickOf(r.Selected))
				row.Send = w.Send{Of: formSelect, Name: d.SelectField, Value: r.Value}
				row.On = r.Selected
			}
			rows = append(rows, row)
		}
		if g.Rubric != "" {
			out = append(out, w.ListGroup{Title: w.Rubric{Text: string(g.Rubric), Form: w.RubricInline}, Count: &w.Num{Value: g.Count}})
		}
		out = append(out, w.List{Rows: rows})
	}
	return out
}
