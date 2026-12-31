// Package bind translates the types of the contract (C-6.2, C-6.8, C-8) into
// Typecase's widgets: a sentence in pieces into running text, an action into
// a button or a link that means what it does, a form's row into a field, an
// option into an option of a pick, a notice into a message. It is the one
// place of the client where a type of the contract becomes a widget, so the
// screens do not each translate them again (the owner's decision of
// 30.09.2026, U-5.7).
//
// Only translation: bind writes no markup, no style, no class and no words of
// its own — every word it hands a widget is the view model's — and it
// chooses no drawn variant the frame decides (a field's width, a dialog's
// size, a message's spacing): those are the screen's, taken from its draft,
// and the screen passes them in or sets them on what bind returns. The guards
// of the screens hold it too (carrel.dev/carrel/client/guard): it imports only
// the view models, the widgets and the standard packages a screen may, and
// no string constant in it holds a word. A screen imports it beside the
// widgets, and nothing else of the client.
package bind

import (
	"slices"

	"carrel.dev/carrel/server/view"
	w "github.com/mixeme/typecase/widget"
)

// Inlines is a sentence of the model in its pieces, each in its face (C-6.2
// Runs): a piece marked mono is monospaced (a login, an address), strong is
// bold (a name), danger an alarm (a source that did not answer), the rest
// plain text. The sentence is never cut or set again
// from the server's words.
func Inlines(r view.Runs) []w.Inline {
	out := make([]w.Inline, 0, len(r))
	for _, p := range r {
		switch p.Mark {
		case view.RunMono:
			out = append(out, w.Mono{Text: string(p.Text)})
		case view.RunCode:
			// A protocol's name, set as code (s-profile-2).
			out = append(out, w.Mono{Text: string(p.Text), Form: w.MonoCode})
		case view.RunStrong:
			out = append(out, w.Strong(p.Text))
		case view.RunDanger:
			out = append(out, w.Span{Face: w.FaceDanger, Text: string(p.Text)})
		case view.RunAccent:
			// The good outcome, the main thing: «@Анна Ковалёва» in the
			// excerpt of a mention's row (tc-dim--accent, mentions-2).
			out = append(out, w.Span{Face: w.FaceAccent, Text: string(p.Text)})
		default:
			out = append(out, w.Text(p.Text))
		}
	}
	return out
}

// Words is a sentence of the model as one string, its pieces one after
// another, for a widget that takes a sentence without faces (the first line
// of a tagline): the frame marks none of its pieces there.
func Words(r view.Runs) string {
	var s string
	for _, p := range r {
		s += string(p.Text)
	}
	return s
}

// Twins are the menu's twins of a head's actions of the third rank, named
// by their ID (note 69 of Typecase, Р-65: a card's Print): shown on a phone
// only, first in «⋯», where the buttons themselves are not.
func Twins(actions []view.Action, third string) []w.MenuPart {
	var out []w.MenuPart
	for _, a := range actions {
		if a.ID == third && a.Enabled && a.Method == "GET" {
			out = append(out, w.MenuItem{Icon: Icon(a.Icon), Label: string(a.Label), Href: a.Href, Tertiary: true})
		}
	}
	return out
}

// Kind is how an action is drawn as a button (C-6.2): the primary action of
// the frame (Primary, is-primary), a destructive one (Danger — delete,
// reset, merge: it destroys, is-danger-solid), else a plain one. Primary
// wins: the contract gives no action both.
func Kind(a view.Action) w.ButtonKind {
	switch {
	case a.Primary:
		return w.ButtonPrimary
	case a.Danger:
		return w.ButtonDangerSolid
	}
	return w.ButtonPlain
}

