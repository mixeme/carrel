// Package contact is the card of a contact, /app/contacts/{account}/{col}/{uid},
// drawn by frame «Контакт · карточка, чтение» (s-contacts-6) of the mockup,
// and after the sheet «rewrite the address» by its outcome's frame
// (s-contacts-16): the drafts frame2go printed for them, with the frames'
// data become the view model's (U-5.1, U-6.1).
package contact

import (
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// printID is Print of the card (U-10): a button of the third rank in the
// head, its twin first in «⋯» on a phone (note 69 of Typecase).
const printID = "record.print"

// The IDs of the page's forms: Send and the deletion post with no form of
// their own.
const (
	formSend   = "send"
	formDelete = "delete"
)

// back is the rail row's label under 641 px: «Back», where «Back to list» does
// not fit the phone's bottom bar (U-1.3).
const back = "Back"

// The screen's words (U-1.3): the lead of a difference, what joins the
// pieces of the meta line, the Drop of the neighbours in the head's meta
// line, what the timeline's inset says of the person it gathers.
const (
	lead           = "· "
	sep            = " · "
	neighboursWord = "Neighbours"
	ofWord         = "of"
	timelineHint   = "All records where this person takes part."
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
	rail = bind.RailWords{Toggle: "toggle", None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom"}
)

// icons are the icons of a record's kind in the timeline's inset (U-4).
var icons = map[view.Kind]w.Icon{
	view.KindEvent:   "cal",
	view.KindTask:    "task",
	view.KindNote:    "note",
	view.KindFile:    "file",
	view.KindContact: "con",
}

// Screen draws the card from its view model. It is read, not edited (U-6.1).
//
//   - The shell: the top bar; the rail of return — «Back to list», the
//     book's sources, the foot.
//   - The head: the photo (or the initials while there is none), the name,
//     where and who (Subtitle), the book; the actions on view — Edit, Send
//     where a letter can go, Print — and «⋯» with the record's menu (Move,
//     Copy, Export .vcf, Publish a link).
//   - After the sheet «rewrite the address», its outcome (Notices).
//   - The fields: phones and the birthday monospaced, the birthday's «in N
//     months» after it, the categories as tags, a phone or an address going
//     where it goes.
//   - The properties kept as the server sent them, folded, the button that
//     shows them (ForeignShow), and what they are.
//   - The same person in other books: the book's mark, its name leading to
//     the record there, how it differs; their number in the rubric.
//   - The timeline's inset: what the session's timeline found (its number in
//     the rubric), the last records, «Open the timeline».
//   - The source: the record's path, when it was read and whether it changed
//     on the server since.
//   - The deletion at the foot.
func Screen(p *view.ContactPage) w.Shell {
	// The answer to a write (s-contacts-16) and the card of a linked record
	// (s-contacts-33, s-dup-8) keep the old anatomy: their frames draw the
	// fields and the sections without the document's layout. The reading
	// card alone (s-contacts-6) is the object card: the name and the fields
	// in the document, the blocks in the column beside it, the place among
	// the book's records in the head's meta line.
	if p.LinkedRecord || len(p.Notices) > 0 {
		return answer(p)
	}
	t := bind.Top(p.Top, top)
	h := w.Head{Pad: w.HeadRule}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	h.Meta = bind.CardMeta(p.Source.Colour, view.Text(p.Source.Stamp), "", w.MarkH11, sep, neighboursWord, ofWord, p.Neighbours)
	acts, danger := actions(p)
	h.Acts = &w.Acts{Items: acts}
	doc := w.Doc{Items: []w.DocPart{docPhoto(p), docFields(p)}}
	layout := w.DocLayout{Items: []w.DocLayoutPart{doc, w.Docmeta{Sections: panel(p), Danger: dangerOf(danger)}}}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	main = append(main, layout)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// actions are the head's actions on view and the deletion apart: Edit, Send
// where a letter can go, Print (of the third rank) and «⋯» with the record's
// menu; the destructive one goes to the foot of the column.
func actions(p *view.ContactPage) (acts []w.ActsPart, danger []w.Button) {
	for _, a := range p.Actions {
		form := formSend
		if a.Danger {
			form = formDelete
		}
		b := bind.Button(a, form)
		b.Tertiary = a.ID == printID
		if a.Danger {
			danger = append(danger, b)
			continue
		}
		acts = append(acts, b)
	}
	if len(p.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: moreButton(p.LinkedRecord),
			Menu:    w.Menu{Items: append(bind.Twins(p.Actions, printID), bind.MenuItems(p.Menu, rail.ReadOnly)...), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	return acts, danger
}

// answer is the card an answer to a write leaves (s-contacts-16) and the
// card of a linked record (s-contacts-33, s-dup-8): the titles of the old
// head — the photo, the name, where and who, the book — and the sections of
// the old body: the fields, what Carrel keeps, the copies, the timeline, the
// source and the deletion.
func answer(p *view.ContactPage) w.Shell {
	h := w.Head{Title: &w.HeadTitle{Text: string(p.Name)}}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	switch {
	case p.LinkedRecord:
		// The linked record is no one copy: no photo of one, no source
		// (s-contacts-33).
	case p.PhotoHref != "":
		h.Photo = &w.HeadPhoto{Src: p.PhotoHref}
	default:
		h.Photo = &w.HeadPhoto{Initials: string(p.Avatar.Initials)}
	}
	if p.Subtitle != "" {
		h.Subs = append(h.Subs, w.HeadSub{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}})
	}
	if !p.LinkedRecord {
		h.Subs = append(h.Subs, bind.SourceSub(p.Source.Colour, view.Text(p.Source.Stamp)))
	}
	acts, danger := actions(p)
	h.Acts = &w.Acts{Items: acts}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	fields := w.Fields{}
	for _, f := range p.Fields {
		fields.Items = append(fields.Items, bind.FieldsItem(f, lead))
	}
	main = append(main, fields)
	if sec := keptSec(p); sec != nil {
		main = append(main, *sec)
	}
	if len(p.Books) > 0 {
		var lines [][]w.SecItemPart
		for _, f := range p.Books {
			lines = append(lines, bind.Book(f, lead))
		}
		rubric := "The same person in other books"
		if p.LinkedRecord {
			rubric = "Where this person is kept"
		}
		main = append(main, w.Sec{Items: []w.SecPart{
			w.Rubric{Text: rubric, Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Books)), Tone: w.BadgeLinked}}},
			w.SecList{Items: lines, Gap: w.StackGapTight},
		}})
	}
	main = append(main, timelineSec(p))
	if p.LinkedRecord {
		// Everything any copy holds, the timeline too; the source and the
		// deletion are a copy's (s-contacts-33; Р-78).
		t := bind.Top(p.Top, top)
		return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
	}
	main = append(main, sourceSec(p))
	for _, b := range danger {
		main = append(main, w.Danger{Button: b})
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// docPhoto is the person in the document (s-contacts-6): the face beside the
// name — the initials while there is none —, the name and where and who
// under it.
func docPhoto(p *view.ContactPage) w.DocPart {
	photo := &w.HeadPhoto{Large: true}
	if p.PhotoHref != "" {
		photo.Src = p.PhotoHref
	} else {
		photo.Initials = string(p.Avatar.Initials)
	}
	d := w.DocPhoto{Photo: photo, Title: &w.DocTitle{Text: string(p.Name)}}
	if p.Subtitle != "" {
		d.Sub = &w.DocSub{Parts: []w.DocSubPart{w.Text(p.Subtitle)}}
	}
	return d
}

// docFields are the card's fields in the document (s-contacts-6): phones and
// the birthday monospaced, the categories as tags, a phone or an address
// going where it goes.
func docFields(p *view.ContactPage) w.Fields {
	fs := w.Fields{Variant: w.FieldsLetter}
	for _, f := range p.Fields {
		fs.Items = append(fs.Items, bind.FieldsItem(f, lead))
	}
	return fs
}

// panel is the column beside the document, in the frame's order
// (s-contacts-6): the same person in other books, the timeline, what Carrel
// keeps as the server sent it, the source.
func panel(p *view.ContactPage) []w.DocmetaSec {
	var secs []w.DocmetaSec
	if len(p.Books) > 0 {
		refs := w.DocRefs{}
		for _, f := range p.Books {
			ref := w.DocRef{Mark: &w.Mark{Colour: string(f.Colour), Size: w.MarkH11Inline}, Name: string(f.Label), Href: f.Href}
			if f.Value != "" {
				ref.What = w.Dim{Parts: []w.Inline{w.Text(lead + string(f.Value))}}
			}
			refs.Items = append(refs.Items, ref)
		}
		secs = append(secs, w.DocmetaSec{
			Title: w.Rubric{Text: "The same person in other books", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Books)), Tone: w.BadgeLinked}}},
			Items: []w.DocmetaPart{refs},
		})
	}
	secs = append(secs, timelinePanel(p))
	if p.ForeignShow != nil || len(p.Foreign) > 0 {
		sec := w.DocmetaSec{Title: w.Rubric{Text: "Kept as the server sent them"}}
		if p.ForeignShow != nil {
			// The number of kept properties is a badge of the rubric, the
			// button beside it (s-contacts-6, as s-notes-2 draws it).
			show := bind.Button(*p.ForeignShow, "")
			show.Small = true
			sec.Title.Items = []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Foreign))}, show}
		} else {
			var lines []bind.DiagLine
			for _, f := range p.Foreign {
				lines = append(lines, bind.DiagLine{Name: string(f.Label), Value: firstLine(string(f.Value))})
			}
			sec.Items = append(sec.Items, bind.Diag(lines...))
		}
		sec.Items = append(sec.Items, w.SecHint{Text: "Properties Carrel does not edit are stored byte for byte and go back untouched."})
		secs = append(secs, sec)
	}
	if p.Source.Path != "" {
		read := string(p.Source.LastRead)
		if p.Source.Compared != "" {
			read += " · " + string(p.Source.Compared)
		}
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Source"}, Items: []w.DocmetaPart{
			bind.Diag(bind.DiagLine{Name: "Path", Value: string(p.Source.Path)}, bind.DiagLine{Name: "Read", Value: read})}})
	}
	return secs
}

