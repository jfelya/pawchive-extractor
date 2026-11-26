// Package store keeps a small local index of what has been downloaded.
//
// It is a JSON document with atomic writes: tiny, portable and easy to inspect.
// The public surface is intentionally narrow so it can be swapped for SQLite
// later without touching callers.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Record is one downloaded (or skipped) file.
type Record struct {
	Key          string    `json:"key"` // "<service>|<path>"
	Creator      string    `json:"creator,omitempty"`
	PostID       string    `json:"post_id"`
	Service      string    `json:"service"`
	User         string    `json:"user"`
	Title        string    `json:"title"`
	Name         string    `json:"name"`
	OrigPath     string    `json:"orig_path"`
	Source       string    `json:"source"` // full | signed | preview
	Kind         string    `json:"kind"`   // image | video | archive | unknown
	Dest         string    `json:"dest"`
	SHA256       string    `json:"sha256"`
	Bytes        int64     `json:"bytes"`
	Width        int       `json:"width,omitempty"`
	Height       int       `json:"height,omitempty"`
	DownloadedAt time.Time `json:"downloaded_at"`
}

type document struct {
	Version int               `json:"version"`
	Files   map[string]Record `json:"files"`
	Hashes  map[string]string `json:"hashes"` // sha256 -> key
}

// Store is a concurrency-safe index.
type Store struct {
	mu   sync.Mutex
	path string
	doc  document
}

// Open loads an index, creating an empty one when the file does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	s.doc = document{Version: 1, Files: map[string]Record{}, Hashes: map[string]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &s.doc); err != nil {
			return nil, err
		}
	}
	if s.doc.Files == nil {
		s.doc.Files = map[string]Record{}
	}
	if s.doc.Hashes == nil {
		s.doc.Hashes = map[string]string{}
	}
	// Migrate legacy keys (service|path) to per-post keys so the same file
	// reused in two posts keeps both records.
	migrated := false
	for k, r := range s.doc.Files {
		if len(strings.Split(k, "|")) == 2 && r.PostID != "" && r.OrigPath != "" {
			nk := PostKey(r.Service, r.PostID, r.OrigPath)
			if nk != k {
				delete(s.doc.Files, k)
				s.doc.Files[nk] = r
				migrated = true
			}
		}
	}
	if migrated {
		s.doc.Hashes = map[string]string{}
		for k, r := range s.doc.Files {
			if r.SHA256 != "" {
				s.doc.Hashes[r.SHA256] = k
			}
		}
		_ = s.saveLocked()
	}
	return s, nil
}

// Key builds the legacy key for a file.
func Key(service, path string) string { return service + "|" + path }

// PostKey builds a unique key per post; the same source file can appear in
// several posts, so the path alone is not unique.
func PostKey(service, postID, path string) string {
	return service + "|" + postID + "|" + path
}

// GetKey returns a record by its exact key.
func (s *Store) GetKey(key string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.doc.Files[key]
	return r, ok
}

// Get returns a record by service and original path.
func (s *Store) Get(service, path string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.doc.Files[Key(service, path)]
	return r, ok
}

// ByHash returns a record already downloaded with the same content.
func (s *Store) ByHash(sha string) (Record, bool) {
	if sha == "" {
		return Record{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.doc.Hashes[sha]
	if !ok {
		return Record{}, false
	}
	r, ok := s.doc.Files[k]
	return r, ok
}

// Put stores a record and persists the index.
func (s *Store) Put(r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Key == "" {
		r.Key = Key(r.Service, r.OrigPath)
	}
	if r.DownloadedAt.IsZero() {
		r.DownloadedAt = time.Now().UTC()
	}
	s.doc.Files[r.Key] = r
	if r.SHA256 != "" {
		s.doc.Hashes[r.SHA256] = r.Key
	}
	return s.saveLocked()
}

// PutBatch stores several records and persists once.
func (s *Store) PutBatch(rs []Record) error {
	if len(rs) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range rs {
		if r.Key == "" {
			r.Key = Key(r.Service, r.OrigPath)
		}
		if r.DownloadedAt.IsZero() {
			r.DownloadedAt = time.Now().UTC()
		}
		s.doc.Files[r.Key] = r
		if r.SHA256 != "" {
			s.doc.Hashes[r.SHA256] = r.Key
		}
	}
	return s.saveLocked()
}

// UpdateDest changes the recorded location of a file.
func (s *Store) UpdateDest(key, dest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.doc.Files[key]
	if !ok {
		return nil
	}
	r.Dest = dest
	s.doc.Files[key] = r
	return s.saveLocked()
}

// DeleteByUser removes every record of one creator and returns how many were
// removed.
func (s *Store) DeleteByUser(service, user string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for k, r := range s.doc.Files {
		if r.Service == service && r.User == user {
			delete(s.doc.Files, k)
			n++
		}
	}
	if n > 0 {
		s.rebuildHashesLocked()
		_ = s.saveLocked()
	}
	return n
}

// Clear removes every record.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doc.Files = map[string]Record{}
	s.doc.Hashes = map[string]string{}
	return s.saveLocked()
}

func (s *Store) rebuildHashesLocked() {
	s.doc.Hashes = map[string]string{}
	for k, r := range s.doc.Files {
		if r.SHA256 != "" {
			s.doc.Hashes[r.SHA256] = k
		}
	}
}

// Count returns how many files are indexed.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.doc.Files)
}

// All returns a copy of every record.
func (s *Store) All() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, 0, len(s.doc.Files))
	for _, r := range s.doc.Files {
		out = append(out, r)
	}
	return out
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
