package web_test

import (
	"net/http"
	"net/url"
	"testing"
)

// Review 15.12.2026, step 19 (finding 47): ?file= on a published folder took
// any path without checking its type; publicFile ran Stat, saw e.Dir and
// still drew a file page with 0 B and a Download answering an error. A folder
// is not a file: the request answers «not found».
func TestAPublishedFolderFileIsNotAFolder(t *testing.T) {
	f := pubDocs(t)
	link := publishFile(t, f, "share", true)
	rec := f.h.do(anon(link + "?file=" + url.QueryEscape("sub")))
	if rec.Code != http.StatusNotFound {
		t.Errorf("?file=sub on a folder: %d, want 404: %.200s", rec.Code, rec.Body.String())
	}
	// The file beside it still opens its page.
	page := publicPage(t, f, link+"?file=readme.txt")
	if page.File == nil || page.File.Name != "readme.txt" {
		t.Errorf("the file of the same folder = %+v", page.File)
	}
}
