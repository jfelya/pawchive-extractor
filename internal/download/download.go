// Package download fetches file candidates, picking the best available one and
// writing it atomically to disk.
package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pawchive-extractor/internal/resolve"
)

// ErrNoCandidate means every URL returned 4xx.
var ErrNoCandidate = errors.New("download: no candidate URL is available")

// ErrNotAFile means the server answered 200 but the body is not what the
// extension promises (for example an HTML error page).
var ErrNotAFile = errors.New("download: response is not the expected file type")

// Result describes a completed download.
type Result struct {
	Path   string
	Source resolve.Source
	Bytes  int64
	SHA256 string
	Kind   string
}

// ProgressFunc reports bytes written so far.
type ProgressFunc func(written, total int64)

// Client is a downloader with a polite default HTTP client.
type Client struct {
	HTTP      *http.Client
	MaxTries  int
	UserAgent string
}

// New returns a downloader. Storage servers reject requests with no
// User-Agent (403) and browser-identifying ones; an app UA is accepted.
func New() *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout: 30 * time.Minute,
			Transport: &http.Transport{
				MaxIdleConns:        16,
				MaxIdleConnsPerHost: 2,
				IdleConnTimeout:     60 * time.Second,
			},
		},
		MaxTries:  3,
		UserAgent: "pawchive-extractor/0.2",
	}
}

// Fetch tries each candidate in order and writes the first usable one to dest.
func (c *Client) Fetch(ctx context.Context, cands []resolve.Candidate, dest string, progress ProgressFunc) (Result, error) {
	var lastErr error
	for _, cand := range cands {
		res, err := c.fetchOne(ctx, cand, dest, progress)
		if err == nil {
			return res, nil
		}
		if errors.Is(err, ErrNotAFile) {
			lastErr = err
			continue
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = ErrNoCandidate
	}
	return Result{}, lastErr
}

func (c *Client) fetchOne(ctx context.Context, cand resolve.Candidate, dest string, progress ProgressFunc) (Result, error) {
	var resp *http.Response
	var err error
	for attempt := 0; attempt < c.MaxTries; attempt++ {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
		if reqErr != nil {
			return Result{}, reqErr
		}
		// The storage WAF rejects requests without a User-Agent (403) and
		// browser-identifying ones; the app UA is accepted.
		req.Header.Set("User-Agent", c.UserAgent)
		resp, err = c.HTTP.Do(req)
		if err == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if err == nil && resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return Result{}, fmt.Errorf("download: HTTP %d for %s", resp.StatusCode, cand.URL)
		}
		time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
	}
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(resp.Body, head)
	head = head[:n]
	kind := Sniff(head)
	if kind == "html" {
		return Result{}, fmt.Errorf("%w: %s answered with HTML", ErrNotAFile, cand.URL)
	}
	if resolve.IsImage(cand.Name) && kind != "image" && kind != "unknown" {
		return Result{}, fmt.Errorf("%w: %s looks like %s", ErrNotAFile, cand.URL, kind)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return Result{}, err
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return Result{}, err
	}
	hash := sha256.New()
	w := io.MultiWriter(f, hash)
	total := resp.ContentLength
	var written int64
	if _, err := w.Write(head); err != nil {
		f.Close()
		os.Remove(tmp)
		return Result{}, err
	}
	written += int64(len(head))
	buf := make([]byte, 64*1024)
	for {
		nn, rerr := resp.Body.Read(buf)
		if nn > 0 {
			if _, werr := w.Write(buf[:nn]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return Result{}, werr
			}
			written += int64(nn)
			if progress != nil {
				progress(written, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return Result{}, rerr
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return Result{}, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return Result{}, err
	}
	return Result{
		Path:   dest,
		Source: cand.Source,
		Bytes:  written,
		SHA256: hex.EncodeToString(hash.Sum(nil)),
		Kind:   kind,
	}, nil
}

// Sniff classifies the first bytes of a response.
func Sniff(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image"
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image"
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return "image"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image"
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		return "video"
	case len(b) >= 4 && string(b[:2]) == "PK":
		return "archive"
	case len(b) >= 5 && strings.HasPrefix(strings.ToLower(string(b[:5])), "<html"):
		return "html"
	case len(b) >= 5 && strings.HasPrefix(strings.ToLower(string(b[:5])), "<!doc"):
		return "html"
	}
	return "unknown"
}
