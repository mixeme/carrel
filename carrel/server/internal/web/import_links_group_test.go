package web

import (
	"strings"
	"testing"

	"carrel.dev/carrel/server/internal/provider/card"
)

// Review 15.12.2026, step 19 (finding 29): linkPatch built SetValues and
// SetParam for a value whose text changed, but not SetGroup, so an Apple
// RELATED value in group item1 lost its group; X-ABLabel stayed an orphan.
func TestLinkPatchKeepsTheValuesGroup(t *testing.T) {
	doc := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:me\r\nFN:Me\r\n" +
		"item1.RELATED:urn:uuid:old-a\r\nitem1.X-ABLABEL:Colleague\r\n" +
		"item1.RELATED:urn:uuid:old-b\r\nitem1.X-ABLABEL:Friend\r\nEND:VCARD\r\n"
	obj, err := card.Parse("/x.vcf", "etag", strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := linkPatch(obj, []string{"RELATED"}, map[string]string{"old-a": "new-a", "old-b": "new-b"})
	if !ok {
		t.Fatal("no patch")
	}
	if err := p.Apply(obj); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range obj.Prop("RELATED") {
		got = append(got, v.Group+":"+v.Text)
	}
	want := []string{"item1:urn:uuid:new-a", "item1:urn:uuid:new-b"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("RELATED after linkPatch = %v, want %v", got, want)
	}
}
