package mailbox

import (
	"context"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"carrel.dev/carrel/server/internal/sealed"
)

// Arrival is a letter that came into the folder open in a tab (M-4): how
// many came since the folder was last read, how many it holds now, and the
// newest of them — the one a page read from now on shows.
type Arrival struct {
	New   int
	Total int
	last  imap.UID
}

// Watch follows the folder open in a tab (M-4): IDLE where the server can
// (RFC 2177), a NOOP every Poll otherwise — and nothing at all when the tab
// is gone, the session is over or the folder is closed. The pool watches
// nothing without a watch: a mailbox is connected only for a live session.
//
// One folder is watched once per connection, however many tabs show it: the
// tabs take the same Watch and read the same arrivals. A request to the
// mailbox stops the IDLE (DONE), goes, and puts it back (Pool.Use).
type Watch struct {
	c      *Conn
	folder string
	ch     chan Arrival
	stop   chan struct{}
	poll   time.Duration

	mu   sync.Mutex
	subs int
	idle *imapclient.IdleCommand
	// seen is the highest UID the page shows; total is the count the server
	// last said. A letter that came is one with a UID above seen — counting
	// letters would not tell it from one that left (a letter deleted and
	// another come is the same count, and the new one is not seen).
	seen   imap.UID
	total  int
	asking bool
}

// Watch starts or joins the watch of the folder on the session's connection
// to the mailbox m: the first tab stops the IDLE, reads the folder's count,
// and puts the IDLE back; the next ones join. The arrivals go out from the
// server's own answers: an EXISTS with a bigger count is a letter that came.
func (p *Pool) Watch(session string, m sealed.Mailbox, folder string, poll time.Duration) (*Watch, error) {
	c := p.conn(poolKey{session, m.ID})
	c.turn <- struct{}{}
	defer func() { <-c.turn }()
	if s := sumOf(m); c.c != nil && c.sum != s {
		c.closeNet()
	}
	if c.c == nil {
		ctx, cancel := context.WithTimeout(context.Background(), watchTimeout)
		defer cancel()
		if err := p.open(ctx, c, m); err != nil {
			return nil, err
		}
	}
	if w := c.watch.Load(); w != nil && w.folder == folder {
		w.subs++
		return w, nil
	}
	if c.watch.Load() != nil {
		c.endWatch(c.watch.Load())
	}
	w := &Watch{c: c, folder: folder, ch: make(chan Arrival, 8), stop: make(chan struct{}), poll: poll, subs: 1}
	c.raw.SetDeadline(time.Now().Add(watchTimeout))
	if _, err := c.selectFolder(folder); err != nil {
		c.raw.SetDeadline(time.Time{})
		return nil, err
	}
	c.raw.SetDeadline(time.Time{})
	w.total = c.count()
	// The folder's last letter is what the page shows: a letter with a bigger
	// UID is one that came after it.
	if uids, err := c.allUIDs(); err == nil && len(uids) > 0 {
		w.seen = uids[len(uids)-1]
	}
	c.watch.Store(w)
	w.resume()
	if c.c.Caps().Has(imap.CapIdle) {
		if w.idle == nil {
			// IDLE is not there: the folder is followed by NOOP, as a server
			// that cannot hold it open (M-4).
			w.followByNoop()
		}
	} else {
		w.followByNoop()
	}
	return w, nil
}

// watchTimeout bounds the SELECT that opens the watch, as a request does.
const watchTimeout = 30 * time.Second

// count is the folder's count as the connection last heard it.
func (c *Conn) count() int {
	if mb := c.c.Mailbox(); mb != nil {
		return int(mb.NumMessages)
	}
	return 0
}

// allUIDs are the UIDs of the open folder's letters, oldest first: what tells
// a letter that came from one that left.
func (c *Conn) allUIDs() ([]imap.UID, error) {
	res, err := c.c.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return res.AllUIDs(), nil
}

// Arrivals are the letters that come, in order.
func (w *Watch) Arrivals() <-chan Arrival { return w.ch }

// Ended is closed when the watch is over — the last tab left, the session
// ended, the mailbox closed: the stream following it has nothing left to
// say and returns (review 15.12.2026, finding 36).
func (w *Watch) Ended() <-chan struct{} { return w.stop }

// Close leaves the watch: the last tab to go stops the IDLE and the folder.
func (w *Watch) Close() {
	c := w.c
	c.turn <- struct{}{}
	defer func() { <-c.turn }()
	w.subs--
	if w.subs > 0 {
		return
	}
	c.endWatch(w)
}

// Reset forgets what the page showed: the letters it knows of are those it is
// read at now.
func (w *Watch) Reset() {
	w.mu.Lock()
	w.total = w.c.count()
	w.mu.Unlock()
}

// UpTo is the arrival's newest letter: what a page read shows.
func (a Arrival) UpTo() imap.UID { return a.last }

// pause stops the IDLE before a command goes over the connection.
func (w *Watch) pause() {
	w.mu.Lock()
	idle := w.idle
	w.idle = nil
	w.mu.Unlock()
	if idle != nil {
		_ = idle.Close()
		_ = idle.Wait()
	}
}

