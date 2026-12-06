package mailbox

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "carrel.dev/typecase/widget"
)

// A letter (s-mailbox-6…8, -11): a document read as a note is read. Importing
// its attachments and other folder moves are later steps of the mail plan;
// its replies use the existing compose sheet, Archive and Trash the existing
// folder move, and the whole letter and each part download directly.
const (
	attachmentsWord = "Attachments"
	senderWord      = "Sender"
	shownAsWord     = "Shown as"
	sourceWord      = "Source"
	downloadWord    = "Download"
)

// letterFaces are the faces of a letter's blocks (s-mailbox-6, -11): the
// reading measure throughout, links with their addresses coming from Block.
var letterFaces = bind.TextFaces{Lead: w.ProseRead, After: w.ProseRead, Tick: w.TickNudge, Code: w.MonoChip}

// Letter draws one letter of a mailbox from its view model.
func Letter(p *view.MailLetterPage) w.Shell {
	main := []w.MainPart{letterHead(p)}
	main = append(main, bind.Notices(p.Notices, w.MsgSpacePage)...)
	main = append(main, w.DocLayout{Items: []w.DocLayoutPart{letterDocument(p), letterColumn(p)}})
	t := bind.Top(p.Top, top)
	return w.Shell{Top: &t, Body: w.ShellBody{Rail: railParts(p.Rail), Main: w.Main{Items: main}}}
}

// LetterForms are the forms of the letter's page: the top bar's, the rail
// foot's, Archive and Trash with the letter's UID, and the notices'.
func LetterForms(p *view.MailLetterPage) []w.PostForm {
	out := bind.TopForms(p.Top)
	out = append(out, bind.FootForms(p.Rail)...)
	for _, a := range []*view.Action{p.Archive, p.Trash} {
		if a == nil || a.Method != "POST" {
			continue
		}
		f := bind.ActionForm(*a, a.ID)
		if a.Name != "" {
			f.Fields = append(f.Fields, w.Hidden{Name: a.Name, Value: a.Value})
		}
		out = append(out, f)
	}
	return append(out, bind.NoticeForms(p.Notices)...)
}

// letterHead is «← Inbox» first, the mailbox, folder and arrival beside it,
// and the neighbours and «⋯» at its end (s-mailbox-6, -7).
func letterHead(p *view.MailLetterPage) w.Head {
	h := w.Head{Meta: letterMeta(p), Pad: w.HeadRule}
	if p.Back != nil {
		b := bind.Button(*p.Back, "")
		h.Back = &b
	}
	var acts []w.ActsPart
	for _, a := range []*view.Action{p.Reply, p.ReplyAll, p.Forward, p.Archive, p.Trash} {
		if a == nil {
			continue
		}
		b := bind.Button(*a, a.ID)
		if a == p.Trash {
			b.Label = ""
			b.Title = string(a.Label)
			if a.Hint != "" {
				b.Title = string(a.Hint)
			}
		}
		acts = append(acts, b)
	}
	if p.Download != nil {
		acts = append(acts, w.Drop{Trigger: w.Button{Icon: dotsIcon, Title: more}, Menu: w.Menu{
			Items: []w.MenuPart{w.MenuItem{Icon: bind.Icon(p.Download.Icon), Label: downloadWord, Detail: &w.Mono{Text: ".eml", Variant: w.Mono11}, Href: p.Download.Href}},
			Width: w.MenuWidth212, Pop: w.MenuUnderEnd,
		}})
	}
	if p.Prev != nil {
		acts = append(acts, neighbour(p.Prev))
	}
	if p.Next != nil {
		acts = append(acts, neighbour(p.Next))
	}
	if len(acts) > 0 {
		h.Acts = &w.Acts{Items: acts}
	}
	return h
}

// neighbour is one of the small arrows at the head's end; nil — no neighbour.
func neighbour(a *view.Action) w.Button {
	if a == nil {
		return w.Button{}
	}
	b := bind.Button(*a, "")
	b.Label = ""
	b.Title = string(a.Label)
	if a.Hint != "" {
		b.Title = string(a.Hint)
	}
	return b
}