// Button is an action as a button with its meaning (U-5.1, U-8): an action
// that goes somewhere (GET) is a link to its Href; one that posts (POST)
// submits the form named form — the Form it stands under, or a PostForm of
// the page (Button.Form), or — one that sends the form it stands in
// (Submits, without a file) — submits that form to its own Href
// (formaction: Remove of a new record's attachment); one that goes
// somewhere with the form it stands in (GET, Submits: «Edit this copy» of
// the sheet of copies, s-contacts-32) submits that form, to its own Href
// when it has one — a decision of a group's card, do=link, adds its pair
// (Action.Name, Value: s-dup-1); an action switched off
// is drawn disabled and says why (Reason), and leads nowhere; one that waits
// for its form's required fields (Waits) is on and pale, and says what it
// waits for (Reason). The label,
// the icon and the kind are the action's.
func Button(a view.Action, form string) w.Button {
	b := w.Button{Label: string(a.Label), Icon: Icon(a.Icon), Kind: Kind(a), Title: string(a.Hint)}
	switch {
	case !a.Enabled:
		b.State = w.ButtonDisabled
		b.Reason = string(a.Reason)
	case a.Pick != "":
		// A button of the selection bar ticks the form named (Pick) and
		// asks its selection address again; it sends no address of its own
		// (Typecase's note 292).
		b.Pick, b.Form = a.Pick, form
	case a.Submits && a.File == "":
		b.Submit, b.To, b.Name, b.Value = true, a.Href, a.Name, a.Value
	case a.Method == "POST":
		b.Form = form
	default:
		b.Href = a.Href
	}
	// One that waits for the required fields of its form (Typecase's task
	// 198): on, pale until they are filled, what it waits for its title.
	if a.Enabled && a.Waits {
		b.State, b.Reason = w.ButtonWaits, string(a.Reason)
	}
	// One of a selection bar that is not for what is ticked (s-files-2):
	// on, pale.
	if a.Enabled && a.Unfit {
		b.State = w.ButtonOff
	}
	// The zone it asks for with the live layer (C-7.1: the view model says
	// it): a sheet, the panel; without the layer, a plain link or form.
	if a.Enabled {
		b.Target = Live(a.Target)
		// Plain says its own zone is none (Typecase's note 291): a link is
		// left to the browser, a send goes the plain way, whatever its form
		// and the container around it name.
		b.Plain = a.Plain
	}
	return b
}

// Zones are the names of the zones the client's pages carry (the document
// names them: C-7.2, the server's names). A target that names another goes
// the plain way — the library's names guard holds that a link asks only for
// a zone the page has.
var Zones []string

// MainZone is the zone of a page's main column, which a link that opens a
// list asks for with the live layer (the document names it).
var MainZone string

// Live is a target as a link or a form names it: the zone's name if the
// pages carry the zone, else none.
func Live(target string) string {
	if slices.Contains(Zones, target) {
		return target
	}
	return ""
}

// FileButton is an action as a button (Button) — one that carries a file
// (Action.File: the photo's Replace and Add) the label of the file input of
// the form named form, which the browser opens without a script and whose
// pick sends the form with the library's script (Typecase's task 109); the
// input's accessible name is the action's label, the screen's where its
// frame names it otherwise. Without a script «Upload» beside it sends the
// file (Upload). One that sends the form it stands in (Submits: the photo of
// a new card) picks a file that sends that form to the action's address
// (FileField.To, Typecase's task 122): the typing goes with the file.
func FileButton(a view.Action, form string) w.Button {
	if a.File == "" || !a.Enabled || a.Method != "POST" {
		return Button(a, form)
	}
	f := &w.FileField{Form: form, Name: a.File, Label: string(a.Label)}
	if a.Submits {
		f.Form, f.To = "", a.Href
	}
	return w.Button{Label: string(a.Label), Icon: Icon(a.Icon), Kind: Kind(a), File: f}
}

// Upload is the button «Upload» beside a button that picks a file
// (FileButton): shown only on a page without a script, it sends the form
// named form with the file picked — or, for an action that sends the form
// it stands in (Submits), that form to the action's address; word is the
// screen's. nil where the action picks no file.
func Upload(a view.Action, form, word string) *w.Button {
	if a.File == "" || !a.Enabled || a.Method != "POST" {
		return nil
	}
	if a.Submits {
		return &w.Button{Label: word, Submit: true, To: a.Href, NoScript: true}
	}
	return &w.Button{Label: word, Form: form, NoScript: true}
}

// iconPrefix is what the contract's icon names start with (U-4: «i-down»),
// the id of the symbol in the sprite; the widget takes the name without it.
const iconPrefix = "i-"

// Icon is an icon of the contract (Action.Icon, «i-down») as the widget's
// name of it («down»): the same symbol of the sprite (U-4). A name without the
// prefix is taken as it is; none is none.
func Icon(name string) w.Icon {
	if len(name) > len(iconPrefix) && name[:len(iconPrefix)] == iconPrefix {
		name = name[len(iconPrefix):]
	}
	return w.Icon(name)
}

// Link is an action that goes somewhere, as a link of running text: its
// label and its address.
func Link(a view.Action) w.Link {
	return w.Link{Text: string(a.Label), Href: a.Href}
}

