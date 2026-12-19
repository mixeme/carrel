package web

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strings"

	cmail "carrel.dev/carrel/server/internal/mail"
	"carrel.dev/carrel/server/internal/sealed"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/store"
)

// The value of the From choice that means the instance's relay.
const mailFromRelay = "relay"

// mailChoice is where a letter goes from: one connected mailbox, or the
// relay. Sender is either path's From and signature; Box is nil for the relay.
type mailChoice struct {
	Sender letterSender
	Box    *sealed.Mailbox
	Relay  cmail.Relay
}

func (c mailChoice) own() bool { return c.Box != nil }

// composeChoice is the choice an ID names, or the default when it names
// nothing usable: the first working mailbox, else the relay (M-7).
func (s *Server) composeChoice(sess *session.Session, u *store.User, id string) mailChoice {
	blob := s.catalogOf(nil, sess)
	for _, m := range blob.Mailboxes {
		if m.ID == id && m.CanSend() {
			box := m
			return s.ownChoice(u, box)
		}
	}
	if id == mailFromRelay && s.relayOn() {
		return mailChoice{Sender: s.senderOf(u), Relay: s.relay()}
	}
	for _, m := range blob.Mailboxes {
		if m.CanSend() {
			box := m
			return s.ownChoice(u, box)
		}
	}
	return mailChoice{Sender: s.senderOf(u), Relay: s.relay()}
}

// ownChoice is a mailbox as From: its address and name, its signature, and
// no instance Reply-To (M-7).
func (s *Server) ownChoice(u *store.User, m sealed.Mailbox) mailChoice {
	name := u.DisplayName
	if name == "" {
		name = u.Login
	}
	fromName := strings.TrimSpace(m.FromName)
	if fromName == "" {
		fromName = name
	}
	return mailChoice{
		Sender: letterSender{Name: name, Address: m.Address, FromName: fromName, From: fromName + " <" + m.Address + ">", Signature: m.Signature},
		Box:    &m,
	}
}

// composeChoiceStrict refuses an ID that names no working sender instead of
// silently sending from another address.
func (s *Server) composeChoiceStrict(sess *session.Session, u *store.User, id string) (mailChoice, error) {
	if id == "" {
		c := s.composeChoice(sess, u, "")
		if c.own() || c.Relay.Configured() && s.relayOn() {
			return c, nil
		}
		return mailChoice{}, errors.New("Choose a mailbox to send from.")
	}
	if id == mailFromRelay {
		if !s.relayOn() {
			return mailChoice{}, errors.New("The relay is not available.")
		}
		return mailChoice{Sender: s.senderOf(u), Relay: s.relay()}, nil
	}
	blob := s.catalogOf(nil, sess)
	for _, m := range blob.Mailboxes {
		if m.ID != id {
			continue
		}
		if !m.CanSend() {
			why := m.SendRefused
			if why == "" {
				why = "sending is not configured"
			}
			return mailChoice{}, errors.New("This mailbox cannot send: " + why + ".")
		}
		return s.ownChoice(u, m), nil
	}
	return mailChoice{}, errors.New("Choose a mailbox to send from.")
}

// composeChoices are every line of the From menu: connected mailboxes,
// including those that cannot send with their reason, then the relay.
func (s *Server) composeChoices(sess *session.Session, u *store.User) []sealed.Mailbox {
	if !s.mailboxesOn() {
		return nil
	}
	return s.catalogOf(nil, sess).Mailboxes
}

// chooseFrom normalises an unusable draft choice to the default, so the
// sheet and the letter agree on the sender.
func (s *Server) chooseFrom(sess *session.Session, u *store.User, d *mailDraft) mailChoice {
	c := s.composeChoice(sess, u, d.From)
	switch {
	case c.own():
		d.From = c.Box.ID
	case c.Relay.Configured():
		d.From = mailFromRelay
	default:
		d.From = ""
	}
	return c
}

// mailboxRelay is a mailbox's SMTP as internal/mail sends through it, over
// the same guarded dial the connection check used.
func (s *Server) mailboxRelay(m sealed.Mailbox) cmail.Mailbox {
	server := m.SMTP
	return cmail.Mailbox{
		Host: server.Host, Port: server.Port, Security: server.Security,
		Username: m.Login, Password: m.Credentials.Password,
		From: m.Address, FromName: m.FromName, MaxLetter: m.MaxLetter,
		Dial: func(ctx context.Context, host string, port int, implicitTLS bool) (net.Conn, error) {
			return s.mail.Dial(ctx, host, port, implicitTLS, m.CertFingerprint)
		},
		TLSConfig: func() *tls.Config { return s.guard.MailTLSConfig(server.Host, m.CertFingerprint) },
	}
}
