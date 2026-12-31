// Package fanout asks many sources one question at once (S-15). A task is an
// object the session keeps: its query, its sources and their states, and the
// items that have arrived, kept in order. Nothing is pushed from here (S-9.4):
// the request layer reads a snapshot, and waits on Changed when it streams.
package fanout

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"

	"carrel.dev/carrel/server/internal/model"
	"carrel.dev/carrel/server/view"
)

// Query is what every source of a task is asked.
type Query struct {
	Text     string     // empty: a list, not a search
	From, To *time.Time // agenda window; nil: no window
}

// Item is one answer. Records carry the object the REPORT returned; files
// carry the name and size the folder listing returned; letters carry what
// the mailbox's server answered its SEARCH with (carrel-mailbox.md M-6).
type Item struct {
	AccountID, Col, Path, UID, ETag string
	Kind                            view.Kind
	FromCache                       bool
	Object                          *model.Object // records; nil for files and letters
	FileName                        string
	FileSize                        int64
	FileModified                    time.Time // the listing's getlastmodified; zero when the server sent none
	// FileDir and FileItems — a folder an album links to (C-5.10): whether it
	// is a folder and how many members it holds, as its server said; a
	// search's answer has neither.
	FileDir   bool
	FileItems *int
	// Letter — a letter of a mailbox; nil for records and files. A letter is
	// no record of a kind (C-2.1): its Kind is empty.
	Letter *Letter
}

// Letter is one letter as a search or a timeline shows it: where it lies,
// its topic, who wrote it and to whom, and when it came.
type Letter struct {
	Mailbox string // the mailbox's label, as its addresses name it
	Account string // the mailbox's ID in the catalog
	Folder  string
	UID     uint32
	Topic   string
	From    string
	To      string
	CC      string
	Date    time.Time
	Size    int64
	Unread  bool
	// MessageID is the letter's own id as its folder's search found it: the
	// way an album's mid: link names it (C-5.10).
	MessageID string
}

// Source is one collection behind a task.
type Source interface {
	ID() string
	Run(ctx context.Context, q Query) ([]Item, error)
}

// Asks is how many far requests a source must make to answer. A source
// that does not say is taken to make one.
//
// SourceTimeout bounds a source, but the waiting is done per request, and
// until 22.09.2026 a collection that had to ask three times got the budget
// of one. On a server that answers every request in three seconds — one
// was measured that day — a calendar holding events, tasks and notes could
// not be searched at all while an address book beside it could, and the
// screen said «No answer in time», which named the server for a shortage
// that was ours. The person's wait is bounded by TotalTimeout, not by
// this: sources run side by side, and a slow one holds nobody up.
type Asks interface {
	Asks() int
}

// budgetFor is how long a source may take: its share per request.
func budgetFor(src Source, per time.Duration) time.Duration {
	n := 1
	if a, ok := src.(Asks); ok && a.Asks() > 1 {
		n = a.Asks()
	}
	return per * time.Duration(n)
}

var (
	// ErrIncomplete wraps an answer that stopped short, such as a folder walk
	// that reached its entry ceiling. The items stay, the source counts as
	// answered, and the reason is its note.
	ErrIncomplete = errors.New("the answer is incomplete")
	// ErrBusy: the session already runs as many fanouts as it may. The task
	// does not start and is not queued.
	ErrBusy = errors.New("fanout: too many live fanouts")
	// ErrUnknownSource: a retry named a source the task does not have.
	ErrUnknownSource = errors.New("fanout: no such source")
)

// Options are the limits and hooks of one task.
type Options struct {
	Parallelism   int           // sources asked at the same time
	SourceTimeout time.Duration // one source
	TotalTimeout  time.Duration // one round: the start, or a retry after the end
	// Key orders items: ascending, and an item arriving later goes after an
	// equal one already shown.
	Key func(Item) string
	// Acquire reserves a live slot for a round and Release frees it; both nil
	// means no ceiling. A round holds its slot until every source settles.
	Acquire func() bool
	Release func()
	// Finished runs once per round, after the last source settles, outside
	// the task's lock.
	Finished func(Snapshot)
	// Now is when a round started and ended, as the screens will say it.
	// Nil is the wall clock; a test gives a fixed one so a fixture holds.
	Now func() time.Time
}

// SourceStatus is one source in a snapshot (C-8.1).
type SourceStatus struct {
	ID        string
	State     view.SourceState
	Count     int  // items it answered with; meaningful for done and empty
	FromCache bool // every item it answered with came from the session cache
	Err       error
	Note      string // why an answered source is incomplete
}

