// Package pawchive implements a read-only client for the public pawchive.pw API.
//
// The API requires no authentication. Everything here is plain HTTP + JSON;
// the site's JavaScript is never executed.
package pawchive

// File is one downloadable artifact attached to a post: the main file, an
// attachment, or a preview. Path and Server together build the original URL.
type File struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Server      string `json:"server"`
	PreviewOnly bool   `json:"preview_only,omitempty"`
	TempURL     string `json:"temp_url,omitempty"`
	TempExpires string `json:"temp_expires,omitempty"`
}

// Empty reports whether the file slot carries no data.
func (f File) Empty() bool { return f.Path == "" && f.Name == "" }

// Post is a full post record returned by the detail endpoint.
type Post struct {
	ID            string  `json:"id"`
	User          string  `json:"user"`
	Service       string  `json:"service"`
	Title         string  `json:"title"`
	Content       string  `json:"content"`
	Embed         any     `json:"embed"`
	SharedFile    bool    `json:"shared_file"`
	Added         string  `json:"added"`
	Published     string  `json:"published"`
	Edited        *string `json:"edited"`
	File          File    `json:"file"`
	Attachments   []File  `json:"attachments"`
	Poll          any     `json:"poll"`
	Captions      any     `json:"captions"`
	Tags          any     `json:"tags"`
	Origin        string  `json:"origin"`
	PreviewState  string  `json:"preview_state"`
	HasFull       bool    `json:"has_full"`
	DetailFetched bool    `json:"detail_fetched"`
}

// Files returns the main file plus attachments, skipping empty slots.
func (p Post) Files() []File {
	out := make([]File, 0, 1+len(p.Attachments))
	if !p.File.Empty() {
		out = append(out, p.File)
	}
	for _, a := range p.Attachments {
		if !a.Empty() {
			out = append(out, a)
		}
	}
	return out
}

// PostSummary is the lighter record returned by list and search endpoints.
type PostSummary struct {
	ID           string `json:"id"`
	User         string `json:"user"`
	Service      string `json:"service"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	Substring    string `json:"substring,omitempty"`
	Published    string `json:"published"`
	File         File   `json:"file"`
	Attachments  []File `json:"attachments"`
	PreviewState string `json:"preview_state"`
	HasFull      bool   `json:"has_full"`
	Origin       string `json:"origin"`
}

// Creator is one entry of the site-wide creator catalogue.
type Creator struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	PublicID     string `json:"public_id"`
	Service      string `json:"service"`
	Indexed      int64  `json:"indexed"`
	Updated      int64  `json:"updated"`
	Favorited    int    `json:"favorited"`
	EverImported bool   `json:"ever_imported"`
}
