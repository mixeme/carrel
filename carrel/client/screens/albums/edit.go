package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Edit draws «Edit album» (s-album-5): a form (AlbumEditSheet.Form) that
// writes the album's name and colour.
//
//   - The head: the pencil, the title, the album muted and pushed right
//     (Subject).
//   - The fields: the name, the focus in it; the colour as swatches with its
//     line under it small and dusty.
//   - The foot: Save — the form's button — with Enter, Cancel with Esc.
func Edit(p *view.AlbumEditSheet) w.Sheet {
	s := w.Sheet{Icon: "pencil", Title: string(p.Title), Width: w.SheetWidth480,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{sheetSubject(p.Subject)}
	}
	for _, r := range bind.Rows(p.Form) {
		s.Body = append(s.Body, albumField(r))
	}
	s.Foot = sheetFoot(p.Actions)
	return s
}

// sheetSubject is what a sheet acts on in its head: muted, pushed right,
// wrapped as it needs.
func sheetSubject(text view.Text) w.Dim {
	return w.Dim{Parts: []w.Inline{w.Text(text)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed}
}
