// Package mailboxtest holds the mail servers the tests of people's own
// mailboxes talk to (carrel-mailbox.md M-3): an IMAP server in memory, a
// small SMTP server that answers EHLO and AUTH and sends nothing, and an
// IMAP server of four commands that announces the roles of its folders. All
// of them are plain text on 127.0.0.1; Dial points the ports a mail server
// may have at them, whatever the host, so a test types the hosts of a frame.
package mailboxtest

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Servers are one person's mail servers: IMAP and SMTP, signing in with
// Login and Password.
type Servers struct {
	IMAP, SMTP      string // host:port on 127.0.0.1
	Login, Password string
	refuseSMTP      atomic.Bool
	size            atomic.Int64
	user            *imapmemserver.User

	mu     sync.Mutex
	letter []SentLetter
}

// SentLetter is a letter the SMTP server took: its envelope and DATA.
type SentLetter struct {
	From string
	To   []string
	Data string
}

// Sent returns the letters this SMTP server took, in order.
func (s *Servers) Sent() []SentLetter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.letter)
}

// Start runs the servers for login and password: the IMAP server holds
// folders (with their attributes when specialUse — the server in memory
// keeps none of them, see Announcing); the SMTP server takes AUTH PLAIN and
// says SIZE 10485760.
func Start(t testing.TB, login, password string, folders map[string][]imap.MailboxAttr, specialUse bool) *Servers {
	t.Helper()
	caps := imap.CapSet{imap.CapIMAP4rev1: {}}
	if specialUse {
		caps[imap.CapSpecialUse] = struct{}{}
		caps[imap.CapCreateSpecialUse] = struct{}{}
	}
	return StartCaps(t, login, password, folders, caps)
}

// StartCaps is Start with what the IMAP server says it can: IMAP4rev1 alone
// has neither MOVE nor UIDPLUS (s-mailbox-5); with IMAP4rev2 it has MOVE,
// UIDPLUS and LIST-STATUS.
func StartCaps(t testing.TB, login, password string, folders map[string][]imap.MailboxAttr, caps imap.CapSet) *Servers {
	t.Helper()
	return start(t, login, password, folders, caps, false)
}

// StartStrict is StartCaps with a server that will not delete a folder
// while it has letters or folders in it, as Dovecot and Cyrus answer: the
// deletion of a folder with letters is tried against one (s-mailbox-42).
func StartStrict(t testing.TB, login, password string, folders map[string][]imap.MailboxAttr, caps imap.CapSet) *Servers {
	t.Helper()
	return start(t, login, password, folders, caps, true)
}

func start(t testing.TB, login, password string, folders map[string][]imap.MailboxAttr, caps imap.CapSet, strict bool) *Servers {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser(login, password)
	names := &strictNames{names: map[string]bool{"INBOX": true}}
	if _, ok := folders["INBOX"]; !ok {
		if err := u.Create("INBOX", nil); err != nil {
			t.Fatal(err)
		}
	}
	for name, attrs := range folders {
		if err := u.Create(name, &imap.CreateOptions{SpecialUse: attrs}); err != nil {
			t.Fatal(err)
		}
		names.names[name] = true
	}
	mem.AddUser(u)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			sess := mem.NewSession()
			if strict {
				return &strictSession{Session: sess, user: u, names: names}, nil, nil
			}
			return sess, nil, nil
		},
		Caps:         caps,
		InsecureAuth: true,
		Logger:       discard{},
	})
	imapLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(imapLn) }()
	t.Cleanup(func() { _ = srv.Close() })

	s := &Servers{IMAP: imapLn.Addr().String(), Login: login, Password: password, user: u}
	s.size.Store(10485760)
	smtpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = smtpLn.Close() })
	s.SMTP = smtpLn.Addr().String()
	go s.serveSMTP(smtpLn)
	return s
}