// Span is an action that goes somewhere, as words in a face the frame gives
// («Already have an account? Sign in» in the accent at 12 px): its label and
// its address.
func Span(a view.Action, face w.Face) w.Span {
	return w.Span{Face: face, Text: string(a.Label), Href: a.Href}
}

// Hidden are the hidden rows of a form, in order (C-6.8 InputHidden): the
// token, the version, the step — what the form carries and nobody fills in.
func Hidden(f view.Form) []w.Hidden {
	var out []w.Hidden
	for _, set := range f.Sets {
		for _, r := range set.Rows {
			if r.Kind == view.InputHidden {
				out = append(out, w.Hidden{Name: r.Name, Value: string(r.Value)})
			}
		}
	}
	return out
}

// Rows are the rows of a form a person sees, in order across its sets: all
// but the hidden ones.
func Rows(f view.Form) []view.FormRow {
	var out []view.FormRow
	for _, set := range f.Sets {
		for _, r := range set.Rows {
			if r.Kind != view.InputHidden {
				out = append(out, r)
			}
		}
	}
	return out
}

// Form is a form of the model as a form that sends: where and how (Action,
// Method), the zone its answer replaces (Target, C-7.2 — a form the server
// marks as answering into a zone, as the folder's selection form), its
// hidden rows and the ID the buttons outside it name it by. What stands in
// it and how it is laid out — Items, Variant — are the screen's.
func Form(f view.Form, id string) w.Form {
	return w.Form{Action: f.Action, Method: f.Method, Target: Live(f.Target), Fields: Hidden(f), ID: id}
}

// PostForm is a form of the model with no field a person fills in — one
// button's form (a card of the forgotten password, s-auth-6; the wipe's
// confirmation, s-auth-10) — as a PostForm the page prints at its end
// (page.Document.Forms), which the button submits by its ID from where it
// stands.
func PostForm(f view.Form, id string) w.PostForm {
	return w.PostForm{ID: id, Action: f.Action, Target: Live(f.Target), Select: f.Select, Fields: Hidden(f)}
}

// Input is a row that is typed into as a field of one line (C-6.8): its name
// and value, its accessible name (Label), the pattern in the empty field
// (Placeholder), monospaced where the frame draws it so (Mono), the cursor
// where the model puts it (Focus), marked when it came back with a reason
// (Error), switched off — shown in its place, not read by the server —
// when ReadOnly, and Required. A password is a password field, a date and a
// time the browser's own, a number brings the digits' keyboard; any other
// kind is a line of text.
func Input(r view.FormRow) w.Input {
	in := w.Input{
		Name:        r.Name,
		Value:       string(r.Value),
		Placeholder: string(r.Placeholder),
		Label:       string(r.Label),
		Mono:        r.Mono,
		Focus:       r.Focus,
		Error:       r.Error != "" || r.Invalid,
		Disabled:    r.ReadOnly,
		Required:    r.Required,
		Numeric:     r.Kind == view.InputNumber || r.Numeric,
		// An end that follows its start, and the date of a time (C-6.8
		// Follows, Day): handed to the library as they are.
		Follows: r.Follows,
		Day:     r.Day,
		// A value its sample follows as another field is typed: the
		// address after the name (FormRow.From, s-profile-5).
		From: r.From,
	}
	switch r.Kind {
	case view.InputPassword:
		in.Kind = w.InputPassword
	case view.InputDate:
		in.Kind = w.InputDate
	case view.InputTime:
		in.Kind = w.InputTime
	}
	return in
}

// Pick is a row chosen from a list (InputSelect) as a list of the browser: its
// name, its accessible name, the cursor, and its options.
func Pick(r view.FormRow) w.Pick {
	return w.Pick{Name: r.Name, Label: string(r.Label), Focus: r.Focus, Options: Options(r.Options)}
}

// Options are the options of a row as the options of a pick (C-6.8 Option):
// the value sent, the label, the one chosen (Selected) and the ones shown and
// not chosen (Disabled). What a pick of the browser cannot show — a rubric
// before an option, a line, a colour, a note on the right, a reason, a value
// typed by hand — is not here: the screen that draws such a list draws it
// with the widget its frame has.
func Options(os []view.Option) []w.PickOption {
	out := make([]w.PickOption, 0, len(os))
	for _, o := range os {
		out = append(out, w.PickOption{Value: o.Value, Label: string(o.Label), On: o.Selected, Unavailable: o.Disabled, Shows: o.Shows, Disables: o.Disables})
	}
	return out
}

