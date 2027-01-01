// Package search is the result of a search across every ticked collection,
// /app/search, drawn by frames «Поиск по всем источникам» (s-find-1), «Поиск
// идёт» (s-find-4) and the column of the result in its states (s-find-5 …
// -10) of the mockup: the draft frame2go printed for s-find-1, with the
// frame's data become the view model's (U-5.1, U-6.1; Typecase's note 114).
package search

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The IDs of the page's forms: the rail's (its ticks submit it) and Stop of
// a search that runs (s-find-4).
const (
	formRail = "rail"
	formStop = "search-stop"
)

// The screen's words (U-1.3): the shell's; the page without a query — its
// title, its field and button, the rubric of the history (s-find-6); the
// rubric of each kind; the sign of a task; the dash of what is not there.
var (
	top = bind.TopWords{
		Brand:  w.Brand{Logo: &w.Logo{Label: "Carrel", ViewBox: "4.79 -31.36 291.08 116.63"}},
		Search: "Search everything…",
		NewKey: "n", SearchKey: "/",
		Theme: bind.ThemeWords{Label: "Theme", Auto: "Auto", Light: "Light", Dark: "Dark"},
		Keys:  bind.KeysWords{Label: "Keyboard shortcuts", Icon: "search", Key: "?", Sheet: "keys"},
		More:  w.Button{Icon: "chev", Title: "More to create"},
	}
	// The sources asked: a number for what each found, none while it is
	// still asked (s-find-4), no «ro» — the search writes nowhere (s-find-1).
	rail = bind.RailWords{Form: formRail, Toggle: "toggle", Tags: "Tags", Davloom: "davloom"}
)

const (
	searchTitle = "Search"
	lookFor     = "What to look for"
	searchLabel = "Search"
	recent      = "Recent searches"
	notDone     = "Not done"
	done        = "Done"
	none        = "—"
	sep         = " · "
	mailRubric  = "Mail"
	albumRubric = "Albums"
	albumWord   = "album"
	albumIcon   = "grid"
)

// kinds are the groups of the result in its order (S-14.1), each with its
// rubric.
var kinds = []struct {
	kind   view.Kind
	rubric string
}{
	{view.KindContact, "Contacts"},
	{view.KindEvent, "Events"},
	{view.KindTask, "Tasks"},
	{view.KindNote, "Notes"},
	{view.KindFile, "Files"},
}