// Append puts a letter into a folder of the IMAP server in memory: its text
// as it would arrive (headers, an empty line, the body; lines end in CRLF or
// LF), when it arrived and its flags.
func (s *Servers) Append(t testing.TB, folder, letter string, at time.Time, flags ...imap.Flag) {
	t.Helper()
	letter = strings.ReplaceAll(strings.ReplaceAll(letter, "\r\n", "\n"), "\n", "\r\n")
	if _, err := s.user.Append(folder, literal{strings.NewReader(letter), int64(len(letter))}, &imap.AppendOptions{Flags: flags, Time: at}); err != nil {
		t.Fatal(err)
	}
}

// Flags are the flags a letter of a folder carries now, as the IMAP server
// has them.
func (s *Servers) Flags(t testing.TB, folder string, uid uint32) []imap.Flag {
	t.Helper()
	return s.fetch(t, folder, uid, &imap.FetchOptions{UID: true, Flags: true})[0].Flags
}

// Raw is a letter of a folder as it lies on the server.
func (s *Servers) Raw(t testing.TB, folder string, uid uint32) string {
	t.Helper()
	whole := &imap.FetchItemBodySection{}
	return string(s.fetch(t, folder, uid, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{whole}})[0].FindBodySection(whole))
}

// fetch asks the IMAP server for one letter with what the test wants of it.
func (s *Servers) fetch(t testing.TB, folder string, uid uint32, options *imap.FetchOptions) []*imapclient.FetchMessageBuffer {
	t.Helper()
	c, err := imapclient.DialInsecure(s.IMAP, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(s.Login, s.Password).Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Select(folder, nil).Wait(); err != nil {
		t.Fatal(err)
	}
	msgs, err := c.Fetch(imap.UIDSetNum(imap.UID(uid)), options).Collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) == 0 {
		t.Fatalf("mailboxtest: no letter %d in %s", uid, folder)
	}
	return msgs
}

type literal struct {
	*strings.Reader
	n int64
}

func (l literal) Size() int64 { return l.n }

// RefuseSMTP makes the SMTP server refuse the password, as a server that
// keeps a separate one for sending (s-mailbox-25), or take it again.
func (s *Servers) RefuseSMTP(refuse bool) { s.refuseSMTP.Store(refuse) }

// SetSize is what SIZE of EHLO says: «up to 25 MB» is 26214400.
func (s *Servers) SetSize(n int64) { s.size.Store(n) }

// RemoveFolder takes a folder away after it was announced or read: a server
// whose folder stopped answering (s-mailbox-14 draws an archive that did not
// answer in 8 s).
func (s *Servers) RemoveFolder(t testing.TB, name string) {
	t.Helper()
	if err := s.user.Delete(name); err != nil {
		t.Fatal(err)
	}
}

