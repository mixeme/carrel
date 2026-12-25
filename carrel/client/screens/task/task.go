// Package task is a task, /app/tasks/{account}/{col}/{uid}, drawn by frame
// «Задача · чтение» (s-tasks-2) of the mockup: the draft frame2go printed for
// it, with the frame's data become the view model's (U-5.1, U-6.3). It is
// read; the edit has its own address. Marking it done is no edit of the form
// but the same three properties the list's tick changes.
package task

import (
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// printID is Print of the card (U-10): a button of the third rank in the
// head, its twin first in «⋯» on a phone (note 69 of Typecase).
const printID = "record.print"

// The IDs of the page's forms: the deletion posts with no form of its own.
// The IDs of the page's forms: the deletion's, and Send's — the record into
// a letter by a POST of its own (Р23 of the server's kinds-parity list).
const (
	formDelete = "delete"
	formSend   = "send"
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
	rail = bind.RailWords{Toggle: "toggle", None: "—", ReadOnly: "ro", Tags: "Tags", Davloom: "davloom", External: "external"}
)

// The screen's words (U-1.3): the lead of a kind and a difference, what
// joins a related record's kind and day, the attachment kept inside the task.
const (
	lead           = "· "
	sep            = " · "
	inside         = "in the task"
	neighboursWord = "Neighbours"
	ofWord         = "of"
)

// The names of the contract the screen places by (C-7.5): Attach goes in the
// rubric of attachments, Mark done carries the tick's glyph.
const (
	attachID = "attach.add"
	doneID   = "task.done"
)

// Screen draws the task from its view model. It is read, not edited.
//
//   - The shell: the top bar; the rail of return — «Back to list», the
//     list's sources, the foot.
//   - The head: the title, where the task lives and — overdue — by how long,
//     in alarm; the actions on view — Edit, Mark done with its tick, Print —
//     and «⋯» with the record's menu (Move, Copy, Export .ics, Publish a
//     link).
//   - The notices, and what the server did not keep of the last save.
//   - The fields: Status, Due (overdue in alarm), Starts, Complete and
//     Priority monospaced, Reminders, Where, Link, the tags.
//   - The description; the attachments with Attach and its arrow, each where
//     it is kept; the related records with their kind and day; the people,
//     the organiser first, as an event's card names them (Р3 of the server's
//     kinds-parity list; no frame draws them yet — Typecase's task 179); the
//     same task in other lists; the source.
//   - The deletion at the foot.
func Screen(p *view.TaskPage) w.Shell {
	// The card of a linked record (s-tasks-17) keeps the old anatomy: its
	// frame draws the fields and the sections without the document's layout.
	// The reading card alone (s-tasks-2) is the object card: the name, the
	// fields and the description in the document, the blocks in the column
	// beside it, the place among the list's records in the head's meta line.
	if p.LinkedRecord {
		return linked(p)
	}
	t := bind.Top(p.Top, top)
	h := w.Head{Pad: w.HeadRule}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	h.Meta = bind.CardMeta(p.Source.Colour, view.Text(p.Source.Stamp), "", w.MarkH11, sep, neighboursWord, ofWord, p.Neighbours)
	acts, attach, danger := actions(p)
	h.Acts = &w.Acts{Items: acts}
	doc := w.Doc{Items: []w.DocPart{w.DocTitle{Text: string(p.Summary)}, docFields(p)}}
	if p.Body != "" {
		doc.Items = append(doc.Items, w.DocHeading{Text: "Description"}, w.Prose{Parts: []w.Inline{w.Text(string(p.Body))}})
	}
	layout := w.DocLayout{Items: []w.DocLayoutPart{doc, w.Docmeta{Sections: panel(p, attach), Danger: dangerOf(danger)}}}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	if p.Loss != nil {
		main = append(main, bind.Loss(*p.Loss, w.MsgSpacePage)...)
	}
	main = append(main, layout)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// linked is the card of a linked task (s-tasks-17): where it is kept, the
// fields and the sections of the old body, no source and no deletion.
func linked(p *view.TaskPage) w.Shell {
	h := w.Head{Title: &w.HeadTitle{Text: string(p.Summary)}, Subs: bind.Sub(p.Subtitle)}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	acts, attach, _ := actions(p)
	h.Acts = &w.Acts{Items: acts}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	for _, sec := range oldSections(p, attach) {
		main = append(main, sec)
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// actions are the head's actions on view, the Attach menu apart (the column
// wears it in its rubric, s-tasks-2) and the deletion apart (the foot of the
// column): Edit, Mark done with its tick, Send, Print of the third rank,
// «⋯» with the record's menu.
func actions(p *view.TaskPage) (acts []w.ActsPart, attach *view.Action, danger []w.Button) {
	for _, a := range p.Actions {
		switch {
		case a.ID == attachID:
			attach = &a
		case a.Danger:
			danger = append(danger, bind.Button(a, formDelete))
		case a.ID == doneID:
			b := bind.Button(a, bind.TickID(a))
			b.Tick = &w.Tick{Glyph: true, Done: p.Done}
			acts = append(acts, b)
		case a.Method == "POST":
			acts = append(acts, bind.Button(a, formSend))
		default:
			b := bind.Button(a, "")
			b.Tertiary = a.ID == printID
			acts = append(acts, b)
		}
	}
	if len(p.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: moreButton(p.LinkedRecord),
			Menu:    w.Menu{Items: append(bind.Twins(p.Actions, printID), bind.MenuItems(p.Menu, rail.ReadOnly)...), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	return acts, attach, danger
}

// docFields are the task's fields in the document (s-tasks-2): Status, Due
// (overdue in alarm), Starts, Complete and Priority monospaced, Reminders,
// Where, Link, the tags.
func docFields(p *view.TaskPage) w.Fields {
	fs := w.Fields{Variant: w.FieldsLetter}
	for _, f := range p.Fields {
		fs.Items = append(fs.Items, bind.FieldsItem(f, lead))
	}
	return fs
}

// panel is the column beside the document (s-tasks-2): the attachments with
// Attach in their rubric, the related records, the people, the same task in
// other lists, the source.
func panel(p *view.TaskPage, attach *view.Action) []w.DocmetaSec {
	var secs []w.DocmetaSec
	if attach != nil || len(p.Attach) > 0 {
		// The number of attachments is a badge of the rubric, the Attach
		// menu beside it (s-tasks-2).
		rubric := w.Rubric{Text: "Attachments", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Attach))}}}
		if attach != nil {
			b := bind.Button(*attach, "")
			b.Menu, b.Small = true, true
			rubric.Items = append(rubric.Items, w.Drop{Trigger: b, Menu: w.Menu{Items: append(bind.MenuItems(attach.Arrow, ""), bind.Uploads(attach.Arrow, upload)...), Width: w.MenuWidth212, Pop: w.MenuUnder}})
		}
		sec := w.DocmetaSec{Title: rubric}
		if len(p.Attach) > 0 {
			var items []w.DocmetaPart
			for _, a := range p.Attach {
				at := w.DocAttach{Name: string(a.Name), Size: w.Dim{Parts: []w.Inline{w.Text(lead + string(a.Type) + sep + string(a.Size))}}, Href: a.Href, From: bind.From(a.From)}
				if a.Inline {
					at.Where = w.Badge{Label: inside}
				}
				items = append(items, at)
			}
			sec.Items = items
		}
		secs = append(secs, sec)
	}
	if len(p.Related) > 0 {
		refs := w.DocRefs{}
		for _, r := range p.Related {
			about := bind.RelatedAbout(r, lead)
			ref := w.DocRef{Name: string(r.Title), Href: r.Href, What: w.Dim{Parts: []w.Inline{w.Text(about)}}}
			ref.From = bind.From(r.From)
			refs.Items = append(refs.Items, ref)
		}
		// The count of related records is a badge of the rubric (s-tasks-2:
		// «Related [0]»).
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Related", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Related))}}}, Items: []w.DocmetaPart{refs}})
	}
	if len(p.Attendees) > 0 {
		refs := w.DocRefs{}
		for _, a := range p.Attendees {
			name := string(a.Name)
			if a.Href == "" {
				name = string(a.Email)
			}
			ref := w.DocRef{Name: name, Href: a.Href, What: w.Dim{Parts: []w.Inline{w.Text(lead + string(a.Status))}}}
			if a.Colour != "" {
				ref.Mark = &w.Mark{Colour: string(a.Colour), Size: w.MarkH11Inline}
			}
			refs.Items = append(refs.Items, ref)
		}
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Attendees", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Attendees))}}}, Items: []w.DocmetaPart{refs}})
	}
	if len(p.Linked) > 0 {
		refs := w.DocRefs{}
		for _, f := range p.Linked {
			ref := w.DocRef{Mark: &w.Mark{Colour: string(f.Colour), Size: w.MarkH11Inline}, Name: string(f.Label), Href: f.Href}
			if f.Value != "" {
				ref.What = w.Dim{Parts: []w.Inline{w.Text(lead + string(f.Value))}}
			}
			refs.Items = append(refs.Items, ref)
		}
		secs = append(secs, w.DocmetaSec{
			Title: w.Rubric{Text: keptRubric(false), Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Linked)), Tone: w.BadgeLinked}}},
			Items: []w.DocmetaPart{refs},
		})
	}
	secs = append(secs, sourceSec(p))
	return secs
}

