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

// Two processes (and two Store values) write the same index. The second writer
// must re-read the file before saving, or it would drop the first one's record.
func TestWritersMergeInsteadOfClobbering(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.json")
	app, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	a := Record{Key: PostKey("patreon", "1", "/a.png"), Service: "patreon", PostID: "1", User: "2", OrigPath: "/a.png", Dest: `C:\x\a.webp`}
	b := Record{Key: PostKey("patreon", "2", "/b.png"), Service: "patreon", PostID: "2", User: "2", OrigPath: "/b.png", Dest: `C:\x\b.webp`}
	if err := app.Put(a); err != nil {
		t.Fatal(err)
	}
	if err := bot.Put(b); err != nil {
		t.Fatal(err)
	}

	check, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := check.GetKey(a.Key); !ok {
		t.Fatal("app record was lost when the bot wrote")
	}
	if _, ok := check.GetKey(b.Key); !ok {
		t.Fatal("bot record missing")
	}
}

func TestReloadPicksUpOtherWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "index.json")
	app, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	rec := Record{Key: PostKey("fanbox", "9", "/n.png"), Service: "fanbox", PostID: "9", User: "7", OrigPath: "/n.png", Dest: `C:\x\n.webp`}
	if err := bot.Put(rec); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.GetKey(rec.Key); ok {
		t.Fatal("test needs a stale app store")
	}
	if err := app.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, ok := app.GetKey(rec.Key); !ok {
		t.Fatal("Reload did not read the other writer's record")
	}
}
