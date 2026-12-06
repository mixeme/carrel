// Package mail builds and sends Carrel's letters (S-26) with net/smtp: the
// instance's own invitations and links, and — when the instance lets them —
// letters people send. A letter always goes from the instance's address; a
// person may give it their name and, when their address is confirmed, a
// Reply-To, never their login as the sender.
//
// The package does not import internal/web and fills no view page.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// Security of the connection to the relay.
const (
	StartTLS = "starttls" // port 587: plain first, then STARTTLS, required
	TLS      = "tls"      // port 465: TLS from the first byte
	None     = "none"     // a relay on the same host or network; no password leaves in the clear
)

// The From of a person's letter (S-26.1): the administrator's choice.
const (
	SenderService = "noreply" // "Ann (via Carrel) <noreply@domain>"
	SenderLogin   = "login"   // "Ann <ann@domain>", on the instance's domain
)

// Relay is the instance's outgoing server and its sender (store.SMTP).
type Relay struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	From     string // the instance's address: the envelope and the From
	FromName string
}

// Mailbox is a person's own outgoing server (carrel-mailbox.md M-7). Dial
// opens its guarded connection; implicit TLS is already on that connection,
// while STARTTLS is done here with TLSConfig. MaxLetter is SIZE of EHLO, 0
// when the server announced none.
type Mailbox struct {
	Host      string
	Port      int
	Security  string
	Username  string
	Password  string
	From      string
	FromName  string
	MaxLetter int64
	Dial      func(ctx context.Context, host string, port int, implicitTLS bool) (net.Conn, error)
	TLSConfig func() *tls.Config
}

// Configured reports whether a letter can be sent at all.
func (r Relay) Configured() bool {
	_, err := mail.ParseAddress(r.From)
	return r.Host != "" && r.Port > 0 && err == nil
}

// Configured reports whether the mailbox has an SMTP server and a sender.
func (m Mailbox) Configured() bool {
	_, err := mail.ParseAddress(m.From)
	return m.Host != "" && m.Port > 0 && m.Dial != nil && err == nil
}

// Attachment is one file of a letter, in its exchange format.
type Attachment struct {
	Name string
	Type string
	Data []byte
}

// Message is a letter before it is written.
type Message struct {
	To      []string
	ReplyTo string // a confirmed address, or empty; it goes with Sender's name
	// Sender is the person's name for the From line: "Ann (via Carrel)".
	// Empty for the instance's own letters.
	Sender string
	// FromLogin, when set, makes the From the person's own address on the
	// instance's domain, "Ann <login@domain>". The envelope stays the
	// instance's address either way (Send), so SPF is not touched.
	FromLogin   string
	Subject     string
	Text        string
	Attachments []Attachment
	// Flowed marks the plain-text parts format=flowed (RFC 3676), as a
	// person's own mailbox sends them. Lines that need it are space-stuffed.
	Flowed bool
}

// ErrHeader is a header value that would break the letter's headers.
var ErrHeader = errors.New("mail: a header holds a line break")

func clean(s string) (string, error) {
	if strings.ContainsAny(s, "\r\n") {
		return "", ErrHeader
	}
	return strings.TrimSpace(s), nil
}

// Addresses checks every recipient: one address each, no display name
// games, nothing that would add a header.
func Addresses(list []string) ([]string, error) {
	var out []string
	for _, a := range list {
		a, err := clean(a)
		if err != nil {
			return nil, err
		}
		if a == "" {
			continue
		}
		parsed, err := mail.ParseAddress(a)
		if err != nil {
			return nil, fmt.Errorf("mail: %q is not an address", a)
		}
		out = append(out, parsed.Address)
	}
	return out, nil
}

// Build writes the letter: headers without anything internal — no paths, no
// collections, no server of the sender's — a plain-text body, and the
// attachments as parts of their own. The From is the relay's (relayFrom).
func Build(relay Relay, m Message, now time.Time) ([]byte, error) {
	from, err := relayFrom(relay, m)
	if err != nil {
		return nil, err
	}
	return write(from, m, now)
}

