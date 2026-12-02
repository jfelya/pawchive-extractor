// Package queue keeps the pending download work on disk, one job at a time.
// The queue is written before a job starts, so killing the process never loses
// work: on restart the running job returns to queued.
package queue

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Kind is the shape of the work a job represents.
type Kind string

const (
	// KindPost downloads one post.
	KindPost Kind = "post"
	// KindCreator is expanded into one KindPost job per post of the creator.
	KindCreator Kind = "creator"
)

// Status is the lifecycle of a job.
type Status string

const (
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
	StatusCanceled Status = "canceled"
)

// Stats accumulates the outcome of a job.
type Stats struct {
	Posts      int   `json:"posts"`
	Files      int   `json:"files"`
	New        int   `json:"new"`
	Skipped    int   `json:"skipped"`
	Duplicates int   `json:"duplicates"`
	Failed     int   `json:"failed"`
	Bytes      int64 `json:"bytes"`
}

// Add merges another job's stats into this one.
func (s *Stats) Add(o Stats) {
	s.Posts += o.Posts
	s.Files += o.Files
	s.New += o.New
	s.Skipped += o.Skipped
	s.Duplicates += o.Duplicates
	s.Failed += o.Failed
	s.Bytes += o.Bytes
}

// Job is one queued unit of work.
type Job struct {
	ID         string    `json:"id"`
	Batch      string    `json:"batch"`
	Kind       Kind      `json:"kind"`
	Service    string    `json:"service"`
	User       string    `json:"user"`
	Creator    string    `json:"creator"`
	PostID     string    `json:"post_id"`
	Title      string    `json:"title"`
	Paths      []string  `json:"paths,omitempty"` // nil = every file of the post
	Status     Status    `json:"status"`
	Attempts   int       `json:"attempts"`
	Error      string    `json:"error,omitempty"`
	NotBefore  time.Time `json:"not_before,omitempty"`
	AddedAt    time.Time `json:"added_at"`
	StartedAt  time.Time `json:"started_at,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	Stats      Stats     `json:"stats"`
}

type document struct {
	Version int   `json:"version"`
	Paused  bool  `json:"paused"`
	Jobs    []Job `json:"jobs"`
}

// Queue is a persisted FIFO of jobs.
type Queue struct {
	mu   sync.Mutex
	path string
	doc  document
}

// Open loads the queue, creating an empty one when missing.
func Open(path string) (*Queue, error) {
	q := &Queue{path: path, doc: document{Version: 1}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return q, nil
		}
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &q.doc); err != nil {
			return nil, err
		}
	}
	return q, nil
}

// Add appends jobs and returns their ids. Empty ids are generated.
func (q *Queue) Add(jobs []Job) ([]string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ids := make([]string, 0, len(jobs))
	for _, j := range jobs {
		if j.ID == "" {
			j.ID = newID()
		}
		if j.Batch == "" {
			j.Batch = j.ID
		}
		if j.Status == "" {
			j.Status = StatusQueued
		}
		if j.AddedAt.IsZero() {
			j.AddedAt = time.Now().UTC()
		}
		for q.findLocked(j.ID) >= 0 {
			j.ID = newID()
		}
		q.doc.Jobs = append(q.doc.Jobs, j)
		ids = append(ids, j.ID)
	}
	return ids, q.saveLocked()
}

// Next takes the first queued job, marks it running and persists that before
// returning, so a crash cannot silently drop it.
func (q *Queue) Next() (Job, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.doc.Paused {
		return Job{}, false, nil
	}
	for i := range q.doc.Jobs {
		if q.doc.Jobs[i].Status != StatusQueued {
			continue
		}
		if !q.doc.Jobs[i].NotBefore.IsZero() && q.doc.Jobs[i].NotBefore.After(time.Now()) {
			continue
		}
		q.doc.Jobs[i].Status = StatusRunning
		q.doc.Jobs[i].StartedAt = time.Now().UTC()
		q.doc.Jobs[i].NotBefore = time.Time{}
		q.doc.Jobs[i].Attempts++
		job := q.doc.Jobs[i]
		return job, true, q.saveLocked()
	}
	return Job{}, false, nil
}

// Requeue puts a job back in the queue after a delay, usually to retry a
// transient failure. It keeps its attempt counter.
func (q *Queue) Requeue(id string, after time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.findLocked(id)
	if i < 0 {
		return errors.New("queue: job not found")
	}
	j := &q.doc.Jobs[i]
	j.Status = StatusQueued
	j.Error = ""
	j.StartedAt = time.Time{}
	j.NotBefore = time.Now().Add(after)
	return q.saveLocked()
}

// Finish records the outcome of a job.
func (q *Queue) Finish(id string, st Stats, jobErr error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.findLocked(id)
	if i < 0 {
		return errors.New("queue: job not found")
	}
	j := &q.doc.Jobs[i]
	j.Stats = st
	j.FinishedAt = time.Now().UTC()
	j.NotBefore = time.Time{}
	if jobErr != nil {
		j.Status = StatusFailed
		j.Error = jobErr.Error()
	} else {
		j.Status = StatusDone
		j.Error = ""
	}
	return q.saveLocked()
}

// Pause stops the worker from taking new jobs. The current one finishes.
func (q *Queue) Pause(on bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.doc.Paused = on
	return q.saveLocked()
}

// Paused reports whether the worker is paused.
func (q *Queue) Paused() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.doc.Paused
}

// Cancel removes a queued job. Running and finished jobs are left alone.
func (q *Queue) Cancel(id string) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.findLocked(id)
	if i < 0 || q.doc.Jobs[i].Status != StatusQueued {
		return false, nil
	}
	q.doc.Jobs = append(q.doc.Jobs[:i], q.doc.Jobs[i+1:]...)
	return true, q.saveLocked()
}

// ResetRunning puts every running job back in the queue. It is called once at
// startup: files already downloaded are skipped, so the retry is idempotent.
func (q *Queue) ResetRunning() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for i := range q.doc.Jobs {
		if q.doc.Jobs[i].Status == StatusRunning {
			q.doc.Jobs[i].Status = StatusQueued
			q.doc.Jobs[i].StartedAt = time.Time{}
			q.doc.Jobs[i].NotBefore = time.Time{}
			q.doc.Jobs[i].Error = ""
			n++
		}
	}
	if n > 0 {
		_ = q.saveLocked()
	}
	return n
}

// Get returns a job by id.
func (q *Queue) Get(id string) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.findLocked(id)
	if i < 0 {
		return Job{}, false
	}
	return q.doc.Jobs[i], true
}

// All returns a copy of every job, in queue order.
func (q *Queue) All() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Job, len(q.doc.Jobs))
	copy(out, q.doc.Jobs)
	return out
}

// Batch returns every job of one batch.
func (q *Queue) Batch(batch string) []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []Job
	for _, j := range q.doc.Jobs {
		if j.Batch == batch {
			out = append(out, j)
		}
	}
	return out
}

// BatchPending reports whether any job of the batch is still queued or running.
func (q *Queue) BatchPending(batch string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.doc.Jobs {
		if j.Batch == batch && (j.Status == StatusQueued || j.Status == StatusRunning) {
			return true
		}
	}
	return false
}

// Pending counts queued and running jobs.
func (q *Queue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, j := range q.doc.Jobs {
		if j.Status == StatusQueued || j.Status == StatusRunning {
			n++
		}
	}
	return n
}

// Queued counts jobs waiting to start.
func (q *Queue) Queued() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, j := range q.doc.Jobs {
		if j.Status == StatusQueued {
			n++
		}
	}
	return n
}

// ClearFinished drops done, failed and canceled jobs and returns how many.
func (q *Queue) ClearFinished() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	kept := q.doc.Jobs[:0]
	removed := 0
	for _, j := range q.doc.Jobs {
		if j.Status == StatusDone || j.Status == StatusFailed || j.Status == StatusCanceled {
			removed++
			continue
		}
		kept = append(kept, j)
	}
	q.doc.Jobs = kept
	if removed > 0 {
		_ = q.saveLocked()
	}
	return removed
}

func (q *Queue) findLocked(id string) int {
	for i := range q.doc.Jobs {
		if q.doc.Jobs[i].ID == id {
			return i
		}
	}
	return -1
}

func (q *Queue) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(q.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(q.doc, "", "  ")
	if err != nil {
		return err
	}
	tmp := q.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, q.path)
}

func newID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().UTC().Format("150405.000000")
	}
	return hex.EncodeToString(b[:])
}
