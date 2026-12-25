package note

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The words of the note on paper (print-5): the rubric of its files, their
// columns, where a file written into the note lies.
const (
	paperAttach = "Attachments"
	paperName   = "Name"
	paperSize   = "Size"
	paperWhere  = "Where"
	paperInNote = "in the note"
)

// Paper draws the note on paper (?print=1, U-10), as frame «Заметка на
// бумаге» (print-5) draws it, in a reader's width: its title, where it lies
// and when it was written, the text read — a heading of the text a heading,
// a task a box, struck when done —, its files with the row naming the
// columns and where each lies, what it keeps as the server sent it — a
// field a property, the text whole —, the foot. Nothing is pressed.
func Paper(p *view.NotePage) w.Page {
	rows := paperBlocks(p.Doc.Rendered)
	if len(p.Meta.Attach) > 0 {
		rows = append(rows, w.PrintRubric{Text: paperAttach}, w.PrintRow{Columns: true, Head: true, Items: []w.PrintRowPart{
			w.PrintCell{Name: paperName}, w.PrintNum{Text: paperSize}, w.PrintNum{Text: paperWhere},
		}})
		for _, a := range p.Meta.Attach {
			// A place is a way through a storage, «sftpgo · vps / Documents /
			// carrel», and wraps on paper as a name does; «in the note» is a
			// word of the column (print-5, Typecase's note 244).
			var where w.PrintRowPart = w.PrintCell{Name: string(a.Place)}
			if a.Inline {
				where = w.PrintNum{Text: paperInNote}
			}
			rows = append(rows, w.PrintRow{Columns: true, Items: []w.PrintRowPart{
				w.PrintCell{Name: string(a.Name)}, w.PrintNum{Text: string(a.Size)}, where,
			}})
		}
	}
	if len(p.Meta.Foreign) > 0 {
		rows = append(rows, w.PrintRubric{Text: keptAsSent})
		for _, f := range p.Meta.Foreign {
			rows = append(rows, w.PrintRow{Field: true, Items: []w.PrintRowPart{w.PrintCell{Name: string(f.Label)}, w.PrintCell{Name: string(f.Value)}}})
		}
	}
	return bind.Paper(p.Print, rows)
}

// paperBlocks are the blocks of the text on paper: a heading, a paragraph
// or a line of a list by its words, a task by its box. A quotation and a
// table go line by line — each paragraph, each row a line of its own
// (review 15.12.2026, finding 67).
func paperBlocks(blocks []view.Block) []w.PagePart {
	var out []w.PagePart
	for _, b := range blocks {
		switch b.Kind {
		case view.BlockHeading:
			out = append(out, w.PrintText{Text: plain(b), Heading: true})
		case view.BlockList, view.BlockQuote:
			out = append(out, paperBlocks(b.Children)...)
		case view.BlockTable:
			for _, row := range b.Children {
				if t := plain(row); t != "" {
					out = append(out, w.PrintText{Text: t})
				}
			}
		case view.BlockTask:
			tick := w.PrintTickOpen
			if b.Checked {
				tick = w.PrintTickDone
			}
			out = append(out, w.PrintText{Text: plain(b), Tick: tick})
		default:
			out = append(out, w.PrintText{Text: plain(b)})
		}
	}
	return out
}

// plain is the words of a block, its children's after its own, separated by
// a space: a block's text never runs into its children's (finding 67).
func plain(b view.Block) string {
	out := string(b.Text)
	for _, c := range b.Children {
		t := plain(c)
		if t == "" {
			continue
		}
		if out != "" {
			out += " "
		}
		out += t
	}
	return out
}
