package main

import (
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"pawchive-extractor/internal/download"
	"pawchive-extractor/internal/imageproc"
	"pawchive-extractor/internal/naming"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/resolve"
	"pawchive-extractor/internal/store"
)

// Config is the persisted user configuration.
type Config struct {
	ConfigVersion  int     `json:"configVersion"`
	DestRoot       string  `json:"destRoot"`
	WebP           bool    `json:"webp"`
	Quality        int     `json:"quality"`
	PreviewQuality int     `json:"previewQuality"`
	Method         int     `json:"method"`
	FilterStrength int     `json:"filterStrength"`
	Sharpness      int     `json:"sharpness"`
	SharpYUV       bool    `json:"sharpYUV"`
	StripMetadata  bool    `json:"stripMetadata"`
	MaxSide        int     `json:"maxSide"`
	KeepOriginal   bool    `json:"keepOriginal"`
	Remember       bool    `json:"rememberDownloads"`
	Upscale        bool    `json:"upscale"`
	UpscaleTo      int     `json:"upscaleTo"`
	Concurrency    int     `json:"concurrency"`
	RatePerSecond  float64 `json:"ratePerSecond"`
	Lang           string  `json:"lang"`
	Theme          string  `json:"theme"`
}

func defaultConfig() Config {
	docs, _ := os.UserHomeDir()
	return Config{
		ConfigVersion:  4,
		DestRoot:       filepath.Join(docs, "Documents", "Pawchive"),
		WebP:           true,
		Quality:        85,
		PreviewQuality: 99,
		Method:         6,
		FilterStrength: 20,
		Sharpness:      0,
		SharpYUV:       true,
		StripMetadata:  true,
		MaxSide:        1920,
		KeepOriginal:   false,
		Remember:       true,
		Upscale:        true,
		UpscaleTo:      1280,
		Concurrency:    2,
		RatePerSecond:  1,
		Lang:           "es",
		Theme:          "dark",
	}
}

// App is the Wails backend.
type App struct {
	ctx    context.Context
	api    *pawchive.Client
	dl     *download.Client
	idx    *store.Store
	cfg    Config
	mu     sync.Mutex
	dir    string
	totMu  sync.Mutex
	totals map[string]int
}

// NewApp builds the application.
func NewApp() *App {
	dir, _ := os.UserConfigDir()
	dir = filepath.Join(dir, "PawchiveExtractor")
	idx, err := store.Open(filepath.Join(dir, "index.json"))
	if err != nil {
		idx, _ = store.Open(filepath.Join(os.TempDir(), "pawchive-index.json"))
	}
	a := &App{
		api:    pawchive.New(),
		dl:     download.New(),
		idx:    idx,
		cfg:    defaultConfig(),
		dir:    dir,
		totals: map[string]int{},
	}
	a.loadConfig()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go func() {
		res := a.VerifyIndex()
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "index:verified", res)
		}
	}()
}

// VerifyResult reports the outcome of a reindex pass.
type VerifyResult struct {
	Checked int `json:"checked"`
	Fixed   int `json:"fixed"`
	Missing int `json:"missing"`
}

// VerifyIndex checks that recorded files still exist and relocates the ones
// that were moved by matching their file name under the download root.
func (a *App) VerifyIndex() VerifyResult {
	cfg := a.GetConfig()
	recs := a.idx.All()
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
			if err := a.idx.UpdateDest(r.Key, p); err == nil {
				res.Fixed++
				continue
			}
		}
		res.Missing++
	}
	return res
}

// Link is one URL found in a post body.
type Link struct {
	URL  string `json:"url"`
	Host string `json:"host"`
	Kind string `json:"kind"` // direct | cloud | other
}

// ExtractLinks lists URLs from a post body and classifies them.
func (a *App) ExtractLinks(content string) []Link {
	raw := urlRe.FindAllString(strings.ReplaceAll(content, "&amp;", "&"), -1)
	seen := map[string]bool{}
	out := []Link{}
	for _, s := range raw {
		s = strings.TrimRight(s, ".,;)")
		if seen[s] {
			continue
		}
		seen[s] = true
		u, err := url.Parse(s)
		if err != nil {
			continue
		}
		out = append(out, Link{URL: s, Host: u.Hostname(), Kind: classifyLink(u)})
	}
	return out
}

