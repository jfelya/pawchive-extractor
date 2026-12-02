package bot

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
)

type fakeEngine struct {
	total    int
	name     string
	posts    []pawchive.PostSummary
	post     *pawchive.Post
	creators []pawchive.Creator
	query    string
}

func (f *fakeEngine) Config() core.Config { return core.DefaultConfig() }
func (f *fakeEngine) LoadConfig() error   { return nil }
func (f *fakeEngine) CreatorName(context.Context, string, string) string {
	return f.name
}
func (f *fakeEngine) CreatorTotal(context.Context, string, string) int { return f.total }
func (f *fakeEngine) TopCreators(context.Context, int) ([]core.CreatorHit, error) {
	return []core.CreatorHit{
		{Service: "patreon", User: "5043939", Name: "Lewdua", ServiceLabel: "Patreon"},
		{Service: "fanbox", User: "59261102", Name: "EggCandy", ServiceLabel: "Fanbox"},
		{Service: "patreon", User: "79018763", Name: "AlexTheAnteater", ServiceLabel: "Patreon"},
	}, nil
}
func (f *fakeEngine) FindCreators(_ context.Context, q string, limit int) ([]core.CreatorHit, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []core.CreatorHit
	for _, c := range f.creators {
		name := strings.ToLower(c.Name + " " + c.PublicID)
		if q == "" || strings.Contains(name, q) {
			out = append(out, core.CreatorHit{
				Service: c.Service, User: c.ID, Name: c.Name,
				ServiceLabel: "Patreon",
			})
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func sampleCreators() []pawchive.Creator {
	return []pawchive.Creator{
		{ID: "5043939", Name: "Lewdua", PublicID: "lewdua", Service: "patreon", Favorited: 3062},
		{ID: "44514730", Name: "Lewdia", PublicID: "lewdia", Service: "fanbox", Favorited: 3},
		{ID: "59261102", Name: "EggCandy", PublicID: "eggcandy", Service: "fanbox", Favorited: 4333},
		{ID: "3295915", Name: "Maplestar", PublicID: "maplestar", Service: "patreon", Favorited: 2000},
		{ID: "79018763", Name: "AlexTheAnteater", PublicID: "alextheanteater", Service: "patreon", Favorited: 318},
	}
}
func (f *fakeEngine) ListPosts(_ context.Context, _, _ string, offset int, query string) ([]pawchive.PostSummary, error) {
	f.query = query
	if offset >= len(f.posts) {
		return nil, nil
	}
	end := offset + pawchive.PageSize
	if end > len(f.posts) {
		end = len(f.posts)
	}
	return f.posts[offset:end], nil
}
func (f *fakeEngine) SearchPosts(context.Context, string, int) ([]pawchive.PostSummary, error) {
	return f.posts, nil
}
func (f *fakeEngine) GetPost(_ context.Context, _, _, id string) (*pawchive.Post, error) {
	if f.post == nil || f.post.ID != id {
		return nil, errNoPost
	}
	return f.post, nil
}
func (f *fakeEngine) DownloadPost(context.Context, core.Request) ([]core.FileResult, error) {
	return nil, nil
}

var errNoPost = errors.New("no post")

func newRouter(t *testing.T, cfg Config) (*Router, *queue.Queue) {
	t.Helper()
	q, err := queue.Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.PairingCode = "ABCD"
	r := NewRouter(cfg, q, &fakeEngine{total: 7, name: "Tester"})
	r.SaveCfg = func(Config) error { return nil }
	return r, q
}

func msgUpdate(chat, user int64, text string) Update {
	return Update{Message: &Message{ID: 1, From: &User{ID: user}, Chat: Chat{ID: chat}, Text: text}}
}

func TestForeignChatIsIgnored(t *testing.T) {
	r, q := newRouter(t, Config{ChatID: 100, UserID: 100, MaxQueue: 10})
	replies := r.Handle(context.Background(), msgUpdate(999, 999, "https://pawchive.pw/patreon/user/1/post/2"))
	if len(replies) != 0 {
		t.Fatalf("foreign chat got replies: %+v", replies)
	}
	if q.Pending() != 0 {
		t.Fatal("foreign chat enqueued work")
	}
}

func TestUnpairedChatNeedsTheCode(t *testing.T) {
	r, _ := newRouter(t, Config{MaxQueue: 10})
	if rr := r.Handle(context.Background(), msgUpdate(55, 55, "/ayuda")); len(rr) != 1 || r.Cfg.ChatID != 0 {
		t.Fatalf("non-start message paired: %+v", rr)
	}
	rr := r.Handle(context.Background(), msgUpdate(55, 55, "/start"))
	if len(rr) != 1 || r.Cfg.ChatID != 55 || r.Cfg.UserID != 55 {
		t.Fatalf("first /start did not pair: %+v", rr)
	}
	if r.Cfg.PairingCode != "" {
		t.Fatal("pairing code was not cleared")
	}
	// Another chat is ignored from now on.
	if rr := r.Handle(context.Background(), msgUpdate(99, 99, "/start")); len(rr) != 0 {
		t.Fatalf("foreign chat got replies after pairing: %+v", rr)
	}
}

func TestPairingAcceptsTheCodeAlone(t *testing.T) {
	r, _ := newRouter(t, Config{MaxQueue: 10})
	rr := r.Handle(context.Background(), msgUpdate(77, 77, "abcd"))
	if len(rr) != 1 || r.Cfg.ChatID != 77 {
		t.Fatalf("code alone did not pair: %+v", rr)
	}
}

func TestPostLinkEnqueues(t *testing.T) {
	r, q := newRouter(t, Config{ChatID: 1, UserID: 1, MaxQueue: 10})
	replies := r.Handle(context.Background(), msgUpdate(1, 1, "https://pawchive.pw/patreon/user/123/post/456"))
	if len(replies) != 1 {
		t.Fatalf("replies = %+v", replies)
	}
	jobs := q.All()
	if len(jobs) != 1 || jobs[0].Kind != queue.KindPost || jobs[0].PostID != "456" {
		t.Fatalf("jobs = %+v", jobs)
	}
	if jobs[0].Creator != "Tester" {
		t.Fatalf("creator not resolved: %+v", jobs[0])
	}
}

func TestCreatorNeedsConfirmation(t *testing.T) {
	r, q := newRouter(t, Config{ChatID: 1, UserID: 1, MaxQueue: 10})
	replies := r.Handle(context.Background(), msgUpdate(1, 1, "https://pawchive.pw/patreon/user/123"))
	if len(replies) != 1 || replies[0].Keyboard == nil {
		t.Fatalf("expected a confirmation keyboard, got %+v", replies)
	}
	if q.Pending() != 0 {
		t.Fatal("creator queued before confirmation")
	}
	data := replies[0].Keyboard.Rows[0][0].Data
	cb := &CallbackQuery{ID: "cb", From: User{ID: 1}, Data: data}
	out := r.Handle(context.Background(), Update{Callback: cb})
	if len(out) != 1 || out[0].Answer == "" {
		t.Fatalf("callback = %+v", out)
	}
	jobs := q.All()
	if len(jobs) != 1 || jobs[0].Kind != queue.KindCreator {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestPauseAndQueueLimit(t *testing.T) {
	r, q := newRouter(t, Config{ChatID: 1, UserID: 1, MaxQueue: 1})
	r.Handle(context.Background(), msgUpdate(1, 1, "https://pawchive.pw/patreon/user/123/post/1"))
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "https://pawchive.pw/patreon/user/123/post/2"))
	if len(rr) != 1 || q.Pending() != 1 {
		t.Fatalf("queue limit not enforced: %+v pending=%d", rr, q.Pending())
	}
	r.Handle(context.Background(), msgUpdate(1, 1, "/pausa"))
	if !q.Paused() {
		t.Fatal("pause did not apply")
	}
	id := q.All()[0].ID
	r.Handle(context.Background(), msgUpdate(1, 1, "/cancelar "+id))
	if q.Pending() != 0 {
		t.Fatal("cancel did not remove the queued job")
	}
}

func TestStatusTextIsTruthful(t *testing.T) {
	r, _ := newRouter(t, Config{ChatID: 1, UserID: 1, MaxQueue: 10})
	r.Status = func() Snapshot {
		return Snapshot{Running: true, Creator: "Lewdua", PostsDone: 2, PostsTotal: 10, File: "01.webp", Percent: 40}
	}
	rr := r.Handle(context.Background(), msgUpdate(1, 1, "/estado"))
	if len(rr) != 1 {
		t.Fatalf("replies = %+v", rr)
	}
	text := rr[0].Text
	for _, want := range []string{"Lewdua", "post 3/10", "40%", "PC:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("status missing %q:\n%s", want, text)
		}
	}
}
