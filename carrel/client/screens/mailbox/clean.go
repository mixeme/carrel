package mailbox

import (
	"carrel.dev/carrel/client/bind"
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// escKey is the key that closes a sheet (s-mailbox-31: «Cancel» and Esc).
const escKey = "Esc"

// CleanSheet is the clean-up of a folder over it (записка Typecase 251,
// владелец 02.12.2026; s-mailbox-31 — «удалить навсегда» без строки
// выгрузки): what is pressed is the title, the mailbox and the folder muted
// on its right; «Carrel keeps no copy» and what the clean-up also removes,
// in alarm; «Clean up … now» — the solid danger, the form's button — and
// Cancel with Esc.
func CleanSheet(p *view.MailCleanSheet) w.Sheet {
	s := w.Sheet{Icon: "trash", Tone: w.SheetIconDanger, Width: w.SheetWidth480, Title: string(p.Title),
		Action: p.Form.Action, Method: p.Form.Method, Fields: bind.Hidden(p.Form)}
	if p.Subject != "" {
		s.Head = []w.SheetHeadPart{w.Dim{Parts: []w.Inline{w.Text(p.Subject)}, Size: w.Dim11_5, Variant: w.DimWrap, Place: w.Pushed}}
	}
	if len(p.Warning) > 0 {
		s.Body = append(s.Body, w.Msg{Parts: bind.MsgParts(p.Warning), Tone: w.MsgAlert, Space: w.MsgFlush})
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
