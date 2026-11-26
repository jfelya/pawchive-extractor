package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"pawchive-extractor/internal/resolve"
)

var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

func TestFetchFallsBackToNextCandidate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/full" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	c := New()
	dest := filepath.Join(t.TempDir(), "01 - page.png")
	res, err := c.Fetch(context.Background(), []resolve.Candidate{
		{URL: srv.URL + "/full", Source: resolve.Full, Name: "page.png"},
		{URL: srv.URL + "/preview", Source: resolve.Preview, Name: "page.png"},
	}, dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != resolve.Preview {
		t.Fatalf("want preview fallback, got %s", res.Source)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("file not written: %v", err)
	}
	if len(res.SHA256) != 64 {
		t.Fatalf("bad sha: %q", res.SHA256)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("part file left behind")
	}
}

func TestFetchRejectsHTMLAsImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html>blocked</html>"))
	}))
	defer srv.Close()

	c := New()
	_, err := c.Fetch(context.Background(), []resolve.Candidate{
		{URL: srv.URL, Source: resolve.Full, Name: "page.jpg"},
	}, filepath.Join(t.TempDir(), "x.jpg"), nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchSendsUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	c := New()
	_, err := c.Fetch(context.Background(), []resolve.Candidate{
		{URL: srv.URL, Source: resolve.Full, Name: "page.png"},
	}, filepath.Join(t.TempDir(), "x.png"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotUA == "" {
		t.Fatal("no User-Agent sent: storage servers answer 403")
	}
}

func TestFetchRejectsHTMLForAnyName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html>blocked</html>"))
	}))
	defer srv.Close()

	c := New()
	_, err := c.Fetch(context.Background(), []resolve.Candidate{
		{URL: srv.URL, Source: resolve.Full, Name: "archive.zip"},
	}, filepath.Join(t.TempDir(), "x.zip"), nil)
	if err == nil {
		t.Fatal("HTML must be rejected even for non-image names")
	}
}

func TestSniff(t *testing.T) {
	cases := map[string]string{
		string(pngBytes):           "image",
		"GIF89a....":               "image",
		"RIFF....WEBP":             "image",
		"\x00\x00\x00\x18ftypisom": "video",
		"PK\x03\x04":               "archive",
		"<html>x":                  "html",
		"random":                   "unknown",
	}
	for in, want := range cases {
		if got := Sniff([]byte(in)); got != want {
			t.Errorf("Sniff(%q) = %q, want %q", in, got, want)
		}
	}
}