// BuildMailbox writes a letter from the person's own mailbox: its address and
// name directly, without the relay's «via Carrel», and flowed plain text.
func BuildMailbox(box Mailbox, m Message, now time.Time) ([]byte, error) {
	address, err := mail.ParseAddress(box.From)
	if err != nil || address.Address != box.From {
		return nil, errors.New("mail: the mailbox address is not an address")
	}
	name, err := clean(box.FromName)
	if err != nil {
		return nil, err
	}
	m.Flowed = true
	return write(mail.Address{Name: name, Address: address.Address}, m, now)
}

// relayFrom is the From of a letter the relay sends (S-26.1): the instance's
// address with the person's name "via" the instance's, or the person's login
// on the instance's domain. A letter from a person's own mailbox
// (carrel-mailbox.md M-7) has a From of its own and passes it to write.
func relayFrom(relay Relay, m Message) (mail.Address, error) {
	name, err := clean(relay.FromName)
	if err != nil {
		return mail.Address{}, err
	}
	if sender, err := clean(m.Sender); err != nil {
		return mail.Address{}, err
	} else if sender != "" {
		if name == "" {
			name = "Carrel"
		}
		name = sender + " (via " + name + ")"
	}
	from := mail.Address{Name: name, Address: relay.From}
	if m.FromLogin != "" {
		domain := domainOf(relay.From)
		own, err := mail.ParseAddress(m.FromLogin + "@" + domain)
		if err != nil || strings.ContainsAny(m.FromLogin, "@<>\r\n") {
			return mail.Address{}, fmt.Errorf("mail: the login %q is not an address on %s", m.FromLogin, domain)
		}
		from = mail.Address{Name: strings.TrimSpace(m.Sender), Address: own.Address}
	}
	return from, nil
}

func domainOf(address string) string {
	return address[strings.LastIndex(address, "@")+1:]
}