func classifyLink(u *url.URL) string {
	h := strings.ToLower(u.Hostname())
	for _, cloud := range []string{"mega.nz", "drive.google.com", "docs.google.com", "mediafire.com", "pixeldrain.com", "gofile.io", "dropbox.com"} {
		if h == cloud || strings.HasSuffix(h, "."+cloud) {
			if cloud == "dropbox.com" {
				return "direct" // dl=1 serves the file directly
			}
			return "cloud"
		}
	}
	if strings.HasSuffix(h, "patreon.com") && strings.HasPrefix(u.Path, "/file") {
		return "direct"
	}
	switch resolve.Ext(u.Path) {
	case "jpg", "jpeg", "png", "gif", "webp", "mp4", "webm", "mov", "zip", "rar", "7z", "pdf":
		return "direct"
	}
	return "other"
}

// CreatorTotal returns the number of posts of a creator (0 when unknown).
func (a *App) CreatorTotal(service, user string) int {
	if a.ctx == nil || !validService(service) || !isNumeric(user) {
		return 0
	}
	key := service + "/" + user
	a.totMu.Lock()
	if n, ok := a.totals[key]; ok {
		a.totMu.Unlock()
		return n
	}
	a.totMu.Unlock()

	body, err := a.api.GetText(a.ctx, "/"+service+"/user/"+user)
	if err != nil {
		return 0
	}
	m := totalRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if n > 0 {
		a.totMu.Lock()
		a.totals[key] = n
		a.totMu.Unlock()
	}
	return n
}

var totalRe = regexp.MustCompile(`of\s*([\d,]+)`)

// PostLinks fetches a post and returns its external links.
func (a *App) PostLinks(service, user, postID string) ([]Link, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	post, err := a.api.Post(a.ctx, service, user, postID)
	if err != nil {
		return nil, err
	}
	return a.ExtractLinks(post.Content), nil
}

// OpenURL opens an http(s) URL in the default browser.
func (a *App) OpenURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || a.ctx == nil {
		return
	}
	runtime.BrowserOpenURL(a.ctx, raw)
}

func (a *App) configPath() string { return filepath.Join(a.dir, "config.json") }

func (a *App) loadConfig() {
	b, err := os.ReadFile(a.configPath())
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &a.cfg)
	if a.cfg.DestRoot == "" {
		a.cfg.DestRoot = defaultConfig().DestRoot
	}
	if a.cfg.PreviewQuality <= 0 {
		a.cfg.PreviewQuality = 99
	}
	// v2: converted images replace the originals by default.
	if a.cfg.ConfigVersion < 2 {
		a.cfg.ConfigVersion = 2
		a.cfg.KeepOriginal = false
		_ = a.saveConfig()
	}
	// v3: preview upscaling is on by default.
	if a.cfg.ConfigVersion < 3 {
		a.cfg.ConfigVersion = 3
		a.cfg.Upscale = true
		_ = a.saveConfig()
	}
	// v4: remember downloads even when the files are moved away.
	if a.cfg.ConfigVersion < 4 {
		a.cfg.ConfigVersion = 4
		a.cfg.Remember = true
		_ = a.saveConfig()
	}
	if a.cfg.RatePerSecond > 0 {
		a.api.Limiter = pawchive.NewLimiter(a.cfg.RatePerSecond, 2)
	}
}

// GetConfig returns the current configuration.
func (a *App) GetConfig() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SaveConfig persists and applies a configuration.
func (a *App) SaveConfig(c Config) error {
	a.mu.Lock()
	a.cfg = c
	if c.RatePerSecond > 0 {
		a.api.Limiter = pawchive.NewLimiter(c.RatePerSecond, 2)
	}
	a.mu.Unlock()
	return a.saveConfig()
}

func (a *App) saveConfig() error {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(a.configPath(), b, 0o644)
}

// ListPosts returns a page of posts for a creator.
func (a *App) ListPosts(service, user string, offset int, query string) ([]pawchive.PostSummary, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	return a.api.UserPosts(a.ctx, service, user, offset, query)
}

// GetPost returns one post with its files.
func (a *App) GetPost(service, user, id string) (*pawchive.Post, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	return a.api.Post(a.ctx, service, user, id)
}

// SearchPosts searches every creator.
func (a *App) SearchPosts(q string, offset int) ([]pawchive.PostSummary, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	return a.api.SearchPosts(a.ctx, q, offset)
}

