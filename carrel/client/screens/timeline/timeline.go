// Package timeline is everything a person is in,
// /app/contacts/{account}/{col}/{uid}/timeline, drawn by frame «Контакт ·
// хронология» (s-contacts-7) of the mockup: the draft frame2go printed for
// it, with the frame's data become the view model's (U-5.1, U-6.1).
package timeline

import (
	"slices"
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// listMain is the ID of the main the filter narrows as one types (Typecase's
// note 185).
const listMain = "list-main"

// The IDs of the page's forms: the rail's (its ticks submit it) and the
// card's deletion.
const (
	formRail   = "rail"
	formDelete = "delete"
)

// The screen's words (U-1.3) for the shell: the mark, the search, the rail.
var (
	top = bind.TopWords{
		Brand:  w.Brand{Logo: &w.Logo{Label: "Carrel", ViewBox: "4.79 -31.36 291.08 116.63"}},
		Search: "Search everything…",
		NewKey: "n", SearchKey: "/",
		Theme: bind.ThemeWords{Label: "Theme", Auto: "Auto", Light: "Light", Dark: "Dark"},
		Keys:  bind.KeysWords{Label: "Keyboard shortcuts", Icon: "search", Key: "?", Sheet: "keys"},
		More:  w.Button{Icon: "chev", Title: "More to create"},
	}
	rail    = bind.RailWords{Form: formRail, Toggle: "toggle", None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom"}
	columns = bind.ColumnWords{Name: "col", Reset: "default", Drag: "drag"}
)

// filter is the screen's word (U-1.3) for the filter of the bar.
const filter = "Filter by word"

// letterWord is the word a letter's row says in the column of its kind
// (M-6; s-mailbox-21): a letter is no kind of records (C-2.1).
const letterWord = "letter"

// albumIcon and albumWord are the album's mark beside its name and the word
// of its kind in the Kind column (s-contacts-7).
const (
	albumIcon = "grid"
	albumWord = "album"
)

// timelineIcons are the marks beside a row's name, by what the row is: the
// kind's icon for a record, the envelope for a letter (s-mailbox-21).
var timelineIcons = map[view.Kind]w.Icon{
	view.KindContact: "con", view.KindEvent: "cal", view.KindTask: "task", view.KindNote: "note", view.KindFile: "doc",
}

// letterIcon is the envelope of a letter's row (s-mailbox-21).
const letterIcon w.Icon = "mail"

// The columns of the timeline (s-contacts-25, -26): the title always first,
// why the record is here (Why) after it and not a column of the menu, then
// date, kind and source — by the person's choice.
var (
	timelineColumns = []string{"title", "date", "kind", "source"}
	cells           = map[string]w.Column{
		"title": w.ColumnName, "date": w.ColumnDate, "kind": w.ColumnKind, "source": w.ColumnSource,
	}
)

// chosen are the columns a person chose for the timeline, by ID in their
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
	if slices.Equal(on, timelineColumns) {
		return nil
	}
	return on
}

// columnRow is a timeline row in the columns a person chose (s-contacts-26):
// the mark, a cell for each column in their order, why the record is here
// (ColumnDetail) always right after the title, leading to the record.
func columnRow(r view.TimelineRow, shown []string) w.ColumnRow {
	c := w.ColumnRow{Mark: w.Mark{Colour: string(r.Colour)}, Href: r.Href}
	if r.TitleBadge != nil {
		b := bind.Badge(*r.TitleBadge)
		c.TitleBadge = &b
	}
	detail := w.ColumnCell{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(r.Why)}}
	for _, id := range shown {
		col, ok := cells[id]
		if !ok {
			continue
		}
		cell := w.ColumnCell{Column: col}
		switch col {
		case w.ColumnName:
			cell.Parts = []w.Inline{w.Text(r.Title)}
		case w.ColumnDate:
			cell.Text = or(string(r.When))
		case w.ColumnKind:
			cell.Text = timelineWhat(r)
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

// timelineWhat is a row's kind in its own column (s-mailbox-21): «letter»
// for a letter, the kind's word for a record.
func timelineWhat(r view.TimelineRow) string {
	if r.Letter {
		return letterWord
	}
	if r.Album {
		return albumWord
	}
	return string(r.Kind)
}

// or is a cell's words, the dash for an empty one.
func or(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Screen draws the timeline from its view model.
//
//   - The shell: the top bar; the rail of sections with «Back to list» apart
//     under them, and «Where to look» — the sources the timeline polled,
//     with their ticks, a feed ro, one that did not answer in error with
//     its retry —, the foot.
//   - The head: the person's avatar, «Timeline», the name, where and who,
//     «in 2 books» for a person in several (Linked); the actions — write a
//     note, a new event, a new task about the person, Print.
//   - The bar: «Filter by word» (a GET form), the range of dates (a GET
//     form, From, To, Show), the filter by kind with each count (links; on
//     a narrow bar it folds), Columns, «⋯», «newest first».
//   - The poll's bar while it runs or a source did not answer: what it
//     polled, the sources that did not answer as an alarm.
//   - The months with their count, a row for each record: its mark, the
//     day, the title, why it is here, its kind, where it lives.
//   - The foot: from when the timeline looked (Note).
//   - The card in the panel, the screen's context (Card): photo, «Card»,
//     Open the card, Edit, «⋯» with the card's menu; its fields, the same
//     person in other books, the source, the deletion.
func Screen(p *view.ContactTimelinePage) w.Shell {
	var avatar w.Avatar
	if p.Card.Avatar != nil {
		avatar = bind.Avatar(*p.Card.Avatar)
	}
	avatar.Size = w.Avatar44
	h := w.Head{
		Avatar: &avatar,
		Kicker: &w.Rubric{Text: "Timeline", Variant: w.RubricBottom2},
		Title:  &w.HeadTitle{Text: string(p.Name)},
		Pad:    w.HeadSnug,
	}
	sub := w.HeadSub{}
	if p.Subtitle != "" {
		lead := string(p.Subtitle)
		if p.Linked != nil {
			lead += " "
		}
		sub.Parts = append(sub.Parts, w.Text(lead))
	}
	if p.Linked != nil {
		sub.Parts = append(sub.Parts, bind.Badge(*p.Linked))
	}
	if len(sub.Parts) > 0 {
		h.Subs = []w.HeadSub{sub}
	}
	var acts []w.ActsPart
	for _, a := range p.Actions {
		acts = append(acts, bind.Button(a, ""))
	}
	h.Acts = &w.Acts{Items: acts}
	main := bind.Notices(p.Notices, w.MsgSpacePage)
	main = append(main, h, bar(p))
	if r := bind.Runbar(&p.Poll); r != nil {
		main = append(main, *r)
	}
	shown := chosen(p.Bar.Columns)
	for _, g := range p.Groups {
		rows := make([]w.ListRow, 0, len(g.Rows))
		for _, r := range g.Rows {
			if shown != nil {
				rows = append(rows, columnRow(r, shown))
				continue
			}
			// A letter says «letter» in the column of its kind (M-6;
			// s-mailbox-21); a record says its kind. The envelope marks a
			// letter beside its name, the kind's icon every other row.
			what, icon := timelineWhat(r), timelineIcons[r.Kind]
			if r.Letter {
				icon = letterIcon
			}
			var badge *w.Badge
			if r.TitleBadge != nil {
				b := bind.Badge(*r.TitleBadge)
				badge = &b
			}
			if r.Album {
				icon = albumIcon // the album's mark beside its name (s-contacts-7)
			}
			rows = append(rows, w.FindRow{
				Mark:       w.Mark{Colour: string(r.Colour)},
				Date:       string(r.When),
				Icon:       icon,
				Title:      []w.Inline{w.Text(r.Title)},
				TitleBadge: badge,
				Detail:     []w.Inline{w.Text(r.Why)},
				What:       what,
				Source:     string(r.Stamp),
				Href:       r.Href,
			})
		}
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: string(g.Rubric), Form: w.RubricInline}, Count: &w.Num{Value: g.Count}},
			w.List{Rows: rows})
	}
	t := bind.Top(p.Top, top)
	var panel *w.Side
	if !p.CardClosed {
		panel = side(p.Card)
	}
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main, ID: bind.MainID(p.Bar.FilterForm, listMain)}, Side: panel}}
}