// timelinePanel is the timeline's inset in the column (s-contacts-6): the
// number of records the session's timeline found — a badge linked — and the
// button that opens it, the last records, what they are.
func timelinePanel(p *view.ContactPage) w.DocmetaSec {
	title := w.Rubric{Text: "Timeline"}
	var items []w.RubricPart
	if p.TimelineCount != nil {
		items = append(items, w.Badge{Label: strconv.Itoa(*p.TimelineCount), Tone: w.BadgeLinked})
	}
	if p.More.Href != "" {
		items = append(items, w.Button{Label: string(p.More.Label), Icon: bind.Icon(p.More.Icon), Href: p.More.Href, Small: true})
	}
	title.Items = items
	sec := w.DocmetaSec{Title: title}
	// The words stand over the records (s-contacts-6).
	sec.Items = append(sec.Items, w.SecHint{Text: timelineHint})
	if len(p.Timeline) > 0 {
		refs := w.DocRefs{}
		for _, r := range p.Timeline {
			when := string(r.Kind)
			if when != "" && r.When != "" {
				when = string(r.Kind) + " · " + string(r.When)
			}
			refs.Items = append(refs.Items, w.DocRef{Name: string(r.Title), Href: r.Href, What: w.Dim{Parts: []w.Inline{w.Text(lead + when)}}})
		}
		sec.Items = append(sec.Items, refs)
	}
	return sec
}

