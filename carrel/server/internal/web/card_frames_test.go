package web_test

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"carrel.dev/carrel/server/view"
)

// The card of a contact as the frames draw it (the client's scan of the
// contacts section, 30.09.2026, group В): the head's buttons with icons,
// phones and the birthday in mono, the tags a row of the fields between
// Birthday and Note, «in 7 months» by the birthday, «Show 3» by the kept
// properties, the other books with their colours and why they differ, the
// timeline inset with the count in its rubric and colours by its rows, and
// the source with the path and whether it changed on the server.

var (
	// The card's head carries its variant (tc-head--rule) since the object
	// card's batch (Typecase ab7b10b, ca67dc2): the class list comes as it is.
	frameCardHead  = regexp.MustCompile(`(?s)<div class="tc-main">\s*<div class="tc-head[^"]*">.*?<div class="tc-acts">(.*?)</div>`)
	frameCardField = regexp.MustCompile(`(?s)<dt>([^<]*)</dt>\s*<dd( class="tc-mono")?>(.*?)</dd>`)
	frameFieldLink = regexp.MustCompile(`(?s)<a class="tc-fields__link" href="([^"]*)">(.*?)</a>`)
	frameDim       = regexp.MustCompile(`<span class="tc-dim">([^<]*)</span>`)
	// The kept count is the rubric's badge, «Show» the button after it
	// (the object card's panel, ca67dc2).
	// The count is the rubric's badge, «Show» the button after it (the object
	// card's panel, ca67dc2): the model still words its label «Show 3», so
	// both parts are read apart.
	frameShowKept = regexp.MustCompile(`Kept as the server sent them <span class="tc-badge">(\d+)</span>\s*<button class="tc-btn is-sm" type="button">([^<]*)</button>`)
	// The card's panel (the object card's skeleton, ca67dc2): Timeline's count
	// is a linked badge in its rubric, its records are the column's items, and
	// the way to it is the rubric's own small button «Open the Timeline».
	frameInset    = regexp.MustCompile(`<div class="tc-rubric">Timeline <span class="tc-badge is-linked">(\d+)</span>`)
	frameInsetRow = regexp.MustCompile(`<span class="tc-stack__item"><a class="tc-dim--accent" href="[^"]*">[^<]+</a>`)
	frameOpenTL   = regexp.MustCompile(`<button class="tc-btn is-sm" type="button"><svg[^>]*><use href="#(i-[\w-]+)"/></svg>Open the Timeline</button>`)
	// The path of a record may stand on two lines (a long address, as
	// s-contacts-6 draws it), so the capture crosses them.
	frameCardDiag = regexp.MustCompile(`(?s)<div class="tc-diag">Path\s+(.+?)\s+Read\s+[^·<]*·\s*([^<]*)</div>`)
	// The other books are the panel column's items now (the object
	// card's skeleton, ca67dc2): a mark, an accented link, and why.
	frameBookRow = regexp.MustCompile(`(?s)<span class="tc-stack__item"><span class="tc-mark[^"]*" data-tc-colour="(#[0-9A-Fa-f]{6})"></span>\s*<a class="tc-dim--accent"[^>]*>([^<]*)</a>\s*<span class="tc-dim">· ([^<]*)</span></span>`)
)

