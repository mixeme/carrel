package web

import (
	"carrel.dev/carrel/server/internal/dupes"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/view"
)

// S-16 у листа «Add to address book» (s-mailbox-9): похожая карточка уже в
// книге — связать или завести новую. Правило то же, что у экрана дубликатов:
// запись файла сравнивается с тем, что эта сессия уже прочла в книге, и ни
// один сервер не спрашивается (S-16: дубликаты обнаруживаются на лету, без
// единого дополнительного запроса). Книгу не читали — сказать нечего, строка
// не стоит: обещать сравнение, которого не было, хуже, чем молчать.

// mailImportLook is the line of the sheet: the card the file brings compared
// with what the session has read of the book chosen.
func (s *Server) mailImportLook(sess *session.Session, dest *collectionCtx, d *importDraft) *view.MailImportLook {
	if dest == nil || d == nil || len(d.Records) == 0 || dest.spec.kind != view.KindContact {
		return nil
	}
	entries := indexedIn(sess, dest.col)
	if len(entries) == 0 {
		return nil
	}
	obj, err := dest.parse("", "", d.Records[0].Doc)
	if err != nil {
		return nil
	}
	blob := s.catalogOf(nil, sess)
	tf := s.timeFor(sess)
	// The card has no identity in the book yet: the file's UID is the book's to
	// keep or to change, so it is no reason to call two cards one. The weight
	// of a UID is turned off for this comparison alone — that is what a weight
	// of 0 means (S-16).
	w := s.dupWeights(blob)
	w.UID = 0
	threshold := s.dupThreshold(blob)

	// The new card is addressed by the identity the file gives it, so the
	// comparison can name it; no other record of the list has that identity
	// unless the book already holds the file's own UID — and that is the
	// import's «already here» question, not this line.
	self := sealed.RecordRef{AccountID: dest.conn.ID, Col: dest.col.Path, UID: d.Records[0].UID}
	if self.UID == "" {
		// A file without UIDs takes one from the collection (S-19): the
		// comparison still needs a name, and one the book cannot hold.
		self.UID = "\x00new"
	}
	recs := []dupes.Record{{Ref: self, Kind: view.KindContact, Keys: dupes.KeysOf(view.KindContact, obj, tf.tz)}}
	byUID := map[string]indexEntry{}
	for _, e := range entries {
		if e.Kind != view.KindContact || e.UID == "" {
			continue
		}
		byUID[e.UID] = e
		recs = append(recs, dupes.Record{Ref: sealed.RecordRef{AccountID: dest.conn.ID, Col: dest.col.Path, UID: e.UID}, Kind: view.KindContact, Keys: e.Keys})
	}
	if len(recs) == 1 {
		return nil
	}
	// The pairs the person said are not duplicates are not offered again
	// (S-16, «Не дубликаты»); Find takes them as «apart».
	var apart [][]sealed.RecordRef
	for _, ig := range blob.Duplicates.Ignored {
		apart = append(apart, ig.Members)
	}
	groups, _ := dupes.Find(recs, w, threshold, apart)
	var match dupes.Group
	for _, g := range groups {
		if g.Kind != view.KindContact || len(g.Members) < 2 || !hasRef(g, self) {
			continue
		}
		// One card beside the new one is the question the sheet asks. A group
		// of three or more is a group: the screen of duplicates is where it is
		// decided, and the sheet says nothing it cannot name.
		if len(g.Members) != 2 {
			return nil
		}
		match = g
	}
	if len(match.Members) == 0 || len(match.Reasons) == 0 {
		return nil
	}
	var other dupes.Record
	for _, m := range match.Members {
		if m.Ref != self {
			other = m
		}
	}
	e, ok := byUID[other.Ref.UID]
	if !ok {
		return nil
	}
	// Already linked needs no second asking.
	for _, g := range blob.Duplicates.Linked {
		if inGroup(g, self) || inGroup(g, other.Ref) {
			return nil
		}
	}
	name := e.Title
	if name == "" {
		name = "A card like this one"
	}
	return &view.MailImportLook{
		Note: lookNote(name, whereOf(dest.col), match.Reasons[0]),
		// The tick carries the card the new one joins (its UID): the import
		// reads it from the draft and links after the write, with the identity
		// the book gave the new card.
		Link: view.FormRow{Name: "link", Label: lookLinkWord(dest.spec.noun), Kind: view.InputCheck, Value: text(other.Ref.UID)},
	}
}

// hasRef reports the record among the members of a group.
func hasRef(g dupes.Group, ref sealed.RecordRef) bool {
	for _, m := range g.Members {
		if m.Ref == ref {
			return true
		}
	}
	return false
}

// inGroup reports the record among the members of a linked group.
func inGroup(g sealed.LinkedGroup, ref sealed.RecordRef) bool {
	for _, m := range g.Members {
		if m == ref {
			return true
		}
	}
	return false
}

// lookNote is the line of the sheet said before the press, the reason with
// it: a reason can be checked and a number cannot (S-16).
func lookNote(name, where string, why dupes.Reason) view.Runs {
	return view.Runs{
		{Text: text(name + " is already in " + where + " — " + reasonText(view.KindContact, why) + ".")},
		{Text: text(" Linking keeps both cards on their servers as one record.")},
	}
}

// lookLinkWord says what the tick takes.
func lookLinkWord(noun string) view.Text {
	return text("Link the new " + noun + " to it")
}

// whereOf names the collection as the sheet says it.
func whereOf(col sealed.Collection) string {
	return collectionLabel(col)
}
