package core

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"pawchive-extractor/internal/store"
)

// VerifyResult reports the outcome of a reindex pass.
type VerifyResult struct {
	Checked int `json:"checked"`
	Fixed   int `json:"fixed"`
	Missing int `json:"missing"`
}

// VerifyIndex checks that recorded files still exist and relocates the ones
// that were moved by matching their file name under the download root.
func (c *Core) VerifyIndex() VerifyResult {
	if err := c.ReloadIndex(); err != nil {
		_ = err
	}
	cfg := c.Config()
	recs := c.IDX.All()
	res := VerifyResult{Checked: len(recs)}
	var missing []store.Record
	for _, r := range recs {
		if fileExists(r.Dest) {
			continue
		}
		missing = append(missing, r)
	}
	if len(missing) == 0 || cfg.DestRoot == "" {
		res.Missing = len(missing)
		return res
	}
	index := map[string]string{}
	_ = filepath.WalkDir(cfg.DestRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		index[strings.ToLower(d.Name())] = p
		return nil
	})
	for _, r := range missing {
		if p, ok := index[strings.ToLower(filepath.Base(r.Dest))]; ok {
			if err := c.IDX.UpdateDest(r.Key, p); err == nil {
				res.Fixed++
				continue
			}
		}
		res.Missing++
	}
	return res
}

// IndexGroup is one creator's slice of the download index.
type IndexGroup struct {
	Service string `json:"service"`
	User    string `json:"user"`
	Label   string `json:"label"`
	Count   int    `json:"count"`
	Bytes   int64  `json:"bytes"`
	Missing int    `json:"missing"`
}

// IndexSummary groups the download index by creator.
func (c *Core) IndexSummary() []IndexGroup {
	if err := c.ReloadIndex(); err != nil {
		_ = err
	}
	groups := map[string]*IndexGroup{}
	for _, r := range c.IDX.All() {
		key := r.Service + "|" + r.User
		g, ok := groups[key]
		if !ok {
			g = &IndexGroup{Service: r.Service, User: r.User, Label: creatorLabel(r)}
			groups[key] = g
		}
		g.Count++
		g.Bytes += r.Bytes
		if !fileExists(r.Dest) {
			g.Missing++
		}
	}
	out := make([]IndexGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Label == out[j].Label {
			return out[i].User < out[j].User
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// creatorLabel derives a readable artist label from the destination path.
func creatorLabel(r store.Record) string {
	if r.Creator != "" {
		return r.Creator
	}
	p := filepath.ToSlash(r.Dest)
	if i := strings.Index(p, "/Pawchive/"); i >= 0 {
		rest := p[i+len("/Pawchive/"):]
		if j := strings.Index(rest, "/"); j > 0 {
			return rest[:j]
		}
	}
	return r.Service + "/" + r.User
}

// ClearIndexGroup removes every record of one creator and returns how many.
func (c *Core) ClearIndexGroup(service, user string) int {
	return c.IDX.DeleteByUser(service, user)
}

// ClearIndex removes every download record.
func (c *Core) ClearIndex() error { return c.IDX.Clear() }

// IndexCount reports how many files are recorded.
func (c *Core) IndexCount() int { return c.IDX.Count() }