func TestContactCardIsTheFrames(t *testing.T) {
	app := newMockupApp(t)
	combined(t, app.h, app.sess, "/app/contacts", contactsPoll)
	card := app.listPath(t, "contacts", "kontakty") + "/4f2b-9c31-a0e7"
	// The inset shows the timeline this session gathered (S-15.4).
	tl := decode[view.ContactTimelinePage](t, app.h.do(get(card+"/timeline", app.sess)))
	waitPoll(t, app.h, app.sess, tl.Poll.TaskID, func(b view.PollBar) bool { return !b.Running })
	tl = decode[view.ContactTimelinePage](t, app.h.do(get(card+"/timeline", app.sess)))
	page := decode[view.ContactPage](t, app.h.do(get(card, app.sess)))
	frame, _, _ := strings.Cut(mockupFrame(t, "s-contacts-6"), "<figcaption")

	head := frameCardHead.FindStringSubmatch(frame)
	if head == nil {
		t.Fatal("s-contacts-6 draws no head: read the frame again")
	}
	// The «⋯» is a button with its menu, drawn closed (from-typecase note
	// 28, task 49) — a details whose summary is the button, which opens
	// without a script (Typecase's task 60): the buttons of the head are
	// those before its menu, and the menu is the card's own, item by item.
	buttons, menu, closed := strings.Cut(head[1], `<div class="tc-menu`)
	if !closed || !strings.Contains(buttons, `<details class="tc-drop"><summary class="tc-btn"`) {
		t.Fatal("s-contacts-6 draws no closed «⋯» with its menu in the head: read the frame again")
	}
	// The meta line carries the neighbours' Drop (ca67dc2), so the frame's
	// first menu is not the card's «⋯»: the menu is read from the head's acts.
	if g, w := serverMenu(page.Menu), albumHeld(t, "card", page.Menu, "s-contacts-6", frameMenuIn(t, "s-contacts-6", menu)); !equalStrings(g, w) {
		t.Errorf("card «⋯» = %q, want %q", g, w)
	}
	var want, got []string
	for _, b := range frameHeadButton.FindAllStringSubmatch(buttons, -1) {
		if label := frameText(b[2]); label != "" {
			icon := frameIcon.FindStringSubmatch(b[2])[1]
			want = append(want, label+" ["+icon+"]")
		}
	}
	for _, a := range page.Actions {
		if !a.Danger {
			got = append(got, string(a.Label)+" ["+a.Icon+"]")
		}
	}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Errorf("head = %q, the frame %q", got, want)
	}
	// A task is made in the tasks, not from a card (note 69, task 168).
	if actionByID(page.Actions, "contact.task") != nil {
		t.Error("the card has New task")
	}
	if p := actionByID(page.Actions, "record.print"); p == nil || p.Href != card+"?print=1" {
		t.Errorf("Print = %+v, want the card with print=1", p)
	}

	// The field list: mono where the frame draws it, the tags as a row of
	// it between Birthday and Note, and what the frame writes dim by the
	// birthday.
	byLabel := map[string]view.Field{}
	var order []string
	for _, f := range page.Fields {
		byLabel[string(f.Label)] = f
		order = append(order, string(f.Label))
	}
	var frameOrder []string
	for _, m := range frameCardField.FindAllStringSubmatch(frame, -1) {
		label := frameText(m[1])
		frameOrder = append(frameOrder, label)
		f, ok := byLabel[label]
		if !ok {
			continue // the set's Анна has fewer rows than the frame's
		}
		if f.Mono != (m[2] != "") {
			t.Errorf("%q: mono %v, the frame %v", label, f.Mono, m[2] != "")
		}
		// A value that goes somewhere is a link (task 52): a phone to
		// call, an address to write to — where the frame draws one, the
		// server's is the same.
		if l := frameFieldLink.FindStringSubmatch(m[3]); l != nil && (f.Href != html.UnescapeString(l[1]) || string(f.Value) != frameText(l[2])) {
			t.Errorf("%q: %q → %q, the frame %q → %q", label, f.Value, f.Href, frameText(l[2]), l[1])
		}
		if label == "Tags" && (len(f.Tags) == 0 || f.Value != "") {
			t.Errorf("Tags is a row of tags: %+v", f)
		}
		if d := frameDim.FindStringSubmatch(m[3]); d != nil {
			shape := "^" + frameDigits.ReplaceAllString(regexp.QuoteMeta(strings.TrimPrefix(frameText(d[1]), "· ")), `\d+`) + "$"
			if !regexp.MustCompile(shape).MatchString(string(f.Aside)) {
				t.Errorf("%q: aside %q, the frame %q", label, f.Aside, d[1])
			}
		}
	}
	for _, f := range page.Fields {
		phone, email := strings.HasPrefix(string(f.Label), "Phone"), strings.HasPrefix(string(f.Label), "Email")
		if phone && !strings.HasPrefix(f.Href, "tel:") || email && f.Href != "mailto:"+string(f.Value) {
			t.Errorf("%q = %q goes to %q: every phone is a tel: link, every address a mailto:", f.Label, f.Value, f.Href)
		}
	}
	at := func(list []string, s string) int {
		for i, x := range list {
			if x == s {
				return i
			}
		}
		return -1
	}
	if b, tg, n := at(order, "Birthday"), at(order, "Tags"), at(order, "Note"); !(b >= 0 && b+1 == tg && tg+1 == n) || at(frameOrder, "Tags") != at(frameOrder, "Birthday")+1 {
		t.Errorf("fields %q, the frame %q: Tags between Birthday and Note", order, frameOrder)
	}

	// «Show 3» by the kept properties.
	if m := frameShowKept.FindStringSubmatch(frame); m == nil {
		t.Fatal("s-contacts-6 draws no «Show N»: read the frame again")
	} else if m[1] != strconv.Itoa(len(page.Foreign)) || m[2] != "Show" ||
		page.ForeignShow == nil || string(page.ForeignShow.Label) != "Show "+m[1] {
		t.Errorf("foreign show = %+v for %d, the frame «%s %s»", page.ForeignShow, len(page.Foreign), m[2], m[1])
	}

	// The inset: its count, a colour by each row, the icon of the way to it.
	if m := frameInset.FindStringSubmatch(frame); m == nil || len(frameInsetRow.FindAllString(frame, -1)) == 0 {
		t.Fatal("s-contacts-6 draws no inset with its count: read the frame again")
	}
	total := 0
	for _, g := range tl.Groups {
		total += len(g.Rows)
	}
	if page.TimelineCount == nil || *page.TimelineCount != total || len(page.Timeline) == 0 {
		t.Errorf("inset count %v, rows %d, the timeline %d", page.TimelineCount, len(page.Timeline), total)
	}
	// Each row a link to its record (Typecase's note 125 p. 8).
	for _, r := range page.Timeline {
		if r.Colour == "" || r.Href == "" {
			t.Errorf("an inset row without its colour or its record: %+v", r)
		}
	}
	if m := frameOpenTL.FindStringSubmatch(frame); m == nil || page.More.Icon != m[1] {
		t.Errorf("More = %+v, the frame %v", page.More, m)
	}

	// The source: the path, and whether it changed on the server.
	m := frameCardDiag.FindStringSubmatch(frame)
	if m == nil {
		t.Fatal("s-contacts-6 draws no path in its source: read the frame again")
	}
	if !strings.HasSuffix(string(page.Source.Path), ".vcf") || string(page.Source.Compared) != frameText(m[2]) {
		t.Errorf("source = %+v, the frame %q", page.Source, m[2])
	}

	// The same person in other books: a colour, a link, and why, capital
	// first as the frame writes it.
	books := frameBookRow.FindAllStringSubmatch(frame, -1)
	if len(books) == 0 {
		t.Fatal("s-contacts-6 draws no other books: read the frame again")
	}
	artem := decode[view.ContactPage](t, app.h.do(get(app.listPath(t, "contacts", "komanda")+"/d41a-6f30-92be", app.sess)))
	if len(artem.Books) == 0 {
		t.Fatalf("Артём is linked in the set, his card has no other books: %+v", artem)
	}
	for _, b := range artem.Books {
		if b.Colour == "" || b.Href == "" || b.Value == "" || !unicode.IsUpper([]rune(string(b.Value))[0]) {
			t.Errorf("book row = %+v, the frame %q", b, books[0][2]+" · "+books[0][3])
		}
	}
}
