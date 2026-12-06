package web

import (
	"reflect"
	"testing"

	"carrel.dev/carrel/server/internal/mailbox"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/view"
)

// Address lists stay lists through Reply, Reply all and the header fields:
// every Reply-To receives the reply, the mailbox itself and duplicates go,
// and one malformed neighbour does not hide a well-formed address.
func TestLetterAddressLists(t *testing.T) {
	one := mailbox.One{
		Reply: "One <one@example.org>, Two <two@example.org>",
		To:    "Me <mix@home.example>, Alice <alice@example.org>, Bob <bob@example.org>",
		CC:    "Carol <carol@example.org>, not an address, Alice <alice@example.org>",
	}
	senders := headerAddresses(one.Reply)
	if want := []string{"one@example.org", "two@example.org"}; !reflect.DeepEqual(senders, want) {
		t.Errorf("Reply-To addresses = %v, want %v", senders, want)
	}
	wantTo := []string{"one@example.org", "two@example.org"}
	wantCc := []string{"alice@example.org", "bob@example.org", "carol@example.org"}
	if to, cc := replyAll(sealed.Mailbox{Address: "mix@home.example"}, one, senders); !reflect.DeepEqual(to, wantTo) || !reflect.DeepEqual(cc, wantCc) {
		t.Errorf("Reply all = %v / %v, want %v / %v", to, cc, wantTo, wantCc)
	}
	if got := headerAddresses("Broken <not an address>, Good <good@example.org>"); !reflect.DeepEqual(got, []string{"good@example.org"}) {
		t.Errorf("a malformed neighbour hid the valid address: %v", got)
	}
	field := letterField("To", "Alice <alice@example.org>, Bob <bob@example.org>")
	if field.Name != "Alice, Bob" || field.Address != "alice@example.org, bob@example.org" ||
		field.Href != "mailto:alice@example.org,bob@example.org" {
		t.Errorf("To field = %+v", field)
	}
}

// Reply opened as a plain page stands over the letter it answers, just as it
// does over that letter in the live overlay (C-6 Under).
func TestMailLetterUnderCompose(t *testing.T) {
	page := view.MailLetterPage{Shell: view.Shell{Title: "Вёрстка сборника"}}
	under := underPage(page)
	if under == nil || under.MailLetter == nil || under.MailLetter.Title != page.Title || under.Mail != nil {
		t.Fatalf("under = %+v", under)
	}
}
