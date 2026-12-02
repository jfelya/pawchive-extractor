package core

import (
	"context"
	stdhtml "html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/resolve"
)

// Link is one URL found in a post body.
type Link struct {
	URL  string `json:"url"`
	Host string `json:"host"`
	Kind string `json:"kind"` // direct | cloud | other
}

// ExtractLinks lists URLs from a post body and classifies them.
func ExtractLinks(content string) []Link {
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
func (c *Core) CreatorTotal(ctx context.Context, service, user string) int {
	if !validService(service) || !isNumeric(user) {
		return 0
	}
	key := service + "/" + user
	c.totMu.Lock()
	if n, ok := c.totals[key]; ok {
		c.totMu.Unlock()
		return n
	}
	c.totMu.Unlock()

	body, err := c.API.GetText(ctxOr(ctx), "/"+service+"/user/"+user)
	if err != nil {
		return 0
	}
	m := totalRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if n > 0 {
		c.totMu.Lock()
		c.totals[key] = n
		c.totMu.Unlock()
	}
	return n
}

var totalRe = regexp.MustCompile(`of\s*([\d,]+)`)

// PostLinks fetches a post and returns its external links.
func (c *Core) PostLinks(ctx context.Context, service, user, postID string) ([]Link, error) {
	post, err := c.API.Post(ctxOr(ctx), service, user, postID)
	if err != nil {
		return nil, err
	}
	return ExtractLinks(post.Content), nil
}

// ListPosts returns a page of posts for a creator.
func (c *Core) ListPosts(ctx context.Context, service, user string, offset int, query string) ([]pawchive.PostSummary, error) {
	return c.API.UserPosts(ctxOr(ctx), service, user, offset, query)
}

// GetPost returns one post with its files.
func (c *Core) GetPost(ctx context.Context, service, user, id string) (*pawchive.Post, error) {
	return c.API.Post(ctxOr(ctx), service, user, id)
}

// SearchPosts searches every creator.
func (c *Core) SearchPosts(ctx context.Context, q string, offset int) ([]pawchive.PostSummary, error) {
	return c.API.SearchPosts(ctxOr(ctx), q, offset)
}

func ctxOr(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// ParseInput understands a creator URL, a post URL, a bare host/path, or a
// plain search term.
func ParseInput(raw string) map[string]string {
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

// ValidService reports whether a service name is safe to put in a URL.
func ValidService(s string) bool { return serviceRe.MatchString(s) }

func validService(s string) bool { return serviceRe.MatchString(s) }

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
func (c *Core) ListCreators(ctx context.Context) ([]CreatorHit, error) {
	body, err := c.API.GetText(ctxOr(ctx), "/artists")
	if err != nil {
		return nil, err
	}
	return parseCreators(body), nil
}

// TopCreators returns the site's most popular creators, as the site itself
// ranks them. The list changes over time; it is fetched on demand.
func (c *Core) TopCreators(ctx context.Context, n int) ([]CreatorHit, error) {
	body, err := c.API.GetText(ctxOr(ctx), "/artists?sort_by=favorited&order=desc")
	if err != nil {
		return nil, err
	}
	hits := parseCreators(body)
	if n > 0 && len(hits) > n {
		hits = hits[:n]
	}
	return hits, nil
}

// CreatorCatalogue downloads the full creator list (~18 MB). Kept for callers
// that need the raw models; Core.SearchCreators caches it.
func (c *Core) CreatorCatalogue(ctx context.Context) ([]pawchive.Creator, error) {
	return c.API.Creators(ctxOr(ctx))
}

// WarmCreators downloads the creator catalogue if it is missing or stale, so
// the first search is instant. The app and the bot share the cache file.
func (c *Core) WarmCreators(ctx context.Context) error {
	if c.Cat == nil {
		return nil
	}
	return c.Cat.Ensure(ctxOr(ctx), c.API.Creators)
}

// SearchCreators finds creators by name. Names are matched against the cached
// full catalogue: exact, prefix, substring, then edit distance for typos.
func (c *Core) SearchCreators(ctx context.Context, query string) ([]CreatorHit, error) {
	return c.FindCreators(ctx, query, 30)
}

// FindCreators is SearchCreators with an explicit result limit.
func (c *Core) FindCreators(ctx context.Context, query string, limit int) ([]CreatorHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return c.ListCreators(ctx)
	}
	if c.Cat == nil {
		return nil, nil
	}
	if err := c.Cat.Ensure(ctxOr(ctx), c.API.Creators); err != nil && c.Cat.Len() == 0 {
		return nil, err
	}
	items := c.Cat.Search(q, limit)
	out := make([]CreatorHit, 0, len(items))
	for _, it := range items {
		if it.ID == "" {
			continue
		}
		name := it.Name
		if name == "" {
			name = it.PublicID
		}
		out = append(out, CreatorHit{
			Service:      it.Service,
			User:         it.ID,
			Name:         name,
			ServiceLabel: serviceLabel(it.Service),
			IconURL:      "https://pawchive.pw/icons/" + it.Service + "/" + it.ID,
		})
	}
	return out, nil
}

func serviceLabel(service string) string {
	switch service {
	case "patreon":
		return "Patreon"
	case "fanbox":
		return "Fanbox"
	case "discord":
		return "Discord"
	}
	return service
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
func (c *Core) CreatorProfile(ctx context.Context, service, user string) CreatorProfile {
	p := CreatorProfile{Name: user, IconURL: "https://pawchive.pw/icons/" + service + "/" + user}
	if !validService(service) || !isNumeric(user) {
		return p
	}
	body, err := c.API.GetText(ctxOr(ctx), "/"+service+"/user/"+user)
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
func (c *Core) CreatorName(ctx context.Context, service, user string) string {
	if !validService(service) || !isNumeric(user) {
		return ""
	}
	body, err := c.API.GetText(ctxOr(ctx), "/"+service+"/user/"+user)
	if err != nil {
		return ""
	}
	if m := artistRe.FindStringSubmatch(body); len(m) > 1 {
		return stdhtml.UnescapeString(m[1])
	}
	return ""
}
