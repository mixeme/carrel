package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The sheet's words (U-1.3): the accessible name of the connection pick in
// its head, and the label of where the album is kept.
const (
	connection = "Connection"
	whereLabel = "Where to keep it"
)

// Sheet draws «New album» (s-album-4, -22): a form (AlbumNewSheet.Form)
// that makes the album where a collection can keep it.
//
//   - The head: the plus, the title, the connection picked from the servers
//     the sheet names (Servers: a menu of links), muted and pushed right.
//   - Nowhere to keep albums (s-album-22): the message, no fields — the
//     sheet is no form —, Connect account with Enter and Cancel with Esc.
//   - Where to keep it (Where): a choice of links between a CalDAV
//     collection and a folder on WebDAV.
//   - «In which collection» (Rubric) and the collections of the connection
//     (Into): radios, each a name with its mark and a link to the same
//     sheet with it chosen (Href, Swap) that the live layer swaps in place.
//   - The fields: Name (focused, required), Colour as swatches with its line
//     under it small and dusty; a refusal over the fields in alarm (Failure
//     under the name, FolderFailure under the fields).
//   - The foot: Create — the form's button — with Enter, Cancel with Esc.
func Sheet(p *view.AlbumNewSheet) w.Sheet {
	s := w.Sheet{Icon: "plus", Title: string(p.Title), Width: w.SheetWidth480, ID: p.ID}
	if len(p.Servers) > 0 {
		s.Head = []w.SheetHeadPart{bind.ServerDrop(p.Servers, connection, p.ID)}
	}
	if p.Empty != nil {
		s.Body = []w.SheetPart{bind.Msg(*p.Empty, w.MsgFlush)}
		s.Foot = sheetFoot(p.Actions)
		return s
	}
	s.Action, s.Method, s.Fields = p.Form.Action, p.Form.Method, bind.Hidden(p.Form)
	if len(p.Where) > 0 {
		seg := w.Seg{Variant: w.SegStart}
		for _, a := range p.Where {
			seg.Options = append(seg.Options, bind.SegOption(a))
		}
		s.Body = append(s.Body, w.Field{Label: whereLabel, Parts: []w.FieldPart{seg}, Width: w.FieldW100})
	}
	if p.Into != nil {
		if p.Rubric != "" {
			s.Body = append(s.Body, w.Rubric{Text: string(p.Rubric)})
		}
		tree := w.Tree{}
		for i, o := range p.Into.Options {
			row := w.TreeRow{
				Mark:        &w.Mark{Colour: string(o.Colour)},
				Label:       string(o.Label),
				Unavailable: o.ReadOnly,
				Href:        o.Href,
				Swap:        p.ID,
				Send:        w.Send{Name: p.Into.Field, Value: o.Value, One: true},
			}
			if o.ReadOnly {
				row.Trail = w.Badge{Label: string(o.Reason)}
			}
			if o.ID == p.Into.Chosen {
				tree.On = i + 1
			}
			tree.Rows = append(tree.Rows, row)
		}
		s.Body = append(s.Body, tree)
	}
	named := false
	for _, r := range bind.Rows(p.Form) {
		s.Body = append(s.Body, albumField(r))
		if r.Name == "name" {
			named = true
			s.Body = append(s.Body, refusals(p)...)
		}
	}
	if !named {
		s.Body = append(s.Body, refusals(p)...)
	}
	s.Foot = sheetFoot(p.Actions)
	return s
}

// refusals are the sheet's alarms over the fields: the name taken (Failure)
// and the refusal of a new folder (FolderFailure), each in alarm when the
// server marked it so.
func refusals(p *view.AlbumNewSheet) []w.SheetPart {
	var out []w.SheetPart
	if p.Failure != nil {
		out = append(out, bind.Msg(*p.Failure, w.MsgFlush))
	}
	if p.FolderFailure != nil {
		out = append(out, bind.Msg(*p.FolderFailure, w.MsgFlush))
	}
	return out
}

// sheetFoot is a sheet's foot: the main answer — the form's button — with
// Enter, and the way out pushed right with Esc.
func sheetFoot(actions []view.Action) []w.SheetFootPart {
	var out []w.SheetFootPart
	for _, a := range actions {
		if a.Method == "GET" && !a.Primary {
			out = append(out, w.Line{Items: []w.LinePart{bind.Button(a, ""), w.Kbd{Keys: esc}}, Gap: w.LineGapNormal, Place: w.Pushed})
			continue
		}
		b := bind.Submit(a)
		if a.Method == "GET" {
			b = bind.Button(a, "")
		}
		if !a.Enabled {
			b.State, b.Reason = w.ButtonDisabled, string(a.Reason)
		}
		out = append(out, b)
		if a.Primary {
			out = append(out, w.Kbd{Keys: enter})
		}
	}
	return out
}

// albumField is a row of the sheet's form as its field, the whole width: a
// colour as swatches, a line under it small and dusty; the rest as its form
// row is drawn (bind.Field), its hint small too.
func albumField(r view.FormRow) w.Field {
	if r.Kind == view.InputRadio && r.Name == "colour" {
		sw := w.Swatches{Name: r.Name}
		for i, o := range r.Options {
			sw.Colours = append(sw.Colours, o.Value)
			if o.Selected {
				sw.On = i
			}
		}
		f := w.Field{Label: string(r.Label), Parts: []w.FieldPart{sw}, Width: w.FieldW100}
		return smallHint(f, r)
	}
	f := bind.Field(r, w.FieldW100)
	f.Parts = f.Parts[:1]
	return smallHint(f, r)
}

// smallHint puts a row's line under its field, small and dusty.
func smallHint(f w.Field, r view.FormRow) w.Field {
	for _, h := range bind.Hint(r) {
		if fh, ok := h.(w.FieldHint); ok && fh.Variant == w.HintPlain {
			fh.Variant = w.HintSmall
			h = fh
		}
		f.Parts = append(f.Parts, h)
	}
	return f
}
