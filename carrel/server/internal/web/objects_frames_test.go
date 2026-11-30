package web_test

import (
	"encoding/json"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var frameObjectsRow = regexp.MustCompile(`(?s)<span class="tc-table__filename">([^<]+)</span></span></td>\s*<td class="tc-mono tc-table__n3">.*?</td><td class="tc-mono tc-table__n4[^"]*">(\d+)</td>`)

// Typecase's note 178 p. 1: «Objects» is what each collection of the set
// holds, the trip of «Личный» and the copy of «Собрать чемодан» in «Работа»
// counted — Личный 5, Работа 6 (s-profile-1); the delete sheet of Личный
// says «5 events, one file, straight to you» (s-profile-9).
func TestObjectsAreWhatTheCollectionsHold(t *testing.T) {
	// A name may stand on two cards: «Files» of nextcloud (1) and of the file
	// server (12, Typecase's note 244). The counts of a name are compared as
	// a set, in order.
	want := map[string][]int{}
	for _, m := range frameObjectsRow.FindAllStringSubmatch(mockupFrame(t, "s-profile-1"), -1) {
		n, _ := strconv.Atoi(m[2])
		name := html.UnescapeString(m[1])
		want[name] = append(want[name], n)
	}
	// «Записи» holds the 16 notes of Neighbours (Typecase's notes 234, 240).
	if !slices.Equal(want["Личный"], []int{5}) || !slices.Equal(want["Работа"], []int{6}) || !slices.Equal(want["Записи"], []int{16}) {
		t.Fatalf("s-profile-1 counts %v: read the frame again", want)
	}
	got := map[string][]int{}
	var walk func(any)
	walk = func(o any) {
		switch v := o.(type) {
		case map[string]any:
			if n, ok := v["objects"].(float64); ok {
				if name, ok := v["label"].(string); ok {
					got[name] = append(got[name], int(n))
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(loadFixture(t, "app-settings-connections/normal.json"))
	for name, n := range want {
		g, ok := got[name]
		slices.Sort(g)
		slices.Sort(n)
		if ok && !slices.Equal(g, n) {
			t.Errorf("%s: the fixture counts %v, the frame %v", name, g, n)
		}
	}

	line := regexp.MustCompile(`\d+ events, one file, straight to you`).FindString(mockupFrame(t, "s-profile-9"))
	if line == "" {
		t.Fatal("s-profile-9 says nothing of the file: read the frame again")
	}
	body, _ := json.Marshal(loadFixture(t, "app-collections-delete/normal.json"))
	if !strings.Contains(string(body), line) {
		t.Errorf("the delete sheet of Личный does not say %q", line)
	}
}
