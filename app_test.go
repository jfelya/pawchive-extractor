package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"

	"pawchive-extractor/internal/imageproc"
	"pawchive-extractor/internal/store"
)

func TestParseInput(t *testing.T) {
	a := &App{}
	cases := []struct{ in, kind, service, user, post string }{
		{"https://pawchive.pw/patreon/user/79018763", "creator", "patreon", "79018763", ""},
		{"https://pawchive.pw/patreon/user/79018763?o=850", "creator", "patreon", "79018763", ""},
		{"https://pawchive.pw/fanbox/user/59261102/", "creator", "fanbox", "59261102", ""},
		{"https://pawchive.pw/patreon/user/79018763/post/173116567", "post", "patreon", "79018763", "173116567"},
		{"pawchive.pw/patreon/user/5043939", "creator", "patreon", "5043939", ""},
		{"patreon/79018763", "creator", "patreon", "79018763", ""},
		{"patreon/user/79018763", "creator", "patreon", "79018763", ""},
		{"https://pawchive.pw/patreon/5043939", "creator", "patreon", "5043939", ""},
		{"maplestar", "query", "", "", ""},
	}
	for _, c := range cases {
		got := a.ParseInput(c.in)
		if got["kind"] != c.kind || got["service"] != c.service || got["user"] != c.user || got["post"] != c.post {
			t.Errorf("ParseInput(%q) = %v, want kind=%s service=%s user=%s post=%s", c.in, got, c.kind, c.service, c.user, c.post)
		}
	}
}

func TestParseCreators(t *testing.T) {
	html := `<a href="/patreon/user/3295915" class="user-card " data-id="3295915"
	  data-service="patreon" data-style="background-image: linear-gradient(rgb(0 0 0 / 50%), rgb(0 0 0 / 80%)), url(/banners/patreon/3295915);">
	  <div class="user-card__icon"><img src="/icons/patreon/3295915"></div>
	  <div class="user-card__info"><span class="user-card__service" style="background-color:#fa5742;">Patreon</span>
	  <div class="user-card__name">Maplestar</div></div></a>`
	hits := parseCreators(html)
	if len(hits) != 1 {
		t.Fatalf("got %d hits", len(hits))
	}
	h := hits[0]
	if h.Name != "Maplestar" || h.Service != "patreon" || h.User != "3295915" {
		t.Fatalf("unexpected hit: %+v", h)
	}
	if h.ServiceLabel != "Patreon" || h.BannerURL == "" {
		t.Fatalf("missing metadata: %+v", h)
	}
}

func TestEncodeBestSizeGuard(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.png")
	img := imaging.New(400, 500, color.NRGBA{R: 200, G: 120, B: 80, A: 255})
	if err := imaging.Save(img, src); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out.webp")
	opts := imageproc.DefaultOptions()
	opts.Quality = 99

	out, err := encodeBest(src, dst, opts, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("WebP output is mandatory even when larger")
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("webp missing")
	}

	out, err = encodeBest(src, dst, opts, true, 50<<20)
	if err != nil || out == nil {
		t.Fatalf("expected a conversion, got out=%v err=%v", out, err)
	}
}

func TestIsDownloadedRequiresFileOnDisk(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{idx: s}
	dest := filepath.Join(dir, "x.webp")
	key := store.PostKey("patreon", "1", "/a/x.png")
	_ = s.Put(store.Record{Key: key, Service: "patreon", PostID: "1", OrigPath: "/a/x.png", Dest: dest, SHA256: "abc"})

	if a.isDownloaded(key) {
		t.Fatal("a record without its file must not count as downloaded")
	}
	if err := os.WriteFile(dest, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.isDownloaded(key) {
		t.Fatal("an existing file must count as downloaded")
	}
}