// oldSections are the sections of a linked task's body (s-tasks-17): the
// fields, the attachments, the related records, the people, the copies.
func oldSections(p *view.TaskPage, attach *view.Action) []w.MainPart {
	main := []w.MainPart{}
	fields := w.Fields{}
	for _, f := range p.Fields {
		fields.Items = append(fields.Items, bind.FieldsItem(f, lead))
	}
	main = append(main, fields)
	// The description stands before the attachments (s-tasks-17), as on the
	// reading card.
	if p.Body != "" {
		main = append(main, w.Sec{Items: []w.SecPart{w.Rubric{Text: "Description"}, w.Prose{Parts: []w.Inline{w.Text(string(p.Body))}}}})
	}
	if attach != nil || len(p.Attach) > 0 {
		// The linked card names the rubric without a counter (s-tasks-17).
		rubric := w.Rubric{Text: "Attachments"}
		if p.LinkedRecord {
			// The frame of a linked task draws no Attach menu there.
		} else if attach != nil {
			b := bind.Button(*attach, "")
			b.Menu, b.Small = true, true
			rubric.Items = []w.RubricPart{w.Drop{Trigger: b, Menu: w.Menu{Items: append(bind.MenuItems(attach.Arrow, ""), bind.Uploads(attach.Arrow, upload)...), Width: w.MenuWidth212, Pop: w.MenuUnder}}}
		}
		sec := []w.SecPart{rubric}
		if len(p.Attach) > 0 {
			sec = append(sec, w.SecList{Items: attachments(p.Attach), Gap: w.StackGapTight})
		}
		main = append(main, w.Sec{Items: sec})
	}
	if len(p.Related) > 0 {
		var lines [][]w.SecItemPart
		for _, r := range p.Related {
			about := bind.RelatedAbout(r, lead)
			lines = append(lines, bind.WithFrom([]w.SecItemPart{
				w.Span{Face: w.FaceAccent, Text: string(r.Title), Href: r.Href},
				w.Text(" "),
				w.Dim{Parts: []w.Inline{w.Text(about)}},
			}, r.From))
		}
		main = append(main, w.Sec{Items: []w.SecPart{w.Rubric{Text: "Related", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Related))}}}, w.SecList{Items: lines}}})
	}
	if len(p.Attendees) > 0 {
		var lines [][]w.SecItemPart
		for _, a := range p.Attendees {
			lines = append(lines, bind.Person(a, lead))
		}
		main = append(main, w.Sec{Items: []w.SecPart{w.Rubric{Text: "Attendees"}, w.SecList{Items: lines}}})
	}
	if len(p.Linked) > 0 {
		var lines [][]w.SecItemPart
		for _, f := range p.Linked {
			lines = append(lines, bind.Book(f, lead))
		}
		main = append(main, w.Sec{Items: []w.SecPart{
			w.Rubric{Text: keptRubric(true), Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Linked)), Tone: w.BadgeLinked}}},
			w.SecList{Items: lines, Gap: w.StackGapTight},
		}})
	}
	return main
}

