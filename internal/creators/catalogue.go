package creators

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"pawchive-extractor/internal/pawchive"
)

const catalogueTTL = 7 * 24 * time.Hour

type catalogueDoc struct {
	LoadedAt time.Time          `json:"loadedAt"`
	Items    []pawchive.Creator `json:"items"`
}

// Catalogue is the site's full creator list, cached on disk so fuzzy search is
// instant after the first load (~18 MB, ~100k entries).
type Catalogue struct {
	mu       sync.RWMutex
	loadMu   sync.Mutex
	path     string
	items    []pawchive.Creator
	loadedAt time.Time
}

// Open loads the cache when present. A corrupt cache is ignored.
func Open(path string) *Catalogue {
	c := &Catalogue{path: path}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return c
	}
	var doc catalogueDoc
	if json.Unmarshal(b, &doc) != nil {
		return c
	}
	c.items = doc.Items
	c.loadedAt = doc.LoadedAt
	return c
}

// Len reports how many creators are loaded.
func (c *Catalogue) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

// Ensure loads the catalogue when empty or older than a week. When the fetch
// fails, a stale cache is still used rather than returning nothing.
func (c *Catalogue) Ensure(ctx context.Context, fetch func(context.Context) ([]pawchive.Creator, error)) error {
	// Serialize loads so a warm-up and a first search do not download twice.
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	c.mu.RLock()
	fresh := len(c.items) > 0 && time.Since(c.loadedAt) < catalogueTTL
	c.mu.RUnlock()
	if fresh {
		return nil
	}
	items, err := fetch(ctx)
	if err != nil {
		c.mu.RLock()
		has := len(c.items) > 0
		c.mu.RUnlock()
		if has {
			return nil
		}
		return err
	}
	c.mu.Lock()
	c.items = items
	c.loadedAt = time.Now().UTC()
	c.mu.Unlock()
	c.save()
	return nil
}

func (c *Catalogue) save() {
	if c.path == "" {
		return
	}
	c.mu.RLock()
	doc := catalogueDoc{LoadedAt: c.loadedAt, Items: c.items}
	c.mu.RUnlock()
	b, err := json.Marshal(doc)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, c.path)
}

// Search ranks creators by name similarity: exact, prefix, contains, tokens,
// then edit distance for typos. Popularity only breaks ties.
func (c *Catalogue) Search(query string, limit int) []pawchive.Creator {
	q := normalizeName(query)
	if q == "" {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	type hit struct {
		item  pawchive.Creator
		score float64
	}
	hits := make([]hit, 0, 32)
	for _, item := range c.items {
		s := scoreName(item.Name, q)
		if slug := scoreName(item.PublicID, q); slug > s {
			s = slug
		}
		if s <= 0 {
			continue
		}
		// Popularity only nudges near-ties; it must not outrank a closer name.
		if item.Favorited > 0 {
			s += math.Log10(float64(item.Favorited) + 1)
		}
		hits = append(hits, hit{item: item, score: s})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].item.Favorited != hits[j].item.Favorited {
			return hits[i].item.Favorited > hits[j].item.Favorited
		}
		return hits[i].item.Name < hits[j].item.Name
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]pawchive.Creator, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.item)
	}
	return out
}

func normalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func scoreName(name, q string) float64 {
	n := normalizeName(name)
	if n == "" {
		return 0
	}
	if n == q {
		return 1000
	}
	if strings.HasPrefix(n, q) {
		// Prefix matches are all close; the extra letters should not bury a
		// well-known name ("EggCandy" vs "Eggs").
		penalty := float64(len(n)-len(q)) * 0.2
		if penalty > 20 {
			penalty = 20
		}
		return 900 - penalty
	}
	if i := strings.Index(n, q); i >= 0 {
		return 800 - float64(i*2)
	}
	if hasAllTokens(n, q) {
		return 700
	}
	if len(q) < 3 {
		return 0
	}
	d := levenshtein(n, q)
	longest := len([]rune(n))
	if lq := len([]rune(q)); lq > longest {
		longest = lq
	}
	sim := 1 - float64(d)/float64(longest)
	if sim < 0.55 {
		return 0
	}
	return 600 * sim
}

func hasAllTokens(name, q string) bool {
	tokens := strings.Fields(q)
	if len(tokens) < 2 {
		return false
	}
	for _, t := range tokens {
		if !strings.Contains(name, t) {
			return false
		}
	}
	return true
}

func levenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := 0; j <= len(br); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
