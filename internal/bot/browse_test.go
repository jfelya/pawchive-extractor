package bot

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
	"pawchive-extractor/internal/resolve"
)

func newBrowseRouter(t *testing.T) (*Router, *queue.Queue, *fakeEngine) {
	t.Helper()
	q, err := queue.Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	var posts []pawchive.PostSummary
	for i := 1; i <= 10; i++ {
		posts = append(posts, pawchive.PostSummary{
			ID: string(rune('0' + i)), Service: "patreon", User: "123",
			Title: "Post " + string(rune('0'+i)),
		})
	}
	eng := &fakeEngine{
		name:     "Tester",
		posts:    posts,
		creators: sampleCreators(),
		post: &pawchive.Post{
			ID: "1", Service: "patreon", User: "123", Title: "Post 1", Published: "2026-01-02",
			File:        pawchive.File{Name: "a.jpg", Path: "/data/aaa.jpg"},
			Attachments: []pawchive.File{{Name: "b.png", Path: "/data/bbb.png"}},
		},
	}
	r := NewRouter(Config{ChatID: 1, UserID: 1, MaxQueue: 10}, q, eng)
	r.SaveCfg = func(Config) error { return nil }
	return r, q, eng
}

func callback(data string) Update {
	return Update{Callback: &CallbackQuery{ID: "cb", From: User{ID: 1}, Data: data}}
}

func TestBrowseCreatorPaginatesOpensAndSelects(t *testing.T) {
	r, q, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/ver https://pawchive.pw/patreon/user/123"))
	if len(rr) != 1 || rr[0].Keyboard == nil {
		t.Fatalf("browse did not start: %+v", rr)
	}
	if !strings.Contains(rr[0].Text, "página 1/2") {
		t.Fatalf("unexpected page text:\n%s", rr[0].Text)
	}
	rr[0].Track(10, false)

	page := r.Handle(context.Background(), callback("p:1"))
	if len(page) != 1 || page[0].Edit != 10 || !strings.Contains(page[0].Text, "página 2/2") {
		t.Fatalf("pagination failed: %+v", page)
	}

	r.Handle(context.Background(), callback("p:0"))
	opened := r.Handle(context.Background(), callback("o:0"))
	if len(opened) != 1 || opened[0].Photo == "" {
		t.Fatalf("post did not open with a preview: %+v", opened)
	}
	if opened[0].Photo != resolve.ThumbnailBase+"/data/aaa.jpg" {
		t.Fatalf("wrong preview URL: %s", opened[0].Photo)
	}
	if !strings.Contains(opened[0].Text, "2 archivos") {
		t.Fatalf("caption missing file count:\n%s", opened[0].Text)
	}
	opened[0].Track(11, true)

	toggled := r.Handle(context.Background(), callback("t:0"))
	if len(toggled) != 1 || toggled[0].CaptionEdit != 11 {
		t.Fatalf("toggle did not edit the caption: %+v", toggled)
	}
	if !strings.Contains(toggled[0].Text, "☑ 01") {
		t.Fatalf("checkbox did not change:\n%s", toggled[0].Text)
	}

	dl := r.Handle(context.Background(), callback("d:sel"))
	if len(dl) != 1 || !strings.Contains(dl[0].Answer, "Encolado (1") {
		t.Fatalf("selected download failed: %+v", dl)
	}
	jobs := q.All()
	if len(jobs) != 1 || len(jobs[0].Paths) != 1 || jobs[0].Paths[0] != "/data/aaa.jpg" {
		t.Fatalf("job paths = %+v", jobs)
	}

	back := r.Handle(context.Background(), callback("b"))
	if len(back) != 1 || back[0].Delete != 11 || back[0].Edit != 10 {
		t.Fatalf("back failed: %+v", back)
	}
}

func TestFilePagingAndSelectionBeyondEight(t *testing.T) {
	r, q, eng := newBrowseRouter(t)
	files := make([]pawchive.File, 12)
	for i := range files {
		files[i] = pawchive.File{Name: fmt.Sprintf("file%02d.jpg", i+1), Path: fmt.Sprintf("/data/f%02d.jpg", i+1)}
	}
	eng.post = &pawchive.Post{
		ID: "1", Service: "patreon", User: "123", Title: "Many files", Published: "2026-01-02",
		File: files[0], Attachments: files[1:],
	}
	opened := r.Handle(context.Background(), msgUpdate(1, 1, "/ver https://pawchive.pw/patreon/user/123/post/1"))
	if len(opened) != 1 || !strings.Contains(opened[0].Text, "página 1/2") {
		t.Fatalf("file paging header missing: %+v", opened)
	}
	opened[0].Track(11, true)

	second := r.Handle(context.Background(), callback("f:1"))
	if len(second) != 1 || !strings.Contains(second[0].Text, "página 2/2") {
		t.Fatalf("second file page not shown: %+v", second)
	}
	toggled := r.Handle(context.Background(), callback("t:8"))
	if len(toggled) != 1 || !strings.Contains(toggled[0].Text, "☑ 09") {
		t.Fatalf("file 9 not selectable: %+v", toggled)
	}
	dl := r.Handle(context.Background(), callback("d:sel"))
	if len(dl) != 1 || !strings.Contains(dl[0].Answer, "Encolado (1") {
		t.Fatalf("selected download failed: %+v", dl)
	}
	jobs := q.All()
	if len(jobs) != 1 || len(jobs[0].Paths) != 1 || jobs[0].Paths[0] != "/data/f09.jpg" {
		t.Fatalf("job paths = %+v", jobs)
	}
}