// ParseInput understands a creator URL, a post URL, a bare host/path, or a
// plain search term.
func (a *App) ParseInput(raw string) map[string]string {
	out := map[string]string{"kind": "", "service": "", "user": "", "post": "", "query": ""}
	s := strings.TrimSpace(raw)
	if s == "" {
		return out
	}
	// "pawchive.pw/patreon/user/123" without scheme.
	if !strings.Contains(s, "://") && strings.Contains(s, ".") && strings.Contains(s, "/") {
		s = "https://" + s
	}
	if !strings.Contains(s, "://") {
		parts := strings.Split(strings.Trim(s, "/"), "/")
		switch {
		case len(parts) == 2 && isNumeric(parts[1]):
			out["kind"], out["service"], out["user"] = "creator", parts[0], parts[1]
		case len(parts) == 3 && parts[1] == "user" && isNumeric(parts[2]):
			out["kind"], out["service"], out["user"] = "creator", parts[0], parts[2]
		default:
			out["kind"], out["query"] = "query", s
		}
		return out
	}
	u, err := url.Parse(s)
	if err != nil {
		out["query"] = s
		out["kind"] = "query"
		return out
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i < len(segs); i++ {
		if segs[i] == "user" && i+1 < len(segs) {
			out["service"] = segs[0]
			out["user"] = segs[i+1]
			out["kind"] = "creator"
		}
		if segs[i] == "post" && i+1 < len(segs) {
			out["post"] = segs[i+1]
			out["kind"] = "post"
			if out["service"] == "" && i >= 2 {
				out["service"] = segs[0]
			}
		}
	}
	// /patreon/5043939 (creator id directly under the service)
	if out["kind"] == "" && len(segs) == 2 && isNumeric(segs[1]) {
		out["kind"], out["service"], out["user"] = "creator", segs[0], segs[1]
	}
	if out["kind"] == "" {
		out["kind"], out["query"] = "query", s
	}
	return out
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var serviceRe = regexp.MustCompile(`^[a-z0-9_-]+$`)

func validService(s string) bool { return serviceRe.MatchString(s) }

// CreatorHit is one result of the site-wide creator search.
type CreatorHit struct {
	Service      string `json:"service"`
	User         string `json:"user"`
	Name         string `json:"name"`
	ServiceLabel string `json:"serviceLabel"`
	IconURL      string `json:"iconUrl"`
	BannerURL    string `json:"bannerUrl"`
}

var (
	creatorCardRe = regexp.MustCompile(`(?s)<a\s+href="/([^/"]+)/user/(\d+)"[^>]*class="user-card[^"]*"[^>]*>(.*?)</a>`)
	creatorNameRe = regexp.MustCompile(`(?s)<div class="user-card__name">\s*(.*?)\s*</div>`)
	creatorSvcRe  = regexp.MustCompile(`(?s)class="user-card__service"[^>]*>\s*([^<]+)`)
	creatorBgRe   = regexp.MustCompile(`url\((/banners/[^)]+)\)`)
)

// ListCreators returns the site's general creator directory.
func (a *App) ListCreators() ([]CreatorHit, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	body, err := a.api.GetText(a.ctx, "/artists")
	if err != nil {
		return nil, err
	}
	return parseCreators(body), nil
}

// SearchCreators queries the site's creator directory so creators that are not
// in the local index can be discovered. It parses text only.
func (a *App) SearchCreators(query string) ([]CreatorHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return a.ListCreators()
	}
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	body, err := a.api.GetText(a.ctx, "/artists?q="+url.QueryEscape(q))
	if err != nil {
		return nil, err
	}
	return parseCreators(body), nil
}

func parseCreators(body string) []CreatorHit {
	var out []CreatorHit
	seen := map[string]bool{}
	for _, m := range creatorCardRe.FindAllStringSubmatch(body, -1) {
		service, user, block := m[1], m[2], m[3]
		key := service + "/" + user
		if seen[key] {
			continue
		}
		seen[key] = true
		hit := CreatorHit{
			Service: service,
			User:    user,
			IconURL: "https://pawchive.pw/icons/" + service + "/" + user,
		}
		if nm := creatorNameRe.FindStringSubmatch(block); len(nm) > 1 {
			hit.Name = stdhtml.UnescapeString(stripTags(nm[1]))
		}
		if sv := creatorSvcRe.FindStringSubmatch(block); len(sv) > 1 {
			hit.ServiceLabel = strings.TrimSpace(stdhtml.UnescapeString(sv[1]))
		}
		if bg := creatorBgRe.FindStringSubmatch(m[0]); len(bg) > 1 {
			hit.BannerURL = "https://pawchive.pw" + bg[1]
		}
		out = append(out, hit)
		if len(out) >= 30 {
			break
		}
	}
	return out
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func stripTags(s string) string { return strings.TrimSpace(tagRe.ReplaceAllString(s, "")) }

// PickFolder opens the native folder picker.
func (a *App) PickFolder(current string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("app not ready")
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Seleccionar carpeta de descargas",
		DefaultDirectory: current,
	})
}