// keptSec is «Kept as the server sent them» of the answer's body
// (s-contacts-16).
func keptSec(p *view.ContactPage) *w.Sec {
	if p.ForeignShow == nil && len(p.Foreign) == 0 {
		return nil
	}
	sec := []w.SecPart{w.Rubric{Text: "Kept as the server sent them"}}
	if p.ForeignShow != nil {
		// The number of kept properties is a badge of the rubric, the button
		// beside it (s-contacts-16): «Kept as the server sent them [3] Show».
		show := bind.Button(*p.ForeignShow, "")
		show.Small = true
		sec[0] = w.Rubric{Text: "Kept as the server sent them", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Foreign))}, show}}
	} else {
		var lines [][]w.SecItemPart
		for _, f := range p.Foreign {
			lines = append(lines, []w.SecItemPart{w.Mono{Text: string(f.Label)}, w.Text(" "), w.Text(f.Value)})
		}
		sec = append(sec, w.SecList{Items: lines})
	}
	sec = append(sec, w.SecHint{Text: "Properties Carrel does not edit are stored byte for byte and go back untouched."})
	return &w.Sec{Items: sec}
}

// timelineSec is the timeline's inset of the answer's body (s-contacts-16).
func timelineSec(p *view.ContactPage) w.Sec {
	rubric := w.Rubric{Text: "Timeline"}
	if p.TimelineCount != nil {
		rubric.Items = []w.RubricPart{w.Mono{Text: strconv.Itoa(*p.TimelineCount), Variant: w.MonoTight}}
	}
	timeline := []w.SecPart{rubric}
	if len(p.Timeline) > 0 {
		var rows []w.ListRow
		for _, r := range p.Timeline {
			rows = append(rows, w.LinkedRow{
				Mark:   w.Mark{Colour: string(r.Colour)},
				Icon:   icons[r.Kind],
				Title:  string(r.Title),
				Detail: string(r.When) + " · " + string(r.Why),
				Href:   r.Href,
			})
		}
		timeline = append(timeline, w.List{Rows: rows})
	}
	timeline = append(timeline, w.SecActs{Items: []w.Button{bind.Button(p.More, "")}})
	return w.Sec{Items: timeline}
}

