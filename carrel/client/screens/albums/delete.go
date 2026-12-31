package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Delete draws «Delete album» (s-album-7): a form (AlbumDeleteSheet.Form)
// that confirms the deletion.
//
//   - The head: the bin in alarm, the title, the album muted and pushed
//     right (Subject).
//   - What goes and that Carrel keeps no copy, in alarm (Warning); what
//     stays in the collections (Note).
//   - The foot: Delete — the solid danger button, off the keyboard — and
//     Cancel with Esc.
func Delete(p *view.AlbumDeleteSheet) w.Sheet {
	s := w.Sheet{Icon: "trash", Tone: w.SheetIconDanger, Title: string(p.Title), Width: w.SheetWidth480,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{sheetSubject(p.Subject)}
	}
	if p.Warning != "" {
		s.Body = append(s.Body, w.Msg{Parts: []w.MsgPart{w.Text(p.Warning)}, Tone: w.MsgAlert, Space: w.MsgFlush})
	}
	if p.Note != "" {
		s.Body = append(s.Body, w.Msg{Parts: []w.MsgPart{w.Text(p.Note)}, Space: w.MsgFlush})
	}
	s.Foot = sheetFoot(p.Actions)
	return s
}
