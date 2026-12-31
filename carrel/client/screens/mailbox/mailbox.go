// Package mailbox is the section Mail: a folder of the person's own mailbox,
// /app/mail/{mailbox}/{folder…}, and the section with no mailbox yet,
// /app/mail — drawn by frames «Почта · входящие» (s-mailbox-1), «Почта ·
// ящика ещё нет» (s-mailbox-2), «Входящие · выбраны три письма»
// (s-mailbox-3) and the move on a server without UIDPLUS (s-mailbox-5) of
// the mockup's chapter 7.24 (carrel-mailbox.md M-4, M-5).
package mailbox

import (
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The IDs of the page's forms: the letters chosen (each row's tick and the
// bar's buttons submit it).
const formSelect = "mail-sel"

// The screen's words (U-1.3) for the shell.
var (
	top = bind.TopWords{
		Brand:  w.Brand{Logo: &w.Logo{Label: "Carrel", ViewBox: "4.79 -31.36 291.08 116.63"}},
		Search: "Search everything…",
		NewKey: "n", SearchKey: "/",
		Theme: bind.ThemeWords{Label: "Theme", Auto: "Auto", Light: "Light", Dark: "Dark"},
		Keys:  bind.KeysWords{Label: "Keyboard shortcuts", Icon: "search", Key: "?", Sheet: "keys"},
		More:  w.Button{Icon: "chev", Title: "More to create"},
	}
	rail = bind.RailWords{None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom", External: "external"}
)

// The screen's words (U-1.3): how many are chosen, the bar's «⋯».
const (
	selected = " selected"
	more     = "More"
	dotsIcon = "dots"
	// nothing is what the bar says before a letter is chosen.
	nothing = "Tick letters to act on them"
)

// The names of the contract the screen places by (C-7.5): what the bar of
// the chosen holds, and which of them go under «⋯» where the bar is narrow
// (s-mailbox-3: Read, Unread, Important and Spam, the rarer ones).
const (
	moveID      = "mail.move"
	selectAllID = "mail.select.all"
)

var secondary = map[string]bool{"mail.read": true, "mail.unread": true, "mail.flag": true, "mail.spam": true}

// Screen draws the folder from its view model, in the state the model is in.
//
//   - The shell (U-2.1): the top bar; the rail — the sections with Mail
//     open, each mailbox by its label and mark with its folders and their
//     unread counts, one that did not answer with why and Retry; the foot
//     with Connect a mailbox.
//   - The head: the folder's name, the line under it — the mailbox, its
//     address, how many letters and unread, the order —, Write.
//   - The notices.
//   - The bar of the chosen while letters are chosen: their size, Read,
//     Unread, Important, Move to with its menu, Archive, Spam, Trash, «⋯»
//     with the rarer ones, how many, Select all, Clear selection. The frame
//     draws it only with letters chosen (s-mailbox-1, -3); without a script
//     the ticks it takes still need it, so it stands then too (tc-nojs).
//   - The letters: each row its tick, its flag, who sent it, its topic with
//     the beginning of its text, the clip, its size and when it came.
//   - «Show 50 more» under the list.
//   - No mailbox: what the mail of a mailbox is and Connect a mailbox.
func Screen(p *view.MailFolderPage) w.Shell {
	main := []w.MainPart{head(p)}
	main = append(main, carried(p.Notices)...)
	main = append(main, bind.Notices(said(p.Notices), w.MsgSpacePage)...)
	switch {
	case p.Empty != nil:
		// The empty words stand in their 580 column (s-mailbox-2).
		main = append(main, w.Empty{Parts: bind.EmptyParts(*p.Empty), Column: true})
	case p.NotRead:
	default:
		// Without a script the bar stands whenever the folder has rows:
		// their ticks and its buttons are what chooses and acts on them;
		// with one it appears with the first tick (the owner's decision of
		// 09.10.2026, Bar.NoScript).
		if p.Select != nil && len(p.Rows) > 0 {
			main = append(main, selection(p))
		}
		main = append(main, list(p))
		if p.More != nil {
			main = append(main, w.Empty{Parts: []w.EmptyPart{bind.Span(*p.More, w.FaceAccent)}, Variant: w.EmptyDusty})
		}
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// carried is the notices the list itself carries, above it: the move that
// left letters struck through on a server without UIDPLUS — the sign in a
// row with the arrow icon, «The letters are copied to ‹Стройка›…»
// (s-mailbox-5).
func carried(ns []view.Notice) []w.MainPart {
	var out []w.MainPart
	for _, n := range ns {
		if n.Role != view.NoticeInfo {
			continue
		}
		out = append(out, bind.Notice(n, w.MsgSpacePage))
	}
	return out
}

// said is the notices the page says over its content — all but the ones the
// list carries.
func said(ns []view.Notice) []view.Notice {
	out := make([]view.Notice, 0, len(ns))
	for _, n := range ns {
		if n.Role != view.NoticeInfo {
			out = append(out, n)
		}
	}
	return out
}

// Forms are the page's forms: the top bar's, the letters chosen, each row's
// flag, the foot's and the notices'.
func Forms(p *view.MailFolderPage) []w.PostForm {
	out := bind.TopForms(p.Top)
	if p.Select != nil {
		out = append(out, bind.PostForm(*p.Select, formSelect))
	}
	for _, r := range p.Rows {
		if r.Flag.Enabled && r.Flag.Method == "POST" {
			out = append(out, bind.ActionForm(r.Flag, r.Flag.ID))
		}
	}
	out = append(out, bind.FootForms(p.Rail)...)
	return append(out, bind.NoticeForms(p.Notices)...)
}

// railParts is the rail: the sections, the mailboxes with their folders —
// or the rubric that says there is none —, the foot.
func railParts(r view.Rail) []w.RailPart {
	nav := bind.Nav(r.Nav)
	parts := []w.RailPart{nav}
	parts = append(parts, bind.Sources(r, rail)...)
	for _, b := range r.Mailboxes {
		sec := w.RailSec{Items: []w.RailSecPart{w.Rubric{Items: []w.RubricPart{w.Line{
			Items: []w.LinePart{w.Mark{Colour: string(b.Colour), Size: w.MarkH11}, w.Text(b.Label)},
			Gap:   w.LineGapNormal,
		}}}}}
		if b.Failed != "" {
			sec.Failed, sec.Why = string(b.Failed), string(b.Why)
			if b.Retry != nil {
				retry := bind.Button(*b.Retry, "")
				sec.Retry = &retry
			}
			parts = append(parts, sec)
			continue
		}
		tree := w.Tree{Variant: w.TreePadded}
		for _, f := range b.Folders {
			row := w.TreeRow{Icon: bind.Icon(f.Icon), Label: string(f.Label), Href: f.Href}
			if f.Unread != nil {
				row.Count = &w.Num{Value: *f.Unread}
			}
			tree.Rows = append(tree.Rows, row)
			if f.On {
				tree.On = len(tree.Rows)
			}
		}
		sec.Items = append(sec.Items, tree)
		parts = append(parts, sec)
	}
	return append(parts, bind.Foot(r, rail))
}

// head is the folder's head: its name, the line under it, Write and the
// folder's «⋯» (s-mailbox-40, -43): New folder inside it, Download as .zip,
// Rename folder, Delete folder. The menu names no zone: its links go as the
// links of the other «⋯» menus do — a sheet's address answers a page, the
// download its file.
func head(p *view.MailFolderPage) w.Head {
	h := w.Head{Title: &w.HeadTitle{Text: string(p.Title)}, Subs: bind.Sub(p.Subtitle)}
	var acts []w.ActsPart
	if p.Write != nil {
		acts = append(acts, bind.Button(*p.Write, ""))
	}
	if len(p.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: w.Button{Icon: dotsIcon, Title: more, Variant: w.ButtonPadX3},
			Menu:    w.Menu{Items: bind.MenuItems(p.Menu, rail.ReadOnly), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	if len(acts) > 0 {
		h.Acts = &w.Acts{Items: acts}
	}
	return h
}

// selection is the bar of the letters chosen (s-mailbox-3): their size, the
// actions in the frame's order — each a button of the form of the chosen,
// its label a title where the bar is narrow —, «⋯» with the rarer ones,
// how many, Select all (with a script only) and Clear selection.
func selection(p *view.MailFolderPage) w.Bar {
	var items []w.BarPart
	if p.Selected > 0 {
		items = append(items, w.Mono{Text: string(p.SelectedSize), Variant: w.MonoMuted})
	} else {
		// Nothing chosen yet: the bar is there for the ticks alone, and
		// says so without a script (s-mailbox-1, -3).
		items = append(items, w.Mono{Text: nothing, Variant: w.MonoMuted})
	}
	items = append(items, w.BarSep{})
	var twins []w.MenuPart
	for _, a := range p.Actions {
		if a.ID == moveID {
			items = append(items, moveTo(p, a))
			continue
		}
		b := bind.Button(a, "")
		if a.Submits && a.Enabled {
			b.Form = formSelect
		}
		// The title says it whole where the label is short: «Mark as read»
		// (Action.Hint), and so does its twin under «⋯».
		title := string(a.Label)
		if a.Hint != "" {
			title = string(a.Hint)
		}
		b.Folds, b.Title, b.Secondary = true, title, secondary[a.ID]
		items = append(items, b)
		if secondary[a.ID] && a.Enabled {
			twins = append(twins, w.MenuItem{Icon: bind.Icon(a.Icon), Label: title, Form: formSelect, To: a.Href, Plain: a.Plain})
		}
	}
	if len(twins) > 0 {
		items = append(items, w.Drop{Trigger: w.Button{Icon: dotsIcon, Title: more}, More: true,
			Menu: w.Menu{Items: twins, Width: w.MenuWidth212, Pop: w.MenuUnderEnd}})
	}
	b := w.Bar{Items: items, Count: &w.BarCount{Text: strconv.Itoa(p.Selected) + selected}, Variant: w.BarSelection, NoScript: p.Selected == 0}
	if p.Select != nil && len(p.Select.Actions) > 0 {
		b.Right = &w.BarRight{}
		for _, a := range p.Select.Actions {
			// The button ticks the selection form (Pick) and asks the
			// selection address again; beside it a page without a script
			// follows the address the action keeps (Typecase's note 292).
			c := bind.Button(a, formSelect)
			c.Folds, c.Small, c.Title, c.ScriptOnly = true, true, string(a.Label), a.ID == selectAllID
			b.Right.Items = append(b.Right.Items, c)
			if a.Href != "" {
				b.Right.Items = append(b.Right.Items, w.Button{Label: string(a.Label), Icon: bind.Icon(a.Icon), Href: a.Href,
					Folds: true, Small: true, Title: string(a.Label), NoScript: true})
			}
		}
	}
	return b
}

// moveTo is Move to with its menu (s-mailbox-4): the mailbox's label as its
// rubric, the folders a letter can go to — each sends the form of the chosen
// to its own address —, and the line that answers «where is New folder?».
func moveTo(p *view.MailFolderPage, a view.Action) w.Drop {
	b := bind.Button(a, "")
	b.Href, b.Form, b.Menu, b.Folds, b.Title = "", "", true, true, string(a.Label)
	var items []w.MenuPart
	if box := openBox(p.Rail); box != "" {
		items = append(items, w.MenuHeading{Rubric: w.Rubric{Text: box}})
	}
	for _, it := range a.Arrow {
		items = append(items, w.MenuItem{Icon: bind.Icon(it.Icon), Label: string(it.Label), Form: formSelect, To: it.Href, Plain: it.Plain})
	}
	if p.MoveNote != "" {
		items = append(items, w.MenuSep{}, w.MenuItem{Label: string(p.MoveNote), Tone: w.MenuToneAside})
	}
	return w.Drop{Trigger: b, Menu: w.Menu{Items: items, Width: w.MenuWidth212, Pop: w.MenuUnder}}
}

// openBox is the label of the mailbox whose folder is open.
func openBox(r view.Rail) string {
	for _, b := range r.Mailboxes {
		for _, f := range b.Folders {
			if f.On {
				return string(b.Label)
			}
		}
	}
	return ""
}

// list is the letters of the page: each row its tick — a field of the form
// of the chosen —, its flag — the button of its own form —, who sent it,
// the topic and the beginning, the clip, the size and the date.
func list(p *view.MailFolderPage) w.List {
	l := w.List{}
	for _, r := range p.Rows {
		t := w.TickedOff
		if r.Selected {
			t = w.TickedOn
		}
		row := w.MailRow{
			Ticked: t, Send: w.Send{Of: formSelect, Name: p.SelectField, Value: r.UID},
			Important: r.Important,
			// A letter struck through after a move on a server without
			// UIDPLUS is drawn as moved, not as unread too (s-mailbox-5).
			Unread: r.Unread && !r.Done, On: r.Selected, Done: r.Done,
			From: string(r.From), Topic: string(r.Topic), Start: string(r.Start), Attached: r.Attached,
			Bytes: string(r.Size), Date: string(r.Date), Href: r.Href,
		}
		if r.Flag.Enabled && r.Flag.Method == "POST" {
			row.Flag = w.Send{Form: r.Flag.ID}
		}
		l.Rows = append(l.Rows, row)
	}
	return l
}