// Area is a row of several lines (InputArea): its name, its text, its
// accessible name, monospaced and the cursor where the model says.
func Area(r view.FormRow) w.Area {
	return w.Area{Name: r.Name, Text: string(r.Value), Label: string(r.Label), Mono: r.Mono, Focus: r.Focus}
}

// PasteInto are a form's items with each text area taking a picture pasted
// into it into the file field of the form (Area.Attach; Typecase's task 88),
// as a file dropped on the page goes there: the edit of a record with
// attachments (s-io-21). Words pasted stay words.
func PasteInto(items []w.FormPart, form string) []w.FormPart {
	field := func(f w.Field) w.Field {
		parts := append([]w.FieldPart(nil), f.Parts...)
		for i, p := range parts {
			if a, ok := p.(w.Area); ok {
				a.Attach = form
				parts[i] = a
			}
		}
		f.Parts = parts
		return f
	}
	out := append([]w.FormPart(nil), items...)
	for i, it := range out {
		switch it := it.(type) {
		case w.Field:
			out[i] = field(it)
		case w.FieldSet:
			set := append([]w.FieldSetPart(nil), it.Items...)
			for j, p := range set {
				if f, ok := p.(w.Field); ok {
					set[j] = field(f)
				}
			}
			it.Items = set
			out[i] = it
		}
	}
	return out
}

// Control is the control of a row by its kind: a pick for a choice from a
// list, an area for several lines, else a field of one line (Input). A tick,
// a set of radios and the buttons Add and Remove of a repeating field are not
// one control of this kind; their translation joins bind with the first
// screen that draws them.
func Control(r view.FormRow) w.FieldPart {
	switch r.Kind {
	case view.InputSelect:
		return Pick(r)
	case view.InputArea:
		return Area(r)
	}
	return Input(r)
}

// Hint is the line under a row's field: the reason it came back with (Error,
// in the danger's tone), else what the value means (Hint) — in pieces where
// the frame marks a part (HintRuns: the envelope's address monospaced,
// s-admin-3); none when the row has neither. The reason takes the hint's
// place: one line under a field.
func Hint(r view.FormRow) []w.FieldPart {
	switch {
	case r.Error != "":
		return []w.FieldPart{w.FieldHint{Parts: []w.Inline{w.Text(r.Error)}, Variant: w.HintDanger}}
	case len(r.HintRuns) > 0:
		return []w.FieldPart{w.FieldHint{Parts: Inlines(r.HintRuns)}}
	case r.Hint != "":
		return []w.FieldPart{w.FieldHint{Parts: []w.Inline{w.Text(r.Hint)}}}
	}
	return nil
}

// Column keeps the lines under a field in the reading column of a settings
// page, 580 px at most (HintColumn: the owner's Р-82, Typecase's note 141); a
// reason in the danger's tone stays as it is.
func Column(parts []w.FieldPart) []w.FieldPart {
	for i, p := range parts {
		if h, ok := p.(w.FieldHint); ok && h.Variant == w.HintPlain {
			h.Variant = w.HintColumn
			parts[i] = h
		}
	}
	return parts
}

// ColumnMsgs keeps the messages among a settings page's parts in its reading
// column, as its hints (Msg.Column; Typecase's note 141): a message alone and
// each of a band of notices (Notices).
func ColumnMsgs(parts []w.MainPart) []w.MainPart {
	for i, p := range parts {
		switch v := p.(type) {
		case w.Msg:
			v.Column = true
			parts[i] = v
		case w.Notices:
			for j, n := range v.Items {
				if m, ok := n.(w.Msg); ok {
					m.Column = true
					v.Items[j] = m
				}
			}
			parts[i] = v
		}
	}
	return parts
}

// Field is a row of a form as a field: its label, the muted part after it
// (LabelAside: «(optional)»), its control (Control) and the line under it
// (Hint). The width is the frame's, from the screen's draft.
func Field(r view.FormRow, width w.FieldWidth) w.Field {
	f := w.Field{Label: string(r.Label), Parts: append([]w.FieldPart{Control(r)}, Hint(r)...), Width: width, Hidden: r.Hidden}
	if r.LabelAside != "" {
		f.LabelAside = w.Dim{Parts: []w.Inline{w.Text(r.LabelAside)}}
	}
	return f
}

// ColumnField is Field on a settings page, its line under it in the page's
// reading column (Column).
func ColumnField(r view.FormRow, width w.FieldWidth) w.Field {
	f := Field(r, width)
	f.Parts = Column(f.Parts)
	return f
}

