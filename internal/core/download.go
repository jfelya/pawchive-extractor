package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pawchive-extractor/internal/download"
	"pawchive-extractor/internal/imageproc"
	"pawchive-extractor/internal/naming"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/resolve"
	"pawchive-extractor/internal/store"
)

// FileResult is the outcome for one file inside a post.
type FileResult struct {
	OrigPath string `json:"origPath"`
	Name     string `json:"name"`
	Status   string `json:"status"` // downloaded | skipped | preview-only | duplicate | error
	Path     string `json:"path"`
	Source   string `json:"source"`
	Bytes    int64  `json:"bytes"`
	Error    string `json:"error"`
}

// Request describes one download operation.
type Request struct {
	Service      string
	User         string
	Creator      string
	PostID       string
	Paths        []string // nil = every file of the post
	AllowPreview bool
	Force        bool
}

// DownloadPost fetches a post (or a subset of its files) using a bounded
// worker pool. It is idempotent: recorded files are skipped unless Force is set.
func (c *Core) DownloadPost(ctx context.Context, req Request) ([]FileResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.ReloadIndex(); err != nil {
		// A stale index only costs duplicate checks, not correctness.
		_ = err
	}
	var filter map[string]bool
	if req.Paths != nil {
		filter = make(map[string]bool, len(req.Paths))
		for _, p := range req.Paths {
			if p != "" {
				filter[p] = true
			}
		}
		if len(filter) == 0 {
			return nil, fmt.Errorf("no files selected")
		}
	}
	post, err := c.API.Post(ctx, req.Service, req.User, req.PostID)
	if err != nil {
		return nil, err
	}
	cfg := c.Config()
	folder := filepath.Join(cfg.DestRoot, naming.Sanitize(req.Creator)+" ["+req.Service+"]", naming.PostFolder(post.Published, post.Title, post.ID))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}

	files := post.Files()
	used := map[string]bool{}
	results := make([]FileResult, 0, len(files))
	var jobs []dlJob
	var records []store.Record

	for i, f := range files {
		if filter != nil && !filter[f.Path] {
			continue
		}
		key := store.PostKey(req.Service, post.ID, f.Path)
		if !req.Force && c.isDownloaded(key) {
			results = append(results, FileResult{OrigPath: f.Path, Name: f.Name, Status: "skipped", Source: "already"})
			continue
		}
		name := naming.Unique(naming.FileName(i+1, f.Name), used)
		dest := filepath.Join(folder, name)

		// The 64-hex token in the path is the original file hash, so identical
		// content can be reused without downloading it again.
		if h := resolve.HashFromPath(f.Path); h != "" && !req.Force {
			if rec, ok := c.IDX.ByHash(h); ok && fileExists(rec.Dest) {
				final := strings.TrimSuffix(dest, filepath.Ext(dest)) + filepath.Ext(rec.Dest)
				if linkOrCopy(rec.Dest, final) == nil {
					rec.Key = key
					rec.Creator = req.Creator
					rec.PostID = post.ID
					rec.OrigPath = f.Path
					rec.Dest = final
					records = append(records, rec)
					results = append(results, FileResult{OrigPath: f.Path, Name: f.Name, Status: "duplicate", Path: final, Source: "hash", Bytes: rec.Bytes})
					continue
				}
			}
		}
		pos := len(results)
		results = append(results, FileResult{OrigPath: f.Path, Name: f.Name, Status: "pending"})
		jobs = append(jobs, dlJob{file: f, dest: dest, index: pos})
	}

	c.emit(Event{Type: "post", PostID: post.ID, Total: int64(len(jobs))})

	workers := cfg.Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > 8 {
		workers = 8
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, job := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j dlJob) {
			defer wg.Done()
			defer func() { <-sem }()
			result, rec := c.downloadOne(ctx, cfg, req.Service, req.User, post, j, req.AllowPreview)
			mu.Lock()
			results[j.index] = result
			if rec != nil {
				rec.Creator = req.Creator
				records = append(records, *rec)
			}
			mu.Unlock()
			c.emit(Event{Type: "file", PostID: post.ID, Name: result.Name, File: &result})
		}(job)
	}
	wg.Wait()

	_ = c.IDX.PutBatch(records)
	c.writeLinks(folder, post.Content)
	// A post whose files all failed (dead links) leaves an empty folder behind.
	if len(results) > 0 && isEmptyDir(folder) {
		_ = os.Remove(folder)
	}
	return results, nil
}

func isEmptyDir(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	names, _ := f.Readdirnames(1)
	return len(names) == 0
}

type dlJob struct {
	file  pawchive.File
	dest  string
	index int
}