// sourceSec is the source's rubric of the answer's body (s-contacts-16): the
// record's path, when it was read and whether it changed on the server since.
func sourceSec(p *view.ContactPage) w.Sec {
	read := string(p.Source.LastRead)
	if p.Source.Compared != "" {
		read += " · " + string(p.Source.Compared)
	}
	return w.Sec{Items: []w.SecPart{
		w.Rubric{Text: "Source"},
		bind.Diag(bind.DiagLine{Name: "Path", Value: string(p.Source.Path)}, bind.DiagLine{Name: "Read", Value: read}),
	}}
}

// dangerOf is the deletion at the column's end; nil where there is none.
func dangerOf(bs []w.Button) *w.Danger {
	if len(bs) == 0 {
		return nil
	}
	b := bs[0]
	b.Icon = ""
	return &w.Danger{Button: b, Space: w.DangerAtEnd}
}

// firstLine is a value's first line, «…» after it when more follow.
func firstLine(v string) string {
	for i := 0; i < len(v); i++ {
		if v[i] == '\n' {
			return v[:i] + "…"
		}
	}
	return v
}

// Forms are the forms of the actions that post with none of their own: Send
// and the deletion, the notices' buttons and the menus' items that post
// (Sign out).
func Forms(p *view.ContactPage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(p.Menu)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	for _, a := range p.Actions {
		if a.Method != "POST" || !a.Enabled {
			continue
		}
		id := formSend
		if a.Danger {
			id = formDelete
		}
		out = append(out, bind.ActionForm(a, id))
	}
	return out
}

// railParts is the card's rail: the section's own (s-contacts-6), or the back
// rail of an answer to a write (s-contacts-16) — «Back to list», with the
// phone's short «Back» (U-1.3), on that row alone.
func railParts(r view.Rail) []w.RailPart {
	nav := w.Nav{}
	for _, n := range r.Nav {
		it := bind.NavItem(n)
		if n.ID == "nav.back" {
			it.Short = back
		}
		nav.Items = append(nav.Items, it)
	}
	parts := []w.RailPart{nav}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// moreButton is the «⋯» of the head: on a linked record's card the narrow
// icon button its frame draws (s-contacts-33, s-agenda-25, s-tasks-17).
func moreButton(linked bool) w.Button {
	b := w.Button{Icon: "dots", Title: "More"}
	if linked {
		b.Variant = w.ButtonPadX3
	}
	return b
}
