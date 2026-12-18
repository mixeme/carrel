package web

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/dav"
	"carrel.dev/carrel/server/internal/provider/file"
)

// Review 15.12.2026, step 19 (finding 33): rangeArchive.block held one lock
// for the whole network read, so a second block waited for the first to come
// — parallel readers of one archive stood in line for the network. The lock
// is per block now: another block goes at once.
func TestTwoBlocksOfAnArchiveAreReadAtOnce(t *testing.T) {
	const blocks = 3
	size := int64(blocks)*rangeBlock + 10
	slow := int64(rangeBlock) // the second block's answer is held
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := parseRange(r.Header.Get("Range"))
		if !ok {
			http.Error(w, "range", http.StatusBadRequest)
			return
		}
		if start == slow {
			time.Sleep(400 * time.Millisecond)
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(bytes.Repeat([]byte{'x'}, int(end-start+1)))
	}))
	defer srv.Close()

	g := dav.NewGuard(&conf.Config{DAVSSRFAllowlist: "127.0.0.1", DAVRequestTimeout: 10 * time.Second, DAVConnectTimeout: time.Second})
	client, err := dav.NewClient(g, srv.URL, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	files, err := file.New(client)
	if err != nil {
		t.Fatal(err)
	}
	a, err := openRange(context.Background(), files, "/archive.zip")
	if err != nil {
		t.Fatal(err)
	}
	a.size = size

	done := make(chan time.Duration, 1)
	go func() {
		at := time.Now()
		_, err := a.ReadAt(make([]byte, 16), slow+1)
		if err != nil {
			t.Error(err)
		}
		done <- time.Since(at)
	}()
	time.Sleep(50 * time.Millisecond)
	fast := time.Now()
	if _, err := a.ReadAt(make([]byte, 16), 1); err != nil {
		t.Fatal(err)
	}
	if got := time.Since(fast); got > 200*time.Millisecond {
		t.Errorf("the free block waited %s for the held one: the lock is held across the network", got)
	}
	<-done
}

// parseRange is «bytes=1024-2047» as its two ends.
func parseRange(h string) (int64, int64, bool) {
	rest, ok := cutPrefix(h, "bytes=")
	if !ok {
		return 0, 0, false
	}
	from, to, ok := cutAt(rest, '-')
	if !ok {
		return 0, 0, false
	}
	a, err := strconv.ParseInt(from, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	b, err := strconv.ParseInt(to, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return a, b, true
}

func cutPrefix(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || s[:len(prefix)] != prefix {
		return s, false
	}
	return s[len(prefix):], true
}

func cutAt(s string, sep byte) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}
