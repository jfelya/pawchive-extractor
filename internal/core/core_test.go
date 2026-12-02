package core

import (
	"context"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/disintegration/imaging"

	"pawchive-extractor/internal/download"
	"pawchive-extractor/internal/imageproc"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/resolve"
	"pawchive-extractor/internal/store"
)

func TestParseInput(t *testing.T) {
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
		got := ParseInput(c.in)
		if got["kind"] != c.kind || got["service"] != c.service || got["user"] != c.user || got["post"] != c.post {
			t.Errorf("ParseInput(%q) = %v, want kind=%s service=%s user=%s post=%s", c.in, got, c.kind, c.service, c.user, c.post)
		}
	}
}

func TestParseCreators(t *testing.T) {
	body := `<a href="/patreon/user/3295915" class="user-card " data-id="3295915"
	  data-service="patreon" data-style="background-image: linear-gradient(rgb(0 0 0 / 50%), rgb(0 0 0 / 80%)), url(/banners/patreon/3295915);">
	  <div class="user-card__icon"><img src="/icons/patreon/3295915"></div>
	  <div class="user-card__info"><span class="user-card__service" style="background-color:#fa5742;">Patreon</span>
	  <div class="user-card__name">Maplestar</div></div></a>`
	hits := parseCreators(body)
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
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.DestRoot = dir
	cfg.Remember = false
	if err := c.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "x.webp")
	key := store.PostKey("patreon", "1", "/a/x.png")
	_ = c.IDX.Put(store.Record{Key: key, Service: "patreon", PostID: "1", OrigPath: "/a/x.png", Dest: dest})

	if c.isDownloaded(key) {
		t.Fatal("a record without its file must not count as downloaded")
	}
	if err := os.WriteFile(dest, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !c.isDownloaded(key) {
		t.Fatal("an existing file must count as downloaded")
	}
	cfg.Remember = true
	if err := c.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if !c.isDownloaded(key) {
		t.Fatal("remember must accept a record whose file is gone")
	}
}

type fakeFetcher struct {
	calls int
	data  []byte
}

func (f *fakeFetcher) Fetch(_ context.Context, cands []resolve.Candidate, dest string, progress download.ProgressFunc) (download.Result, error) {
	f.calls++
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return download.Result{}, err
	}
	if err := os.WriteFile(dest, f.data, 0o644); err != nil {
		return download.Result{}, err
	}
	if progress != nil {
		progress(int64(len(f.data)), int64(len(f.data)))
	}
	return download.Result{Path: dest, Source: cands[0].Source, Bytes: int64(len(f.data)), SHA256: "deadbeef", Kind: "image"}, nil
}

func TestFindCreatorsUsesCachedCatalogue(t *testing.T) {
	dir := t.TempDir()
	cache := `{"loadedAt":"` + time.Now().UTC().Format(time.RFC3339) + `","items":[` +
		`{"id":"5043939","name":"Lewdua","public_id":"lewdua","service":"patreon","favorited":3062},` +
		`{"id":"44514730","name":"Lewdia","public_id":"lewdia","service":"fanbox","favorited":3}]}`
	if err := os.WriteFile(filepath.Join(dir, "creators-cache.json"), []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := c.FindCreators(context.Background(), "lewdia", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) < 2 || hits[0].Name != "Lewdia" || hits[0].User != "44514730" {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[1].Name != "Lewdua" {
		t.Fatalf("similar name missing: %+v", hits)
	}
}

func TestDownloadPostConvertsSkipsAndEmits(t *testing.T) {
	dir := t.TempDir()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/post/9") {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"id":"9","user":"123","service":"patreon","title":"Hello","published":"2026-01-02",
			"content":"","file":{"name":"a.png","path":"/data/abc.png"}}`)
	}))
	defer api.Close()

	png := filepath.Join(dir, "src.png")
	if err := imaging.Save(imaging.New(300, 200, color.NRGBA{R: 10, G: 120, B: 200, A: 255}), png); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(png)
	if err != nil {
		t.Fatal(err)
	}

	c, err := Open(filepath.Join(dir, "cfg"))
	if err != nil {
		t.Fatal(err)
	}
	c.API = pawchive.NewWithBase(api.URL)
	f := &fakeFetcher{data: data}
	c.DL = f
	cfg := DefaultConfig()
	cfg.DestRoot = filepath.Join(dir, "out")
	cfg.Concurrency = 1
	cfg.MaxSide = 200
	if err := c.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	var files []Event
	var postTotal int64
	c.SetEventSink(func(e Event) {
		if e.Type == "post" {
			postTotal = e.Total
		}
		if e.Type == "file" {
			files = append(files, e)
		}
	})

	req := Request{Service: "patreon", User: "123", Creator: "Tester", PostID: "9", AllowPreview: true}
	res, err := c.DownloadPost(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Status != "downloaded" {
		t.Fatalf("results = %+v", res)
	}
	if !strings.HasSuffix(strings.ToLower(res[0].Path), ".webp") {
		t.Fatalf("expected a WebP output, got %q", res[0].Path)
	}
	if _, err := os.Stat(res[0].Path); err != nil {
		t.Fatalf("converted file missing: %v", err)
	}
	if f.calls != 1 {
		t.Fatalf("fetch calls = %d", f.calls)
	}
	if c.IndexCount() != 1 {
		t.Fatalf("index count = %d", c.IndexCount())
	}
	if len(files) != 1 {
		t.Fatalf("expected one file event, got %d", len(files))
	}
	if postTotal != 1 {
		t.Fatalf("post event total = %d", postTotal)
	}
	rec, ok := c.IDX.GetKey(store.PostKey("patreon", "9", "/data/abc.png"))
	if !ok {
		t.Fatal("record missing")
	}
	st, err := os.Stat(res[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Bytes != st.Size() {
		t.Fatalf("index bytes = %d, file size = %d", rec.Bytes, st.Size())
	}

	res, err = c.DownloadPost(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Status != "skipped" {
		t.Fatalf("second run = %+v", res)
	}
	if f.calls != 1 {
		t.Fatalf("a remembered file was fetched again")
	}
}
