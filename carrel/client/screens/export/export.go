// Package export is the sheet that asks which collection a combined view
// hands over, /app/{kind}/export, drawn by frame «Экспорт из объединённого
// вида · лист» (s-agenda-30). The screen under the sheet is the page it was
// opened from (ExportSheet.Under), drawn by that page's screen — the registry
// puts the two together (screens.over).
package export

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The screen's words (U-1.3): the keys of the sheet's two answers.
const (
	enter = "Enter"
	esc   = "Esc"
)

// Sheet draws the sheet: a GET form (ExportSheet.Form) that sends the
// collection chosen and, for a calendar, what of it goes in.
//
//   - The head: the icon, the title («Export»), where it is opened from,
//     muted, pushed right (Subject).
//   - The collections of the kind under the rubric («Which collections»),
//     each a tick under Target.Field with its mark and its server; the ones
//     the server says are ticked (On) are on.
//   - A calendar's span: the whole of it or days, as segments (the whole one
//     turns the days off), and the two days side by side.
//   - The foot: Download — the form's button, the extension monospaced — with
//     Enter, Cancel with Esc.
func Sheet(p *view.ExportSheet) w.Sheet {
	// The collections as ticks (s-agenda-30): each a checkbox of the form
	// under Target.Field, ticked as the server says — the rail's choice.
	rows := w.SheetTickRows{}
	for _, o := range p.Target.Options {
		ticked := w.TickedOff
		if o.On {
			ticked = w.TickedOn
		}
		rows.Items = append(rows.Items, w.TickRow{
			Ticked: ticked,
			Mark:   w.Mark{Colour: string(o.Colour)},
			Label:  string(o.Label),
			Meta:   string(o.Stamp),
			Send:   w.Send{Name: p.Target.Field, Value: o.Value},
		})
	}
	body := []w.SheetPart{w.Rubric{Text: string(p.Rubric)}, rows}
	// What goes in and the days stand in one line (s-agenda-30).
	var line []w.LinePart
	for _, r := range bind.Rows(p.Form) {
		switch r.Kind {
		case view.InputRadio:
			seg := w.Seg{Name: r.Name, Variant: w.SegStart}
			for _, o := range r.Options {
				seg.Options = append(seg.Options, w.SegOption{Label: string(o.Label), Value: o.Value, On: o.Selected, Disables: o.Disables})
			}
			line = append(line, w.Field{Label: string(r.Label), Parts: []w.FieldPart{seg}})
		case view.InputDate:
			line = append(line, bind.Field(r, w.FieldSM))
		default:
			line = append(line, bind.Field(r, w.FieldW100))
		}
	}
	if len(line) > 0 {
		body = append(body, w.Line{Items: line, Gap: w.LineGapNormal})
	}
	var foot []w.SheetFootPart
	for _, a := range p.Actions {
		if a.Primary {
			foot = append(foot, download(a), w.Kbd{Keys: enter})
			continue
		}
		foot = append(foot, w.Line{Items: []w.LinePart{bind.Button(a, ""), w.Kbd{Keys: esc}}, Gap: w.LineGapNormal, Place: w.Pushed})
	}
	s := w.Sheet{
		Icon: "export", Title: string(p.Title),
		Body:   body,
		Foot:   foot,
		Width:  w.SheetWidth520,
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form),
	}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{w.Dim{Parts: []w.Inline{w.Text(p.Subject)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed}}
	}
	return s
}

// download is «Download ‹.ics›» (s-agenda-30): the extension after the
// words monospaced and small.
func download(a view.Action) w.Button {
	b := bind.Button(a, "")
	label := string(a.Label)
	for i := 1; i < len(label); i++ {
		if label[i] == '.' && label[i-1] == ' ' {
			b.Label = label[:i-1]
			b.Aside = &w.Mono{Text: label[i:], Variant: w.Mono11}
			break
		}
	}
	return b
}
