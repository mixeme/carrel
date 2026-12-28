// Package mentions is where a person is named,
// /app/contacts/{account}/{col}/{uid}/mentions, drawn by frame «Упоминания ·
// экран» (mentions-2) of the mockup: the same shell as the timeline
// (s-contacts-7), a search for one person over the ticked sources — the poll's
// bar, the sources in the rail, the kinds with their counts — without the
// timeline's range and its word: a mention is not dated, it stands where it
// stands.
package mentions

import (
	"slices"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// mentionsIcons are the marks beside a row's name, by what the row is
// (mentions-2: a contact's contact, an event's calendar, a task's check, a
// note's note).
var mentionsIcons = map[string]w.Icon{
	"contact": "con", "event": "cal", "task": "task", "note": "note",
}

// The ID of the page's form: the rail's (its ticks submit it).
const formRail = "rail"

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
	rail = bind.RailWords{Form: formRail, Toggle: "toggle", None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom", NoLinks: "no links"}
)

// Screen draws the page: the head with the person, the strip by kind, the
// two groups — «In other cards» and «Named with @» — each a list, or the
// frame's empty screen (mentions-5). No panel: the frame mentions-2 draws
// none.
func Screen(p *view.MentionsPage) w.Shell {
	var avatar w.Avatar
	if p.Avatar != nil {
		avatar = bind.Avatar(*p.Avatar)
	}
	avatar.Size = w.Avatar44
	h := w.Head{
		Avatar: &avatar,
		Kicker: &w.Rubric{Text: "Mentions", Variant: w.RubricBottom2},
		Title:  &w.HeadTitle{Text: string(p.Name)},
		Pad:    w.HeadSnug,
	}
	// The line under the name says what the screen is and what it is not:
	// «Where she is named, not where she takes part · the timeline has that»
	// (mentions-2).
	sub := w.HeadSub{}
	if p.Subtitle != "" {
		lead := string(p.Subtitle) + " · "
		if p.Linked != nil {
			lead += ""
		}
		sub.Parts = append(sub.Parts, w.Text(lead))
	}
	sub.Parts = append(sub.Parts, w.Text("Where they are named, not where they take part · the timeline has that"))
	if p.Linked != nil {
		sub.Parts = append(sub.Parts, w.Text(" "), bind.Badge(*p.Linked))
	}
	h.Subs = []w.HeadSub{sub}
	var acts []w.ActsPart
	for _, a := range p.Actions {
		acts = append(acts, bind.Button(a, ""))
	}
	if len(acts) > 0 {
		h.Acts = &w.Acts{Items: acts}
	}
	main := bind.Notices(p.Notices, w.MsgSpacePage)
	main = append(main, h, bar(p))
	// The poll's bar while the search runs or a source did not answer, as the
	// timeline's (mentions-2 draws it: «Searched · 6 of 7 answered · 8 records»).
	if r := bind.Runbar(&p.Poll); r != nil {
		main = append(main, *r)
	}
	if p.Empty != "" && len(p.Groups) == 0 {
		// The empty words stand in their 580 column, two phrases, as the
		// mail's (mentions-5).
		main = append(main, w.Empty{Parts: []w.EmptyPart{w.Text(p.Empty)}, Column: true})
	}
	shown := chosen(p.Bar.Columns)
	for _, g := range p.Groups {
		rows := make([]w.ListRow, 0, len(g.Rows))
		for _, r := range g.Rows {
			if shown != nil {
				rows = append(rows, columnRow(r, shown))
				continue
			}
			// No kind's mark beside the name: the frame draws the day there
			// (mentions-2: «10 Aug | Артём Белов | names her as colleague»).
			// The line's pieces keep their faces: the @-link's name is the
			// accent one (tc-dim--accent).
			rows = append(rows, w.FindRow{
				Mark:   w.Mark{Colour: string(r.Colour)},
				Date:   string(r.When),
				Icon:   mentionsIcons[string(r.Kind)],
				Title:  []w.Inline{w.Text(r.Title)},
				Detail: bind.Inlines(r.Why),
				What:   string(r.Kind),
				Source: string(r.Stamp),
				Href:   r.Href,
			})
		}
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: string(g.Rubric), Form: w.RubricInline}, Count: &w.Num{Value: g.Count}},
			w.List{Rows: rows})
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// Forms are the page's forms: the rail's, the retries of its sources, the
// items of the menus that post (Sign out). No card's form: the screen has
// no panel (mentions-2).
func Forms(p *view.MentionsPage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(nil)...)
	if f := bind.RailForm(p.Rail, formRail); f != nil {
		out = append(out, *f)
	}
	out = append(out, bind.NoticeForms(p.Notices)...)
	out = append(out, bind.PollForms(&p.Poll)...)
	return out
}

