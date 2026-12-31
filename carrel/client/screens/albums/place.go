package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Place draws «Move album» and «Copy album» (s-album-18, -8): a form
// (AlbumPlaceSheet.Form) that sends the collection chosen.
//
//   - The head: the move's icon (the copy's for a copy), the title, and the
//     album and where it lies, muted, pushed right (Subject).
//   - The rubric (Rubric) and the collections under it as radios: the mark
//     of each, the one it is in off and saying why (Reason), the others with
//     their server at the end; the chosen one on. A node off cannot be
//     chosen.
//   - The foot: Move or Copy — the form's button — with Enter, Cancel with
//     Esc.
func Place(p *view.AlbumPlaceSheet) w.Sheet {
	icon := w.Icon("move")
	if p.Copy {
		icon = "dup"
	}
	s := w.Sheet{Icon: icon, Title: string(p.Title), Width: w.SheetWidth520,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{sheetSubject(p.Subject)}
	}
	if p.Rubric != "" {
		s.Body = append(s.Body, w.Rubric{Text: string(p.Rubric)})
	}
	tree := w.Tree{}
	for i, o := range p.Target.Options {
		row := w.TreeRow{Mark: &w.Mark{Colour: string(o.Colour)}, Label: string(o.Label), Unavailable: o.ReadOnly,
			Send: w.Send{Name: p.Target.Field, Value: o.Value, One: true}, Href: o.Href}
		trail := string(o.Stamp)
		if o.ReadOnly {
			trail = string(o.Reason)
		}
		if trail != "" {
			row.Trail = w.Mono{Text: trail, Variant: w.Mono10Dusty}
		}
		if o.ID == p.Target.Chosen {
			tree.On = i + 1
		}
		tree.Rows = append(tree.Rows, row)
	}
	s.Body = append(s.Body, tree)
	s.Foot = sheetFoot(p.Actions)
	return s
}