// RevealFile opens Explorer with the file selected.
func (a *App) RevealFile(path string) {
	if path == "" {
		return
	}
	_ = exec.Command("explorer.exe", "/select,"+path).Start()
}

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

// DownloadPost fetches every file of a post using a bounded worker pool.
func (a *App) DownloadPost(service, user, creator, postID string, allowPreview bool) ([]FileResult, error) {
	return a.downloadPost(service, user, creator, postID, nil, allowPreview, false)
}

// DownloadPostForce re-downloads every file, even ones already recorded.
func (a *App) DownloadPostForce(service, user, creator, postID string, allowPreview bool) ([]FileResult, error) {
	return a.downloadPost(service, user, creator, postID, nil, allowPreview, true)
}

// DownloadFiles fetches only the selected original paths of a post.
func (a *App) DownloadFiles(service, user, creator, postID string, paths []string, allowPreview bool) ([]FileResult, error) {
	return a.downloadSelected(service, user, creator, postID, paths, allowPreview, false)
}

// DownloadFilesForce re-downloads the selected paths even if recorded.
func (a *App) DownloadFilesForce(service, user, creator, postID string, paths []string, allowPreview bool) ([]FileResult, error) {
	return a.downloadSelected(service, user, creator, postID, paths, allowPreview, true)
}

func (a *App) downloadSelected(service, user, creator, postID string, paths []string, allowPreview, force bool) ([]FileResult, error) {
	sel := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p != "" {
			sel[p] = true
		}
	}
	if len(sel) == 0 {
		return nil, fmt.Errorf("no files selected")
	}
	return a.downloadPost(service, user, creator, postID, sel, allowPreview, force)
}

