package store

import (
	"path/filepath"
	"testing"
)

func TestPutAndReload(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "index.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	rec := Record{
		Key:     PostKey("patreon", "1", "/a/b.png"),
		Service: "patreon", OrigPath: "/a/b.png", PostID: "1", User: "2",
		Name: "b.png", Source: "full", Kind: "image", Dest: `C:\x\b.png`, SHA256: "abc",
	}
	if err := s.Put(rec); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 1 {
		t.Fatalf("count = %d", s.Count())
	}
	if _, ok := s.ByHash("abc"); !ok {
		t.Fatal("hash lookup failed")
	}

	s2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s2.GetKey(rec.Key)
	if !ok || got.Dest != rec.Dest {
		t.Fatalf("reload failed: %+v", got)
	}
}