// Snapshot is a task as one reader sees it.
type Snapshot struct {
	ID       string
	Query    Query
	Running  bool
	Started  time.Time // start of the last round
	Finished time.Time // end of the last round; zero while running
	Sources  []SourceStatus
	Items    []Item
}

// Task is one fanout. Lock order: the task's lock may be held while Acquire
// and Release take the session's lock, never the other way round; Running
// does not lock, so the session can ask it under its own.
type Task struct {
	id    string
	query Query
	opts  Options
	sem   *semaphore.Weighted

	running atomic.Bool

	mu       sync.Mutex
	runs     []*run
	items    []entry
	ctx      context.Context
	cancel   context.CancelFunc
	pending  int
	round    int  // bumped by every round
	open     bool // the round has sources to settle
	started  time.Time
	finished time.Time
	changed  chan struct{}
}

type run struct {
	src   Source
	gen   int // bumped on every launch and expiry: a late answer of an older one is dropped
	state view.SourceState
	count int
	cache bool
	err   error
	note  string
}

type entry struct {
	key  string
	src  int
	item Item
}

// Start asks every source and returns at once; the sources settle in the
// background. With no slot free it returns ErrBusy and asks nobody.
func Start(id string, q Query, sources []Source, opts Options) (*Task, error) {
	if opts.Parallelism < 1 {
		opts.Parallelism = 1
	}
	if opts.Acquire != nil && !opts.Acquire() {
		return nil, ErrBusy
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	t := &Task{
		id:      id,
		query:   q,
		opts:    opts,
		sem:     semaphore.NewWeighted(int64(opts.Parallelism)),
		changed: make(chan struct{}),
	}
	t.mu.Lock()
	for _, src := range sources {
		t.runs = append(t.runs, &run{src: src, state: view.SourceWaiting})
	}
	t.beginRoundLocked()
	for i := range t.runs {
		t.launchLocked(i)
	}
	snap, round, done := t.endRoundIfIdleLocked()
	t.mu.Unlock()
	t.finish(snap, round, done)
	return t, nil
}

// ID is the task identifier the routes carry.
func (t *Task) ID() string { return t.id }

// Query is what the task asks.
func (t *Task) Query() Query { return t.query }

// Running reports whether a round is still going, its Finished hook included.
// It does not lock.
func (t *Task) Running() bool { return t.running.Load() }

// Changed is closed on the next change of the task. Take it before the
// snapshot, so a change between the two is not missed.
func (t *Task) Changed() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.changed
}

// Snapshot copies the task.
func (t *Task) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

// Cancel stops the round: sources not yet answered become cancelled, what has
// arrived stays. It returns after the states are written.
func (t *Task) Cancel() {
	t.mu.Lock()
	ctx, cancel := t.ctx, t.cancel
	t.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	t.expire(ctx)
}

// Retry asks one settled source again, and nobody else. Its earlier items go.
// After the end of the task this is a new round, which needs a slot.
func (t *Task) Retry(sourceID string) error {
	t.mu.Lock()
	i := -1
	for n, r := range t.runs {
		if r.src.ID() == sourceID {
			i = n
			break
		}
	}
	if i < 0 {
		t.mu.Unlock()
		return ErrUnknownSource
	}
	if s := t.runs[i].state; s == view.SourceWaiting || s == view.SourceQuerying {
		t.mu.Unlock()
		return nil
	}
	if t.pending == 0 {
		if t.opts.Acquire != nil && !t.opts.Acquire() {
			t.mu.Unlock()
			return ErrBusy
		}
		t.beginRoundLocked()
	}
	t.launchLocked(i)
	t.notifyLocked()
	t.mu.Unlock()
	return nil
}

// RetryFailed asks again every settled source that did not answer —
// refused, timed out or unreachable —, and nobody else: «Retry all» of the
// menu of refusals (states-16). A source stopped by hand stays as it is.
// None of them is no error and asks nothing. After the end of the task this
// is a new round, which needs a slot.
func (t *Task) RetryFailed() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var again []int
	for i, r := range t.runs {
		if r.state == view.SourceError || r.state == view.SourceTimeout || r.state == view.SourceUnavailable {
			again = append(again, i)
		}
	}
	if len(again) == 0 {
		return nil
	}
	if t.pending == 0 {
		if t.opts.Acquire != nil && !t.opts.Acquire() {
			return ErrBusy
		}
		t.beginRoundLocked()
	}
	for _, i := range again {
		t.launchLocked(i)
	}
	t.notifyLocked()
	return nil
}

func (t *Task) beginRoundLocked() {
	t.ctx, t.cancel = context.WithTimeout(context.Background(), t.opts.TotalTimeout)
	t.round++
	t.open = true
	t.started = t.opts.Now()
	t.finished = time.Time{}
	t.running.Store(true)
	ctx := t.ctx
	go func() {
		<-ctx.Done()
		t.expire(ctx)
	}()
}