// write writes a letter from from; its Message-ID is on the From's domain.
func write(from mail.Address, m Message, now time.Time) ([]byte, error) {
	to, err := Addresses(m.To)
	if err != nil {
		return nil, err
	}
	if len(to) == 0 {
		return nil, errors.New("mail: no recipient")
	}
	subject, err := clean(m.Subject)
	if err != nil {
		return nil, err
	}
	domain := domainOf(from.Address)
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}

	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", strings.Join(to, ", "))
	if m.ReplyTo != "" {
		rt, err := Addresses([]string{m.ReplyTo})
		if err != nil || len(rt) != 1 {
			return nil, errors.New("mail: the reply address is not an address")
		}
		// The person's name, as From carries it: the reply goes to them, not
		// to a bare address (s-mail-7).
		name, err := clean(m.Sender)
		if err != nil {
			return nil, err
		}
		header("Reply-To", (&mail.Address{Name: name, Address: rt[0]}).String())
	}
	header("Subject", mime.QEncoding.Encode("utf-8", subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("MIME-Version", "1.0")

	body := func(w *bytes.Buffer) {
		qp := quotedprintable.NewWriter(w)
		text := m.Text
		if m.Flowed {
			text = flow(text)
		}
		_, _ = qp.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
		_ = qp.Close()
	}
	contentType := "text/plain; charset=utf-8"
	if m.Flowed {
		contentType += "; format=flowed"
	}
	if len(m.Attachments) == 0 {
		header("Content-Type", contentType)
		header("Content-Transfer-Encoding", "quoted-printable")
		b.WriteString("\r\n")
		body(&b)
		return b.Bytes(), nil
	}
	boundary := "carrel-" + hex.EncodeToString(id)
	header("Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	b.WriteString("\r\n--" + boundary + "\r\n")
	b.WriteString("Content-Type: " + contentType + "\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	body(&b)
	for _, a := range m.Attachments {
		n, err := clean(a.Name)
		if err != nil {
			return nil, err
		}
		t := a.Type
		if t == "" {
			t = "application/octet-stream"
		}
		b.WriteString("\r\n--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + mime.FormatMediaType(t, map[string]string{"name": n}) + "\r\n")
		b.WriteString("Content-Disposition: " + mime.FormatMediaType("attachment", map[string]string{"filename": n}) + "\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		enc := base64.StdEncoding.EncodeToString(a.Data)
		for len(enc) > 76 {
			b.WriteString(enc[:76] + "\r\n")
			enc = enc[76:]
		}
		b.WriteString(enc + "\r\n")
	}
	b.WriteString("\r\n--" + boundary + "--\r\n")
	return b.Bytes(), nil
}

// flow space-stuffs the lines RFC 3676 reserves, except the signature mark.
func flow(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if line != "-- " && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, ">") || strings.HasPrefix(line, "From ")) {
			lines[i] = " " + line
		}
	}
	return strings.Join(lines, "\n")
}

// Send hands the letter to the relay and returns what it last said. STARTTLS
// is required when asked for: a relay that does not offer it is an error,
// never a silent fall back to the clear. A password is sent only over TLS or
// to a relay on this host (net/smtp refuses otherwise).
func Send(ctx context.Context, relay Relay, to []string, data []byte) (string, error) {
	if !relay.Configured() {
		return "", errors.New("mail: SMTP is not configured")
	}
	out, err := submit(ctx, relaySubmission(relay), to, func() ([]byte, error) { return data, nil }, false)
	return out.Reply, err
}

// Outcome is how a letter to several went: what the relay last said, and
// those it refused at RCPT TO, each with its reply.
type Outcome struct {
	Reply   string
	Refused []Refusal
}

// Refusal is one recipient the relay would not take, and its words.
type Refusal struct {
	Address, Reply string
}

// SendEach hands a person's letter to the relay recipient by recipient: one
// refused is noted with the relay's reply and the letter goes to the rest
// (s-mail-18). Nobody taken, it does not go: the error is the relay's reply
// to the last. The letter is written once someone is taken: what it makes
// on the way — links — is not made for a letter that does not go (s-mail-17).
func SendEach(ctx context.Context, relay Relay, to []string, letter func() ([]byte, error)) (Outcome, error) {
	if !relay.Configured() {
		return Outcome{}, errors.New("mail: SMTP is not configured")
	}
	return submit(ctx, relaySubmission(relay), to, letter, true)
}

// SendMailbox hands a person's letter to their own SMTP server, recipient by
// recipient as SendEach does. SIZE is checked against the letter actually
// written, before DATA; the server's refusal keeps its complete reply.
func SendMailbox(ctx context.Context, box Mailbox, to []string, letter func() ([]byte, error)) (Outcome, error) {
	if !box.Configured() {
		return Outcome{}, errors.New("mail: the mailbox SMTP is not configured")
	}
	checked := letter
	if box.MaxLetter > 0 {
		checked = func() ([]byte, error) {
			data, err := letter()
			if err != nil {
				return nil, err
			}
			if int64(len(data)) > box.MaxLetter {
				return nil, fmt.Errorf("mail: the letter is %d bytes; the mail server accepts at most %d", len(data), box.MaxLetter)
			}
			return data, nil
		}
	}
	return submit(ctx, mailboxSubmission(box), to, checked, true)
}

func relaySubmission(relay Relay) submission {
	return submission{
		host: relay.Host, port: relay.Port, security: relay.Security,
		username: relay.Username, password: relay.Password, envelope: relay.From,
	}
}

func mailboxSubmission(box Mailbox) submission {
	return submission{
		host: box.Host, port: box.Port, security: box.Security,
		username: box.Username, password: box.Password, envelope: box.From,
		dial: box.Dial, tlsConfig: box.TLSConfig, own: true,
	}
}

// Reply is what the relay answered to a letter that did not go, as the
// relay wrote it — «550 mailbox unavailable» — and, when no reply came, the
// error itself. net/textproto quotes the text of a reply; a screen that
// names a failure by its reply (s-admin-1) shows it unquoted, on one line.
func Reply(err error) string {
	if err == nil {
		return ""
	}
	var tp *textproto.Error
	if errors.As(err, &tp) {
		return strings.Join(strings.Fields(fmt.Sprintf("%03d %s", tp.Code, tp.Msg)), " ")
	}
	return strings.Join(strings.Fields(err.Error()), " ")
}

// submission is one outgoing server and the envelope sender a letter goes
// under: the instance relay's, or a mailbox's SMTP with its own address.
type submission struct {
	host, security     string
	port               int
	username, password string
	envelope           string
	dial               func(ctx context.Context, host string, port int, implicitTLS bool) (net.Conn, error)
	tlsConfig          func() *tls.Config
	own                bool
}

// submit sends the letter over one session; each — a recipient refused is
// noted, not the end of it.
func submit(ctx context.Context, sub submission, to []string, letter func() ([]byte, error), each bool) (out Outcome, err error) {
	addr := net.JoinHostPort(sub.host, strconv.Itoa(sub.port))
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	tlsConf := &tls.Config{ServerName: sub.host, MinVersion: tls.VersionTLS12}
	if sub.tlsConfig != nil {
		tlsConf = sub.tlsConfig()
	}
	switch {
	case sub.dial != nil:
		conn, err = sub.dial(ctx, sub.host, sub.port, sub.security == TLS)
	case sub.security == TLS:
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tlsConf}).DialContext(ctx, "tcp", addr)
	default:
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return Outcome{}, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	}
	c, err := smtp.NewClient(conn, sub.host)
	if err != nil {
		conn.Close()
		return Outcome{}, err
	}
	defer c.Close()
	if err := c.Hello(domainOf(sub.envelope)); err != nil {
		return Outcome{}, err
	}
	if sub.security == StartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return Outcome{}, errors.New("mail: the relay does not offer STARTTLS")
		}
		if err := c.StartTLS(tlsConf); err != nil {
			return Outcome{}, err
		}
	}
	if sub.username != "" {
		var auth smtp.Auth = smtp.PlainAuth("", sub.username, sub.password, sub.host)
		if sub.own {
			// The mailbox guard, not net/smtp's host-name heuristic, decides
			// where a password may travel (S-5.1); a test's guarded host need
			// not be named localhost.
			auth = mailboxAuth{username: sub.username, password: sub.password}
		}
		if err := c.Auth(auth); err != nil {
			return Outcome{}, err
		}
	}
	if err := c.Mail(sub.envelope); err != nil {
		return Outcome{}, err
	}
	taken := 0
	var last error
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			if !each {
				return Outcome{}, err
			}
			out.Refused = append(out.Refused, Refusal{Address: rcpt, Reply: Reply(err)})
			last = err
			continue
		}
		taken++
	}
	if taken == 0 {
		return out, last
	}
	data, err := letter()
	if err != nil {
		_ = c.Reset()
		_ = c.Quit()
		return Outcome{}, err
	}
	w, err := c.Data()
	if err != nil {
		return Outcome{}, err
	}
	if _, err := w.Write(data); err != nil {
		return Outcome{}, err
	}
	if err := w.Close(); err != nil {
		return Outcome{}, err
	}
	_ = c.Quit()
	out.Reply = fmt.Sprintf("250 accepted for %d recipient(s)", taken)
	return out, nil
}

// mailboxAuth is AUTH PLAIN for a mailbox's SMTP; the guarded connection is
// the reason a password leaves at all (S-5.1).
type mailboxAuth struct{ username, password string }

func (a mailboxAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a mailboxAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("mail: the SMTP server asked more of AUTH PLAIN")
	}
	return nil, nil
}
