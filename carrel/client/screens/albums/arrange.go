package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Arrange draws «Arrange album» (s-album-19): a form
// (AlbumArrangeSheet.Form) that sends the order of the materials.
//
//   - The head: the drag handle, the title, the album muted and pushed right
//     (Subject).
//   - The rubric (Rubric) and the materials in the album's order: each row
//     the face of By date with a drag handle in front and its order carried
//     by a hidden «m» of the form, no tick.
//   - The foot: Apply — the form's button — with Enter, Cancel with Esc.
func Arrange(p *view.AlbumArrangeSheet) w.Sheet {
	s := w.Sheet{Icon: "drag", Title: string(p.Title), Width: w.SheetWidth900,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{sheetSubject(p.Subject)}
	}
	if p.Rubric != "" {
		s.Body = append(s.Body, w.Rubric{Text: string(p.Rubric)})
	}
	list := w.List{}
	for _, r := range p.Rows {
		list.Rows = append(list.Rows, w.FindRow{
			Send:   w.Send{Name: moveField, Value: r.Value, Hidden: true},
			Drag:   true,
			Mark:   w.Mark{Colour: string(r.Item.Colour)},
			Date:   string(r.Item.When),
			Icon:   albumKindIcon(r.Item),
			Title:  []w.Inline{w.Text(r.Item.Title)},
			Detail: []w.Inline{w.Text(r.Item.Detail)},
			What:   kindWord(r.Item),
			Source: string(r.Item.Stamp),
			Href:   r.Item.Href,
		})
	}
	s.Body = append(s.Body, list)
	s.Foot = sheetFoot(p.Actions)
	return s
}
