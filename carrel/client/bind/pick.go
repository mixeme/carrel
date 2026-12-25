package bind

import (
	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// The pick of a server (task 309): a sheet's head names the server it reads
// (s-mail-6, -13), a rubric names the one a folder comes from (s-io-4) — the
// menu under the pick holds them all.

// ServerPick is the pick: the chosen server named on the trigger, the menu
// of them all under it — each a link to the same screen with it open, one
// that is off saying why. label names the pick (the screen's word: its
// aria-label and the placeholder of an empty pick); mark colours the trigger
// with the chosen one's mark — the import's rubric draws it (s-io-4), a
// sheet's head names the server plain (s-mail-6).
func ServerPick(t view.TargetPicker, label string, mark bool) w.Drop {
	pick := w.Pick{Label: label, Value: label, Unset: true, Variant: w.PickT12W240}
	menu := w.Menu{Width: w.MenuWidth290, Pop: w.MenuUnder}
	for _, o := range t.Options {
		it := w.MenuItem{Mark: &w.Mark{Colour: string(o.Colour)}, Label: string(o.Stamp), Href: o.Href}
		if o.ReadOnly {
			it.Reason, it.Href = string(o.Reason), ""
		}
		if o.ID == t.Chosen {
			it.On = true
			pick.Value, pick.Unset = string(o.Stamp), false
			if mark {
				pick.Mark = &w.Mark{Colour: string(o.Colour)}
			}
		}
		menu.Items = append(menu.Items, it)
	}
	return w.Drop{Trigger: pick, Menu: menu}
}
