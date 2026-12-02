package main

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/imageproc"
	"pawchive-extractor/internal/pawchive"
)

// Config is the persisted user configuration (owned by the shared core).
type Config = core.Config

// FileResult is the outcome for one file inside a post.
type FileResult = core.FileResult

// Link is one URL found in a post body.
type Link = core.Link

// CreatorHit is one result of the site-wide creator search.
type CreatorHit = core.CreatorHit

// CreatorProfile is the display data for a creator page.
type CreatorProfile = core.CreatorProfile

// IndexGroup is one creator's slice of the download index.
type IndexGroup = core.IndexGroup

// VerifyResult reports the outcome of a reindex pass.
type VerifyResult = core.VerifyResult

// App is the Wails adapter over core.
type App struct {
	ctx  context.Context
	core *core.Core
}

// NewApp builds the application.
func NewApp() *App {
	c, err := core.Open(core.DefaultDir())
	if err != nil {
		panic(fmt.Sprintf("core: %v", err))
	}
	return &App{core: c}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Wails events are derived here, never inside core, so the bot can use the
	// same engine with a different sink.
	a.core.SetEventSink(func(e core.Event) {
		if a.ctx == nil {
			return
		}
		switch e.Type {
		case "progress":
			runtime.EventsEmit(a.ctx, "download:progress", map[string]any{
				"postId": e.PostID, "name": e.Name, "written": e.Written, "total": e.Total,
			})
		case "file":
			if e.File != nil {
				runtime.EventsEmit(a.ctx, "download:file", *e.File)
			}
		}
	})
	go func() {
		res := a.core.VerifyIndex()
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "index:verified", res)
		}
	}()
	go func() {
		// Warm the creator catalogue so the first directory search is instant.
		_ = a.core.WarmCreators(a.ctx)
	}()
}

func (a *App) ready() error {
	if a.ctx == nil {
		return fmt.Errorf("app not ready")
	}
	return nil
}

// VerifyIndex checks the index and relocates moved files.
func (a *App) VerifyIndex() VerifyResult { return a.core.VerifyIndex() }

// ExtractLinks lists URLs from a post body and classifies them.
func (a *App) ExtractLinks(content string) []Link { return core.ExtractLinks(content) }

// CreatorTotal returns the number of posts of a creator (0 when unknown).
func (a *App) CreatorTotal(service, user string) int {
	return a.core.CreatorTotal(a.ctx, service, user)
}

// PostLinks fetches a post and returns its external links.
func (a *App) PostLinks(service, user, postID string) ([]Link, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.PostLinks(a.ctx, service, user, postID)
}

// OpenURL opens an http(s) URL in the default browser.
func (a *App) OpenURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || a.ctx == nil {
		return
	}
	runtime.BrowserOpenURL(a.ctx, raw)
}

// GetConfig returns the current configuration.
func (a *App) GetConfig() Config { return a.core.Config() }

// SaveConfig persists and applies a configuration.
func (a *App) SaveConfig(c Config) error { return a.core.SaveConfig(c) }

// ListPosts returns a page of posts for a creator.
func (a *App) ListPosts(service, user string, offset int, query string) ([]pawchive.PostSummary, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.ListPosts(a.ctx, service, user, offset, query)
}

// GetPost returns one post with its files.
func (a *App) GetPost(service, user, id string) (*pawchive.Post, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.GetPost(a.ctx, service, user, id)
}

// SearchPosts searches every creator.
func (a *App) SearchPosts(q string, offset int) ([]pawchive.PostSummary, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.SearchPosts(a.ctx, q, offset)
}

// ParseInput understands a creator URL, a post URL, a bare host/path, or a
// plain search term.
func (a *App) ParseInput(raw string) map[string]string { return core.ParseInput(raw) }

// ListCreators returns the site's general creator directory.
func (a *App) ListCreators() ([]CreatorHit, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.ListCreators(a.ctx)
}

// SearchCreators queries the site's creator directory.
func (a *App) SearchCreators(query string) ([]CreatorHit, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.SearchCreators(a.ctx, query)
}

// PickFolder opens the native folder picker.
func (a *App) PickFolder(current string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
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

// DownloadPost fetches every file of a post using a bounded worker pool.
func (a *App) DownloadPost(service, user, creator, postID string, allowPreview bool) ([]FileResult, error) {
	return a.download(core.Request{Service: service, User: user, Creator: creator, PostID: postID, AllowPreview: allowPreview})
}

// DownloadPostForce re-downloads every file, even ones already recorded.
func (a *App) DownloadPostForce(service, user, creator, postID string, allowPreview bool) ([]FileResult, error) {
	return a.download(core.Request{Service: service, User: user, Creator: creator, PostID: postID, AllowPreview: allowPreview, Force: true})
}

// DownloadFiles fetches only the selected original paths of a post.
func (a *App) DownloadFiles(service, user, creator, postID string, paths []string, allowPreview bool) ([]FileResult, error) {
	return a.download(core.Request{Service: service, User: user, Creator: creator, PostID: postID, Paths: paths, AllowPreview: allowPreview})
}

// DownloadFilesForce re-downloads the selected paths even if recorded.
func (a *App) DownloadFilesForce(service, user, creator, postID string, paths []string, allowPreview bool) ([]FileResult, error) {
	return a.download(core.Request{Service: service, User: user, Creator: creator, PostID: postID, Paths: paths, AllowPreview: allowPreview, Force: true})
}

func (a *App) download(req core.Request) ([]FileResult, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.core.DownloadPost(a.ctx, req)
}

// IndexSummary groups the download index by creator.
func (a *App) IndexSummary() []IndexGroup { return a.core.IndexSummary() }

// ClearIndexGroup removes every record of one creator and returns how many.
func (a *App) ClearIndexGroup(service, user string) int {
	return a.core.ClearIndexGroup(service, user)
}

// ClearIndex removes every download record.
func (a *App) ClearIndex() error { return a.core.ClearIndex() }

// IndexCount reports how many files are recorded.
func (a *App) IndexCount() int { return a.core.IndexCount() }

// EncoderPath reports where cwebp was found, or "" when it is missing.
func (a *App) EncoderPath() string { return imageproc.FindCWebP() }

// CreatorProfile reads the creator name, avatar and banner from the page meta
// tags. Text only; the page is never rendered.
func (a *App) CreatorProfile(service, user string) CreatorProfile {
	return a.core.CreatorProfile(a.ctx, service, user)
}

// CreatorName reads the display name from the creator page meta tag.
func (a *App) CreatorName(service, user string) string {
	return a.core.CreatorName(a.ctx, service, user)
}

// OpenFolder opens a path in Explorer.
func (a *App) OpenFolder(path string) {
	if path == "" {
		return
	}
	// explorer.exe is a GUI process: hiding it would also hide its window.
	_ = exec.Command("explorer.exe", path).Start()
}