// Dial is a prober's dial to these servers: IMAP at 993 and 143, SMTP at
// 465 and 587, whatever the host; the connection is plain text even where
// the server is reached over TLS, since the dial is what does TLS.
func (s *Servers) Dial(ctx context.Context, host string, port int, implicitTLS bool, pin string) (net.Conn, error) {
	addr := map[int]string{993: s.IMAP, 143: s.IMAP, 465: s.SMTP, 587: s.SMTP}[port]
	if addr == "" {
		return nil, fmt.Errorf("mailboxtest: no server at port %d", port)
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
}

// serveSMTP answers EHLO, AUTH PLAIN — the login and password, unless
// refused — MAIL, RCPT, DATA and QUIT. A taken letter is kept for Sent().
func (s *Servers) serveSMTP(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			defer conn.Close()
			r := bufio.NewReader(conn)
			fmt.Fprintf(conn, "220 smtp.test ESMTP\r\n")
			var from string
			var to []string
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				cmd := strings.ToUpper(strings.TrimSpace(line))
				switch {
				case strings.HasPrefix(cmd, "EHLO"):
					fmt.Fprintf(conn, "250-smtp.test\r\n250-SIZE %d\r\n250 AUTH PLAIN\r\n", s.size.Load())
				case strings.HasPrefix(cmd, "AUTH PLAIN"):
					fields := strings.Fields(strings.TrimSpace(line))
					raw, _ := base64.StdEncoding.DecodeString(fields[len(fields)-1])
					if !s.refuseSMTP.Load() && string(raw) == "\x00"+s.Login+"\x00"+s.Password {
						fmt.Fprintf(conn, "235 2.7.0 Authentication successful\r\n")
					} else {
						fmt.Fprintf(conn, "535 5.7.8 Error: authentication failed\r\n")
					}
				case strings.HasPrefix(cmd, "MAIL FROM:"):
					from = envelopeAddress(line, len("MAIL FROM:"))
					to = nil
					fmt.Fprintf(conn, "250 2.1.0 Ok\r\n")
				case strings.HasPrefix(cmd, "RCPT TO:"):
					to = append(to, envelopeAddress(line, len("RCPT TO:")))
					fmt.Fprintf(conn, "250 2.1.5 Ok\r\n")
				case cmd == "DATA":
					fmt.Fprintf(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
					data, err := readSMTPData(r)
					if err != nil {
						return
					}
					s.mu.Lock()
					s.letter = append(s.letter, SentLetter{From: from, To: slices.Clone(to), Data: data})
					s.mu.Unlock()
					fmt.Fprintf(conn, "250 2.0.0 Ok: queued\r\n")
					from, to = "", nil
				case cmd == "RSET":
					from, to = "", nil
					fmt.Fprintf(conn, "250 2.0.0 Ok\r\n")
				case strings.HasPrefix(cmd, "QUIT"):
					fmt.Fprintf(conn, "221 bye\r\n")
					return
				default:
					fmt.Fprintf(conn, "502 not here\r\n")
				}
			}
		}(conn)
	}
}

// envelopeAddress takes the address out of MAIL FROM:<…> or RCPT TO:<…>.
func envelopeAddress(line string, prefix int) string {
	rest := strings.TrimSpace(line[prefix:])
	start := strings.IndexByte(rest, '<')
	end := strings.LastIndexByte(rest, '>')
	if start >= 0 && end > start {
		return rest[start+1 : end]
	}
	if i := strings.IndexAny(rest, " \r\n"); i >= 0 {
		return rest[:i]
	}
	return rest
}

// readSMTPData reads a DATA body up to the dot line, un-stuffing dots.
func readSMTPData(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == ".\r\n" || line == ".\n" {
			return b.String(), nil
		}
		b.WriteString(strings.TrimPrefix(line, "."))
	}
}

type discard struct{}

// strictSession is a session of the server in memory that refuses DELETE
// while the folder has letters or folders in it.
type strictSession struct {
	imapserver.Session
	user  *imapmemserver.User
	names *strictNames
}

func (s *strictSession) Create(name string, options *imap.CreateOptions) error {
	if err := s.Session.Create(name, options); err != nil {
		return err
	}
	s.names.add(name)
	return nil
}

func (s *strictSession) Rename(oldName, newName string, options *imap.RenameOptions) error {
	if err := s.Session.Rename(oldName, newName, options); err != nil {
		return err
	}
	s.names.rename(oldName, newName)
	return nil
}

func (s *strictSession) Delete(name string) error {
	if st, err := s.user.Status(name, &imap.StatusOptions{NumMessages: true}); err == nil && st.NumMessages != nil && *st.NumMessages > 0 {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Mailbox is not empty"}
	}
	if s.names.hasChildren(name) {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Mailbox has children"}
	}
	if err := s.Session.Delete(name); err != nil {
		return err
	}
	s.names.remove(name)
	return nil
}

