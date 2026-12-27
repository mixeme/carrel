package mailbox

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The sheet's words (U-1.3): the key that does the main thing, and what
// «Open the folder» sends (open=1).
const (
	enterKey  = "Enter"
	openID    = "mail.folder.open"
	openName  = "open"
	openValue = "1"
)

// MoveSheet draws «Move folder» / «Copy folder» over the folder (s-mailbox-44,
// -45): the icon, the title, where from; «Where to put it» with the tree of
// mailboxes and their folders — each row a radio of the sheet's field and a
// link to the sheet with it chosen, one that cannot be chosen off with its
// badge, the chosen one on —; why nothing was done, when the mailbox refused;
// what goes with the folder. The foot: Move or Copy — the form's button — with
// Enter, «Open the folder» for a page without a script, Cancel with Esc.
func MoveSheet(p *view.MailFolderMoveSheet) w.Sheet {
	s := w.Sheet{Icon: bind.Icon(p.Icon), Title: string(p.Title), Width: w.SheetWidth520, ID: p.ID,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{w.Dim{Parts: []w.Inline{w.Text(p.Subject)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed}}
	}
	s.Body = []w.SheetPart{w.Rubric{Text: string(p.Rubric)}, folderTree(p.Tree, p.ID)}
	if p.Failure != nil {
		s.Body = append(s.Body, bind.Msg(*p.Failure, w.MsgFlushTop2))
	}
	if p.Note != "" {
		s.Body = append(s.Body, w.Msg{Parts: []w.MsgPart{w.Text(p.Note)}, Space: w.MsgFlushTop2})
	}
	s.Foot = moveFoot(p.Actions)
	return s
}

// folderTree is the «Where to put it» of the sheet: every row a radio of the
// field (to) and a link to the sheet with it chosen, which the live layer
// swaps in; a row that cannot be chosen is off with its badge; a mailbox's
// note «top level» stands at its row's end; the chosen row is on.
func folderTree(t view.MailFolderTree, swap string) w.Tree {
	out := w.Tree{}
	indents := []w.TreeIndent{w.TreeLevel0, w.TreeLevel22, w.TreeLevel40, w.TreeLevel58, w.TreeLevel76}
	for _, r := range t.Rows {
		row := w.TreeRow{Icon: bind.Icon(r.Icon), Label: string(r.Label), Indent: indents[min(r.Depth, len(indents)-1)],
			Send: w.Send{Name: t.Field, Value: r.ID, One: true}}
		switch {
		case r.Off:
			row.Unavailable, row.Trail = true, w.Badge{Label: string(r.Badge)}
		default:
			row.Href, row.Swap = r.Href, swap
			if r.Note != "" {
				row.Trail = w.TreeNote{Text: string(r.Note)}
			}
		}
		out.Rows = append(out.Rows, row)
		if r.ID != "" && r.ID == t.Chosen {
			out.On = len(out.Rows)
		}
	}
	return out
}

// moveFoot is the sheet's foot: the main button — a submit of the sheet's
// form, off with its reason while nothing is chosen — with Enter; «Open the
// folder», the form's second button on a page without a script; Cancel and
// Esc at the end.
func moveFoot(actions []view.Action) []w.SheetFootPart {
	var out []w.SheetFootPart
	var cancel []w.LinePart
	for _, a := range actions {
		if a.Method != "POST" {
			cancel = append(cancel, bind.Button(a, ""), w.Kbd{Keys: escKey})
			continue
		}
		b := bind.Button(a, "")
		if a.Enabled {
			b = bind.Submit(a)
		}
		if a.ID == openID {
			b.Name, b.Value, b.NoScript = openName, openValue, true
			out = append(out, b)
			continue
		}
		out = append(out, b)
		if a.Primary {
			out = append(out, w.Kbd{Keys: enterKey})
		}
	}
	if len(cancel) > 0 {
		out = append(out, w.Line{Gap: w.LineGapNormal, Place: w.Pushed, Items: cancel})
	}
	return out
}