// Forms are the page's forms: the rail's, the retries of its sources, the
// card's deletion, the items of the menus that post (Sign out).
func Forms(p *view.ContactTimelinePage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(p.Card.Menu)...)
	if f := bind.RailForm(p.Rail, formRail); f != nil {
		out = append(out, *f)
	}
	out = append(out, bind.PollForms(&p.Poll)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	for _, a := range p.Card.Actions {
		if a.Danger && a.Method == "POST" && a.Enabled {
			out = append(out, bind.ActionForm(a, formDelete))
		}
	}
	return out
}

// railParts is the rail of sections with the way back apart under them.
func railParts(r view.Rail) []w.RailPart {
	nav, back := w.Nav{}, w.Nav{Apart: true}
	var rows []view.NavRow
	for _, n := range r.Nav {
		if n.ID == "nav.back" {
			it := bind.NavItem(n)
			it.Short = "Back"
			back.Items = append(back.Items, it)
			continue
		}
		rows = append(rows, n)
	}
	nav = bind.Nav(rows)
	parts := []w.RailPart{nav}
	if len(back.Items) > 0 {
		parts = append(parts, back)
	}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// bar is the bar over the timeline.
func bar(p *view.ContactTimelinePage) w.Bar {
	var items []w.BarPart
	if p.Bar.FilterForm != nil {
		// «Filter by word» first, as the agenda's (s-contacts-7; Typecase's
		// note 154): it keeps the window and the kind.
		f := bind.Narrows(bind.Filter(p.Bar, filter, "Filter"), listMain)
		f.Variant = w.FilterH26W200
		items = append(items, f)
	}
	if f := p.Range.Form; f != nil {
		// The kind and the word go with the window (Range.Hidden).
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
	if len(p.Bar.Segments) > 0 {
		seg := w.Seg{}
		for _, a := range p.Bar.Segments {
			seg.Options = append(seg.Options, bind.SegOption(a))
		}
		items = append(items, w.SegFold{Seg: seg})
	}
	if c := p.Bar.Columns; c != nil {
		cols := bind.Columns(*c, columns)
		trigger := cols.Trigger.(w.Button)
		trigger.Secondary = true
		cols.Trigger, cols.Menu.Pop = trigger, w.MenuUnder
		items = append(items, cols)
		// «⋯» holds the twin of what leaves the bar as it narrows
		// (components-19, Typecase's task 112: s-contacts-7, -14): Columns.
		// ждёт библиотеку: U-5.5 #22 — the twin of Columns is an item with
		// nothing to follow or send: the menu that is a form of the columns
		// stands in no item
		items = append(items, w.Drop{
			Trigger: w.Button{Icon: "dots", Title: "More"},
			More:    true,
			Menu:    w.Menu{Items: []w.MenuPart{w.MenuItem{Icon: bind.Icon(c.Icon), Label: string(c.Label)}}, Pop: w.MenuUnderEnd, Inline: true},
		})
	}
	return w.Bar{
		Items:   items,
		Right:   &w.BarRight{Items: []w.BarPart{w.Mono{Text: "newest first"}}, Secondary: true},
		Variant: w.BarWide,
	}
}

// side is the card in the panel: the screen's context, not a selection.
func side(c view.Details) *w.Side {
	var tools []w.HeadTool
	var danger []w.Button
	for _, a := range c.Actions {
		b := bind.Button(a, formDelete)
		if a.Danger {
			b.Icon = ""
			danger = append(danger, b)
			continue
		}
		b.Small = true
		tools = append(tools, b)
	}
	if len(c.Menu) > 0 {
		tools = append(tools, w.Drop{
			Trigger: w.Button{Icon: "dots", Small: true, Title: "More"},
			Menu:    w.Menu{Items: bind.MenuItems(c.Menu, rail.ReadOnly), Width: w.MenuWidth212, Pop: w.MenuUnder},
		})
	}
	photo := &w.HeadPhoto{Large: true}
	if c.Avatar != nil {
		photo.Initials, photo.Src = string(c.Avatar.Initials), c.Avatar.Href
	}
	h := w.Head{
		Photo:  photo,
		Kicker: &w.Rubric{Text: "Card"},
		Tools:  tools,
		Acts:   &w.Acts{Items: []w.ActsPart{w.Close{Label: "Close the panel", Href: c.Close}}},
		Middle: true,
		Pad:    w.HeadSnug,
	}
	items := []w.SidePart{h}
	fields := w.Fields{}
	for _, f := range c.Fields {
		fields.Items = append(fields.Items, bind.FieldsItem(f, "· "))
	}
	items = append(items, fields)
	if len(c.Books) > 0 {
		var lines [][]w.SecItemPart
		for _, f := range c.Books {
			lines = append(lines, bind.Book(f, "· "))
		}
		items = append(items, w.Sec{Items: []w.SecPart{
			w.Rubric{Text: "The same person in other books", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(c.Books)), Tone: w.BadgeLinked}}},
			// The words stand over the list (s-contacts-7).
			w.SecHint{Text: "Linked on the duplicates screen. The records stay on their own servers; here they are shown as one person.", Apart: true},
			w.SecList{Items: lines, Gap: w.StackGapTight},
		}})
	}
	items = append(items, w.Sec{Items: []w.SecPart{
		w.Rubric{Text: "Source"},
		bind.Diag(bind.DiagLine{Name: "UID", Value: string(c.Source.UID)}, bind.DiagLine{Name: "Read", Value: string(c.Source.LastRead)}),
	}})
	for _, b := range danger {
		items = append(items, w.Danger{Button: b})
	}
	return &w.Side{Items: items}
}

// Rail is the page's rail alone and the form its ticks send: the end of a
// poll brings it out of band (C-7.4; Typecase's note 124).
func Rail(r view.Rail) ([]w.RailPart, *w.PostForm) { return railParts(r), bind.RailForm(r, formRail) }
