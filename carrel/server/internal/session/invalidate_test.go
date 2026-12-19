package session

import "testing"

// Review 15.12.2026, step 9: InvalidateConnection dropped "body", "etag"
// and "thumb" of a connection, but not "fthumb" — a file's thumbnail kept
// its version and stayed after the connection was edited. Every keyed kind
// of a connection goes.
func TestInvalidateConnectionDropsFileThumbs(t *testing.T) {
	cfg := testCfg()
	cfg.CacheMaxThumbBytes = 1000
	mgr := NewManager(cfg)
	s, err := mgr.Create("a-1", "alice", testDataKey(t))
	if err != nil {
		t.Fatal(err)
	}
	c := s.Cache()
	c.PutFileThumb("conn-a", "/c/one/a.png", "v1", []byte("thumb"))
	c.PutETagMap("conn-a", "/c/one", []byte("map"))
	c.PutETagMap("conn-b", "/c/two", []byte("other"))
	c.InvalidateConnection("conn-a")
	if _, ok := c.GetFileThumb("conn-a", "/c/one/a.png", "v1"); ok {
		t.Error("a file's thumbnail of the edited connection stayed")
	}
	if _, ok := c.GetETagMap("conn-a", "/c/one"); ok {
		t.Error("the version map of the edited connection stayed")
	}
	if _, ok := c.GetETagMap("conn-b", "/c/two"); !ok {
		t.Error("another connection's map was dropped")
	}
}