func (t *Task) launchLocked(i int) {
	r := t.runs[i]
	r.gen++
	r.state, r.count, r.cache, r.err, r.note = view.SourceWaiting, 0, false, nil, ""
	t.dropItemsLocked(i)
	t.pending++
	go t.work(t.ctx, i, r.gen, r.src)
}

func (t *Task) work(ctx context.Context, i, gen int, src Source) {
	if !t.markQuerying(i, gen) {
		return
	}
	sctx, cancel := context.WithTimeout(ctx, budgetFor(src, t.opts.SourceTimeout))
	defer cancel()
	items, err := ask(withSlots(sctx, t.sem), src, t.query)
	t.settle(ctx, sctx, i, gen, items, err)
}

// The ceiling counts far requests in flight, not sources. It used to be
// held for the whole of a source: a source took a slot, kept it while it
// asked its collection kind by kind, and gave it back at the end. That
// made a calendar of three kinds three times slower than an address book
// of one for no reason the person could see, while the permitted
// concurrency stood idle.
//
// A slot is now taken around one request and given straight back, so the
// kinds of a collection go side by side under the same ceiling — the
// server is asked no harder than before, and the waiting is as short as
// the ceiling allows. The rule that keeps this safe is that **nobody
// holds a slot while waiting for one**: every holder is doing a request
// that will end and release. Hold-and-wait is what deadlocks — four
// sources each holding one of four slots and each wanting three more
// would wait for ever.
type slotKey struct{}

func withSlots(ctx context.Context, sem *semaphore.Weighted) context.Context {
	if sem == nil {
		return ctx
	}
	return context.WithValue(ctx, slotKey{}, sem)
}

// Slot waits for room to make one far request and returns the release.
// Outside a fanout, or when the round is over, it lets the caller through
// with a release that does nothing: a source must work the same when
// nobody is counting.
func Slot(ctx context.Context) (release func(), err error) {
	sem, _ := ctx.Value(slotKey{}).(*semaphore.Weighted)
	if sem == nil {
		return func() {}, nil
	}
	if err := sem.Acquire(ctx, 1); err != nil {
		return func() {}, err
	}
	var once sync.Once
	return func() { once.Do(func() { sem.Release(1) }) }, nil
}

// ask asks one source, and a panic inside it is that source's failure. The
// source parses what a far server sent; nothing it meets may end the process
// and every session in it (S-21).
func ask(ctx context.Context, src Source, q Query) (items []Item, err error) {
	defer func() {
		if r := recover(); r != nil {
			items, err = nil, fmt.Errorf("fanout: source %s failed: %v", src.ID(), r)
		}
	}()
	return src.Run(ctx, q)
}

// AskingKind runs one part of a source and turns a panic into that part's
// error, the way ask does for a whole source (S-21). A source that asks
// its kinds side by side needs this: a panic does not cross a goroutine,
// so ask's own guard would not catch one raised in a part, and a far
// server's malformed answer would end the process and every session in
// it.
func AskingKind(what string, run func() ([]Item, error)) (items []Item, err error) {
	defer func() {
		if r := recover(); r != nil {
			items, err = nil, fmt.Errorf("fanout: %s failed: %v", what, r)
		}
	}()
	return run()
}

func (t *Task) markQuerying(i, gen int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.runs[i]
	if r.gen != gen {
		return false
	}
	r.state = view.SourceQuerying
	t.notifyLocked()
	return true
}

// settle writes one answer. Keys are computed before the lock: a sort key
// may read the whole object.
func (t *Task) settle(roundCtx, source context.Context, i, gen int, items []Item, err error) {
	state, note := classify(roundCtx, source, items, err)
	answered := state == view.SourceDone || state == view.SourceEmpty
	var fresh []entry
	if answered {
		fresh = make([]entry, len(items))
		for n, it := range items {
			fresh[n] = entry{key: t.key(it), src: i, item: it}
		}
		sort.SliceStable(fresh, func(a, b int) bool { return fresh[a].key < fresh[b].key })
	}

	t.mu.Lock()
	r := t.runs[i]
	if r.gen != gen {
		t.mu.Unlock()
		return
	}
	r.state, r.note = state, note
	if answered {
		r.count = len(items)
		r.cache = len(items) > 0
		for _, it := range items {
			r.cache = r.cache && it.FromCache
		}
		t.items = merge(t.items, fresh)
	} else {
		r.err = err
		if r.err == nil {
			r.err = roundCtx.Err()
		}
	}
	t.pending--
	t.notifyLocked()
	snap, round, done := t.endRoundIfIdleLocked()
	t.mu.Unlock()
	t.finish(snap, round, done)
}

