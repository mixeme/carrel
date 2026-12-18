package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/provider/file"
)

// An open restore reads its archive where it lies, a piece at a time, and
// keeps none of it on Carrel's disk (S-24.3, the owner's decision of
// 19.10.2026): the manifest and the zip's directory at the end, the cipher's
// header at the start, the records of the collections restored. age reads
// from any chunk and zip by its directory, so the middle of an archive is
// fetched only when it is restored.

// archive is where an open restore reads from.
type archive interface {
	io.ReaderAt
	Size() int64
}

// memArchive is an archive a browser sent without a script, up to the
// ceiling of an import: held in the session's memory, as the parsed file of
// an import is, until Restore or Cancel.
type memArchive struct{ *bytes.Reader }

// errNoRange is a server that answers a range with the whole file: the
// archive cannot be read on it without fetching all of it.
var errNoRange = errors.New("this server sends the whole file where a part is asked (it ignores HTTP Range), so an archive on it cannot be opened without downloading all of it")

// errArchiveChanged is an archive that is not the one opened: its version
// changed between the steps.
var errArchiveChanged = errors.New("the archive changed on its server since it was opened; open it again")

// errArchiveUnverified is an archive whose server gives no ETag: a block of
// it could not be told from a block of another file at the same path.
var errArchiveUnverified = errors.New("the archive's server gives no version (ETag), so the archive cannot be read safely while it may change; put it on a server that does, or upload it from this computer")

// The pieces a far archive is fetched in, and how many are kept in memory:
// the zip reader and the cipher read a few kilobytes at a time, a request
// each would be thousands of requests.
const (
	rangeBlock = 1 << 20
	rangeKept  = 8
)

// rangeArchive is an archive on a WebDAV storage, read by HTTP Range: a
// block at a time, the last few blocks kept; every answer must be a part
// (206) of the same version (ETag) the archive was opened at.
type rangeArchive struct {
	files *file.Provider
	path  string
	size  int64
	etag  string
	// deadline bounds one block's fetch: a request that hangs is given up,
	// not held for the guard's own terms.
	deadline time.Duration

	mu     sync.Mutex
	blocks map[int64][]byte
	order  []int64
	// locks are the blocks' own locks: a block is fetched once, and two
	// readers of different blocks do not wait for each other.
	locks map[int64]*sync.Mutex
}

// openRange opens the archive at path on files: its size and its version
// from the answer to its first byte.
func openRange(ctx context.Context, files *file.Provider, path string) (*rangeArchive, error) {
	d, err := files.Open(ctx, path, &dav.Range{Start: 0, End: 0})
	if err != nil {
		return nil, err
	}
	d.Body.Close()
	if d.Status != http.StatusPartialContent {
		return nil, errNoRange
	}
	size, ok := rangeTotal(d.Range)
	if !ok {
		return nil, errNoRange
	}
	return &rangeArchive{files: files, path: path, size: size, etag: d.ETag, deadline: rangeBlockDeadline,
		blocks: map[int64][]byte{}, locks: map[int64]*sync.Mutex{}}, nil
}

// rangeBlockDeadline bounds one block's fetch when nothing else says: the
// guard's own request timeout is the outer bound, this keeps a hung answer
// from holding a reader for it.
const rangeBlockDeadline = 2 * time.Minute

// rangeTotal is the whole length of a Content-Range: «bytes 0-0/1234».
func rangeTotal(cr string) (int64, bool) {
	_, total, ok := strings.Cut(cr, "/")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	return n, err == nil && n >= 0
}

func (a *rangeArchive) Size() int64 { return a.size }

func (a *rangeArchive) ReadAt(p []byte, off int64) (int, error) {
	if off >= a.size {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && off < a.size {
		b, err := a.block(off / rangeBlock)
		if err != nil {
			return n, err
		}
		c := copy(p[n:], b[off%rangeBlock:])
		n += c
		off += int64(c)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// block is the i-th block of the archive, fetched once while it is among the
// last few read. The lock is the block's own, taken for the network read
// only by that block's readers: another block goes at once (review
// 15.12.2026, finding 33). A block is cached only when the archive has an
// ETag; without one a changed archive could not be told, and blocks of the
// old and the new file would be glued silently.
func (a *rangeArchive) block(i int64) ([]byte, error) {
	if b, ok := a.kept(i); ok {
		return b, nil
	}
	lock := a.lockOf(i)
	lock.Lock()
	defer lock.Unlock()
	// Another reader of this block may have fetched it meanwhile.
	if b, ok := a.kept(i); ok {
		return b, nil
	}
	start := i * rangeBlock
	end := min(start+rangeBlock, a.size) - 1
	ctx, cancel := context.WithTimeout(context.Background(), a.deadline)
	defer cancel()
	d, err := a.files.Open(ctx, a.path, &dav.Range{Start: start, End: end})
	if err != nil {
		return nil, err
	}
	defer d.Body.Close()
	switch {
	case d.Status != http.StatusPartialContent:
		return nil, errNoRange
	case a.etag == "" || d.ETag == "":
		return nil, errArchiveUnverified
	case d.ETag != a.etag:
		return nil, errArchiveChanged
	}
	b, err := io.ReadAll(io.LimitReader(d.Body, end-start+2))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) != end-start+1 {
		return nil, errArchiveChanged
	}
	a.mu.Lock()
	a.blocks[i] = b
	a.order = append(a.order, i)
	if len(a.order) > rangeKept {
		delete(a.blocks, a.order[0])
		a.order = a.order[1:]
	}
	a.mu.Unlock()
	return b, nil
}

// kept is a block already in memory.
func (a *rangeArchive) kept(i int64) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.blocks[i]
	return b, ok
}

// lockOf is the i-th block's lock, made the first time it is asked.
func (a *rangeArchive) lockOf(i int64) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.locks[i]
	if !ok {
		l = &sync.Mutex{}
		a.locks[i] = l
	}
	return l
}