// Tone is the look of a notice by its role (C-8 NoticeRole): an alert — the
// password nobody can recover, a letter that did not go — in the alert's
// tone, an accent in the accent's, information plain.
func Tone(r view.NoticeRole) w.MsgTone {
	switch r {
	case view.NoticeAlert:
		return w.MsgAlert
	case view.NoticeAccent:
		return w.MsgAccent
	}
	return w.MsgPlain
}

// Msg is a notice as a message (C-6.2 Notice): its tone by its role, its
// title bold and its body after it, a space between them; a body in pieces
// (Runs) keeps each piece's face. The spacing is the
// frame's (space). The notice's actions and its technical block are drawn by
// the screen where its frame draws them; a notice that has them is not all
// here.
func Msg(n view.Notice, space w.MsgSpace) w.Msg {
	var parts []w.MsgPart
	if n.Title != "" {
		parts = append(parts, w.Strong(n.Title))
		if n.Body != "" || len(n.Runs) > 0 {
			parts = append(parts, w.Text(" "))
		}
	}
	if n.Body != "" {
		parts = append(parts, w.Text(n.Body))
	}
	for _, r := range n.Runs {
		if r.Colour != "" {
			// A collection by its mark and name (s-conflict-11).
			parts = append(parts, w.Mark{Colour: string(r.Colour)}, w.Text(" "+string(r.Text)))
			continue
		}
		for _, p := range Inlines(view.Runs{r}) {
			parts = append(parts, p.(w.MsgPart))
		}
	}
	return w.Msg{Parts: parts, Tone: Tone(n.Role), Icon: Icon(n.Icon), Space: space}
}

// Remove is the button that closes a line of a repeating field (InputRemove,
// C-6.8): a submit button of the form that sends its name and the line
// (remove=<line>) — without scripts the server answers without the line;
// with them the library empties and hides its fields. It is destructive in
// the plain way: it breaks the line off, the card keeps its data until it
// is saved.
func Remove(r view.FormRow) w.Button {
	return w.Button{Label: string(r.Label), Kind: w.ButtonDanger, Submit: true, Name: r.Name, Value: string(r.Value)}
}

// Add is the button «Add …» of a repeating field (InputAdd, C-6.8) and the
// template of the lines one press adds in place (Template), each line drawn
// by line — the screen's, which lays it out as its frame does. The
// template's ID is the row's name and value («add.tel»).
func Add(r view.FormRow, line func(view.FormRow) []w.FieldSetPart) (w.Button, w.Template) {
	id := r.Name + "." + string(r.Value)
	t := w.Template{ID: id}
	for _, row := range r.Template {
		t.Items = append(t.Items, line(row)...)
	}
	return w.Button{Label: string(r.Label), Adds: id}, t
}

// Loss is what the server did not keep of a save (C-9 LossReport) as
// notices in the plain tone, as its frames draw them: what was lost in bold
// (Title), then the properties, monospaced, a comma between them and a full
// stop after (states-12, -17, -24, -31); the days
// of a series the server did not keep in a message of their own (Days,
// states-36). A notice, not a lock and not an alarm: the record is written.
// No properties lost — no message of them.
func Loss(l view.LossReport, space w.MsgSpace) []w.MainPart {
	var out []w.MainPart
	if len(l.Properties) > 0 {
		var parts []w.MsgPart
		if l.Title != "" {
			parts = append(parts, w.Strong(l.Title), w.Text(" "))
		}
		for i, p := range l.Properties {
			if i > 0 {
				parts = append(parts, w.Text(", "))
			}
			parts = append(parts, w.Mono{Text: string(p)})
		}
		out = append(out, w.Msg{Parts: append(parts, w.Text(".")), Space: space})
	}
	if l.Days != nil {
		out = append(out, Msg(*l.Days, space))
	}
	return out
}

// Facts are a set's lines that are read and not sent (FieldSet.Facts): the
// name, the value monospaced, its muted tail after it (appearance-1).
func Facts(fs []view.Fact) w.Fields {
	out := w.Fields{Variant: w.FieldsBleed130, Place: w.Grown}
	for _, f := range fs {
		it := w.FieldsItem{Term: string(f.Label), Value: []w.ValuePart{w.Mono{Text: string(f.Value)}}}
		if f.Aside != "" {
			it.Value = append(it.Value, w.Text(" · "+string(f.Aside)))
		}
		out.Items = append(out.Items, it)
	}
	return out
}