// expire settles every source still open when the round's context ends:
// cancelled when it was stopped, timeout when the ceiling passed. A source
// that ignores its context cannot keep the indicator alive.
func (t *Task) expire(ctx context.Context) {
	t.mu.Lock()
	if t.ctx != ctx || t.pending == 0 {
		t.mu.Unlock()
		return
	}
	state := view.SourceTimeout
	if errors.Is(ctx.Err(), context.Canceled) {
		state = view.SourceCancelled
	}
	for _, r := range t.runs {
		if r.state == view.SourceWaiting || r.state == view.SourceQuerying {
			r.gen++
			r.state, r.err = state, ctx.Err()
		}
	}
	t.pending = 0
	t.notifyLocked()
	snap, round, done := t.endRoundIfIdleLocked()
	t.mu.Unlock()
	t.finish(snap, round, done)
}

// endRoundIfIdleLocked closes a round whose sources have all settled. The
// task keeps reading as running until finish has run the hook, so a reader
// that sees the end also sees what the hook wrote.
func (t *Task) endRoundIfIdleLocked() (Snapshot, int, bool) {
	if t.pending > 0 || !t.open {
		return Snapshot{}, 0, false
	}
	t.open = false
	t.finished = t.opts.Now()
	t.cancel()
	if t.opts.Release != nil {
		t.opts.Release()
	}
	snap := t.snapshotLocked()
	snap.Running = false
	return snap, t.round, true
}

func (t *Task) finish(snap Snapshot, round int, done bool) {
	if !done {
		return
	}
	if t.opts.Finished != nil {
		t.opts.Finished(snap)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.round == round && !t.open {
		t.running.Store(false)
		t.notifyLocked()
	}
}

func (t *Task) notifyLocked() {
	close(t.changed)
	t.changed = make(chan struct{})
}

func (t *Task) dropItemsLocked(i int) {
	kept := t.items[:0]
	for _, e := range t.items {
		if e.src != i {
			kept = append(kept, e)
		}
	}
	for n := len(kept); n < len(t.items); n++ {
		t.items[n] = entry{}
	}
	t.items = kept
}

func (t *Task) snapshotLocked() Snapshot {
	s := Snapshot{
		ID:       t.id,
		Query:    t.query,
		Running:  t.running.Load(),
		Started:  t.started,
		Finished: t.finished,
		Sources:  make([]SourceStatus, len(t.runs)),
		Items:    make([]Item, len(t.items)),
	}
	for n, r := range t.runs {
		s.Sources[n] = SourceStatus{ID: r.src.ID(), State: r.state, Count: r.count, FromCache: r.cache, Err: r.err, Note: r.note}
	}
	for n, e := range t.items {
		s.Items[n] = e.item
	}
	return s
}

func (t *Task) key(it Item) string {
	if t.opts.Key == nil {
		return ""
	}
	return t.opts.Key(it)
}

// merge inserts sorted fresh entries into sorted items; an entry already
// shown stays ahead of an equal newcomer, so rows do not jump.
func merge(items, fresh []entry) []entry {
	if len(fresh) == 0 {
		return items
	}
	out := make([]entry, 0, len(items)+len(fresh))
	a, b := 0, 0
	for a < len(items) && b < len(fresh) {
		if fresh[b].key < items[a].key {
			out = append(out, fresh[b])
			b++
		} else {
			out = append(out, items[a])
			a++
		}
	}
	out = append(out, items[a:]...)
	return append(out, fresh[b:]...)
}

// classify is C-8.1. An empty answer and a refusal differ; a server that
// could not be reached is unavailable, not a refusal.
func classify(round, source context.Context, items []Item, err error) (view.SourceState, string) {
	switch {
	case err == nil || errors.Is(err, ErrIncomplete):
		note := ""
		if err != nil {
			note = strings.TrimPrefix(err.Error(), ErrIncomplete.Error()+": ")
		}
		if len(items) == 0 {
			return view.SourceEmpty, note
		}
		return view.SourceDone, note
	case errors.Is(round.Err(), context.Canceled):
		return view.SourceCancelled, ""
	case round.Err() != nil,
		source != nil && errors.Is(source.Err(), context.DeadlineExceeded),
		errors.Is(err, context.DeadlineExceeded):
		return view.SourceTimeout, ""
	}
	var op *net.OpError
	var dns *net.DNSError
	if errors.As(err, &op) || errors.As(err, &dns) {
		if op != nil && op.Timeout() {
			return view.SourceTimeout, ""
		}
		return view.SourceUnavailable, ""
	}
	return view.SourceError, ""
}
