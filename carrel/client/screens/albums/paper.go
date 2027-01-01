package albums

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Paper draws the album on paper (?print=1, U-10), as frame «Альбом на
// бумаге» (s-album-14) draws it: the heading with how many materials, what
// it was printed from, the months with their rows — the day monospaced on
// the left, the name in bold with the tick of a task, what it is busy
// with, its kind and its source under the name —, the foot. Nothing is
// pressed.
func Paper(p *view.AlbumPage) w.Page {
	var rows []w.PagePart
	if p.Date != nil {
		for _, g := range p.Date.Groups {
			if g.Rubric != "" {
				rows = append(rows, w.PrintRubric{Text: string(g.Rubric)})
			}
			for _, r := range g.Rows {
				rows = append(rows, w.PrintRow{Items: []w.PrintRowPart{
					w.Mono{Text: string(r.When), Variant: w.MonoFace},
					w.PrintCell{Name: string(r.Title), Detail: paperDetail(r), Tick: paperTick(r)},
				}})
			}
		}
	}
	return bind.Paper(p.Print, rows)
}

// The words of the list on paper (print-9): the heads of the three columns.
const (
	colName      = "Name"
	colMaterials = "Materials"
	colChanged   = "Changed"
)

// PaperList draws the list of albums on paper (?print=1; print-9): the
// heading and what it was printed from, the heads of the columns, each place
// by its rubric, its albums — the name with the kind and the theme's words
// under it, how many materials and when it changed — and the foot, which
// says how many albums are shown of how many.
func PaperList(p *view.AlbumsPage) w.Page {
	rows := []w.PagePart{w.PrintRow{Columns: true, Head: true, Items: []w.PrintRowPart{
		w.PrintCell{Name: colName}, w.PrintNum{Text: colMaterials}, w.PrintNum{Text: colChanged},
	}}}
	for _, g := range p.Groups {
		if g.Rubric != "" {
			rows = append(rows, w.PrintRubric{Text: string(g.Rubric)})
		}
		for _, r := range g.Rows {
			rows = append(rows, w.PrintRow{Columns: true, Items: []w.PrintRowPart{
				w.PrintCell{Name: string(r.Title), Detail: string(r.PaperLine)},
				w.PrintNum{Text: string(r.Materials)},
				w.PrintNum{Text: string(r.Changed)},
			}})
		}
	}
	return bind.Paper(p.Print, rows)
}

// paperTick is the box before a task's name on paper: open, done, or none
// for any other material.
func paperTick(r view.AlbumItem) w.PrintTick {
	if r.Kind != view.KindTask {
		return w.PrintNoTick
	}
	if r.Done {
		return w.PrintTickDone
	}
	return w.PrintTickOpen
}

// paperDetail is the line under a name on paper: what the material is busy
// with, its kind in a word (a letter says «letter»), and where it lies,
// joined by the separator.
func paperDetail(r view.AlbumItem) string {
	what := string(r.Kind)
	if r.Letter {
		what = letterWord
	}
	out := ""
	for _, s := range []string{string(r.Detail), what, string(r.Stamp)} {
		if s == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += s
	}
	return out
}
