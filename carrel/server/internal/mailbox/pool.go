package mailbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"carrel.dev/carrel/server/internal/sealed"
)

// ErrBusy is the process's ceiling of connections reached and not freed
// while the request could wait (M-4, CARREL_MAILBOX_MAX_CONNECTIONS): the
// mailbox did not answer, as a source that timed out (C-8.1).
var ErrBusy = errors.New("mailbox: every connection of the process is taken")

// Pool holds the IMAP connections of people's own mailboxes (M-4): one per
// session and mailbox, opened at the first request to the mailbox and
// closed by idleness, sign-out and the end of the session. The requests to
// one mailbox go over its connection one at a time: providers cut parallel
// connections of an account, and ten tabs of one person would take them all.
// Max bounds the connections of the process; over it a request waits within
// its context, then refuses (ErrBusy), not a queue without end.
type Pool struct {
	Prober    *Prober
	Max       int
	IdleClose time.Duration

	mu    sync.Mutex
	conns map[poolKey]*Conn
	live  int
	freed chan struct{} // closed and made again each time a connection closes
}

type poolKey struct{ session, mailbox string }

// NewPool is the pool of a process.
func NewPool(p *Prober, max int, idleClose time.Duration) *Pool {
	return &Pool{Prober: p, Max: max, IdleClose: idleClose, conns: map[poolKey]*Conn{}, freed: make(chan struct{})}
}

// Conn is one session's way into one mailbox: the connection when it is
// open, and what the session last knew of the mailbox — its folders, or why
// it did not answer. Its methods are called inside Use only.
type Conn struct {
	pool *Pool
	key  poolKey
	turn chan struct{} // one request at a time

	c        *imapclient.Client
	raw      net.Conn
	sum      string // what the connection was opened with
	selected string
	used     time.Time
	timer    *time.Timer

	// watch is the folder this connection follows while a tab shows it (M-4);
	// nil — nothing is watched and the connection is an ordinary one. The
	// library tells the client what the server says unprompted in a goroutine
	// of its own, so the pointer is read and set atomically.
	watch atomic.Pointer[Watch]

	smu   sync.Mutex
	state State
}

// State is what a session last knew of a mailbox: its folders with their
// counts and when they were read, or why the mailbox did not answer and when.
type State struct {
	Folders []Folder
	Read    time.Time
	Err     error
	Failed  time.Time
}

// Use runs fn over the session's connection to the mailbox m, opening it
// first where it is not open — dialled through the guard, signed in. A
// request waits for the one before it on the same mailbox within ctx. The
// connection's deadline is ctx's while fn runs. A failure of the connection
// itself closes it, and the next request opens another; a refusal of a
// command (NO, BAD) keeps it.
func (p *Pool) Use(ctx context.Context, session string, m sealed.Mailbox, fn func(*Conn) error) error {
	c := p.conn(poolKey{session, m.ID})
	select {
	case c.turn <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	defer func() { <-c.turn }()
	if s := sumOf(m); c.c != nil && c.sum != s {
		c.closeNet() // the mailbox was edited: its servers or password
	}
	if c.c == nil {
		if err := p.open(ctx, c, m); err != nil {
			return err
		}
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.raw.SetDeadline(deadline)
	}
	// A watch's IDLE blocks every command: the request stops it first, and
	// the watch takes it back after the request is answered (M-4).
	if w := c.watch.Load(); w != nil {
		w.pause()
		defer w.resume()
	}
	err := fn(c)
	if c.raw != nil {
		_ = c.raw.SetDeadline(time.Time{})
	}
	var ie *imap.Error
	if err != nil && !errors.As(err, &ie) {
		c.closeNet()
	}
	c.used = time.Now()
	if c.c != nil && p.IdleClose > 0 {
		if c.timer == nil {
			c.timer = time.AfterFunc(p.IdleClose, c.closeIfIdle)
		} else {
			c.timer.Reset(p.IdleClose)
		}
	}
	return err
}

// open takes a place among the process's connections and dials the mailbox
// m, signed in: what the letters that come while the folder is watched are
// counted on. The client tells the connection what the server says unprompted
// (M-4); a connection dialled before any watch simply says nothing new.
func (p *Pool) open(ctx context.Context, c *Conn, m sealed.Mailbox) error {
	if err := p.acquire(ctx); err != nil {
		return err
	}
	cl, raw, err := p.Prober.dialWith(ctx, m.IMAP, m.CertFingerprint, c.exists, nil)
	if err == nil {
		err = cl.Login(m.Login, m.Credentials.Password).Wait()
		if err != nil {
			_ = cl.Close()
			var ie *imap.Error
			if errors.As(err, &ie) && ie.Type == imap.StatusResponseTypeNo {
				err = fmt.Errorf("%w: %s", ErrRefused, ie.Text)
			}
		}
	}
	if err != nil {
		p.release()
		return err
	}
	c.c, c.raw, c.sum, c.selected = cl, raw, sumOf(m), ""
	return nil
}

// conn is the session's Conn of the mailbox, made where there is none.
func (p *Pool) conn(k poolKey) *Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.conns[k]
	if !ok {
		c = &Conn{pool: p, key: k, turn: make(chan struct{}, 1)}
		p.conns[k] = c
	}
	return c
}

