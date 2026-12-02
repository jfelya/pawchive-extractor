package bot

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
)

// Notifier delivers bot messages (implemented by Client).
type Notifier interface {
	Send(ctx context.Context, chatID int64, text string) (int, error)
	Edit(ctx context.Context, chatID int64, msgID int, text string) error
}

// Worker runs queued jobs one at a time and reports progress.
type Worker struct {
	Q        *queue.Queue
	E        Engine
	N        Notifier
	ChatFn   func() int64
	Every    time.Duration
	MaxPosts int
	Log      *Logger

	mu         sync.Mutex
	snap       Snapshot
	active     string
	activeMsg  int
	lastEdit   time.Time
	mutedUntil time.Time
	detail     string
}

// NewWorker builds a worker. ChatFn is read at send time so pairing after
// startup still delivers to the right chat.
func NewWorker(q *queue.Queue, e Engine, n Notifier, chat func() int64, every time.Duration, log *Logger) *Worker {
	if every <= 0 {
		every = 5 * time.Second
	}
	return &Worker{Q: q, E: e, N: n, ChatFn: chat, Every: every, Log: log}
}

func (w *Worker) chatID() int64 {
	if w.ChatFn == nil {
		return 0
	}
	return w.ChatFn()
}

// Run processes the queue until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	go w.tick(ctx)
	for ctx.Err() == nil {
		if w.chatID() == 0 {
			// Not paired yet: nothing may run, or its messages have nowhere to go.
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		if w.Q.Paused() {
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		job, ok, err := w.Q.Next()
		if err != nil {
			w.logf("queue next: %v", err)
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		if !ok {
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		w.process(ctx, job)
	}
}

func (w *Worker) tick(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.flush(ctx)
		}
	}
}

func (w *Worker) process(ctx context.Context, job queue.Job) {
	// The app may have changed config.json while the bot was idle.
	if err := w.E.LoadConfig(); err != nil {
		w.logf("config reload: %v", err)
	}
	w.begin(job)
	switch job.Kind {
	case queue.KindCreator:
		w.expand(ctx, job)
	case queue.KindPost:
		w.download(ctx, job)
	default:
		_ = w.Q.Finish(job.ID, queue.Stats{}, fmt.Errorf("unknown job kind %q", job.Kind))
	}
}

func (w *Worker) begin(job queue.Job) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.active != job.Batch {
		w.active = job.Batch
		w.activeMsg = 0
		w.snap = Snapshot{Creator: job.Creator, PostsTotal: 1}
		w.lastEdit = time.Time{}
	}
	w.snap.Running = true
	w.snap.Paused = false
	w.snap.Creator = job.Creator
	w.snap.File = ""
	w.snap.FilesDone = 0
	w.snap.Percent = 0
}

func (w *Worker) expand(ctx context.Context, job queue.Job) {
	posts, err := w.allPosts(ctx, job.Service, job.User)
	if err != nil {
		_ = w.Q.Finish(job.ID, queue.Stats{}, err)
		w.logf("expand %s/%s: %v", job.Service, job.User, err)
		w.maybeSummary(ctx, job.Batch)
		return
	}
	jobs := make([]queue.Job, 0, len(posts))
	existing := map[string]bool{}
	for _, j := range w.Q.Batch(job.Batch) {
		if j.Kind == queue.KindPost {
			existing[j.PostID] = true
		}
	}
	for _, p := range posts {
		if existing[p.ID] {
			continue // already queued or done after an interrupted expansion
		}
		title := p.Title
		if title == "" {
			title = "post " + p.ID
		}
		jobs = append(jobs, queue.Job{
			Batch: job.Batch, Kind: queue.KindPost,
			Service: job.Service, User: job.User, Creator: job.Creator,
			PostID: p.ID, Title: title,
		})
	}
	if len(jobs) > 0 {
		if _, err := w.Q.Add(jobs); err != nil {
			_ = w.Q.Finish(job.ID, queue.Stats{}, err)
			w.maybeSummary(ctx, job.Batch)
			return
		}
	}
	_ = w.Q.Finish(job.ID, queue.Stats{}, nil)
	w.mu.Lock()
	w.snap.PostsTotal = len(jobs)
	w.mu.Unlock()
	w.logf("expanded %s to %d posts", job.Creator, len(jobs))
	if len(jobs) == 0 {
		w.maybeSummary(ctx, job.Batch)
	}
}

func (w *Worker) allPosts(ctx context.Context, service, user string) ([]pawchive.PostSummary, error) {
	const capPosts = 2000
	var out []pawchive.PostSummary
	for offset := 0; offset < capPosts; offset += pawchive.PageSize {
		posts, err := w.E.ListPosts(ctx, service, user, offset, "")
		if err != nil {
			return nil, err
		}
		out = append(out, posts...)
		if len(posts) < pawchive.PageSize {
			break
		}
	}
	if len(out) > capPosts {
		out = out[:capPosts]
	}
	if w.MaxPosts > 0 && len(out) > w.MaxPosts {
		out = out[:w.MaxPosts]
	}
	return out, nil
}

