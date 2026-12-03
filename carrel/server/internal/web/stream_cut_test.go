package web

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// directoryRefused takes the entries of a zip and refuses its directory: the
// write of the end of central directory fails, as a full disk or a browser
// gone at the last moment would.
type directoryRefused struct{ bytes.Buffer }

func (d *directoryRefused) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("PK\x05\x06")) {
		return 0, errors.New("disk gone")
	}
	return d.Buffer.Write(p)
}

// Review 30.11.2026, item 3: Close of a notebook's zip writes its directory,
// and a failure there was dropped — the archive arrived broken with no word.
func TestANotebookZipWhoseDirectoryFailedIsAnError(t *testing.T) {
	var w directoryRefused
	if err := writeNotebook(&w, &collectionCtx{}, nil); err == nil {
		_, rerr := zip.NewReader(bytes.NewReader(w.Bytes()), int64(w.Len()))
		t.Fatalf("writeNotebook said nothing; the archive reads %v", rerr)
	}
}

// refusedAnswer is a response that takes the entries of a zip and refuses
// its directory (directoryRefused): the write of the end of central
// directory fails, as a full disk would.
type refusedAnswer struct {
	directoryRefused
	header http.Header
}

func (r *refusedAnswer) Header() http.Header {
	if r.header == nil {
		r.header = http.Header{}
	}
	return r.header
}

func (r *refusedAnswer) WriteHeader(int) {}

// Review 30.11.2026, item 3: Close of a folder's zip writes its directory,
// and a failure there was dropped — the download arrived broken with no
// word. It comes back as an error with its reason, marked errBrokeOff: the
// answer has begun, and its caller cuts it.
func TestAFolderZipWhoseDirectoryFailedIsAnError(t *testing.T) {
	var w refusedAnswer
	err := (&Server{}).zipOf(&w, httptest.NewRequest(http.MethodGet, "/", nil), &fileCtx{}, nil, "files")
	if err == nil {
		_, rerr := zip.NewReader(bytes.NewReader(w.Bytes()), int64(w.Len()))
		t.Fatalf("zipOf said nothing; the archive reads %v", rerr)
	}
	if !errors.Is(err, errBrokeOff) || !strings.Contains(err.Error(), "disk gone") {
		t.Errorf("the reason was lost: %v", err)
	}
}

// cutStream cuts an answer begun and broken (the browser counts the
// download failed) and lets a whole one end as it is.
func TestCutStreamCutsOnlyABrokenAnswer(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	cutStream(r, "whole", nil)
	defer func() {
		if got := recover(); got != http.ErrAbortHandler {
			t.Errorf("a broken answer: recovered %v, want http.ErrAbortHandler", got)
		}
	}()
	cutStream(r, "broken", errors.New("disk gone"))
	t.Error("a broken answer went on")
}