// Screen draws the search from its view model.
//
//   - The shell: the top bar — the query in its field, the door to the
//     search again (Refresh: when the pass ended, off while it runs); the
//     rail of sections and «Sources» — the collections asked, each with
//     what it found, one that did not answer in error —, the foot.
//   - Without a query (s-find-6): «Search», what it would search, the field
//     «What to look for» with Search, the recent searches as links.
//   - The head: the query in quotes, what was found; the kinds as segments.
//   - The bar of the pass (s-find-1, -4, -5, -9, -10): what it says; while
//     it runs Stop (its form under it); a pass that ended — how long it
//     took, and the red «N failed» with its menu of refusals.
//   - The kinds in their order, each with its count, a row for each record
//     in the look of its kind (note 114): a contact's face, an event's day
//     and the time beside the place, a task's sign and due, a note's
//     excerpt, a file's size, time and access — the match in bold.
//   - Nothing to show (s-find-5, -7, -9): the words of why; the notice of
//     too many searches (s-find-8); the line about files.
func Screen(p *view.SearchPage) w.Shell {
	t := bind.Top(p.Top, top)
	var main []w.MainPart
	main = append(main, bind.Notices(p.Notices, w.MsgFlushSides)...)
	if p.Query == "" {
		main = append(main, noQuery(p)...)
		return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
	}
	main = append(main, head(p))
	if r, ok := Bar(p); ok {
		main = append(main, r)
		if stop, ok := stopAction(&p.Poll); ok {
			main = append(main, bind.ActionForm(stop, formStop))
		}
	}
	for _, k := range kinds {
		var rows []w.ListRow
		for _, r := range p.Results {
			if r.Kind == k.kind && !r.Letter && !r.Album {
				rows = append(rows, row(r))
			}
		}
		if len(rows) == 0 {
			continue
		}
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: k.rubric, Form: w.RubricInline}, Count: &w.Num{Value: len(rows)}},
			w.List{Rows: rows})
	}
	// Albums stand in a group of their own after the files (s-find-1).
	var albums []w.ListRow
	for _, r := range p.Results {
		if r.Album {
			albums = append(albums, row(r))
		}
	}
	if len(albums) > 0 {
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: albumRubric, Form: w.RubricInline}, Count: &w.Num{Value: len(albums)}},
			w.List{Rows: albums})
	}
	// The letters of the mailboxes last, in a group of their own
	// (s-mailbox-14): in the results they are usually the most, and before
	// the records they would hide them.
	var letters []w.ListRow
	for _, r := range p.Results {
		if r.Letter {
			letters = append(letters, row(r))
		}
	}
	if len(letters) > 0 {
		main = append(main,
			w.ListGroup{Title: w.Rubric{Text: mailRubric, Form: w.RubricInline}, Count: &w.Num{Value: len(letters)}},
			w.List{Rows: letters})
	}
	if p.Empty != "" {
		main = append(main, w.Empty{Parts: []w.EmptyPart{w.Text(p.Empty)}})
	}
	if len(p.Note) > 0 {
		main = append(main, w.Msg{Parts: msgParts(p.Note)})
	}
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// Forms are the page's forms: the rail's, the retries of its sources, the
// items of the menus that post (Sign out).
func Forms(p *view.SearchPage) []w.PostForm {
	out := bind.TopForms(p.Top)
	if f := bind.RailForm(p.Rail, formRail); f != nil {
		out = append(out, *f)
	}
	out = append(out, bind.PollForms(&p.Poll)...)
	return append(out, bind.NoticeForms(p.Notices)...)
}

// head is the query in quotes and what was found; the kinds as segments.
// With mail among the sources the kinds are seven — the frame folds them
// into a SegFold (s-mailbox-14); without it s-find-1 draws the bare switch
// (s-find-1).
func head(p *view.SearchPage) w.Head {
	h := w.Head{Title: &w.HeadTitle{Text: "«" + string(p.Query) + "»"}}
	if p.Subtitle != "" {
		h.Subs = []w.HeadSub{{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}}}
	}
	if len(p.Results) > 0 && len(p.Bar.Segments) > 0 {
		seg := w.Seg{}
		for _, a := range p.Bar.Segments {
			seg.Options = append(seg.Options, bind.SegOption(a))
		}
		if folded(p.Bar.Segments) {
			h.Acts = &w.Acts{Items: []w.ActsPart{w.SegFold{Seg: seg}}}
		} else {
			h.Acts = &w.Acts{Items: []w.ActsPart{seg}}
		}
	}
	return h
}

// folded says whether the kinds go into a SegFold: the segment of letters
// makes the bar one the frame folds (s-mailbox-14). The screen has the
// segment's words — the view model's label — and tells it so.
func folded(segments []view.Action) bool {
	// Seven kinds — All and six of them, with mail or with albums (s-find-1,
	// s-mailbox-14) — are one the frame folds into a SegFold.
	return len(segments) > 6
}

