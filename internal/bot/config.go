package bot

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Config is the bot's own configuration. It lives next to the app's
// config.json, never in the repository.
type Config struct {
	Token           string `json:"-"`
	TokenEnc        string `json:"tokenEnc,omitempty"`
	ChatID          int64  `json:"chatId"`
	UserID          int64  `json:"userId"`
	PairingCode     string `json:"pairingCode,omitempty"`
	PollTimeout     int    `json:"pollTimeoutSeconds"`
	ProgressSeconds int    `json:"progressSeconds"`
	MaxQueue        int    `json:"maxQueue"`
}

// DefaultConfig returns the bot defaults.
func DefaultConfig() Config {
	return Config{PollTimeout: 25, ProgressSeconds: 5, MaxQueue: 2000}
}

// LoadConfig reads bot.json, decrypts the token and applies defaults.
// PAWCHIVE_BOT_TOKEN overrides the stored token (useful for a quick test).
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, err
		}
	}
	if cfg.PollTimeout <= 0 {
		cfg.PollTimeout = 25
	}
	if cfg.ProgressSeconds <= 0 {
		cfg.ProgressSeconds = 5
	}
	if cfg.MaxQueue <= 0 {
		cfg.MaxQueue = 2000
	}
	if cfg.TokenEnc != "" && cfg.Token == "" {
		tok, err := unprotect(cfg.TokenEnc)
		if err != nil {
			return cfg, err
		}
		cfg.Token = tok
	}
	if env := strings.TrimSpace(os.Getenv("PAWCHIVE_BOT_TOKEN")); env != "" {
		cfg.Token = env
	}
	return cfg, nil
}

// Save writes bot.json atomically, encrypting the token at rest.
func (c Config) Save(path string) error {
	if c.Token != "" {
		enc, err := protect(c.Token)
		if err != nil {
			return err
		}
		c.TokenEnc = enc
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NewPairingCode returns a short code the owner sends with /start to authorize
// the chat. It is cleared once paired.
func NewPairingCode() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "PAWCHV"
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b[:])
}
