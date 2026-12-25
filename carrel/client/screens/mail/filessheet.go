package mail

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// FilesSheet draws «Save to files» of a letter's attachment (s-mailbox-10):
// the folder it goes into and the name it takes.
//
//   - The head: the icon, the title, the pick of the storage pushed right —
//     each of them a link to the sheet on it —, what is saved muted (its
//     name and size), the cross back to the letter.
//   - The storage and its folders as a tree, one radio each under the tree's
//     field, the folder chosen on, the way to it open; a read-only one off
//     with its badge.
//   - «Saved as»: the name the rule gives the file, monospaced and only to
//     read, and under it why it is numbered when it is.
//   - The foot: «Save to ‹the folder chosen›» with Enter, Cancel with Esc
//     pushed.
func FilesSheet(p *view.MailFilesSheet) w.Sheet {
	body := []w.SheetPart{filesTree(p.Tree)}
	for _, set := range p.Form.Sets {
		for _, r := range set.Rows {
			if r.Kind == view.InputHidden {
				continue
			}
			body = append(body, bind.Field(r, w.FieldW100))
		}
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
	head := []w.SheetHeadPart{bind.ServerPick(p.Server, serverWord, false),
		w.Dim{Parts: []w.Inline{w.Text(p.Aside)}, Size: w.Dim11_5, Variant: w.DimWrap}}
	head = append(head, w.Close{Label: closeWord, Href: p.Back})
	return w.Sheet{
		Icon: w.Icon(p.Icon), Title: string(p.Title),
		Head:   head,
		Body:   body,
		Foot:   foot,
		Width:  w.SheetWidthFull,
		Action: p.Form.Action, Fields: bind.Hidden(p.Form),
	}
}

// filesTree is the storage and its folders, depth first: each a radio under
// the tree's field, the chosen one on, a read-only one off with its badge.
func filesTree(t view.FileTree) w.Tree {
	out := w.Tree{}
	indents := []w.TreeIndent{w.TreeLevel0, w.TreeLevel22, w.TreeLevel40, w.TreeLevel58, w.TreeLevel76}
	var walk func(ns []view.FileTreeNode, depth int)
	walk = func(ns []view.FileTreeNode, depth int) {
		for _, n := range ns {
			row := w.TreeRow{Icon: "file", Label: n.Label, Indent: indents[min(depth, len(indents)-1)]}
			if t.Field != "" {
				row.Send = w.Send{Name: t.Field, Value: n.ID, One: true}
			}
			if n.ReadOnly {
				row.Unavailable, row.Trail = true, w.Badge{Label: "read-only"}
			}
			out.Rows = append(out.Rows, row)
			if n.ID != "" && n.ID == t.Chosen {
				out.On = len(out.Rows)
			}
			walk(n.Children, depth+1)
		}
	}
	walk(t.Nodes, 0)
	return out
}
