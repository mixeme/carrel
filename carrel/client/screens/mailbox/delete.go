package mailbox

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// emlWord is the format of the copy the sheet offers, monospaced after
// «Download» (U-1.3).
const emlWord = ".eml"

// DeleteSheet draws «Delete forever» / «Delete» over the folder
// (s-mailbox-30, -31): what is pressed, the mailbox, the folder and how many
// letters muted on its right; the price in alarm — «Carrel keeps no copy»,
// or, where the mailbox has no Trash, that the letter goes at once —; in
// Trash and Spam the way to take a copy along, «Download .eml first» with
// how many files that is; «Delete forever» — the solid danger, the form's
// button — and Cancel with Esc.
func DeleteSheet(p *view.MailDeleteSheet) w.Sheet {
	s := w.Sheet{Icon: "trash", Tone: w.SheetIconDanger, Width: w.SheetWidth480, Title: string(p.Title),
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{w.Dim{Parts: []w.Inline{w.Text(p.Subject)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed}}
	}
	if len(p.Warning) > 0 {
		s.Body = append(s.Body, w.Msg{Parts: bind.MsgParts(p.Warning), Tone: w.MsgAlert, Space: w.MsgFlush})
	}
	if p.Download != nil {
		// «Download» with the format monospaced after it, as the frame
		// writes it (s-mailbox-30).
		b := bind.Button(*p.Download, "")
		b.Aside = &w.Mono{Text: emlWord, Variant: w.Mono11}
		line := w.Line{Items: []w.LinePart{b}, Gap: w.LineGapNormal}
		if p.DownloadNote != "" {
			line.Items = append(line.Items, w.Dim{Parts: []w.Inline{w.Text(p.DownloadNote)}, Size: w.Dim11_5, Variant: w.DimWrap})
		}
		s.Body = append(s.Body, line)
	}
	for _, a := range p.Actions {
		if a.Method == "GET" {
			s.Foot = append(s.Foot, w.Line{Items: []w.LinePart{bind.Button(a, ""), w.Kbd{Keys: escKey}}, Gap: w.LineGapNormal, Place: w.Pushed})
			continue
		}
		s.Foot = append(s.Foot, bind.Submit(a))
	}
	return s
}
