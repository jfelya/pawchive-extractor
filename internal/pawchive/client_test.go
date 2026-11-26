package pawchive

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUserPostsBuildsQuery(t *testing.T) {
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"1","user":"5043939","service":"patreon","title":"Natasha","has_full":true}]`))
	}))
	defer srv.Close()

	c := NewWithBase(srv.URL)
	c.Limiter = NewLimiter(1000, 10)
	posts, err := c.UserPosts(context.Background(), "patreon", "5043939", 100, "Natasha")
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].Title != "Natasha" || !posts[0].HasFull {
		t.Fatalf("unexpected posts: %+v", posts)
	}
	if gotPath != "/api/v1/patreon/user/5043939" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotQuery != "o=100&q=Natasha" {
		t.Fatalf("query = %q", gotQuery)
	}
}

func TestPostParsesFiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"id":"173116567","user":"79018763","service":"patreon","title":"T",
			"file":{"name":"Page 266.png","path":"/202/3c/a.png","server":"https://n4.pawchive.pw"},
			"attachments":[{"name":"p2.png","path":"/203/3c/b.png","server":"https://n4.pawchive.pw"}],
			"has_full":true
		}`))
	}))
	defer srv.Close()

	c := NewWithBase(srv.URL)
	c.Limiter = NewLimiter(1000, 10)
	p, err := c.Post(context.Background(), "patreon", "79018763", "173116567")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Files()) != 2 {
		t.Fatalf("want 2 files, got %d", len(p.Files()))
	}
	if p.Files()[0].Name != "Page 266.png" {
		t.Fatalf("main file missing: %+v", p.Files())
	}
}

func TestHTTPErrorNoRetryOn404(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.NotFound(w, r)
	}))
	defer srv.Close()

	c := NewWithBase(srv.URL)
	c.Limiter = NewLimiter(1000, 10)
	c.MaxRetries = 3
	_, err := c.Post(context.Background(), "patreon", "1", "2")
	if err == nil {
		t.Fatal("expected error")
	}
	he, ok := err.(*HTTPError)
	if !ok || he.StatusCode != 404 {
		t.Fatalf("expected HTTPError 404, got %T %v", err, err)
	}
	if calls != 1 {
		t.Fatalf("404 must not be retried, calls = %d", calls)
	}
}

func TestLimiterWaits(t *testing.T) {
	l := NewLimiter(1000, 1)
	for i := 0; i < 3; i++ {
		if err := l.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}
