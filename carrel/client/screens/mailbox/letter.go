package mailbox

import (
	"strconv"

	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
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
	lead            = "· "
	sep             = " · "
	neighboursWord  = "Neighbours"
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

// letterMeta is the line beside Back (s-mailbox-6): the open mailbox's
// colour, «home · Inbox · », the arrival monospaced, and — when the folder
// was listed and holds more than this letter — the Drop «N of M» of the
// neighbours, the open one On (the object card's variant В2, note 258).
func letterMeta(p *view.MailLetterPage) *w.HeadSub {
	subs := bind.Sub(p.Subtitle)
	if len(subs) == 0 {
		return nil
	}
	meta := subs[0]
	if colour := openColour(p.Rail); colour != "" {
		meta.Parts = append([]w.HeadSubPart{w.Mark{Colour: colour, Size: w.MarkH11}}, meta.Parts...)
	}
	if n := p.Neighbours; n != nil && len(n.Items) > 0 {
		meta.Parts = append(meta.Parts, w.Text(sep))
		items := make([]w.MenuPart, 0, len(n.Items))
		for _, a := range n.Items {
			items = append(items, w.MenuItem{Label: string(a.Label), On: a.On, Href: a.Href})
		}
		// The menu names the zone its items ask: the next letter takes the
		// page's main column's place under the live layer (the owner,
		// 14.12.2026).
		meta.Parts = append(meta.Parts, w.Drop{
			Trigger: w.Button{Label: strconv.Itoa(n.At) + " of " + strconv.Itoa(n.Of), Menu: true, Small: true, Title: neighboursWord},
			Menu:    w.Menu{Items: items, Width: w.MenuWidth212, Pop: w.MenuUnder, Target: bind.MainZone},
		})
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

// letterAttachments are the letter's parts in the side column (s-mailbox-6):
// each with its name, its kind and size, what the desk does with it — an .ics
// into the calendar, a .vcf into a book, any file into the files — and its
// download, as the accepted letter card draws them (записка Typecase 258:
// DocAttachment.Acts left the document, the acts live on the column's row).
func letterAttachments(files *view.MailLetterFiles) w.DocmetaSec {
	// The rubric wears the count, and — where the letter's card draws Attach
	// — its menu (s-mailbox-6, note 258: what the desk does with a file is on
	// its row).
	sec := w.DocmetaSec{
		Title: w.Rubric{Text: attachmentsWord, Items: []w.RubricPart{w.Badge{Label: strconv.Itoa(files.Count)}}},
	}
	for _, r := range files.Rows {
		at := w.DocAttach{
			Name: string(r.Name),
			Size: w.Dim{Parts: []w.Inline{w.Text(lead + string(r.Kind))}},
			Href: r.Href,
		}
		for _, a := range r.Actions {
			b := bind.Button(a, "")
			b.Small = true
			at.Acts = append(at.Acts, b)
		}
		at.Acts = append(at.Acts, w.Button{Icon: "download", Title: downloadWord, Href: r.Href, Small: true})
		sec.Items = append(sec.Items, at)
	}
	return sec
}

// letterColumn is the side column (s-mailbox-6): the sender with the timeline
// it opens, what the shown text came from, the attachments with what the desk
// does with each, the source, and the deletion at its foot.
func letterColumn(p *view.MailLetterPage) w.Docmeta {
	secs := []w.DocmetaSec{letterSender(p.Sender), letterShownAs(p)}
	if p.Attachments != nil && len(p.Attachments.Rows) > 0 {
		secs = append(secs, letterAttachments(p.Attachments))
	}
	secs = append(secs, letterSource(p.Source))
	return w.Docmeta{Sections: secs, Danger: letterDanger(p)}
}

// letterDanger is the deletion at the column's foot (s-mailbox-6): one red
// button, the trash action's, a danger's in the solid kind.
func letterDanger(p *view.MailLetterPage) *w.Danger {
	if p.Trash == nil {
		return nil
	}
	b := w.Button{Label: "Delete letter", Kind: w.ButtonDangerSolid}
	if p.Trash.Method == "POST" {
		b.Form = p.Trash.ID
		b.Name, b.Value = p.Trash.Name, p.Trash.Value
	} else {
		b.Href = p.Trash.Href
	}
	return &w.Danger{Button: b, Space: w.DangerAtEnd}
}

// letterSender is the sender's name and address (s-mailbox-6): the book's
// mark where the address is in one, the name leading to the card, what the
// book is called muted; the timeline opens from the rubric's button, Add to
// address book stands under the row for a stranger.
func letterSender(s view.MailLetterSender) w.DocmetaSec {
	sec := w.DocmetaSec{Title: w.Rubric{Text: senderWord}}
	if s.Timeline != nil {
		b := bind.Button(*s.Timeline, "")
		b.Small = true
		sec.Title.Items = []w.RubricPart{b}
	}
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
	// The book's mark stands before the name, inline (s-mailbox-6).
	ref := w.DocRef{Name: string(s.Name), Href: s.Href, What: w.Dim{Parts: what}, Mark: &w.Mark{Size: w.MarkH11Inline}}
	if s.Colour != "" {
		ref.Mark.Colour = string(s.Colour)
	}
	sec.Items = append(sec.Items, w.DocRefs{Items: []w.DocRef{ref}})
	if s.Add != nil {
		b := bind.Button(*s.Add, "")
		b.Small = true
		sec.Items = append(sec.Items, w.SecActs{Items: []w.Button{b}})
	}
	return sec
}

// letterShownAs says whether the text is the letter's text part or HTML
// translated into blocks; the original opens from the rubric's button
// (s-mailbox-6: «Shown as [Show original]»).
func letterShownAs(p *view.MailLetterPage) w.DocmetaSec {
	sec := w.DocmetaSec{Title: w.Rubric{Text: shownAsWord}}
	if len(p.ShownAs) > 0 {
		sec.Items = append(sec.Items, w.SecHint{Text: bind.Words(p.ShownAs)})
	}
	if p.Original != nil {
		b := bind.Button(*p.Original, "")
		b.Small = true
		sec.Title = w.Rubric{Text: shownAsWord, Items: []w.RubricPart{b}}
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
