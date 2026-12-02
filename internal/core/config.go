// Package core is the headless engine of Pawchive Extractor: configuration,
// index, post lookup and download orchestration. The desktop app and the
// Telegram bot are thin adapters over this package.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"pawchive-extractor/internal/creators"
	"pawchive-extractor/internal/download"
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

// DefaultConfig returns the same defaults the desktop app ships with.
func DefaultConfig() Config {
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

// DefaultDir is the per-user data directory shared by the app and the bot.
func DefaultDir() string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "PawchiveExtractor")
}

// Fetcher is the download seam, so tests and dry runs can replace the network.
type Fetcher interface {
	Fetch(ctx context.Context, cands []resolve.Candidate, dest string, progress download.ProgressFunc) (download.Result, error)
}

// Event is a progress notification. The app re-emits them as Wails events;
// the bot turns them into a Telegram status message.
type Event struct {
	Type    string      `json:"type"` // file | progress
	PostID  string      `json:"postId"`
	Name    string      `json:"name"`
	Written int64       `json:"written"`
	Total   int64       `json:"total"`
	File    *FileResult `json:"file,omitempty"`
}

// Core is the shared engine.
type Core struct {
	Dir string
	API *pawchive.Client
	DL  Fetcher
	IDX *store.Store
	Cat *creators.Catalogue

	mu     sync.Mutex
	cfg    Config
	sinkMu sync.RWMutex
	sink   func(Event)

	totMu  sync.Mutex
	totals map[string]int
}

// Open loads the index and configuration from dir, creating them when missing.
func Open(dir string) (*Core, error) {
	if dir == "" {
		dir = DefaultDir()
	}
	idx, err := store.Open(filepath.Join(dir, "index.json"))
	if err != nil {
		fallback := filepath.Join(os.TempDir(), "pawchive-index.json")
		idx, err = store.Open(fallback)
		if err != nil {
			return nil, err
		}
	}
	c := &Core{
		Dir:    dir,
		API:    pawchive.New(),
		DL:     download.New(),
		IDX:    idx,
		Cat:    creators.Open(filepath.Join(dir, "creators-cache.json")),
		cfg:    DefaultConfig(),
		totals: map[string]int{},
	}
	if err := c.LoadConfig(); err != nil {
		return nil, err
	}
	return c, nil
}

// SetEventSink installs the progress consumer (nil disables notifications).
func (c *Core) SetEventSink(fn func(Event)) {
	c.sinkMu.Lock()
	c.sink = fn
	c.sinkMu.Unlock()
}

func (c *Core) emit(e Event) {
	c.sinkMu.RLock()
	fn := c.sink
	c.sinkMu.RUnlock()
	if fn != nil {
		fn(e)
	}
}

// Config returns a copy of the current configuration.
func (c *Core) Config() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

func (c *Core) configPath() string { return filepath.Join(c.Dir, "config.json") }

// LoadConfig reads config.json and applies the version migrations.
func (c *Core) LoadConfig() error {
	b, err := os.ReadFile(c.configPath())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		c.applyLimiter(c.cfg)
		return nil
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		// Keep the unreadable file for recovery and start from defaults instead
		// of refusing to launch.
		_ = os.Rename(c.configPath(), c.configPath()+".corrupt")
		c.applyLimiter(c.cfg)
		return nil
	}
	if cfg.DestRoot == "" {
		cfg.DestRoot = DefaultConfig().DestRoot
	}
	if cfg.PreviewQuality <= 0 {
		cfg.PreviewQuality = 99
	}
	migrated := false
	if cfg.ConfigVersion < 2 {
		cfg.ConfigVersion = 2
		cfg.KeepOriginal = false
		migrated = true
	}
	if cfg.ConfigVersion < 3 {
		cfg.ConfigVersion = 3
		cfg.Upscale = true
		migrated = true
	}
	if cfg.ConfigVersion < 4 {
		cfg.ConfigVersion = 4
		cfg.Remember = true
		migrated = true
	}
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
	if migrated {
		_ = c.saveConfig()
	}
	c.applyLimiter(cfg)
	return nil
}

// SaveConfig persists a configuration and applies the rate limit.
func (c *Core) SaveConfig(cfg Config) error {
	c.mu.Lock()
	c.cfg = cfg
	c.mu.Unlock()
	c.applyLimiter(cfg)
	return c.saveConfig()
}

func (c *Core) applyLimiter(cfg Config) {
	if cfg.RatePerSecond > 0 {
		c.API.Limiter = pawchive.NewLimiter(cfg.RatePerSecond, 2)
	}
}

func (c *Core) saveConfig() error {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.configPath())
}

// ReloadIndex re-reads index.json so records written by the other process are
// visible before a download decides what is already present.
func (c *Core) ReloadIndex() error { return c.IDX.Reload() }