// noQuery is the page without a query (s-find-6): «Search» and what it would
// search; the field and Search; the recent searches, each a link to its
// result with how much it found and when.
func noQuery(p *view.SearchPage) []w.MainPart {
	h := w.Head{Title: &w.HeadTitle{Text: searchTitle}}
	if p.Subtitle != "" {
		h.Subs = []w.HeadSub{{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}}}
	}
	name := p.Top.Search.Name
	form := w.Form{Action: p.Top.Search.Action, Method: "get", Items: []w.FormPart{
		w.Field{Label: lookFor, Width: w.FieldLG, Parts: []w.FieldPart{w.Input{Kind: w.InputSearch, Name: name, Label: lookFor, Focus: true}}},
		w.Field{Label: " ", Parts: []w.FieldPart{w.Button{Label: searchLabel, Kind: w.ButtonPrimary, Submit: true}}},
	}}
	out := []w.MainPart{h, form}
	if hs := p.Top.Search.History; len(hs) > 0 {
		items := []w.MenuPart{w.MenuHeading{Rubric: w.Rubric{Text: recent, Form: w.RubricItem}}}
		for _, r := range hs {
			trail := string(r.Outcome)
			if r.When != "" {
				trail += sep + string(r.When)
			}
			items = append(items, w.MenuItem{Icon: "clock", Label: string(r.Query), Href: r.Href,
				Trail: w.Mono{Text: trail, Variant: w.Mono11DustyTight, Place: w.Pushed}})
		}
		out = append(out, w.Pad{Items: []w.PadPart{w.Menu{Items: items, Width: w.MenuWidthFull}}})
	}
	return out
}

// Bar is the bar of the pass on this page (runbar), and whether it stands:
// the page's and the zone poll's.
func Bar(p *view.SearchPage) (w.Runbar, bool) { return runbar(&p.Poll) }

// runbar is the bar of the pass, one rule in every state (Typecase's notes
// 118 and 208): while it runs the meter, once it is over the dot of how it
// ended (bind.RunResult); what it says in two lengths (bind.RunSay); after
// them the red «N failed» with its menu when a source refused; while it
// runs Stop pushed, once it is over how long ago it answered. No bar
// before a pass (no query, nothing ticked, too many).
func runbar(p *view.PollBar) (w.Runbar, bool) {
	if p.TaskID == "" {
		return w.Runbar{}, false
	}
	bar := w.Runbar{Result: bind.RunResult(p), Parts: []w.RunbarPart{bind.RunSay(p)}}
	if bar.Result == w.RunGoing {
		bar.Meter = w.Meter{Percent: p.Percent}
	}
	if p.Failed != "" {
		bar.Parts = append(bar.Parts, bind.Refusals(p))
	}
	switch {
	case p.Running:
		if stop, ok := stopAction(p); ok {
			bar.Parts = append(bar.Parts, w.Push{Items: []w.PushPart{w.Button{Label: string(stop.Label), Small: true, Form: formStop}}})
		}
	case p.Aside != "":
		bar.Parts = append(bar.Parts, w.Mono{Text: string(p.Aside), Place: w.Pushed})
	}
	return bar, true
}

// stopAction is Stop of a pass that runs.
func stopAction(p *view.PollBar) (view.Action, bool) {
	if !p.Running {
		return view.Action{}, false
	}
	for _, a := range p.Actions {
		if a.ID == "poll.stop" && a.Enabled && a.Method == "POST" {
			return a, true
		}
	}
	return view.Action{}, false
}