func TestDownloadAllUsesNilPaths(t *testing.T) {
	r, q, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/ver patreon/123"))
	rr[0].Track(10, false)
	r.Handle(context.Background(), callback("o:0"))
	dl := r.Handle(context.Background(), callback("d:all"))
	if len(dl) != 1 || !strings.Contains(dl[0].Answer, "Encolado (2") {
		t.Fatalf("download all failed: %+v", dl)
	}
	jobs := q.All()
	if len(jobs) != 1 || jobs[0].Paths != nil {
		t.Fatalf("download all should leave Paths nil: %+v", jobs)
	}
}

func TestSearchInsideCreatorUsesTheQuery(t *testing.T) {
	r, _, eng := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/ver patreon/123"))
	rr[0].Track(10, false)
	out := r.Handle(context.Background(), msgUpdate(1, 1, "/buscar gato"))
	if len(out) != 1 || !strings.Contains(out[0].Text, "“gato”") {
		t.Fatalf("search reply = %+v", out)
	}
	if eng.query != "gato" {
		t.Fatalf("creator query not passed to the API: %q", eng.query)
	}
}

func TestArtistsListShowsSeedsAndOpensOne(t *testing.T) {
	r, _, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/artistas"))
	if len(rr) != 1 || rr[0].Keyboard == nil {
		t.Fatalf("artists reply = %+v", rr)
	}
	if !strings.Contains(rr[0].Text, "Top 10") {
		t.Fatalf("missing header:\n%s", rr[0].Text)
	}
	data := ""
	for _, row := range rr[0].Keyboard.Rows {
		for _, b := range row {
			if b.Data == "a:patreon:5043939" && strings.Contains(b.Text, "Lewdua") {
				data = b.Data
			}
		}
	}
	if data == "" {
		t.Fatalf("Lewdua seed missing: %+v", rr[0].Keyboard.Rows)
	}
	out := r.Handle(context.Background(), callback(data))
	if len(out) != 1 || out[0].Keyboard == nil || !strings.Contains(out[0].Text, "página 1/2") {
		t.Fatalf("selecting an artist did not open its posts: %+v", out)
	}
}

func TestArtistSearchFindsSimilarAndOpens(t *testing.T) {
	r, _, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/artista lewdia"))
	if len(rr) != 1 || rr[0].Keyboard == nil {
		t.Fatalf("search reply = %+v", rr)
	}
	if !strings.Contains(rr[0].Text, "Lewdia") {
		t.Fatalf("expected the matching artist:\n%s", rr[0].Text)
	}
	data := ""
	for _, row := range rr[0].Keyboard.Rows {
		for _, b := range row {
			if b.Data == "a:fanbox:44514730" {
				data = b.Data
			}
		}
	}
	if data == "" {
		t.Fatalf("Lewdia button missing: %+v", rr[0].Keyboard.Rows)
	}
	out := r.Handle(context.Background(), callback(data))
	if len(out) != 1 || out[0].Keyboard == nil {
		t.Fatalf("selecting the artist did not open posts: %+v", out)
	}
}

func TestPlainNameSearchesArtists(t *testing.T) {
	r, _, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "maplestar"))
	if len(rr) != 1 || !strings.Contains(rr[0].Text, "Maplestar") {
		t.Fatalf("name not matched:\n%+v", rr)
	}
}

func TestArtistSearchWithoutMatches(t *testing.T) {
	r, _, _ := newBrowseRouter(t)
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/artista zzzzzz"))
	if len(rr) != 1 || !strings.Contains(rr[0].Text, "No encontré") {
		t.Fatalf("expected a no-results reply: %+v", rr)
	}
}

func TestLazyPagingLoadsMorePosts(t *testing.T) {
	q, err := queue.Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeEngine{name: "Big", total: 120}
	for i := 1; i <= 120; i++ {
		eng.posts = append(eng.posts, pawchive.PostSummary{
			ID: fmt.Sprintf("%d", i), Service: "patreon", User: "123",
			Title: fmt.Sprintf("Post %d", i),
		})
	}
	r := NewRouter(Config{ChatID: 1, UserID: 1, MaxQueue: 10}, q, eng)
	r.SaveCfg = func(Config) error { return nil }

	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/ver patreon/123"))
	if !strings.Contains(rr[0].Text, "página 1/15") {
		t.Fatalf("page count did not use the creator total:\n%s", rr[0].Text)
	}
	rr[0].Track(10, false)
	if n := len(r.session(1).Posts); n != 50 {
		t.Fatalf("initial load = %d posts, want one API page", n)
	}

	out := r.Handle(context.Background(), callback("p:7"))
	if len(out) != 1 || !strings.Contains(out[0].Text, "página 8/15") {
		t.Fatalf("lazy page failed: %+v", out)
	}
	if n := len(r.session(1).Posts); n < 64 {
		t.Fatalf("page 8 needs 64 posts loaded, got %d", n)
	}
}
