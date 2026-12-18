package web

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// Review 15.12.2026, step 19 (finding 35): the goroutine that streamed an
// attachment from a foreign IMAP server into the storage read that server's
// answer without a recover — a panic in the parse took the whole process
// down. streamInto turns it into the transfer's error; the pipe is closed
// with it, so the upload fails and the letter says the file was not saved.
func TestAnAttachmentStreamThatPanicsIsAnError(t *testing.T) {
	var buf bytes.Buffer
	_, err := streamInto(func(w io.Writer) (int64, error) {
		panic("bad literal")
	}, &buf)
	if err == nil || !strings.Contains(err.Error(), "bad literal") {
		t.Errorf("panic from a stream: err = %v, want an error naming the panic", err)
	}
	// A stream that answers an error keeps it as it was.
	sent := errors.New("no such part")
	if _, err := streamInto(func(w io.Writer) (int64, error) { return 0, sent }, &buf); !errors.Is(err, sent) {
		t.Errorf("error from a stream = %v, want %v", err, sent)
	}
}
