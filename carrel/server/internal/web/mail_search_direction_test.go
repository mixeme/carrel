package web

import (
	"testing"

	"carrel.dev/carrel/server/internal/fanout"
	"carrel.dev/carrel/server/internal/sealed"
)

// Review 15.12.2026, step 19 (finding 40): letterRow told a letter the
// person wrote from one they got by strings.Contains of the mailbox address
// in the From header — for me@example.com a letter from notme@example.com
// showed as «to», and an empty address made every letter «to».
func TestTheDirectionOfALetterIsByItsWholeAddress(t *testing.T) {
	s := &Server{}
	blob := sealed.Blob{Mailboxes: []sealed.Mailbox{{ID: "m1", Label: "me", Address: "me@example.com"}}}
	cases := []struct {
		name, from, want string
	}{
		{"a letter from another address that contains our address", "Некто <notme@example.com>", "from Некто"},
		{"a letter the person wrote", "Me <me@example.com>", "to Пётр"},
	}
	for _, c := range cases {
		l := &fanout.Letter{Account: "m1", Folder: "INBOX", Topic: "Тема", From: c.from, To: "Пётр <p@example.org>"}
		if c.name == "a letter the person wrote" {
			l.From, l.To = "Me <me@example.com>", "Пётр <p@example.org>"
		}
		if got := string(s.letterRow(timeFmt{}, blob, l).Detail); got != c.want {
			t.Errorf("%s: Detail = %q, want %q", c.name, got, c.want)
		}
	}
	// A mailbox with no address named sends nothing as «to».
	blob.Mailboxes[0].Address = ""
	l := &fanout.Letter{Account: "m1", Folder: "INBOX", Topic: "Тема", From: "Некто <x@example.org>", To: "Пётр <p@example.org>"}
	if got := string(s.letterRow(timeFmt{}, blob, l).Detail); got != "from Некто" {
		t.Errorf("no address named: Detail = %q, want «from Некто»", got)
	}
}