func (w *Worker) download(ctx context.Context, job queue.Job) {
	w.mu.Lock()
	w.snap.Post = job.Title
	w.snap.FilesDone = 0
	w.snap.Percent = 0
	w.mu.Unlock()

	results, err := w.E.DownloadPost(ctx, core.Request{
		Service: job.Service, User: job.User, Creator: job.Creator,
		PostID: job.PostID, Paths: job.Paths, AllowPreview: true,
	})
	if err != nil && job.Attempts < 2 {
		if rerr := w.Q.Requeue(job.ID, 30*time.Second); rerr == nil {
			w.logf("post %s attempt %d failed, retrying in 30s: %v", job.PostID, job.Attempts, err)
			return
		}
	}
	st := tally(results)
	if err != nil {
		st.Failed++
	}
	fErr := error(nil)
	if err != nil {
		fErr = err
	}
	if qerr := w.Q.Finish(job.ID, st, fErr); qerr != nil {
		w.logf("queue finish: %v", qerr)
	}

	w.mu.Lock()
	w.snap.PostsDone++
	w.snap.FilesDone = 0
	w.snap.File = ""
	w.snap.Percent = 0
	w.snap.Failures += st.Failed
	w.mu.Unlock()

	w.logf("post %s: files=%d new=%d skipped=%d duplicates=%d failed=%d err=%v",
		job.PostID, st.Files, st.New, st.Skipped, st.Duplicates, st.Failed, err)
	w.maybeSummary(ctx, job.Batch)
}

func (w *Worker) maybeSummary(ctx context.Context, batch string) {
	if w.Q.BatchPending(batch) {
		return
	}
	jobs := w.Q.Batch(batch)
	var st queue.Stats
	posts := 0
	creator := ""
	for _, j := range jobs {
		if creator == "" {
			creator = j.Creator
		}
		if j.Kind == queue.KindPost {
			posts++
			st.Add(j.Stats)
		} else if j.Status == queue.StatusFailed {
			st.Failed++
		}
	}
	view := StatsView{Files: st.Files, New: st.New, Skipped: st.Skipped, Duplicates: st.Duplicates, Failed: st.Failed, Bytes: st.Bytes}
	text := SummaryText(creator, posts, view)

	w.mu.Lock()
	w.detail = buildDetail(jobs)
	msgID := w.activeMsg
	w.active = ""
	w.activeMsg = 0
	w.snap.Running = false
	w.snap.Post = ""
	w.snap.File = ""
	muted := time.Now().Before(w.mutedUntil)
	w.mu.Unlock()

	if muted {
		w.logf("summary muted for %s", creator)
		return
	}
	if msgID > 0 {
		if err := w.N.Edit(ctx, w.chatID(), msgID, text); err == nil {
			return
		}
	}
	if _, err := w.N.Send(ctx, w.chatID(), text); err != nil {
		w.logf("summary send: %v", err)
	}
}

func (w *Worker) flush(ctx context.Context) {
	w.mu.Lock()
	if w.active == "" || time.Now().Before(w.mutedUntil) {
		w.mu.Unlock()
		return
	}
	if !w.lastEdit.IsZero() && time.Since(w.lastEdit) < w.Every {
		w.mu.Unlock()
		return
	}
	text := ProgressText(w.snap, w.Q.Queued())
	msgID := w.activeMsg
	w.lastEdit = time.Now()
	w.mu.Unlock()

	if msgID == 0 {
		id, err := w.N.Send(ctx, w.chatID(), text)
		if err != nil {
			w.logf("progress send: %v", err)
			return
		}
		w.mu.Lock()
		if w.active != "" && w.activeMsg == 0 {
			w.activeMsg = id
		}
		w.mu.Unlock()
		return
	}
	if err := w.N.Edit(ctx, w.chatID(), msgID, text); err != nil {
		w.logf("progress edit: %v", err)
	}
}

// OnEvent receives core progress events.
func (w *Worker) OnEvent(e core.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch e.Type {
	case "post":
		w.snap.FilesTotal = int(e.Total)
		w.snap.FilesDone = 0
		w.snap.Percent = 0
		w.snap.File = ""
	case "progress":
		if e.Total > 0 {
			w.snap.Percent = int(e.Written * 100 / e.Total)
		}
		if e.Name != "" {
			w.snap.File = e.Name
		}
	case "file":
		w.snap.FilesDone++
		w.snap.Percent = 0
		if e.File != nil {
			w.snap.File = e.File.Name
		}
	}
}

// Status returns a copy of the current snapshot.
func (w *Worker) Status() Snapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.snap
	s.Paused = w.Q.Paused()
	return s
}

// Detail returns the per-post breakdown of the last finished batch.
func (w *Worker) Detail() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.detail
}

// Mute suppresses progress and summaries for d.
func (w *Worker) Mute(d time.Duration) {
	w.mu.Lock()
	w.mutedUntil = time.Now().Add(d)
	w.mu.Unlock()
}

func (w *Worker) logf(format string, args ...any) {
	if w.Log != nil {
		w.Log.Printf(format, args...)
	}
}

func tally(results []core.FileResult) queue.Stats {
	st := queue.Stats{Posts: 1, Files: len(results)}
	for _, r := range results {
		switch r.Status {
		case "downloaded":
			st.New++
		case "duplicate":
			st.Duplicates++
		case "skipped":
			st.Skipped++
		case "preview-only", "error":
			st.Failed++
		}
		st.Bytes += r.Bytes
	}
	return st
}

func buildDetail(jobs []queue.Job) string {
	var b strings.Builder
	b.WriteString("Último lote:\n")
	lines := 0
	for _, j := range jobs {
		if j.Kind != queue.KindPost {
			if j.Status == queue.StatusFailed && j.Error != "" {
				fmt.Fprintf(&b, "• Lote de creador — %s\n", truncate(j.Error, 80))
				lines++
			}
			continue
		}
		if lines == 30 {
			b.WriteString("…\n")
			break
		}
		label := j.Title
		if label == "" {
			label = "post " + j.PostID
		}
		fmt.Fprintf(&b, "• %s — archivos %d, fallos %d", label, j.Stats.Files, j.Stats.Failed)
		if j.Status == queue.StatusFailed && j.Error != "" {
			fmt.Fprintf(&b, " (%s)", truncate(j.Error, 80))
		}
		b.WriteString("\n")
		lines++
	}
	if lines == 0 {
		return ""
	}
	return strings.TrimRight(b.String(), "\n")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
