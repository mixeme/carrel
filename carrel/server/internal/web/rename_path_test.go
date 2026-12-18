package web

import "testing"

// Review 15.12.2026, step 19 (finding 46): renameFolder joined path.Dir with
// "/" — for a folder directly under the root path.Dir is "/", and the new
// path became "//Docs2/".
func TestRenamedFolderPathHasNoDoubleSlash(t *testing.T) {
	for _, c := range []struct{ from, name, want string }{
		{"/Docs/", "Docs2", "/Docs2/"},
		{"/alice/files/Docs/", "Docs2", "/alice/files/Docs2/"},
		{"/alice/files/a/b/", "c", "/alice/files/a/c/"},
	} {
		if got := renamedFolderPath(c.from, c.name); got != c.want {
			t.Errorf("renamedFolderPath(%q, %q) = %q, want %q", c.from, c.name, got, c.want)
		}
	}
}