// letterMeta is the line beside Back, with the open mailbox's colour.
func letterMeta(p *view.MailLetterPage) *w.HeadSub {
	subs := bind.Sub(p.Subtitle)
	if len(subs) == 0 {
		return nil
	}
	meta := subs[0]
	if colour := openColour(p.Rail); colour != "" {
		meta.Parts = append([]w.HeadSubPart{w.Mark{Colour: colour, Size: w.MarkH12}}, meta.Parts...)
	}
	return &meta
}

// openColour is the colour of the mailbox whose folder is open.
func openColour(r view.Rail) string {
	for _, b := range r.Mailboxes {
		for _, f := range b.Folders {
			if f.On {
				return string(b.Colour)
			}
		}
	}
	return ""
}

// letterDocument is the topic, the headers, the text and its attachments.
// HTML-only and an unknown charset are said before the text; a cut is said
// where the shown text ends, with the original and .eml beside it.
func letterDocument(p *view.MailLetterPage) w.Doc {
	items := []w.DocPart{w.DocTitle{Text: string(p.Doc.Title)}, letterFields(p.Fields)}
	if p.HTMLOnly {
		parts := bind.MsgParts(p.ShownAs)
		if p.Original != nil {
			b := bind.Button(*p.Original, "")
			b.Small = true
			parts = append(parts, w.Text(" "), b)
		}
		items = append(items, w.Msg{Icon: "doc", Parts: parts, Space: w.MsgFlushAboveWide})
	}
	if len(p.BadCharset) > 0 {
		items = append(items, w.Msg{Parts: bind.MsgParts(p.BadCharset), Space: w.MsgFlushBelowWide})
	}
	items = append(items, w.DocRuled{Items: letterText(p.Doc)})
	if p.Cut {
		parts := bind.MsgParts(p.Rest)
		var buttons []w.MsgPart
		if p.Original != nil {
			b := bind.Button(*p.Original, "")
			b.Small = true
			buttons = append(buttons, b)
		}
		if p.Download != nil {
			b := bind.Button(*p.Download, "")
			b.Small = true
			buttons = append(buttons, b)
		}
		if len(buttons) > 0 {
			parts = append(parts, w.Break{})
			for i, b := range buttons {
				if i > 0 {
					parts = append(parts, w.Text(" "))
				}
				parts = append(parts, b)
			}
		}
		items = append(items, w.Msg{Parts: parts, Space: w.MsgFlushAboveWide})
	}
	if p.Attachments != nil {
		items = append(items, letterAttachments(p.Attachments))
	}
	return w.Doc{Items: items}
}

// letterText keeps an HTML letter's <footer> apart from its reading text:
// the last Muted blocks are the muted subscription foot of s-mailbox-11.
func letterText(doc view.MailLetterDoc) []w.DocPart {
	muted := min(max(doc.Muted, 0), len(doc.Rendered))
	cut := len(doc.Rendered) - muted
	out := bind.DocText(doc.Rendered[:cut], letterFaces)
	if muted > 0 {
		faces := letterFaces
		faces.Lead, faces.After = w.ProseMuted, w.ProseMuted
		out = append(out, bind.DocText(doc.Rendered[cut:], faces)...)
	}
	return out
}

