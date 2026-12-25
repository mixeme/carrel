// Package note is a note, /app/notes/{account}/{col}/{uid}, read — frame
// «Заметка · чтение» (s-notes-2) — and edited at …/{uid}/edit — frame
// «Заметка · правка» (s-notes-20) — and at …/new — frame «Заметка · новая»
// (s-notes-30; edit.go): one view model, NotePage, in either mode (U-6.4).
// The drafts frame2go printed for them, with the frames' data become the
// view model's (U-5.1).
package note

import (
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// printID is Print of the card (U-10): a button of the third rank in the
// head, its twin first in «⋯» on a phone (note 69 of Typecase).
const printID = "record.print"

// The IDs of the page's forms: the deletion posts with no form of its own;
// the edit is a document that is a form, which Save of its bar submits — as
// the frames name it, an edit's (s-notes-20) and a new note's (s-notes-30);
// barSuffix is what the IDs of the forms of the bar's Attach end with — the
// column's Attach has the same items, and a file input each.
const (
	formDelete = "delete"
	// formSend is Send's: the note into a letter by a POST of its own.
	formSend  = "send"
	formEdit  = "note-edit"
	formNew   = "note-new"
	barSuffix = ".bar"
)

// formOf is the ID of the document that is the form of the note's edit: a
// new note's, which has no record yet, or an edit's.
func formOf(p *view.NotePage) string {
	if p.Source.UID == "" {
		return formNew
	}
	return formEdit
}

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

// The screen's words (U-1.3): the rubrics of the column, the lead of a kind
// and of a difference, what joins a kind and a day, the attachment kept
// inside the note, the rail's rubric of the neighbours and the phone's short
// «Back», «Upload» after Attach's arrow (Typecase's task 109), the rubric of
// what the note keeps as the server sent it and what that is (task 253).
const (
	keptAsSent = "Kept as the server sent them"
	keptHint   = "Properties Carrel does not edit are stored byte for byte and go back untouched."
	neighbours = "Neighbours"
	ofWord     = "of"
	back       = "Back"
	lead       = "· "
	sep        = " · "
	inside     = "in the note"
	upload     = "Upload"
)

// The client's controls of the bar over the text (U-6.4): the source, the
// width of the text, the side column — none of them the server's.
const (
	source     = "Source"
	fullWidth  = "Full width"
	readWidth  = "Reading width"
	hideColumn = "Hide the side column"
)

// The names of the contract the screen places by (C-7.5): Attach goes in the
// rubric of attachments.
const attachID = "attach.add"

// faces are the faces the page draws a note's text in (s-notes-2).
var faces = bind.TextFaces{Lead: w.ProseLead, After: w.ProseLeadAfter, Tick: w.TickNudge, Code: w.MonoChip}

// Screen draws the note from its view model, read or in its edit
// (NoteDoc.Mode).
//
//   - The shell: the top bar; the rail of return — «Back to list», the
//     notebooks, the notes beside it (Neighbours, the open one on), the
//     foot.
//   - Read: the head — the notebook's mark, where the note lives and when,
//     monospaced —, Edit, Export Markdown, Print, the client's Source, width
//     and side column, «⋯» with the record's menu (Move, Copy, Publish a
//     link); the notices; the text — its title, its paragraphs, headings,
//     tasks (a tick a sign, U-6.4), lists, quotations, code, tables —; the
//     column: tags, related records, attachments with Attach, the same note in
//     other notebooks, the source, Delete note.
//   - In the edit — edit.go.
func Screen(p *view.NotePage) w.Shell {
	var main []w.MainPart
	if p.Doc.Mode == view.NoteEditing {
		main = edit(p)
	} else {
		main = read(p)
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// Forms are the forms of the actions that post with none of their own: the
// deletion, Attach «From this computer» with its file of a note read — in
// the edit the file is the document's —, an attachment's Remove in the edit,
// the notices' buttons and the menus' items that post (Sign out). The edit's
// form is its document.
func Forms(p *view.NotePage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(p.Meta.Menu)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	for _, a := range p.Meta.Actions {
		switch {
		case a.ID == attachID && p.Doc.Mode == view.NoteEditing:
			out = append(out, bind.EditFileForms(a.Arrow)...)
		case a.ID == attachID:
			out = append(out, bind.MenuForms(a.Arrow)...)
		case a.Danger && a.Method == "POST" && a.Enabled:
			out = append(out, bind.ActionForm(a, formDelete))
		}
	}
	for _, a := range p.Doc.Bar {
		if p.Doc.Mode != view.NoteEditing && a.Method == "POST" && a.Enabled {
			out = append(out, bind.ActionForm(a, formSend))
		}
	}
	if p.Doc.Mode == view.NoteEditing {
		for _, a := range p.Doc.Bar {
			if a.ID == attachID {
				out = append(out, bind.EditFileForms(barItems(a.Arrow))...)
			}
		}
		for _, a := range p.Meta.Attach {
			for _, act := range a.Actions {
				if act.Method == "POST" && act.Enabled && !act.Submits {
					out = append(out, bind.ActionForm(act, removeID(act)))
				}
			}
		}
	}
	return out
}

// removeID is the ID of the form of an attachment's Remove: its action's ID
// and address, one per attachment.
func removeID(a view.Action) string {
	return a.ID + a.Href
}

// railParts is the rail of a note's page: the section's own (s-notes-2,
// s-notes-20), or the back rail of a new note (s-notes-30) — «Back to list»,
// with the phone's short «Back» (U-1.3) on that row alone.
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

// read is the note read: its head, the notices, the text and its column.
func read(p *view.NotePage) []w.MainPart {
	var acts []w.ActsPart
	for _, a := range p.Doc.Bar {
		form := ""
		if a.Method == "POST" {
			form = formSend
		}
		b := bind.Button(a, form)
		b.Tertiary = a.ID == printID && !p.Doc.Source
		acts = append(acts, b)
	}
	// Source is its icon, the word its hint; the width is of the third rank:
	// on a phone it means nothing (note 69 of Typecase).
	// A linked record's head has Edit and «⋯» alone (s-notes-32): its text
	// is no one copy's source.
	if !p.LinkedRecord {
		seg := widthSeg(p.Look, true)
		var sourceButton, sideButton w.Button
		for _, a := range p.Doc.Controls {
			switch a.ID {
			case "note.source":
				sourceButton = bind.Button(a, "")
				if !p.Doc.Source {
					sourceButton.Label, sourceButton.Icon, sourceButton.Title = "", "code", string(a.Label)
				}
			case "note.side":
				sideButton = bind.Button(a, "")
				sideButton.Label, sideButton.Icon, sideButton.Title = "", "panel", string(a.Label)
				// The side column's button: the phone draws the column under
				// the text and no button (Typecase's note 242 p. 9).
				sideButton.Side = true
			case "note.width.full":
				seg.Options[0].Href, seg.Options[0].On = a.Href, a.On
				seg.Target = bind.Live(a.Target)
			case "note.width.read":
				seg.Options[1].Href, seg.Options[1].On = a.Href, a.On
			}
		}
		acts = append(acts, sourceButton, seg, sideButton)
	}
	more := w.Button{Icon: "dots", Title: "More"}
	if p.LinkedRecord {
		more.Variant = w.ButtonPadX3 // s-notes-32
	}
	if len(p.Meta.Menu) > 0 {
		acts = append(acts, w.Drop{
			Trigger: more,
			Menu:    w.Menu{Items: append(bind.Twins(p.Doc.Bar, printID), bind.MenuItems(p.Meta.Menu, rail.ReadOnly)...), Width: w.MenuWidth212, Pop: w.MenuUnderEnd},
		})
	}
	// The meta line of the note's head (s-notes-2, s-notes-20): the
	// notebook's mark (12 px here), the stamp, the note's day, and the place
	// among the notebook's notes. A linked record (s-notes-32) draws where it
	// is kept and the notebook its text came from instead, its mark before
	// its name.
	var meta []w.HeadSubPart
	if p.LinkedRecord {
		meta = []w.HeadSubPart{w.Text(p.Subtitle)}
		if f := p.TextFrom; f != nil {
			meta = []w.HeadSubPart{w.Text(p.Subtitle + " "), w.Mark{Colour: string(f.Colour), Size: w.MarkH12}, w.Text(f.Name)}
		}
	} else {
		var when view.Text
		if p.Meta.Date != "" {
			when = p.Meta.Date
		}
		m := bind.CardMeta(p.Source.Colour, view.Text(p.Source.Stamp), when, w.MarkH12, sep, neighbours, ofWord, p.Neighbours)
		if m != nil {
			meta = m.Parts
		}
	}
	head := w.Head{Meta: &w.HeadSub{Parts: meta}, Acts: &w.Acts{Items: acts}, Pad: w.HeadRule}
	// «← Записи» first in the head (s-notes-2): the way back left the rail
	// when the card took its section's own rail (snapshot ca67dc2).
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		head.Back = &b
	}
	main := []w.MainPart{head}
	main = append(main, notices(p)...)
	doc := w.Doc{Items: append([]w.DocPart{w.DocTitle{Text: string(p.Doc.Title)}}, bind.DocText(p.Doc.Rendered, faces)...)}
	if p.Doc.Source {
		doc.Text = true
		doc.Items = []w.DocPart{w.DocTitle{Text: string(p.Doc.Title)}, w.DocCode{Text: string(p.Doc.Body), Wrap: true}}
	}
	var secs []w.DocmetaSec
	if len(p.Meta.Tags) > 0 {
		var tags []w.LinePart
		for _, t := range bind.Tags(p.Meta.Tags) {
			tags = append(tags, t)
		}
		// «linked» at the rubric: another copy holds other tags (s-notes-2).
		title := w.Rubric{Text: "Tags"}
		if b := p.Meta.TagsBadge; b != nil {
			title.Items = []w.RubricPart{bind.Badge(*b)}
		}
		// The notebook a tag kept came from, on a linked record (s-notes-32).
		if f := p.Meta.TagsFrom; f != nil {
			tags = append(tags, w.Text(" "), w.Dim{Mark: &w.Mark{Colour: string(f.Colour), Size: w.MarkH11Inline}, Parts: []w.Inline{w.Text(f.Name)}})
		}
		secs = append(secs, w.DocmetaSec{Title: title, Items: []w.DocmetaPart{w.Line{Block: true, Gap: w.LineGapTight, Items: tags}}})
	}
	// The note's link, as an event's and a task's card shows it (Р8 of the
	// kinds-parity list): a reference the note points at, drawn as Related
	// draws its own. No frame draws it yet (Typecase's task 172).
	if l := p.Meta.Link; l != nil {
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: string(l.Label)},
			Items: []w.DocmetaPart{w.DocRefs{Items: []w.DocRef{{Name: string(l.Value), Href: l.Href}}}}})
	}
	if len(p.Meta.Related) > 0 {
		refs := w.DocRefs{}
		for _, r := range p.Meta.Related {
			about := bind.RelatedAbout(r, lead)
			refs.Items = append(refs.Items, w.DocRef{Name: string(r.Title), Href: r.Href, What: w.Dim{Parts: []w.Inline{w.Text(about)}}, From: bind.From(r.From)})
		}
		// The count of related records is a badge of the rubric (s-notes-2,
		// s-notes-20, s-notes-32: «Related [2]»).
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Related", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Meta.Related))}}}, Items: []w.DocmetaPart{refs}})
	}
	// The note's people, as an event's and a task's card names them — the
	// organiser first —, drawn as Related draws its records: the frame lets
	// a section stand beside its own only in their shape. The name leads to
	// the card when the books know it, else the address; what each said
	// muted (Р3 of the kinds-parity list; no frame draws them yet —
	// Typecase's task 179).
	if len(p.Meta.Attendees) > 0 {
		refs := w.DocRefs{}
		for _, a := range p.Meta.Attendees {
			name := string(a.Name)
			if a.Href == "" {
				name = string(a.Email)
			}
			refs.Items = append(refs.Items, w.DocRef{Name: name, Href: a.Href, What: w.Dim{Parts: []w.Inline{w.Text(lead + string(a.Status))}}})
		}
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Attendees"}, Items: []w.DocmetaPart{refs}})
	}
	secs = append(secs, column(p)...)
	layout := w.DocLayout{View: layoutOf(p.Look), Items: []w.DocLayoutPart{doc}}
	if p.Doc.HideSide && p.Look.Wide {
		layout.View = w.DocViewFocus
	}
	if !p.Doc.HideSide {
		layout.Items = append(layout.Items, w.Docmeta{Sections: secs, Danger: danger(p.Meta.Actions)})
	}
	return append(main, layout)
}