// railParts is the rail of sections with the way back apart under them, as
// the timeline draws it.
func railParts(r view.Rail) []w.RailPart {
	nav, back := w.Nav{}, w.Nav{Apart: true}
	for _, n := range r.Nav {
		it := bind.NavItem(n)
		if n.ID == "nav.back" {
			it.Short = "Back"
			back.Items = append(back.Items, it)
			continue
		}
		nav.Items = append(nav.Items, it)
		if n.On {
			nav.On = len(nav.Items)
		}
	}
	parts := []w.RailPart{nav}
	if len(back.Items) > 0 {
		parts = append(parts, back)
	}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// The columns of the screen, as the timeline's (s-contacts-25, -26): the
// title first, why the record names the person after it and not a column,
// then date, kind and source.
var (
	mentionColumns = []string{"title", "date", "kind", "source"}
	cells          = map[string]w.Column{
		"title": w.ColumnName, "date": w.ColumnDate, "kind": w.ColumnKind, "source": w.ColumnSource,
	}
	columnWords = bind.ColumnWords{Name: "col", Reset: "default", Drag: "drag"}
)

// chosen are the columns a person chose, by ID in their order; nil while
// they are the frame's own.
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
	if slices.Equal(on, mentionColumns) {
		return nil
	}
	return on
}

// columnRow is a mention in the columns a person chose: the mark, a cell for
// each column in their order, why the record names the person
// (ColumnDetail) always right after the title, leading to the record.
func columnRow(r view.MentionsRow, shown []string) w.ColumnRow {
	c := w.ColumnRow{Mark: w.Mark{Colour: string(r.Colour)}, Href: r.Href}
	detail := w.ColumnCell{Column: w.ColumnDetail, Parts: bind.Inlines(r.Why)}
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
			cell.Text = or(string(r.When), "—")
		case w.ColumnKind:
			cell.Text = string(r.Kind)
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

// or is a cell's words, the dash for an empty one.
func or(s, dash string) string {
	if s == "" {
		return dash
	}
	return s
}

// bar is the bar over the screen (mentions-2): the kinds with their counts,
// «Columns» and «newest first». No filter by word and no range: a mention is
// not dated, and the text around one is the row's own line.
func bar(p *view.MentionsPage) w.Bar {
	var items []w.BarPart
	if len(p.Bar.Segments) > 0 {
		seg := w.Seg{}
		for _, a := range p.Bar.Segments {
			seg.Options = append(seg.Options, bind.SegOption(a))
		}
		items = append(items, w.SegFold{Seg: seg})
	}
	if c := p.Bar.Columns; c != nil {
		// The frame draws «Columns» as a plain button of the bar (mentions-2),
		// not as the timeline's second-rank one (s-contacts-7).
		cols := bind.Columns(*c, columnWords)
		trigger := cols.Trigger.(w.Button)
		trigger.Secondary = true
		cols.Trigger, cols.Menu.Pop = trigger, w.MenuUnder
		items = append(items, cols)
		// «⋯» holds the twin of what leaves the bar as it narrows:
		// the same Columns item without anything to follow.
		// ждёт библиотеку: U-5.5 #23
		items = append(items, w.Drop{
			Trigger: w.Button{Icon: "dots", Title: "More"},
			More:    true,
			Menu: w.Menu{
				Items:  []w.MenuPart{w.MenuItem{Icon: bind.Icon(c.Icon), Label: string(c.Label)}},
				Pop:    w.MenuUnderEnd,
				Inline: true,
			},
		})
	}
	return w.Bar{
		Items: items,
		Right: &w.BarRight{Items: []w.BarPart{w.Mono{Text: "newest first"}}, Secondary: true},
	}
}

// Rail is the page's rail alone and the form its ticks send.
func Rail(r view.Rail) ([]w.RailPart, *w.PostForm) { return railParts(r), bind.RailForm(r, formRail) }
