package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// Cache keeps every TMDB answer a replay needed in a file, so the next
// replay sees the same catalog: a change in the result is then the code's,
// not TMDB's. Refresh it (delete the file) to replay against today's TMDB.
type Cache struct {
	Inner identify.Catalog
	Path  string

	mu      sync.Mutex
	entries map[string]json.RawMessage
	dirty   bool
	Misses  int // answers that came from TMDB this run
}

type cached struct {
	NotFound bool            `json:"nf,omitempty"`
	V        json.RawMessage `json:"v,omitempty"`
}

// OpenCache loads the file (none yet is an empty cache).
func OpenCache(inner identify.Catalog, path string) (*Cache, error) {
	c := &Cache{Inner: inner, Path: path, entries: map[string]json.RawMessage{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	return c, json.Unmarshal(b, &c.entries)
}

// Save writes the file when something new came in.
func (c *Cache) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.dirty {
		return nil
	}
	return writeJSON(c.Path, c.entries)
}

func through[T any](c *Cache, ctx context.Context, k string, fetch func() (T, error)) (T, error) {
	var zero T
	c.mu.Lock()
	raw, ok := c.entries[k]
	c.mu.Unlock()
	if ok {
		var e cached
		if err := json.Unmarshal(raw, &e); err == nil {
			if e.NotFound {
				return zero, identify.ErrNotFound
			}
			var v T
			if err := json.Unmarshal(e.V, &v); err == nil {
				return v, nil
			}
		}
	}
	v, err := fetch()
	var e cached
	switch {
	case errors.Is(err, identify.ErrNotFound):
		e.NotFound = true
	case err != nil:
		return zero, err // not cached: a network error is not an answer
	default:
		if e.V, err = json.Marshal(v); err != nil {
			return zero, err
		}
	}
	raw, _ = json.Marshal(e)
	c.mu.Lock()
	c.entries[k], c.dirty = raw, true
	c.Misses++
	c.mu.Unlock()
	if e.NotFound {
		return zero, identify.ErrNotFound
	}
	return v, nil
}

// langs keys an answer by the hint's languages too: the same season gives
// more names when Auto matches Korean text.
func langs(ctx context.Context) string { return strings.Join(identify.HintLanguages(ctx), ",") }

// Uncached is the catalog behind the cache, for lookups not worth keeping
// (an import's thousands of titles).
func (c *Cache) Uncached() identify.Catalog { return c.Inner }

func (c *Cache) Search(ctx context.Context, q string) ([]identify.Title, error) {
	return through(c, ctx, "search:"+langs(ctx)+":"+q, func() ([]identify.Title, error) { return c.Inner.Search(ctx, q) })
}

func (c *Cache) Get(ctx context.Context, k identify.Kind, id int) (identify.Title, error) {
	return through(c, ctx, fmt.Sprintf("get:%s:%d", k, id), func() (identify.Title, error) { return c.Inner.Get(ctx, k, id) })
}

func (c *Cache) Season(ctx context.Context, show, season int) ([]identify.Episode, error) {
	return through(c, ctx, fmt.Sprintf("season:%s:%d:%d", langs(ctx), show, season), func() ([]identify.Episode, error) {
		return c.Inner.Season(ctx, show, season)
	})
}

func (c *Cache) Find(ctx context.Context, id, source string) ([]identify.Title, error) {
	return through(c, ctx, "find:"+source+":"+id, func() ([]identify.Title, error) { return c.Inner.Find(ctx, id, source) })
}

// Providers passes through when the catalog has them (TMDB does).
func (c *Cache) Providers(ctx context.Context, k identify.Kind, id int) (map[string][]int, error) {
	pc, ok := c.Inner.(identify.ProviderCatalog)
	if !ok {
		return nil, identify.ErrNotFound
	}
	return through(c, ctx, fmt.Sprintf("providers:%s:%d", k, id), func() (map[string][]int, error) { return pc.Providers(ctx, k, id) })
}

// Availability passes through when the catalog has it (TMDB does).
func (c *Cache) Availability(ctx context.Context, k identify.Kind, id int) (map[string]identify.Where, error) {
	ac, ok := c.Inner.(identify.AvailabilityCatalog)
	if !ok {
		return nil, identify.ErrNotFound
	}
	return through(c, ctx, fmt.Sprintf("where:%s:%d", k, id), func() (map[string]identify.Where, error) { return ac.Availability(ctx, k, id) })
}

// PersonMovies passes through when the catalog has them (TMDB does).
func (c *Cache) PersonMovies(ctx context.Context, name string) ([]identify.Title, error) {
	pc, ok := c.Inner.(identify.PeopleCatalog)
	if !ok {
		return nil, nil
	}
	return through(c, ctx, "people:"+name, func() ([]identify.Title, error) { return pc.PersonMovies(ctx, name) })
}

// SearchYear passes through when the catalog has it (TMDB does).
func (c *Cache) SearchYear(ctx context.Context, k identify.Kind, q string, year int) ([]identify.Title, error) {
	yc, ok := c.Inner.(identify.YearCatalog)
	if !ok {
		return nil, nil
	}
	return through(c, ctx, fmt.Sprintf("year:%s:%s:%d:%s", langs(ctx), k, year, q), func() ([]identify.Title, error) { return yc.SearchYear(ctx, k, q, year) })
}

// FilmsAlsoNamed passes through when the catalog has it (TMDB does).
func (c *Cache) FilmsAlsoNamed(ctx context.Context, q string) ([]identify.Title, error) {
	ac, ok := c.Inner.(identify.AlsoNamedCatalog)
	if !ok {
		return nil, nil
	}
	return through(c, ctx, "also:"+q, func() ([]identify.Title, error) { return ac.FilmsAlsoNamed(ctx, q) })
}

// AltTitles passes through when the catalog has them (TMDB does).
func (c *Cache) AltTitles(ctx context.Context, k identify.Kind, id int) ([]string, error) {
	ac, ok := c.Inner.(identify.AltTitleCatalog)
	if !ok {
		return nil, identify.ErrNotFound
	}
	return through(c, ctx, fmt.Sprintf("alt:%s:%d", k, id), func() ([]string, error) { return ac.AltTitles(ctx, k, id) })
}

// EpisodeNames passes through when the catalog has them (TMDB does).
func (c *Cache) EpisodeNames(ctx context.Context, show, season, episode int) ([]string, error) {
	nc, ok := c.Inner.(identify.EpisodeNamesCatalog)
	if !ok {
		return nil, nil
	}
	return through(c, ctx, fmt.Sprintf("epnames:%d:%d:%d", show, season, episode), func() ([]string, error) {
		return nc.EpisodeNames(ctx, show, season, episode)
	})
}