// acquire takes a place among the process's connections, waiting for one to
// close within ctx.
func (p *Pool) acquire(ctx context.Context) error {
	for {
		p.mu.Lock()
		if p.Max <= 0 || p.live < p.Max {
			p.live++
			p.mu.Unlock()
			return nil
		}
		freed := p.freed
		p.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			return ErrBusy
		}
	}
}

func (p *Pool) release() {
	p.mu.Lock()
	p.live--
	close(p.freed)
	p.freed = make(chan struct{})
	p.mu.Unlock()
}

// Live is how many connections the process holds open.
func (p *Pool) Live() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.live
}

// closeNet closes the connection, if open; what the session knew stays. A
// folder watched on it is left with no watch: the next Watch asks again.
func (c *Conn) closeNet() {
	if c.c == nil {
		return
	}
	if w := c.watch.Load(); w != nil {
		c.endWatch(w)
	}
	_ = c.raw.SetDeadline(time.Now().Add(2 * time.Second))
	_ = c.c.Logout().Wait()
	_ = c.c.Close()
	c.c, c.raw, c.selected = nil, nil, ""
	c.pool.release()
}

// Drop closes the connection: the next request opens another. It is what a
// caller does after DeleteFolder took the folder the connection had
// selected: a server may close the connection with it, and what follows on
// it would find nothing to answer.
func (c *Conn) Drop() { c.closeNet() }

// closeIfIdle closes the connection when nothing used it for IdleClose; a
// request going on keeps it, and so does a watch: a folder a tab shows is in
// use, and its IDLE holds the connection while the tab is open (M-4).
func (c *Conn) closeIfIdle() {
	select {
	case c.turn <- struct{}{}:
	default:
		return
	}
	defer func() { <-c.turn }()
	if c.c == nil || c.watch.Load() != nil {
		return
	}
	if time.Since(c.used) >= c.pool.IdleClose {
		c.closeNet()
	}
}

// End closes the connections of a session and forgets what it knew of its
// mailboxes: sign-out and the end of the session (M-4). A request going on
// is waited for.
func (p *Pool) End(session string) {
	p.forget(func(k poolKey) bool { return k.session == session })
}

// Forget closes the connections to one mailbox in every session and forgets
// what they knew of it: it was disconnected or edited.
func (p *Pool) Forget(mailbox string) {
	p.forget(func(k poolKey) bool { return k.mailbox == mailbox })
}

func (p *Pool) forget(match func(poolKey) bool) {
	p.mu.Lock()
	var gone []*Conn
	for k, c := range p.conns {
		if match(k) {
			gone = append(gone, c)
			delete(p.conns, k)
		}
	}
	p.mu.Unlock()
	for _, c := range gone {
		c.turn <- struct{}{}
		if c.timer != nil {
			c.timer.Stop()
		}
		c.closeNet()
		<-c.turn
	}
}

// Known is what the session knows of its mailboxes, by ID, without asking
// any of them: the rail of a page outside Mail counts from it (M-4).
func (p *Pool) Known(session string) map[string]State {
	p.mu.Lock()
	var cs []*Conn
	for k, c := range p.conns {
		if k.session == session {
			cs = append(cs, c)
		}
	}
	p.mu.Unlock()
	out := map[string]State{}
	for _, c := range cs {
		out[c.key.mailbox] = c.State()
	}
	return out
}

// State is what the session knows of the mailbox.
func (c *Conn) State() State {
	c.smu.Lock()
	defer c.smu.Unlock()
	return c.state
}

// Note keeps what was learnt of the mailbox: its folders read now, or why it
// did not answer — the folders read before stay.
func (c *Conn) Note(folders []Folder, err error) {
	c.smu.Lock()
	defer c.smu.Unlock()
	if err != nil {
		c.state.Err, c.state.Failed = err, time.Now()
		return
	}
	c.state = State{Folders: folders, Read: time.Now()}
}

// StateOf is what the session knows of one mailbox, without asking it.
func (p *Pool) StateOf(session, mailbox string) (State, bool) {
	p.mu.Lock()
	c, ok := p.conns[poolKey{session, mailbox}]
	p.mu.Unlock()
	if !ok {
		return State{}, false
	}
	return c.State(), true
}

// NoteFailure keeps why a mailbox did not answer the session, when the
// connection could not even be opened (Use did not reach its fn).
func (p *Pool) NoteFailure(session, mailbox string, err error) {
	p.conn(poolKey{session, mailbox}).Note(nil, err)
}

// Caps is what the server says it can.
func (c *Conn) Caps() imap.CapSet { return c.c.Caps() }

// sumOf is what a connection opens with: a change of the servers, the login
// or the password opens it again.
func sumOf(m sealed.Mailbox) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s\x00%s\x00%s\x00%s", m.IMAP.Host, m.IMAP.Port, m.IMAP.Security, m.Login, m.Credentials.Password, m.CertFingerprint)))
	return hex.EncodeToString(h[:])
}

// TimedOut says whether err is a server that did not answer in time: the
// rail says «no reply» and how long it was waited for (s-mailbox-1).
func TimedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, ErrBusy) ||
		(errors.As(err, &ne) && ne.Timeout())
}
