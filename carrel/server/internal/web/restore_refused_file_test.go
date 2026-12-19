package web_test

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// Review 15.12.2026, step 9 (finding 14): one file of the archive whose nine
// names «(restored …)» were all taken ended the whole collection's restore —
// the files after it were not written and the report gave no count. It is
// one refused file now, and the rest go on.
func TestOneFileWithEveryNameTakenDoesNotEndTheRest(t *testing.T) {
	f := backupFixture(t)
	// A second file of the same collection, after the first in the archive.
	f.srv.SeedFile(filesDocs+"share/second.txt", "second")
	m := openArchive(t, f, func() {
		// The server names the copies by the day in its own zone
		// (restore.go: time.Now().In(s.tz())).
		loc, err := time.LoadLocation(f.h.cfg.Timezone)
		if err != nil {
			loc = time.UTC
		}
		day := time.Now().In(loc).Format("2006-01-02")
		// readme.txt holds other bytes here than in the archive, and its
		// name and nine numbered copies are taken on the server.
		f.srv.SeedFile(filesDocs+"share/readme.txt", "changed since the copy")
		for n := 1; n <= 9; n++ {
			inside := day
			if n > 1 {
				inside += " " + strconv.Itoa(n)
			}
			f.srv.SeedFile(filesDocs+"share/readme (restored "+inside+").txt", "taken")
		}
		// The second file is gone here: the restore has to write it again.
		f.srv.RemoveFile(filesDocs + "share/second.txt")
	})
	run := actionByID(m.Form.Actions, "restore.run")
	if run == nil {
		t.Fatalf("no run in %+v", m.Form.Actions)
	}
	rep := restoreRun(t, f, run.Href, matchForm(m))
	lines := reportLines(rep)
	if !strings.Contains(lines, "every name beside it is taken") {
		t.Fatalf("the refused file is not in the report:\n%s", lines)
	}
	// The files after it went: the restore did not end with the refused one.
	if body, ok := f.srv.File(filesDocs + "share/second.txt"); !ok || body != "second" {
		t.Errorf("the file after the refused one is not restored: %q %v; %v", body, ok, f.srv.Names(filesDocs+"share/"))
	}
}
