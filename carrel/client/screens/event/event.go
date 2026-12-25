// Package event is an event, /app/calendar/{account}/{col}/{uid}, drawn by
// frame «Событие · карточка» (s-agenda-2) of the mockup: the draft frame2go
// printed for it, with the frame's data become the view model's (U-5.1,
// U-6.2). It is read: here one comes from a search, a link in another record,
// a person's timeline, a narrow screen.
package event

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

// The screen's words (U-1.3): the lead of a status, a kind and a difference,
// what a badge of a time made in another zone says, the attachment kept
// inside the event.
const (
	lead           = "· "
	sep            = " · "
	zoneHint       = "Created in another time zone"
	inside         = "in the event"
	neighboursWord = "Neighbours"
	ofWord         = "of"
)

// attachID is the name of the action Attach (C-7.5): the screen puts it in
// the rubric of attachments, not with the other actions.
const attachID = "attach.add"

// Screen draws the event from its view model. It is read, not edited.
//
//   - The shell: the top bar; the rail of return — «Back to list», the
//     calendar's sources, the foot.
//   - The head: the calendar's mark, the title, the calendar; the actions on
//     view — Edit, New task, Print — and «⋯» with the record's menu (Move,
//     Copy, Export .ics, Publish a link).
//   - The notices, and what the server did not keep of the last save.
//   - The fields: When in its pieces, the zone it was made in as a badge;
//     Repeats with its end as a badge; Reminders, Where, Status, the tags.
//   - The description; the attendees — a person the books know by the
//     book's mark and a link to the card, a stranger by the address —, their
//     number in the rubric; the attachments with Attach and its arrow, each
//     where it is kept; the related records; the same event in other
//     calendars; the source.
//   - The deletion at the foot, and under it the line of a series.
func Screen(p *view.EventPage) w.Shell {
	// The card of a linked record (s-agenda-25) keeps the old anatomy: its
	// frame draws the fields and the sections without the document's layout.
	// The reading card alone (s-agenda-2) is the object card: the name, the
	// fields and the description in the document, the blocks in the column
	// beside it, the place among the calendar's records in the head's meta
	// line.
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
	doc := w.Doc{Items: []w.DocPart{w.DocTitle{Text: string(p.Summary)}, fields(p.Fields)}}
	if p.Body != "" {
		doc.Items = append(doc.Items, w.DocHeading{Text: "Description"}, w.Prose{Parts: []w.Inline{w.Text(string(p.Body))}})
	}
	layout := w.DocLayout{Items: []w.DocLayoutPart{doc, w.Docmeta{Sections: panel(p, attach), Danger: dangerOf(danger, p)}}}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	if p.Loss != nil {
		main = append(main, bind.Loss(*p.Loss, w.MsgSpacePage)...)
	}
	main = append(main, layout)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// linked is the card of a linked event (s-agenda-25): where it is kept, the
// fields and the sections of the old body, no source and no deletion.
func linked(p *view.EventPage) w.Shell {
	h := w.Head{Title: &w.HeadTitle{Text: string(p.Summary)}, Subs: []w.HeadSub{{Parts: []w.HeadSubPart{w.Text(p.Subtitle)}}}}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	acts, attach, _ := actions(p)
	h.Acts = &w.Acts{Items: acts}
	main := []w.MainPart{h}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	main = append(main, linkedFields(p.Fields))
	if p.Body != "" {
		main = append(main, w.Sec{Items: []w.SecPart{w.Rubric{Text: "Description"}, w.Prose{Parts: []w.Inline{w.Text(p.Body)}}}})
	}
	for _, sec := range oldSections(p, attach) {
		main = append(main, sec)
	}
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// actions are the head's actions on view, the Attach menu apart (the column
// wears it in its rubric, s-agenda-2) and the deletion apart (the foot of
// the column): Edit, New task, Send, Print of the third rank, «⋯» with the
// record's menu.
func actions(p *view.EventPage) (acts []w.ActsPart, attach *view.Action, danger []w.Button) {
	for _, a := range p.Actions {
		switch {
		case a.ID == attachID:
			attach = &a
		case a.Danger:
			danger = append(danger, bind.Button(a, formDelete))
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

// panel is the column beside the document (s-agenda-2): the people, the
// attachments with Attach in their rubric, the related records, the same
// event in other calendars, the source.
func panel(p *view.EventPage, attach *view.Action) []w.DocmetaSec {
	var secs []w.DocmetaSec
	if len(p.Attendees) > 0 {
		refs := w.DocRefs{}
		for _, a := range p.Attendees {
			refs.Items = append(refs.Items, attendeeRef(a))
		}
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Attendees", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Attendees))}}}, Items: []w.DocmetaPart{refs}})
	}
	if attach != nil || len(p.Attach) > 0 {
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
			ref := w.DocRef{Name: string(r.Title), Href: r.Href, What: w.Dim{Parts: []w.Inline{w.Text(bind.RelatedAbout(r, lead))}}}
			ref.From = bind.From(r.From)
			refs.Items = append(refs.Items, ref)
		}
		secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Related", Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(len(p.Related))}}}, Items: []w.DocmetaPart{refs}})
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
	read := string(p.Source.LastRead)
	if p.Source.Compared != "" {
		read += sep + string(p.Source.Compared)
	}
	secs = append(secs, w.DocmetaSec{Title: w.Rubric{Text: "Source"}, Items: []w.DocmetaPart{
		bind.Diag(bind.DiagLine{Name: "Path", Value: string(p.Source.Path)}, bind.DiagLine{Name: "Read", Value: read}),
	}})
	return secs
}

// attendeeRef is a person of the event as a record the column points at
// (s-agenda-2): the book's mark where the books know the address, the name
// leading to the card, a stranger by the address; what the person said
// muted after the lead.
func attendeeRef(a view.AttendeeRow) w.DocRef {
	name := string(a.Name)
	if a.Href == "" {
		name = string(a.Email)
	}
	ref := w.DocRef{Name: name, Href: a.Href, What: w.Dim{Parts: []w.Inline{w.Text(lead + string(a.Status))}}}
	if a.Colour != "" {
		ref.Mark = &w.Mark{Colour: string(a.Colour), Size: w.MarkH11Inline}
	}
	return ref
}

// oldSections are the sections of a linked event's body (s-agenda-25): the
// people, the attachments, the related records, the copies.
func oldSections(p *view.EventPage, attach *view.Action) []w.MainPart {
	main := []w.MainPart{}
	if len(p.Attendees) > 0 {
		var lines [][]w.SecItemPart
		for _, a := range p.Attendees {
			lines = append(lines, bind.Attendee(a, lead))
		}
		main = append(main, w.Sec{Items: []w.SecPart{
			w.Rubric{Text: "Attendees", Items: []w.RubricPart{w.Mono{Text: strconv.Itoa(len(p.Attendees)), Variant: w.MonoTight}}},
			w.SecList{Items: lines, Columns: true},
		}})
	}
	if attach != nil || len(p.Attach) > 0 {
		rubric := w.Rubric{Text: "Attachments"}
		if attach != nil {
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
			lines = append(lines, bind.WithFrom([]w.SecItemPart{
				w.Span{Face: w.FaceAccent, Text: string(r.Title), Href: r.Href},
				w.Text(" "),
				w.Dim{Parts: []w.Inline{w.Text(bind.RelatedAbout(r, lead))}},
			}, r.From))
		}
		main = append(main, w.Sec{Items: []w.SecPart{w.Rubric{Text: "Related"}, w.SecList{Items: lines}}})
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

// dangerOf is the deletion at the column's end, the line of a series under
// it (s-agenda-2); nil where there is none.
func dangerOf(bs []w.Button, p *view.EventPage) *w.Danger {
	if len(bs) == 0 {
		return nil
	}
	b := bs[0]
	b.Icon = ""
	return &w.Danger{Button: b, Note: string(p.Recurrence.Note), Space: w.DangerAtEnd}
}

// Forms are the forms of the actions that post with none of their own: the
// deletion, Attach «From this computer» with its file, the notices' buttons
// and the menus' items that post (Sign out).
func Forms(p *view.EventPage) []w.PostForm {
	out := append(bind.TopForms(p.Top), bind.MenuForms(p.Menu)...)
	out = append(out, bind.NoticeForms(p.Notices)...)
	for _, a := range p.Actions {
		switch {
		case a.ID == attachID:
			out = append(out, bind.MenuForms(a.Arrow)...)
		case a.Danger && a.Method == "POST" && a.Enabled:
			out = append(out, bind.ActionForm(a, formDelete))
		case a.Method == "POST" && a.Enabled:
			out = append(out, bind.ActionForm(a, formSend))
		}
	}
	return out
}

// railParts is the card's rail: the section's own, as its list wears it —
// the sections, the calendar's sources, the tags, the foot (snapshot
// ca67dc2). The way back is no row here: it stands first in the head.
func railParts(r view.Rail) []w.RailPart {
	nav := w.Nav{}
	for _, n := range r.Nav {
		nav.Items = append(nav.Items, bind.NavItem(n))
	}
	parts := []w.RailPart{nav}
	parts = append(parts, bind.Sources(r, rail)...)
	return append(parts, bind.Foot(r, rail))
}

// linkedFields are the event's fields of a linked record's card (s-agenda-25):
// the plain fields, as its frame draws them.
func linkedFields(fs []view.Field) w.Fields {
	out := w.Fields{}
	for _, f := range fs {
		it := bind.FieldsItem(f, lead)
		if len(f.Runs) > 0 && f.Badge.Label != "" {
			for i := len(it.Value) - 1; i >= 0; i-- {
				if b, ok := it.Value[i].(w.Badge); ok {
					b.Title = zoneHint
					it.Value[i] = b
					break
				}
			}
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// fields are the event's fields as the lines of a card: When in its pieces,
// a badge of a time made in another zone saying so where a pointer rests.
func fields(fs []view.Field) w.Fields {
	out := w.Fields{Variant: w.FieldsLetter}
	for _, f := range fs {
		it := bind.FieldsItem(f, lead)
		if len(f.Runs) > 0 && f.Badge.Label != "" {
			// The badge is the last but what a linked record names after
			// it (Field.From).
			for i := len(it.Value) - 1; i >= 0; i-- {
				if b, ok := it.Value[i].(w.Badge); ok {
					b.Title = zoneHint
					it.Value[i] = b
					break
				}
			}
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// attachments are the lines of the event's attachments: the name, the type
// and size muted, and where the file is kept — «in the event» for data
// inside it (S-20). The name is a link where it goes (Href: data inside the record
// downloads, a file in Files opens there; task 93); an attachment is taken
// off on the edit only (s-agenda-3), and the card carries no action for it.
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
// where it is kept (s-agenda-25).
func keptRubric(linked bool) string {
	if linked {
		return "Where this event is kept"
	}
	return "The same event in other calendars"
}
