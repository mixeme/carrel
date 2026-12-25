package mail

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The words of the sheet that takes a letter's attachment into the desk
// (U-1.3): the rubric over the collections, the keys of its two answers.
const (
	intoWord  = "Into"
	enterKey2 = "Enter"
)

// ImportSheet draws «Add to calendar» / «Add to address book» of a letter's
// attachment (s-mailbox-9): the import of S-19, its source the attachment.
//
//   - The head: the icon, the title, what is attached muted and pushed
//     right («from the letter · .ics · 1 event»), the cross back to the
//     letter.
//   - What the file carries as the letter's headers stand: the summary, the
//     time monospaced, the place, the organiser with the address muted.
//   - «Into» and the collections of the kind as a tree: a server, under it
//     its collections with their marks, one radio each under the picker's
//     field; a read-only one closed with its reason; the chosen one on.
//   - What the person would not think of: that no answer goes to the
//     organiser (Note), in the accent.
//   - The foot: «Add to ‹the collection chosen›» with Enter, Cancel with
//     Esc pushed.
func ImportSheet(p *view.MailImportSheet) w.Sheet {
	body := []w.SheetPart{importFields(p.Fields), w.Rubric{Text: intoWord}, importTree(p.Into)}
	// S-16: a card already in the book stands under the tree with its tick —
	// «Link the new contact to it» — in the same form, so the import links the
	// two as it writes (s-mailbox-9; the tick carries the card's UID).
	if p.Look != nil {
		body = append(body, w.SheetHint{Text: said(p.Look.Note)},
			w.SheetChecks{Items: []w.Check{bind.Check(p.Look.Link)}})
	}
	if len(p.Note) > 0 {
		var parts []w.MsgPart
		for _, in := range bind.Inlines(p.Note) {
			if mp, ok := in.(w.MsgPart); ok {
				parts = append(parts, mp)
			}
		}
		body = append(body, w.Msg{Parts: parts, Tone: w.MsgAccent, Space: w.MsgFlush})
	}
	var foot []w.SheetFootPart
	var cancel w.Button
	for _, a := range p.Form.Actions {
		b := bind.Button(a, "")
		if a.Primary {
			b.To = a.Href
			foot = append(foot, b, w.Kbd{Keys: enterKey2})
			continue
		}
		cancel = b
	}
	foot = append(foot, w.Line{Items: []w.LinePart{cancel, w.Kbd{Keys: escKey}}, Gap: w.LineGapNormal, Place: w.Pushed})
	return w.Sheet{
		Icon: w.Icon(p.Icon), Title: string(p.Title),
		Head: []w.SheetHeadPart{w.Dim{Parts: []w.Inline{w.Text(p.Aside)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed},
			w.Close{Label: closeWord, Href: p.Back}},
		Body:   body,
		Foot:   foot,
		Width:  w.SheetWidth520,
		Action: p.Form.Action, Fields: bind.Hidden(p.Form),
	}
}

// importFields is what the attachment carries, as the letter's own headers
// stand (s-mailbox-9): a value, monospaced where it is a time or an
// address, and what is muted after it.
func importFields(fields []view.Field) w.Fields {
	out := w.Fields{Variant: w.FieldsLetter}
	for _, f := range fields {
		it := w.FieldsItem{Term: string(f.Label)}
		if f.Mono {
			it.Face = w.ValueMono
		}
		if f.Value != "" {
			it.Value = append(it.Value, w.Text(f.Value))
		}
		if f.Aside != "" {
			it.Value = append(it.Value, w.Text(" "), w.Dim{Parts: []w.Inline{w.Text(f.Aside)}})
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// said is a phrase of the server as one line: its pieces joined, the marks
// of the runs left out (a hint says it as words, not as pieces).
func said(r view.Runs) string {
	line := ""
	for _, p := range r {
		line += string(p.Text)
	}
	return line
}

// importTree is the collections of the kind as the tree of the sheet// (s-mailbox-9): a server as a row of its own, under it the collections
// with their marks, each a radio under the picker's field.
func importTree(t view.TargetPicker) w.Tree {
	tree := w.Tree{Variant: w.TreeNarrow}
	server := ""
	on := 0
	for _, o := range t.Options {
		if string(o.Stamp) != server {
			server = string(o.Stamp)
			tree.Rows = append(tree.Rows, w.TreeRow{Icon: "server", Label: server})
		}
		row := w.TreeRow{Mark: &w.Mark{Colour: string(o.Colour)}, Label: string(o.Label), Unavailable: o.ReadOnly,
			Indent: w.TreeLevel22, Send: w.Send{Name: t.Field, Value: o.Value, One: true}}
		if o.ReadOnly {
			row.Trail = w.Badge{Label: string(o.Reason)}
		}
		if o.ID == t.Chosen {
			on = len(tree.Rows) + 1
		}
		tree.Rows = append(tree.Rows, row)
	}
	tree.On = on
	return tree
}
