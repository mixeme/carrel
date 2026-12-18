package settings_test

import (
	"strings"
	"testing"

	"carrel.dev/carrel/client/screens/settings"
	"carrel.dev/carrel/server/view"
)

// Review 15.12.2026, step 18 (finding 65): «Show password» of a mailbox or a
// feed turned the button to «Hide password», but the value was drawn
// nowhere — only the server's card had the row with the password and Copy
// (s-profile-4). The check of the plan: the page with a shown password
// carries it and the Copy button.
func TestAShownMailboxPasswordIsOnThePage(t *testing.T) {
	page := &view.ConnectionsPage{Mailboxes: []view.MailboxCard{{
		ID: "home", Label: "home", Address: "mix@home.example", IMAP: "mail.home.example:993",
		Password: &view.SecretField{Shown: true, Value: "s3cret", Reveal: view.Action{ID: "show"}},
	}}}
	html := settings.Connections(page).Render()
	if !strings.Contains(html, "s3cret") {
		t.Errorf("the shown password is not drawn:\n%s", html)
	}
	if !strings.Contains(html, "Copy") {
		t.Errorf("no Copy beside the shown password:\n%s", html)
	}
}

func TestAShownFeedPasswordIsOnThePage(t *testing.T) {
	page := &view.ConnectionsPage{Subscriptions: []view.SubscriptionCard{{
		ID: "f-1", Title: "Праздники", URL: "https://feeds.example/ru.ics", Access: "password saved",
		Password: &view.SecretField{Shown: true, Value: "feed-secret", Reveal: view.Action{ID: "show"}},
	}}}
	html := settings.Connections(page).Render()
	if !strings.Contains(html, "feed-secret") {
		t.Errorf("the shown feed password is not drawn:\n%s", html)
	}
	if !strings.Contains(html, "Copy") {
		t.Errorf("no Copy beside the shown feed password:\n%s", html)
	}
}

// Review 15.12.2026, step 18 (finding 68): «Update collection list» sets the
// button's form to conn-picks, which only a tick of a collection or a feed
// row created; a connection with no collections at all — the very case that
// calls for the update — left the button pointing at a form that does not
// exist. The page must print conn-picks whenever a card offers rediscover.
func TestRediscoverHasItsFormWithoutCollections(t *testing.T) {
	page := &view.ConnectionsPage{Accounts: []view.ConnectionCard{{
		AccountID: "a-1", Title: "nextcloud", Server: "https://dav.example", Login: "mix",
		Actions: []view.Action{{ID: "connection.rediscover", Label: "Update collection list", Href: "/app/settings/connections?op=rediscover&a=a-1", Method: "GET", Enabled: true}},
	}}}
	found := false
	for _, f := range settings.ConnectionsForms(page) {
		if f.ID == "conn-picks" {
			found = true
		}
	}
	if !found {
		t.Errorf("rediscover has no conn-picks form to send: %+v", settings.ConnectionsForms(page))
	}
}