// row is a record of the result in the columns of its own section (the
// owner's verdict of 09.12.2026: «Идея была показывать столбцы, как в
// разделе»; s-find-1, s-find-4, s-mailbox-14): one row for every kind, its
// cells the kind's — a contact's phone, email and organisation, an event's
// day, time and place, a task's due and share, a note's excerpt and day, a
// file's size, stamp and access, a letter's day, who wrote it and to whom —
// and the kind's mark beside the name. The number of columns differs by
// kind, and that is meant: the row is the section's own, not a common grid.
func row(r view.FindRow) w.ListRow {
	title := []w.Inline{w.Text(r.Title)}
	if len(r.Marked) > 0 {
		title = bind.Inlines(r.Marked)
	}
	c := w.ColumnRow{Mark: w.Mark{Colour: string(r.Colour)}, Href: r.Href}
	if r.Letter {
		// A letter is no kind of record (C-2.1): the day it came, the topic,
		// who wrote it and to whom, and where it lies.
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnDate, Text: or(r.When)},
			{Column: w.ColumnName, Parts: title, Icon: "mail"},
			{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(string(r.Detail))}},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
		return c
	}
	if r.TitleBadge != nil {
		b := bind.Badge(*r.TitleBadge)
		c.TitleBadge = &b
	}
	if r.Album {
		// An album (s-find-1): the grid mark, how many materials it holds,
		// the word of its kind and the day it changed, and no tick: an
		// album is put together, not done.
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnName, Parts: title, Icon: albumIcon},
			{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(or(r.Detail))}},
			{Column: w.ColumnKind, Text: albumWord},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
			{Column: w.ColumnDate, Text: or(r.When)},
		}
		return c
	}
	icon := kindIcons[r.Kind]
	switch r.Kind {
	case view.KindContact:
		// The kind's mark beside the name, and no avatar: a result is the
		// section's row, and the search has no room for a face (s-find-1).
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnName, Parts: title, Icon: icon},
			{Column: w.ColumnPhone, Text: or(r.Subtitle)},
			{Column: w.ColumnEmail, Text: or(r.Detail)},
			{Column: w.ColumnOrg, Text: or(r.Caption)},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
	case view.KindEvent:
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnDate, Text: or(r.When)},
			{Column: w.ColumnName, Parts: title, Icon: icon},
			{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(string(r.Detail))}},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
	case view.KindTask:
		// A sign, not a button: a task is ticked in its list or on its card.
		c.Tick = &w.Tick{Sign: true, Done: r.Done, Label: notDone}
		if r.Done {
			c.Tick.Label = done
		}
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnName, Parts: title, Icon: icon},
			{Column: w.ColumnDue, Text: or(r.When)},
			{Column: w.ColumnComplete, Text: or(r.Progress)},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
	case view.KindNote:
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnName, Parts: title, Icon: icon},
			{Column: w.ColumnExcerpt, Text: or(r.Detail)},
			{Column: w.ColumnDate, Text: or(r.When)},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
	default:
		// A file: its collection's mark where a folder has its tick (note 114
		// p. 3) — the result has no bar of actions over what is ticked.
		c.Cells = []w.ColumnCell{
			{Column: w.ColumnName, Parts: title, Icon: bind.Icon(r.Icon)},
			{Column: w.ColumnValue, Text: string(r.Size)},
			{Column: w.ColumnChanged, Text: or(r.Changed)},
			{Column: w.ColumnDetail, Parts: []w.Inline{w.Text(string(r.Access))}},
			{Column: w.ColumnSource, Text: string(r.Stamp)},
		}
	}
	return c
}

// railParts is the rail of sections, the sources asked and the foot.
func railParts(r view.Rail) []w.RailPart {
	nav := bind.Nav(r.Nav)
	parts := append([]w.RailPart{nav}, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// msgParts are the pieces of a line in their faces.
func msgParts(rs view.Runs) []w.MsgPart {
	var out []w.MsgPart
	for _, in := range bind.Inlines(rs) {
		if p, ok := in.(w.MsgPart); ok {
			out = append(out, p)
		}
	}
	return out
}

// or is a value, or the dash where the model has none.
func or(t view.Text) string {
	if t == "" {
		return none
	}
	return string(t)
}

// Rail is the page's rail alone and the form its ticks send: the end of a
// poll brings it out of band (C-7.4; Typecase's note 124).
func Rail(r view.Rail) ([]w.RailPart, *w.PostForm) { return railParts(r), bind.RailForm(r, formRail) }

// PollBar is the bar of a pass alone (runbar), whether it stands: a pass's
// stream and its fallback bring it.
func PollBar(p *view.PollBar) (w.Runbar, bool) { return runbar(p) }
