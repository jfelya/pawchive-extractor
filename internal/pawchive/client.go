package pawchive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the only site the extractor talks to.
	DefaultBaseURL = "https://pawchive.pw"
	// PageSize is the fixed page size of the API.
	PageSize = 50
)

// HTTPError describes a non-2xx response.
type HTTPError struct {
	StatusCode int
	URL        string
	RetryAfter time.Duration
	Body       string
}

func (e *HTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("pawchive: HTTP %d for %s: %s", e.StatusCode, e.URL, e.Body)
	}
	return fmt.Sprintf("pawchive: HTTP %d for %s", e.StatusCode, e.URL)
}

// Client is a polite, retrying client for the public API.
type Client struct {
	BaseURL    string
	HTTP       *http.Client
	Limiter    *Limiter
	UserAgent  string
	MaxRetries int
}

// New returns a client configured for the real site (1 req/s, burst 2).
func New() *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		HTTP:       &http.Client{Timeout: 90 * time.Second},
		Limiter:    NewLimiter(1, 2),
		UserAgent:  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) pawchive-extractor/0.1",
		MaxRetries: 5,
	}
}

// NewWithBase is used by tests to point at a local server.
func NewWithBase(base string) *Client {
	c := New()
	c.BaseURL = strings.TrimRight(base, "/")
	return c
}

// UserPosts lists posts of one creator, optionally filtered by a query.
func (c *Client) UserPosts(ctx context.Context, service, user string, offset int, query string) ([]PostSummary, error) {
	q := url.Values{}
	q.Set("o", strconv.Itoa(offset))
	if query != "" {
		q.Set("q", query)
	}
	var out []PostSummary
	err := c.getJSON(ctx, fmt.Sprintf("/api/v1/%s/user/%s?%s", esc(service), esc(user), q.Encode()), &out)
	return out, err
}

// SearchPosts searches every post on the site.
func (c *Client) SearchPosts(ctx context.Context, query string, offset int) ([]PostSummary, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("o", strconv.Itoa(offset))
	var out []PostSummary
	err := c.getJSON(ctx, "/api/v1/posts?"+q.Encode(), &out)
	return out, err
}

// Post fetches the full detail of a single post.
func (c *Client) Post(ctx context.Context, service, user, id string) (*Post, error) {
	var out Post
	err := c.getJSON(ctx, fmt.Sprintf("/api/v1/%s/user/%s/post/%s", esc(service), esc(user), esc(id)), &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Creators downloads the site-wide creator catalogue (~16 MB).
func (c *Client) Creators(ctx context.Context) ([]Creator, error) {
	var out []Creator
	err := c.getJSON(ctx, "/api/v1/creators", &out)
	return out, err
}

// GetText fetches a page body. Used only to read the creator name meta tag;
// the HTML is never rendered.
func (c *Client) GetText(ctx context.Context, path string) (string, error) {
	resp, err := c.do(ctx, strings.TrimRight(c.BaseURL, "/")+path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return string(b), err
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	resp, err := c.do(ctx, strings.TrimRight(c.BaseURL, "/")+path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("pawchive: decode %s: %w", path, err)
	}
	return nil
}

func (c *Client) do(ctx context.Context, fullURL string) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		if c.Limiter != nil {
			if err := c.Limiter.Wait(ctx); err != nil {
				return nil, err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return nil, err
		}
		if c.UserAgent != "" {
			req.Header.Set("User-Agent", c.UserAgent)
		}
		req.Header.Set("Accept", "application/json")

		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if attempt == c.MaxRetries {
				return nil, err
			}
			if err := sleep(ctx, backoff(attempt, 0)); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		herr := &HTTPError{
			StatusCode: resp.StatusCode,
			URL:        fullURL,
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
			Body:       strings.TrimSpace(string(body)),
		}
		lastErr = herr

		if !retryable(resp.StatusCode) || attempt == c.MaxRetries {
			return nil, herr
		}
		if err := sleep(ctx, backoff(attempt, herr.RetryAfter)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func retryable(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// backoff returns 1s, 2s, 4s... with jitter, never less than retryAfter.
func backoff(attempt int, retryAfter time.Duration) time.Duration {
	d := time.Second << uint(attempt) // 1s, 2s, 4s, 8s, 16s, 32s
	if d > time.Minute {
		d = time.Minute
	}
	jitter := time.Duration(rand.Int63n(int64(d / 4)))
	d += jitter
	if retryAfter > d {
		d = retryAfter
	}
	return d
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func esc(s string) string { return url.PathEscape(s) }
