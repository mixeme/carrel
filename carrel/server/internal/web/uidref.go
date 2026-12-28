package web

import "carrel.dev/carrel/server/internal/provider/cal"

// A record names another by UID in RELATED-TO of a calendar, and in
// RELATED, MEMBER or Apple's X-ADDRESSBOOKSERVER-MEMBER of a card — bare,
// or as a urn:uuid: URI (RFC 6350 §6.6.6, §6.7.5; RFC 4122 §3). Every
// reading of such a value goes through splitUIDRef, so the form is decided
// in one place — the rule itself is cal.SplitUIDRef, which the reader of a
// text's links (markdown.go) reads too.

func splitUIDRef(v string) (prefix, uid string) { return cal.SplitUIDRef(v) }
