package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// addFilterID is the form the filter in the sheet's head belongs to (its GET
// form of its own, as the attach sheet's search): the sheet itself is a POST
// form, and HTML has no form within a form.
const addFilterID = "album-add-filter"

// The names the add sheet's rows send under (C-6.10 AlbumAddRow.Value,
// AlbumArrangeRow.Value).
const (
	addField  = "add"
	moveField = "m"
)

// Add draws «Add to album» (s-album-9): a form (AlbumAddSheet.Form) that
// adds the materials ticked.
//
//   - The head: the plus, the title, and the filter by word — a GET form of
//     its own the query line names (Filter).
//   - The body: a picker — left the sources (All, the connections and their
//     collections, the mailboxes and their folders), right «Found» with its
//     count and the materials as rows of By date, each a tick of the form
//     under «add», the ticked ones on.
//   - The foot: Add — or Add N, the count the server sends — with Enter,
//     off with why while nothing is ticked; Cancel with Esc.
func Add(p *view.AlbumAddSheet) w.Sheet {
	s := w.Sheet{Icon: "plus", Title: string(p.Title), Width: w.SheetWidth900,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if f, ok := addFilter(p.Filter); ok {
		s.Head = []w.SheetHeadPart{f}
	}
	pick := w.SheetPick{Rail: []w.SheetPickRail{sourceTree(p.Rail)}}
	for _, g := range p.Groups {
		if g.Rubric != "" {
			pick.List = append(pick.List, w.ListGroup{Title: w.Rubric{Text: string(g.Rubric), Form: w.RubricInline}, Count: &w.Num{Value: g.Count}})
		}
		list := w.List{}
		for _, r := range g.Rows {
			tick := w.TickOf(w.TickedOff)
			if r.Ticked {
				tick = w.TickOf(w.TickedOn)
			}
			list.Rows = append(list.Rows, w.FindRow{
				Ticked: tick,
				// A ticked row stands out, as the frame draws it (s-album-9).
				On:     r.Ticked,
				Send:   w.Send{Name: addField, Value: r.Value},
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
		pick.List = append(pick.List, list)
	}
	s.Body = []w.SheetPart{pick}
	s.Foot = sheetFoot(p.Actions)
	return s
}

// AddForms are the forms of the add sheet's page: the filter's own, sent
// with GET (the query line names it), and the page's under the sheet.
func AddForms(p *view.AlbumAddSheet) []w.PostForm {
	if p.Filter.Action == "" {
		return nil
	}
	return []w.PostForm{{ID: addFilterID, Action: p.Filter.Action, Method: "get", Fields: bind.Hidden(p.Filter)}}
}

// addFilter is the filter in the sheet's head: the query line, whose name
// and value are the filter form's row, sent to the form of its own.
func addFilter(f view.Form) (w.Filter, bool) {
	rows := bind.Rows(f)
	if f.Action == "" && len(rows) == 0 {
		return w.Filter{}, false
	}
	flt := w.Filter{
		Query:   w.Query{Placeholder: filter, Short: filterShort, Label: filter},
		Waiting: true,
		Quiet:   true,
		Variant: w.FilterT12W200,
		Place:   w.Pushed,
	}
	if f.Action != "" {
		flt.Query.Of = addFilterID
	}
	for _, r := range rows {
		flt.Query.Name = r.Name
		flt.Query.Value = string(r.Value)
		flt.Waiting = r.Value == ""
	}
	return flt, true
}

// sourceTree is the tree of the sheet's sources: «All» first, then each
// connection with its collections and each mailbox with its folders, the
// rows under a head indented, each a link to the sheet with it chosen.
func sourceTree(rows []view.AlbumSourceRow) w.Tree {
	t := w.Tree{Variant: w.TreePadded}
	for i, r := range rows {
		row := w.TreeRow{Label: string(r.Label), Href: r.Href}
		switch {
		case r.Icon != "":
			row.Icon = bind.Icon(r.Icon)
		case r.Colour != "":
			row.Mark = &w.Mark{Colour: string(r.Colour)}
		default:
			row.Mark = &w.Mark{Kind: w.MarkMulti}
		}
		if r.Depth > 0 {
			row.Indent = sourceIndent(r.Depth)
		}
		if r.On {
			t.On = i + 1
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// sourceIndent is how deep a row of the source tree stands.
func sourceIndent(depth int) w.TreeIndent {
	indents := []w.TreeIndent{0, w.TreeLevel22, w.TreeLevel40, w.TreeLevel58}
	if depth >= len(indents) {
		return indents[len(indents)-1]
	}
	return indents[depth]
}

// kindWord is a material's kind in a word: a letter is «letter».
func kindWord(r view.AlbumItem) string {
	if r.Letter {
		return letterWord
	}
	return string(r.Kind)
}