// letterFields are From, To, Cc and Date: a person's name with the address
// muted beside it, the day monospaced (s-mailbox-6).
func letterFields(fields []view.MailLetterField) w.Fields {
	out := w.Fields{Variant: w.FieldsLetter}
	for _, f := range fields {
		it := w.FieldsItem{Term: string(f.Label), Href: f.Href}
		if f.Name != "" {
			name := string(f.Name)
			if f.Address != "" {
				name += " "
			}
			it.Value = append(it.Value, w.Text(name))
		}
		if f.Address != "" {
			if f.Label == "Date" {
				it.Face = w.ValueMono
				it.Value = append(it.Value, w.Text(f.Address))
			} else {
				it.Value = append(it.Value, w.Dim{Parts: []w.Inline{w.Text(f.Address)}})
			}
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// letterAttachments lists each part with its kind and size and its download;
// imports into the calendar, a book and the files are the mail plan's step 5.
func letterAttachments(files *view.MailLetterFiles) w.DocAttached {
	out := w.DocAttached{Title: w.Rubric{Text: attachmentsWord, Variant: w.RubricBelow,
		Items: []w.RubricPart{w.Num{Value: files.Count}}}}
	for _, r := range files.Rows {
		// What the desk does with the part (M-8), then its download.
		var acts []w.Button
		for _, a := range r.Actions {
			b := bind.Button(a, "")
			b.Small = true
			acts = append(acts, b)
		}
		acts = append(acts, w.Button{Icon: "download", Title: downloadWord, Href: r.Href, Small: true})
		out.Items = append(out.Items, w.DocAttachment{
			Icon: bind.Icon(r.Icon), Name: string(r.Name),
			Size: w.Mono{Text: string(r.Kind), Variant: w.MonoDusty11},
			Acts: acts,
		})
	}
	return out
}

// letterColumn is the sender, what the shown text came from, and the source.
func letterColumn(p *view.MailLetterPage) w.Docmeta {
	return w.Docmeta{Sections: []w.DocmetaSec{
		letterSender(p.Sender),
		letterShownAs(p),
		letterSource(p.Source),
	}}
}

// letterSender is the sender's name and address; a card, timeline and Add are
// drawn when the model has those ties to the rest of the desk (step 5).
func letterSender(s view.MailLetterSender) w.DocmetaSec {
	sec := w.DocmetaSec{Title: w.Rubric{Text: senderWord}}
	var what []w.Inline
	if s.What != "" {
		what = append(what, w.Text(s.What))
	}
	if s.Email != "" {
		if len(what) > 0 {
			what = append(what, w.Text(" · "))
		}
		what = append(what, w.Text(s.Email))
	}
	ref := w.DocRef{Name: string(s.Name), Href: s.Href, What: w.Dim{Parts: what}, Mark: &w.Mark{Size: w.MarkH11Inline}}
	if s.Colour != "" {
		ref.Mark.Colour = string(s.Colour)
	}
	refs := w.DocRefs{Items: []w.DocRef{ref}}
	if s.Timeline != nil {
		refs.Items = append(refs.Items, w.DocRef{Name: string(s.Timeline.Label), Href: s.Timeline.Href})
	}
	sec.Items = append(sec.Items, refs)
	if s.Add != nil {
		b := bind.Button(*s.Add, "")
		b.Small = true
		sec.Items = append(sec.Items, w.SecActs{Items: []w.Button{b}})
	}
	return sec
}

// letterShownAs says whether the text is the letter's text part or HTML
// translated into blocks, and opens the original where there is one.
func letterShownAs(p *view.MailLetterPage) w.DocmetaSec {
	sec := w.DocmetaSec{Title: w.Rubric{Text: shownAsWord}}
	if len(p.ShownAs) > 0 {
		sec.Items = append(sec.Items, w.SecHint{Text: bind.Words(p.ShownAs)})
	}
	if p.Original != nil {
		b := bind.Button(*p.Original, "")
		b.Small = true
		sec.Items = append(sec.Items, w.SecActs{Items: []w.Button{b}})
	}
	return sec
}

// letterSource is the letter's UID, folder, size and when it was read.
func letterSource(s view.MailLetterSource) w.DocmetaSec {
	lines := []bind.DiagLine{{Name: "UID", Value: string(s.UID)}, {Name: "Folder", Value: string(s.Folder)}, {Name: "Size", Value: string(s.Size)}}
	if s.Read != "" {
		lines = append(lines, bind.DiagLine{Name: "Read", Value: string(s.Read)})
	}
	return w.DocmetaSec{Title: w.Rubric{Text: sourceWord}, Items: []w.DocmetaPart{bind.Diag(lines...)}}
}