// sourceSec is the source's rubric in the column (s-tasks-2): the record's
// path, when it was read and whether it changed on the server since.
func sourceSec(p *view.TaskPage) w.DocmetaSec {
	read := string(p.Source.LastRead)
	if p.Source.Compared != "" {
		read += sep + string(p.Source.Compared)
	}
	return w.DocmetaSec{Title: w.Rubric{Text: "Source"}, Items: []w.DocmetaPart{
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

// Forms are the forms of the actions that post with none of their own: Mark
// done, the deletion, Attach «From this computer» with its file, the
// notices' buttons and the menus' items that post (Sign out).
func Forms(p *view.TaskPage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(p.Menu)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	for _, a := range p.Actions {
		switch {
		case a.ID == attachID:
			out = append(out, bind.MenuForms(a.Arrow)...)
		case a.Method != "POST" || !a.Enabled:
		case a.Danger:
			out = append(out, bind.ActionForm(a, formDelete))
		case a.ID == doneID:
			out = append(out, bind.ActionForm(a, bind.TickID(a)))
		default:
			out = append(out, bind.ActionForm(a, formSend))
		}
	}
	return out
}

// railParts is the card's rail: the section's own, as its list wears it —
// the sections, the list's sources, the tags, the foot (snapshot ca67dc2).
// The way back is no row here: it stands first in the head.
func railParts(r view.Rail) []w.RailPart {
	nav := w.Nav{}
	for _, n := range r.Nav {
		nav.Items = append(nav.Items, bind.NavItem(n))
	}
	parts := []w.RailPart{nav}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// attachments are the lines of the task's attachments: the name, a link
// where it goes (data inside the task downloads, a file in Files opens
// there), the type and size muted, and «in the task» for data inside it
// (S-20). An attachment is taken off on the edit only.
func attachments(rows []view.AttachRow) [][]w.SecItemPart {
	var out [][]w.SecItemPart
	for _, a := range rows {
		var line []w.SecItemPart
		if a.Href != "" {
			line = append(line, w.Link{Text: string(a.Name), Href: a.Href}, w.Text(" "))
		} else {
			line = append(line, w.Text(string(a.Name)+" "))
		}
		line = append(line, w.Dim{Parts: []w.Inline{w.Text(string(a.Type) + " · " + string(a.Size))}})
		if a.Inline {
			line = append(line, w.Text(" "), w.Badge{Label: inside})
		}
		out = append(out, bind.WithFrom(line, a.From))
	}
	return out
}

// upload is the screen's word (U-1.3) for the item after Attach's arrow that
// sends the file picked on a page without a script (Typecase's task 109).
const upload = "Upload"

// moreButton is the «⋯» of the head: on a linked record's card the narrow
// icon button its frame draws (s-contacts-33, s-agenda-25, s-tasks-17).
func moreButton(linked bool) w.Button {
	b := w.Button{Icon: "dots", Title: "More"}
	if linked {
		b.Variant = w.ButtonPadX3
	}
	return b
}

// keptRubric is the rubric of the other copies: on a linked record's card,
// where it is kept (s-tasks-17).
func keptRubric(linked bool) string {
	if linked {
		return "Where this task is kept"
	}
	return "The same task in other lists"
}