// The server asks at the start whether the session can do what it announces
// (IMAP4rev2 is NAMESPACE and MOVE): a wrapper that hid them would be closed
// at once.
func (s *strictSession) Namespace() (*imap.NamespaceData, error) {
	return s.Session.(imapserver.SessionNamespace).Namespace()
}

func (s *strictSession) Move(w *imapserver.MoveWriter, numSet imap.NumSet, dest string) error {
	return s.Session.(imapserver.SessionMove).Move(w, numSet, dest)
}

// strictNames are the folder names a strict server holds, kept beside it:
// the folders inside one are those whose name begins with its name and the
// separator.
type strictNames struct {
	mu    sync.Mutex
	names map[string]bool
}

func (n *strictNames) add(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.names[name] = true
}

func (n *strictNames) remove(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.names, name)
}

func (n *strictNames) rename(oldName, newName string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for name := range n.names {
		switch {
		case name == oldName:
			delete(n.names, name)
			n.names[newName] = true
		case strings.HasPrefix(name, oldName+"/"):
			delete(n.names, name)
			n.names[newName+strings.TrimPrefix(name, oldName)] = true
		}
	}
}

func (n *strictNames) hasChildren(name string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for other := range n.names {
		if strings.HasPrefix(other, name+"/") {
			return true
		}
	}
	return false
}

func (discard) Printf(string, ...any) {}

// Announcing is an IMAP server of four commands that announces the roles of
// its folders (SPECIAL-USE, RFC 6154), and lets in any login. Each of
// folders is a line of LIST after its first attribute: «(\HasNoChildren
// \Sent) "/" Sent»; none — INBOX, Sent, Drafts, Bin as the trash, and
// Shared that cannot be selected.
func Announcing(t testing.TB, folders ...string) string {
	t.Helper()
	return announcing(t, false, folders...)
}

// RefusingLogin is an IMAP server that answers every LOGIN «NO
// [AUTHENTICATIONFAILED] Authentication failed», as a server that does not
// take the password typed (s-mailbox-36).
func RefusingLogin(t testing.TB) string {
	t.Helper()
	return announcing(t, true)
}

func announcing(t testing.TB, refuse bool, folders ...string) string {
	t.Helper()
	list := ""
	for _, f := range folders {
		list += "* LIST " + f + "\r\n"
	}
	if list == "" {
		list = "* LIST (\\HasNoChildren) \"/\" INBOX\r\n" +
			"* LIST (\\HasNoChildren \\Sent) \"/\" Sent\r\n" +
			"* LIST (\\HasNoChildren \\Drafts) \"/\" Drafts\r\n" +
			"* LIST (\\HasNoChildren \\Trash) \"/\" Bin\r\n" +
			"* LIST (\\Noselect \\HasChildren) \"/\" Shared\r\n"
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				fmt.Fprintf(conn, "* OK [CAPABILITY IMAP4rev1 SPECIAL-USE LIST-EXTENDED] ready\r\n")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					f := strings.Fields(line)
					if len(f) < 2 {
						continue
					}
					tag, cmd := f[0], strings.ToUpper(f[1])
					switch cmd {
					case "CAPABILITY":
						fmt.Fprintf(conn, "* CAPABILITY IMAP4rev1 SPECIAL-USE LIST-EXTENDED\r\n%s OK done\r\n", tag)
					case "LOGIN":
						if refuse {
							fmt.Fprintf(conn, "%s NO [AUTHENTICATIONFAILED] Authentication failed\r\n", tag)
							continue
						}
						fmt.Fprintf(conn, "%s OK [CAPABILITY IMAP4rev1 SPECIAL-USE LIST-EXTENDED] in\r\n", tag)
					case "LIST":
						fmt.Fprintf(conn, "%s%s OK listed\r\n", list, tag)
					case "LOGOUT":
						fmt.Fprintf(conn, "* BYE\r\n%s OK out\r\n", tag)
						return
					default:
						fmt.Fprintf(conn, "%s BAD not here\r\n", tag)
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}