func (a *App) downloadPost(service, user, creator, postID string, filter map[string]bool, allowPreview, force bool) ([]FileResult, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("app not ready")
	}
	post, err := a.api.Post(a.ctx, service, user, postID)
	if err != nil {
		return nil, err
	}
	cfg := a.GetConfig()
	folder := filepath.Join(cfg.DestRoot, naming.Sanitize(creator)+" ["+service+"]", naming.PostFolder(post.Published, post.Title, post.ID))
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
		key := store.PostKey(service, post.ID, f.Path)
		if !force && a.isDownloaded(key) {
			results = append(results, FileResult{OrigPath: f.Path, Name: f.Name, Status: "skipped", Source: "already"})
			continue
		}
		name := naming.Unique(naming.FileName(i+1, f.Name), used)
		dest := filepath.Join(folder, name)

		// The 64-hex token in the path is the original file hash, so identical
		// content can be reused without downloading it again.
		if h := resolve.HashFromPath(f.Path); h != "" && !force {
			if rec, ok := a.idx.ByHash(h); ok && fileExists(rec.Dest) {
				final := strings.TrimSuffix(dest, filepath.Ext(dest)) + filepath.Ext(rec.Dest)
				if linkOrCopy(rec.Dest, final) == nil {
					rec.Key = key
					rec.Creator = creator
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
			result, rec := a.downloadOne(cfg, service, user, post, j, allowPreview)
			mu.Lock()
			results[j.index] = result
			if rec != nil {
				rec.Creator = creator
				records = append(records, *rec)
			}
			mu.Unlock()
			runtime.EventsEmit(a.ctx, "download:file", result)
		}(job)
	}
	wg.Wait()

	_ = a.idx.PutBatch(records)
	a.writeLinks(folder, post.Content)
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

func (a *App) downloadOne(cfg Config, service, user string, post *pawchive.Post, j dlJob, allowPreview bool) (FileResult, *store.Record) {
	cands := resolve.Candidates(j.file)
	if len(cands) == 0 {
		return FileResult{OrigPath: j.file.Path, Name: j.file.Name, Status: "error", Error: "no candidate URL"}, nil
	}
	progress := a.progressFn(post.ID, j.file.Name)
	res, status, err := a.fetchBest(cands, j.dest, allowPreview, progress)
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

func (a *App) progressFn(postID, name string) download.ProgressFunc {
	var last int64
	return func(written, total int64) {
		now := time.Now().UnixMilli()
		if written != total && now-atomic.LoadInt64(&last) < 250 {
			return
		}
		atomic.StoreInt64(&last, now)
		runtime.EventsEmit(a.ctx, "download:progress", map[string]any{
			"postId": postID, "name": name, "written": written, "total": total,
		})
	}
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
func (a *App) IndexSummary() []IndexGroup {
	groups := map[string]*IndexGroup{}
	for _, r := range a.idx.All() {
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
func (a *App) ClearIndexGroup(service, user string) int {
	return a.idx.DeleteByUser(service, user)
}

// ClearIndex removes every download record.
func (a *App) ClearIndex() error {
	return a.idx.Clear()
}

// isDownloaded reports whether a file record exists. When "remember" is on the
// file itself does not need to be on disk, so moving the archive away does not
// trigger a re-download.
func (a *App) isDownloaded(key string) bool {
	rec, ok := a.idx.GetKey(key)
	if !ok {
		return false
	}
	if a.GetConfig().Remember {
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

func (a *App) fetchBest(cands []resolve.Candidate, dest string, allowPreview bool, progress download.ProgressFunc) (download.Result, string, error) {
	var full, preview []resolve.Candidate
	for _, c := range cands {
		if c.Source == resolve.Preview {
			preview = append(preview, c)
		} else {
			full = append(full, c)
		}
	}
	if len(full) > 0 {
		if res, err := a.dl.Fetch(a.ctx, full, dest, progress); err == nil {
			return res, "", nil
		}
	}
	if len(preview) == 0 {
		return download.Result{}, "error", fmt.Errorf("no downloadable source")
	}
	if !allowPreview {
		return download.Result{}, "preview-only", nil
	}
	res, err := a.dl.Fetch(a.ctx, preview, dest, progress)
	if err != nil {
		return res, "error", err
	}
	return res, "", nil
}

var urlRe = regexp.MustCompile(`https?://[^\s"'<>\\)]+`)

func (a *App) writeLinks(folder, content string) {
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

// IndexCount reports how many files are recorded.
func (a *App) IndexCount() int { return a.idx.Count() }

// EncoderPath reports where cwebp was found, or "" when it is missing.
func (a *App) EncoderPath() string { return imageproc.FindCWebP() }

var artistRe = regexp.MustCompile(`<meta name="artist_name" content="([^"]*)"`)

// CreatorProfile is the display data for a creator page.
type CreatorProfile struct {
	Name      string `json:"name"`
	IconURL   string `json:"iconUrl"`
	BannerURL string `json:"bannerUrl"`
}

var (
	iconRe   = regexp.MustCompile(`<meta property="og:image" content="([^"]*)"`)
	bannerRe = regexp.MustCompile(`src="(/banners/[^"]*)"`)
)

// CreatorProfile reads the creator name, avatar and banner from the page meta
// tags. Text only; the page is never rendered.
func (a *App) CreatorProfile(service, user string) CreatorProfile {
	p := CreatorProfile{Name: user, IconURL: "https://pawchive.pw/icons/" + service + "/" + user}
	if a.ctx == nil || !validService(service) || !isNumeric(user) {
		return p
	}
	body, err := a.api.GetText(a.ctx, "/"+service+"/user/"+user)
	if err != nil {
		return p
	}
	if m := artistRe.FindStringSubmatch(body); len(m) > 1 {
		p.Name = stdhtml.UnescapeString(m[1])
	}
	if m := iconRe.FindStringSubmatch(body); len(m) > 1 {
		if u := safePawchiveURL(m[1]); u != "" {
			p.IconURL = u
		}
	}
	if m := bannerRe.FindStringSubmatch(body); len(m) > 1 {
		if u := safePawchiveURL(m[1]); u != "" {
			p.BannerURL = u
		}
	}
	return p
}

// safePawchiveURL returns the URL only when it points at pawchive.pw over
// http(s); anything else is dropped.
func safePawchiveURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if h == "pawchive.pw" || strings.HasSuffix(h, ".pawchive.pw") {
		return raw
	}
	return ""
}

// CreatorName reads the display name from the creator page meta tag.
// It parses text only; the page is never rendered.
func (a *App) CreatorName(service, user string) string {
	if a.ctx == nil || !validService(service) || !isNumeric(user) {
		return ""
	}
	body, err := a.api.GetText(a.ctx, "/"+service+"/user/"+user)
	if err != nil {
		return ""
	}
	if m := artistRe.FindStringSubmatch(body); len(m) > 1 {
		return stdhtml.UnescapeString(m[1])
	}
	return ""
}

// OpenFolder opens a path in Explorer.
func (a *App) OpenFolder(path string) {
	if path == "" {
		return
	}
	// explorer.exe is a GUI process: hiding it would also hide its window.
	_ = exec.Command("explorer.exe", path).Start()
}
