// Package resolve decides which URL gives the best available version of a file.
package resolve

import (
	"net/url"
	"path"
	"strings"

	"pawchive-extractor/internal/pawchive"
)

// Source describes where a candidate URL comes from.
type Source string

const (
	// Full is the archived original on an n* storage server.
	Full Source = "full"
	// Signed is a temporary signed URL issued by the site.
	Signed Source = "signed"
	// Preview is the downscaled thumbnail (long side <= 800 px).
	Preview Source = "preview"
)

// Candidate is one URL to try, best first.
type Candidate struct {
	URL    string
	Source Source
	Name   string
}

// ThumbnailBase is the public image host used for previews.
const ThumbnailBase = "https://img.pawchive.pw/thumbnail/data"

// Candidates returns the URLs to try for a file, in quality order.
// Only pawchive.pw hosts are accepted, so a tampered API response cannot point
// the downloader at an arbitrary server.
func Candidates(f pawchive.File) []Candidate {
	var out []Candidate
	if f.Path != "" && allowedURL(f.Server) {
		u := strings.TrimRight(f.Server, "/") + "/data" + f.Path
		if f.Name != "" {
			u += "?f=" + url.QueryEscape(f.Name)
		}
		out = append(out, Candidate{URL: u, Source: Full, Name: f.Name})
	}
	if f.TempURL != "" && allowedURL(f.TempURL) {
		out = append(out, Candidate{URL: f.TempURL, Source: Signed, Name: f.Name})
	}
	if f.Path != "" {
		out = append(out, Candidate{URL: ThumbnailBase + f.Path, Source: Preview, Name: f.Name})
	}
	return out
}

// allowedURL reports whether a URL belongs to the pawchive.pw domain.
func allowedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "pawchive.pw" || strings.HasSuffix(h, ".pawchive.pw")
}

// Ext returns the lowercase extension of a file name or path, without the dot.
func Ext(name string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
}

// HashFromPath returns the SHA-256 embedded in a kemono-style path
// ("/ab/cd/<64 hex>.jpg"), which is the content hash of the original file.
func HashFromPath(p string) string {
	base := strings.TrimSuffix(path.Base(p), path.Ext(p))
	if len(base) != 64 {
		return ""
	}
	for _, r := range base {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ""
		}
	}
	return base
}

// IsImage reports whether the extension is a raster image we can process.
func IsImage(name string) bool {
	switch Ext(name) {
	case "jpg", "jpeg", "png", "webp", "gif", "bmp":
		return true
	}
	return false
}

// IsVideo reports whether the extension is a video we download untouched.
func IsVideo(name string) bool {
	switch Ext(name) {
	case "mp4", "webm", "mov", "mkv", "avi":
		return true
	}
	return false
}