// notices are the notices over the text and what the server did not keep of
// the last save — that one flush under the bar, as the other kinds' forms
// draw it (states-31, -17, -12).
func notices(p *view.NotePage) []w.MainPart {
	out := bind.Notices(p.Notices, w.MsgSpacePage)
	if p.Loss != nil {
		out = append(out, bind.Loss(*p.Loss, w.MsgFlushTop2)...)
	}
	return out
}

// column is what the column holds read and in the edit alike: the
// attachments with Attach and its arrow — in the edit each with its Remove
// at the right (DocAttach.Remove, s-notes-20) —, the same note in other
// notebooks, the source — none for a new note, which has no record yet
// (s-notes-30).
func column(p *view.NotePage) []w.DocmetaSec {
	var secs []w.DocmetaSec
	attach := columnAttach(p)
	editing := p.Doc.Mode == view.NoteEditing
	if attach != nil || len(p.Meta.Attach) > 0 {
		// The number of attachments is a badge of the rubric, the Attach menu
		// beside it (s-notes-2, s-notes-20, s-notes-30). A linked record's
		// card names the rubric alone (s-notes-32): its attachments are the
		// copies', none is added from here.
		rubric := w.Rubric{Text: "Attachments"}
		if !p.LinkedRecord {
			rubric.Items = []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Meta.Attach))}}
		}
		if attach != nil {
			b := bind.Button(*attach, "")
			b.Menu, b.Small = true, true
			// Read, a file goes at once by a form of its own; in the edit it
			// is the document's and goes with Save (s-notes-20, -30).
			items := append(bind.MenuItems(attach.Arrow, ""), bind.Uploads(attach.Arrow, upload)...)
			if editing {
				items = editFiles(attach.Arrow, formOf(p), listOf(p))
			}
			rubric.Items = append(rubric.Items, w.Drop{Trigger: b, Menu: w.Menu{Items: items, Width: w.MenuWidth212, Pop: w.MenuUnder}})
		}
		var items []w.DocmetaPart
		for _, a := range p.Meta.Attach {
			at := w.DocAttach{Name: string(a.Name), Size: w.Dim{Parts: []w.Inline{w.Text(lead + string(a.Size))}}, Href: a.Href, From: bind.From(a.From)}
			for _, act := range a.Actions {
				if !editing {
					break
				}
				r := bind.Button(act, removeID(act))
				r.Icon, r.Kind, r.Small = "", w.ButtonPlain, true
				if act.Danger {
					r.Kind = w.ButtonDanger
				}
				at.Remove = &r
			}
			switch {
			case a.Inline:
				at.Where = w.Badge{Label: inside}
			case a.Place != "":
				at.Where = w.Badge{Label: string(a.Place)}
			}
			items = append(items, at)
		}
		sec := w.DocmetaSec{Title: rubric, Items: items}
		if editing && attach != nil {
			sec.ID = listOf(p) // where a picked file joins (FileField.List)
		}
		secs = append(secs, sec)
	}
	if len(p.Meta.Linked) > 0 {
		refs := w.DocRefs{}
		for _, f := range p.Meta.Linked {
			ref := w.DocRef{Mark: &w.Mark{Colour: string(f.Colour), Size: w.MarkH11Inline}, Name: string(f.Label), Href: f.Href}
			if f.Value != "" {
				ref.What = w.Dim{Parts: []w.Inline{w.Text(lead + string(f.Value))}}
			}
			refs.Items = append(refs.Items, ref)
		}
		secs = append(secs, w.DocmetaSec{
			Title: w.Rubric{Text: keptRubric(p.LinkedRecord), Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Meta.Linked)), Tone: w.BadgeLinked}}},
			Items: []w.DocmetaPart{refs},
		})
	}
	if kept := keptSec(p.Meta); kept != nil {
		secs = append(secs, *kept)
	}
	if p.Source.UID == "" {
		return secs
	}
	lines := []bind.DiagLine{{Name: "UID", Value: string(p.Source.UID)}}
	read := string(p.Source.LastRead)
	if p.Source.Compared != "" {
		read += sep + string(p.Source.Compared)
	}
	lines = append(lines, bind.DiagLine{Name: "Read", Value: read})
	return append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Source"}, Items: []w.DocmetaPart{bind.Diag(lines...)}})
}

