package queue

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var errTest = errors.New("boom")

func newQueue(t *testing.T) (*Queue, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return q, p
}

func TestAddNextFinishSurvivesRestart(t *testing.T) {
	q, p := newQueue(t)
	jobs := []Job{
		{Batch: "b1", Kind: KindPost, Service: "patreon", User: "1", PostID: "9", Title: "One"},
		{Batch: "b1", Kind: KindPost, Service: "patreon", User: "1", PostID: "10", Title: "Two"},
	}
	if _, err := q.Add(jobs); err != nil {
		t.Fatal(err)
	}
	if q.Pending() != 2 {
		t.Fatalf("pending = %d", q.Pending())
	}

	first, ok, err := q.Next()
	if err != nil || !ok {
		t.Fatalf("next: ok=%v err=%v", ok, err)
	}
	if first.PostID != "9" || first.Status != StatusRunning {
		t.Fatalf("unexpected job: %+v", first)
	}

	// The queue is written before the job starts, so a crash loses nothing.
	reopened, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.Get(first.ID)
	if !ok || got.Status != StatusRunning {
		t.Fatalf("running state not persisted: %+v", got)
	}
	if n := reopened.ResetRunning(); n != 1 {
		t.Fatalf("reset count = %d", n)
	}
	if job, _ := reopened.Get(first.ID); job.Status != StatusQueued {
		t.Fatalf("status after reset = %s", job.Status)
	}

	if err := q.Finish(first.ID, Stats{Posts: 1, Files: 3, New: 3, Bytes: 100}, nil); err != nil {
		t.Fatal(err)
	}
	done, _ := q.Get(first.ID)
	if done.Status != StatusDone || done.Stats.New != 3 {
		t.Fatalf("unexpected finished job: %+v", done)
	}
	if q.Pending() != 1 {
		t.Fatalf("pending after finish = %d", q.Pending())
	}
}

func TestFinishWithErrorMarksFailed(t *testing.T) {
	q, _ := newQueue(t)
	ids, err := q.Add([]Job{{Batch: "b", Kind: KindPost, Service: "fanbox", User: "2", PostID: "5"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Next(); err != nil {
		t.Fatal(err)
	}
	if err := q.Finish(ids[0], Stats{}, errTest); err != nil {
		t.Fatal(err)
	}
	job, _ := q.Get(ids[0])
	if job.Status != StatusFailed || job.Error != "boom" {
		t.Fatalf("unexpected job: %+v", job)
	}
}

func TestCancelOnlyRemovesQueued(t *testing.T) {
	q, _ := newQueue(t)
	ids, err := q.Add([]Job{
		{Batch: "b", Kind: KindPost, Service: "patreon", User: "1", PostID: "1"},
		{Batch: "b", Kind: KindPost, Service: "patreon", User: "1", PostID: "2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Next(); err != nil {
		t.Fatal(err)
	}
	if ok, err := q.Cancel(ids[0]); err != nil || ok {
		t.Fatalf("running job must not cancel: ok=%v err=%v", ok, err)
	}
	if ok, err := q.Cancel(ids[1]); err != nil || !ok {
		t.Fatalf("queued job should cancel: ok=%v err=%v", ok, err)
	}
	if q.Queued() != 0 {
		t.Fatalf("queued = %d", q.Queued())
	}
}

func TestPausePersistsAndBatchPending(t *testing.T) {
	q, p := newQueue(t)
	_, err := q.Add([]Job{
		{Batch: "x", Kind: KindPost, Service: "patreon", User: "1", PostID: "1"},
		{Batch: "y", Kind: KindPost, Service: "patreon", User: "1", PostID: "2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Pause(true); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.Paused() {
		t.Fatal("pause did not persist")
	}
	if !reopened.BatchPending("x") || reopened.BatchPending("z") {
		t.Fatal("BatchPending is wrong")
	}
	if n := reopened.ClearFinished(); n != 0 {
		t.Fatalf("cleared %d unfinished jobs", n)
	}
}

func TestRequeueDelaysTheRetry(t *testing.T) {
	q, _ := newQueue(t)
	ids, err := q.Add([]Job{{Batch: "b", Kind: KindPost, Service: "patreon", User: "1", PostID: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := q.Next(); !ok {
		t.Fatal("job did not start")
	}
	if err := q.Requeue(ids[0], 40*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := q.Next(); ok {
		t.Fatal("a delayed job must not start early")
	}
	time.Sleep(60 * time.Millisecond)
	job, ok, err := q.Next()
	if err != nil || !ok {
		t.Fatalf("retry did not become ready: ok=%v err=%v", ok, err)
	}
	if job.ID != ids[0] || job.Attempts != 2 {
		t.Fatalf("unexpected retry: %+v", job)
	}
}