// resume puts the IDLE back after a command. A connection closed meanwhile
// has nowhere to put it: the next Watch opens another.
func (w *Watch) resume() {
	c := w.c
	if c.c == nil || !c.c.Caps().Has(imap.CapIdle) {
		return
	}
	w.mu.Lock()
	has := w.idle != nil
	w.mu.Unlock()
	if has {
		return
	}
	cmd, err := w.c.c.Idle()
	if err != nil {
		return
	}
	w.mu.Lock()
	if w.idle == nil {
		w.idle = cmd
	} else {
		_ = cmd.Close()
	}
	w.mu.Unlock()
}

// followByNoop is the watch of a server without IDLE (M-4): a NOOP every
// Poll seconds over the same connection. The connection's own answers are
// what says a letter came.
func (w *Watch) followByNoop() {
	go func() {
		t := time.NewTicker(w.poll)
		defer t.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
				w.tick()
			}
		}
	}()
}

// tick is one NOOP of a server without IDLE: it waits for the connection's
// turn, asks, goes.
func (w *Watch) tick() {
	c := w.c
	select {
	case c.turn <- struct{}{}:
	default:
		return // a request is going; the next tick will do
	}
	defer func() { <-c.turn }()
	if c.c == nil || c.watch.Load() != w {
		return
	}
	c.raw.SetDeadline(time.Now().Add(watchTimeout))
	_ = c.c.Noop().Wait()
	c.raw.SetDeadline(time.Time{})
	if uids, err := c.allUIDs(); err == nil {
		w.note(uids)
	}
}

// note takes the folder's letters as the server has them and says what came:
// every letter whose UID is above the one the page showed. A letter that left
// changes nothing — a count would take it for a letter that came, a UID never
// does. Reading the folder anew is what moves the mark (Read).
func (w *Watch) note(uids []imap.UID) {
	w.mu.Lock()
	seen := w.seen
	w.total = len(uids)
	w.mu.Unlock()
	came, last := 0, imap.UID(0)
	for _, uid := range uids {
		if uid > last {
			last = uid
		}
		if uid > seen {
			came++
		}
	}
	if came == 0 {
		return
	}
	select {
	case w.ch <- Arrival{New: came, Total: len(uids), last: last}:
	default: // a tab that does not read fast enough is not the server's concern
	}
}

// exists is the server's own word (IDLE): the folder holds another number of
// letters than it did. What came is not told by that number — a letter gone
// and a letter come are the same count — so the letters are asked again, in
// a goroutine of the watch's own (askLater). The client's handler runs in
// its reader and blocks it, hence the goroutine.
func (c *Conn) exists(uint32) {
	if w := c.watch.Load(); w != nil {
		w.askLater()
	}
}

// askLater marks that the letters must be read and starts a goroutine of the
// watch's own: the client's handler runs in the client's reader and blocks
// it, so a command asked there would wait for the goroutine that has to
// answer it. The goroutine takes the connection's turn as a request does —
// one command at a time on one connection —, stops the IDLE, asks, and
// puts the IDLE back.
func (w *Watch) askLater() {
	w.mu.Lock()
	if w.asking {
		w.mu.Unlock()
		return
	}
	w.asking = true
	w.mu.Unlock()
	go func() {
		defer func() {
			w.mu.Lock()
			w.asking = false
			w.mu.Unlock()
		}()
		c := w.c
		c.turn <- struct{}{}
		defer func() { <-c.turn }()
		if c.c == nil || c.watch.Load() != w {
			return
		}
		w.pause()
		c.raw.SetDeadline(time.Now().Add(watchTimeout))
		uids, err := c.allUIDs()
		c.raw.SetDeadline(time.Time{})
		w.resume()
		if err == nil {
			w.note(uids)
		}
	}()
}

// ReadFolder is the page having read a folder of the mailbox: the watch of
// that folder, if one runs, takes the letters the page shows as seen. A
// folder nobody watches needs nothing — the next Watch reads it anew.
func (p *Pool) ReadFolder(session, mailbox string, uids []imap.UID) {
	p.mu.Lock()
	c, ok := p.conns[poolKey{session, mailbox}]
	p.mu.Unlock()
	if !ok {
		return
	}
	if w := c.watch.Load(); w != nil {
		w.Read(uids)
	}
}

// Read is the page having read the folder: the letters it shows are the ones
// seen, and what comes is whatever is newer.
func (w *Watch) Read(uids []imap.UID) Arrival {
	w.mu.Lock()
	if len(uids) > 0 {
		w.seen = uids[len(uids)-1]
	}
	w.total = len(uids)
	got := Arrival{Total: w.total}
	w.mu.Unlock()
	return got
}

// endWatch stops the watch w and forgets it, with the IDLE and the folder.
// A stale watch — one already replaced by another — is left alone: closing
// its last tab must not end the watch that now holds the connection.
func (c *Conn) endWatch(w *Watch) {
	if w == nil || c.watch.Load() != w {
		return
	}
	c.watch.Store(nil)
	w.pause()
	close(w.stop)
}

// watching says whether the connection watches a folder (a test says so).
func (c *Conn) watching() bool { return c.watch.Load() != nil }