func (c *Core) downloadOne(ctx context.Context, cfg Config, service, user string, post *pawchive.Post, j dlJob, allowPreview bool) (FileResult, *store.Record) {
	cands := resolve.Candidates(j.file)
	if len(cands) == 0 {
		return FileResult{OrigPath: j.file.Path, Name: j.file.Name, Status: "error", Error: "no candidate URL"}, nil
	}
	progress := c.progressFn(post.ID, j.file.Name)
	res, status, err := c.fetchBest(ctx, cands, j.dest, allowPreview, progress)
	if err != nil || status != "" {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		return FileResult{OrigPath: j.file.Path, Name: j.file.Name, Status: status, Error: msg, Source: string(res.Source)}, nil
	}

	rec := &store.Record{
		Key: store.PostKey(service, post.ID, j.file.Path), PostID: post.ID, Service: service, User: user,
		Title: post.Title, Name: j.file.Name, OrigPath: j.file.Path, Source: string(res.Source),
		Kind: res.Kind, Dest: j.dest, SHA256: res.SHA256, Bytes: res.Bytes,
	}
	result := FileResult{OrigPath: j.file.Path, Name: j.file.Name, Status: "downloaded", Path: j.dest, Source: string(res.Source), Bytes: res.Bytes}

	if cfg.WebP && resolve.IsImage(j.file.Name) {
		isPreview := res.Source == resolve.Preview
		upscale := isPreview && cfg.Upscale
		opts := imageproc.Options{
			MaxSide: cfg.MaxSide, Quality: cfg.Quality, Method: cfg.Method,
			FilterStrength: cfg.FilterStrength, Sharpness: cfg.Sharpness,
			SharpYUV: cfg.SharpYUV, StripMetadata: cfg.StripMetadata,
			Upscale: upscale, UpscaleTo: cfg.UpscaleTo,
		}
		if isPreview {
			opts.MaxSide = 0
			opts.Quality = cfg.PreviewQuality
			if opts.Quality <= 0 {
				opts.Quality = 99
			}
			// Upscaling grows the pixel area; cap the output at 2x the source
			// bytes so it does not balloon.
			if upscale && res.Bytes > 0 {
				opts.TargetBytes = res.Bytes * 2
			}
		}
		webp := strings.TrimSuffix(j.dest, filepath.Ext(j.dest)) + ".webp"
		out, perr := encodeBest(j.dest, webp, opts, isPreview && !upscale, res.Bytes)
		if perr != nil {
			result.Error = perr.Error()
		} else if out != nil {
			result.Path = out.Output
			result.Bytes = out.Bytes
			rec.Dest = out.Output
			rec.Bytes = out.Bytes
			if !cfg.KeepOriginal && fileExists(out.Output) && out.Bytes > 0 {
				_ = os.Remove(j.dest)
			}
		}
	}
	return result, rec
}

// encodeBest converts to WebP. Previews are always converted: it steps the
// quality down to keep the result near the source size, and if even the lowest
// step is larger it still returns the WebP (WebP output is mandatory).
func encodeBest(src, dst string, opts imageproc.Options, guardSize bool, srcBytes int64) (*imageproc.Result, error) {
	if !guardSize {
		out, err := imageproc.Process(src, dst, opts)
		if err != nil {
			return nil, err
		}
		return &out, nil
	}
	// Previews: ask cwebp for a target size so the WebP does not balloon.
	if srcBytes > 0 {
		o := opts
		o.TargetBytes = srcBytes
		if out, err := imageproc.Process(src, dst, o); err == nil {
			if out.Bytes <= srcBytes+srcBytes/10 {
				return &out, nil
			}
		}
	}
	var last *imageproc.Result
	for _, q := range []int{opts.Quality, 94, 90, 86, 82, 78, 74} {
		o := opts
		o.TargetBytes = 0
		o.Quality = q
		out, err := imageproc.Process(src, dst, o)
		if err != nil {
			return nil, err
		}
		last = &out
		if out.Bytes <= srcBytes {
			return last, nil
		}
	}
	return last, nil
}

func (c *Core) progressFn(postID, name string) download.ProgressFunc {
	var last int64
	return func(written, total int64) {
		now := time.Now().UnixMilli()
		if written != total && now-atomic.LoadInt64(&last) < 250 {
			return
		}
		atomic.StoreInt64(&last, now)
		c.emit(Event{Type: "progress", PostID: postID, Name: name, Written: written, Total: total})
	}
}

// IsDownloaded reports whether a file key is already recorded.
func (c *Core) IsDownloaded(key string) bool { return c.isDownloaded(key) }

// isDownloaded reports whether a file record exists. When "remember" is on the
// file itself does not need to be on disk, so moving the archive away does not
// trigger a re-download.
func (c *Core) isDownloaded(key string) bool {
	rec, ok := c.IDX.GetKey(key)
	if !ok {
		return false
	}
	if c.Config().Remember {
		return true
	}
	return fileExists(rec.Dest)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func linkOrCopy(src, dst string) error {
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func (c *Core) fetchBest(ctx context.Context, cands []resolve.Candidate, dest string, allowPreview bool, progress download.ProgressFunc) (download.Result, string, error) {
	var full, preview []resolve.Candidate
	for _, cd := range cands {
		if cd.Source == resolve.Preview {
			preview = append(preview, cd)
		} else {
			full = append(full, cd)
		}
	}
	if len(full) > 0 {
		if res, err := c.DL.Fetch(ctx, full, dest, progress); err == nil {
			return res, "", nil
		}
	}
	if len(preview) == 0 {
		return download.Result{}, "error", fmt.Errorf("no downloadable source")
	}
	if !allowPreview {
		return download.Result{}, "preview-only", nil
	}
	res, err := c.DL.Fetch(ctx, preview, dest, progress)
	if err != nil {
		return res, "error", err
	}
	return res, "", nil
}

var urlRe = regexp.MustCompile(`https?://[^\s"'<>\\)]+`)

func (c *Core) writeLinks(folder, content string) {
	links := urlRe.FindAllString(strings.ReplaceAll(content, "&amp;", "&"), -1)
	if len(links) == 0 {
		return
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range links {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	_ = os.WriteFile(filepath.Join(folder, "_links.txt"), []byte(strings.Join(out, "\n")+"\n"), 0o644)
}