// keptSec is «Kept as the server sent them» above Source, as a contact's
// card has it (Carrel's task 253, s-notes-2): folded, «Show 4» in its
// rubric; open, a row a property — its name and its value monospaced, as
// Source, a long text its first line —; then what they are. Nil where the
// note keeps nothing.
func keptSec(m view.NoteMeta) *w.DocmetaSec {
	if m.ForeignShow == nil && len(m.Foreign) == 0 {
		return nil
	}
	sec := w.DocmetaSec{Title: w.Rubric{Text: keptAsSent}}
	if m.ForeignShow != nil {
		show := bind.Button(*m.ForeignShow, "")
		show.Small = true
		// The number of kept properties is a badge of the rubric, the button
		// beside it (s-notes-2, as s-contacts-1 draws it).
		sec.Title.Items = []w.RubricPart{w.Badge{Label: strconv.Itoa(len(m.Foreign))}, show}
	} else {
		var lines []bind.DiagLine
		for _, f := range m.Foreign {
			lines = append(lines, bind.DiagLine{Name: string(f.Label), Value: firstLine(string(f.Value))})
		}
		sec.Items = append(sec.Items, bind.Diag(lines...))
	}
	sec.Items = append(sec.Items, w.SecHint{Text: keptHint})
	return &sec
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

// danger is the deletion at the column's end; nil where there is none (a new
// note).
func danger(actions []view.Action) *w.Danger {
	for _, a := range actions {
		if a.Danger {
			b := bind.Button(a, formDelete)
			b.Icon = ""
			return &w.Danger{Button: b, Space: w.DangerAtEnd}
		}
	}
	return nil
}

// layoutOf is how wide the note stands (Typecase's note 79, task 204): the
// reading measure by default, the page's width where the person chose it
// (Look.Wide, «Open notes in full width», s-notes-2, -3).
func layoutOf(look view.Look) w.DocView {
	if look.Wide {
		return w.DocViewFull
	}
	return w.DocViewMeasure
}

// widthSeg is the switch of the width in a bar, the width in force on:
// of the third rank in the reading bar (on a phone it means nothing, note
// 69 of Typecase), of the second in the edit's.
func widthSeg(look view.Look, reading bool) w.Seg {
	s := w.Seg{Options: []w.SegOption{{Label: fullWidth, On: look.Wide}, {Label: readWidth, On: !look.Wide}}}
	if reading {
		s.Tertiary = true
	} else {
		s.Secondary = true
	}
	return s
}

// keptRubric is the rubric of the other copies: on a linked record's card,
// where it is kept (s-notes-32).
func keptRubric(linked bool) string {
	if linked {
		return "Where this note is kept"
	}
	return "The same note in other notebooks"
}
