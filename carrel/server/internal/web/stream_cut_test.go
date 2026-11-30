package web

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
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
