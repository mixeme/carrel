package sealed

import (
	"encoding/json"
	"strings"
	"testing"

	"carrel.dev/carrel/server/view"
)

// A blob written while a list could be marked as albums (25–27.12.2026)
// carries an "album" key on an entry. The mark is gone (the owner's decision
// of 27.12.2026, note 288): the key is not read, the list is an ordinary list
// of tasks, and a blob written now does not carry it any more.
func TestAnOldAlbumMarkIsNotRead(t *testing.T) {
	var b Blob
	old := `{"collections":[{"accountID":"a1","path":"/albomy/","name":"Альбомы","kinds":["task"],"album":true}]}`
	if err := json.Unmarshal([]byte(old), &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Collections) != 1 || !b.Collections[0].Has(view.KindTask) {
		t.Fatalf("collections = %+v", b.Collections)
	}
	out, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"album"`) {
		t.Errorf("a blob written now = %s", out)
	}
}
