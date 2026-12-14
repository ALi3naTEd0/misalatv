package trakt

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// lists holds your Trakt lists (watched, ratings, watchlist) for every Trakt
// value of the same app: the dashboard's parts share one read. A list is read
// again only when /sync/last_activities says it changed. Trakt asks for that,
// and besides each account's allowance it has a limit per internet address,
// with rules it does not publish (trakt-api issue 1107): ask for little.
type lists struct {
	mu        sync.Mutex
	auth      string // whose lists: another sign-in starts over
	activity  map[string]map[string]any
	checkedAt time.Time
	read      map[string]kept // by path
}

type kept struct {
	raw   []byte
	stamp string // its last change on Trakt when it was read
	at    time.Time
}

const (
	// checkEvery is how often Trakt is asked whether a list changed.
	checkEvery = 5 * time.Minute
	// keepFor is how long a list is trusted without reading it again.
	keepFor = 24 * time.Hour
	// pageSize is the most Trakt gives at once; smallPage what it gives when
	// it caps a list lower.
	pageSize, smallPage = 250, 100
)

// pagePause separates the pages of a list, so a long one is not a burst.
var pagePause = 400 * time.Millisecond

var (
	listsMu sync.Mutex
	allOf   = map[string]*lists{}
)

func (t *Trakt) lists() *lists {
	listsMu.Lock()
	defer listsMu.Unlock()
	k := t.base() + "|" + t.ClientID
	l := allOf[k]
	if l == nil {
		l = &lists{}
		allOf[k] = l
	}
	return l
}

// forget drops what is kept of the lists under prefix: MiSalaTV changed them.
func (t *Trakt) forget(prefix string) {
	l := t.lists()
	l.mu.Lock()
	defer l.mu.Unlock()
	for path := range l.read {
		if strings.HasPrefix(path, prefix) {
			delete(l.read, path)
		}
	}
	l.checkedAt = time.Time{}
}

// list reads one of your lists into out (a pointer to a slice). group and
// field name its last change in /sync/last_activities.
func (t *Trakt) list(ctx context.Context, path, group, field string, h map[string]string, out any) error {
	l := t.lists()
	l.mu.Lock()
	defer l.mu.Unlock() // one read at a time: the others wait and reuse it
	if l.auth != h["Authorization"] {
		l.auth, l.activity, l.checkedAt, l.read = h["Authorization"], nil, time.Time{}, map[string]kept{}
	}
	have, ok := l.read[path]
	if time.Since(l.checkedAt) >= checkEvery {
		var act map[string]any
		if err := t.Do(ctx, "GET", t.base()+"/sync/last_activities", h, nil, &act, false); err != nil {
			if ok {
				return json.Unmarshal(have.raw, out) // what we have is still the best answer
			}
			if sink.Waits(err) || ctx.Err() != nil {
				return err
			}
			act = nil // no such answer: read the list in full
		}
		l.activity, l.checkedAt = map[string]map[string]any{}, time.Now()
		for k, v := range act {
			if m, isMap := v.(map[string]any); isMap {
				l.activity[k] = m
			}
		}
	}
	stamp, _ := l.activity[group][field].(string)
	if ok && stamp != "" && stamp == have.stamp && time.Since(have.at) < keepFor {
		return json.Unmarshal(have.raw, out)
	}
	raw, err := t.pages(ctx, path, h)
	if err != nil {
		if ok {
			return json.Unmarshal(have.raw, out)
		}
		return err
	}
	l.read[path] = kept{raw: raw, stamp: stamp, at: time.Now()}
	return json.Unmarshal(raw, out)
}

// pages reads every page of a Trakt list. A server that ignores the page and
// sends it all again is read once.
func (t *Trakt) pages(ctx context.Context, path string, h map[string]string) ([]byte, error) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	items := []json.RawMessage{}
	var first string
	size := smallPage // how many a full page has
	for page := 1; page <= 200; page++ {
		if page > 1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(pagePause):
			}
		}
		var batch []json.RawMessage
		if err := t.Do(ctx, "GET", fmt.Sprintf("%s%s%spage=%d&limit=%d", t.base(), path, sep, page, pageSize), h, nil, &batch, false); err != nil {
			return nil, err
		}
		if len(batch) > 0 {
			if page > 1 && string(batch[0]) == first {
				break // the same page again: paging ignored
			}
			if page == 1 {
				first, size = string(batch[0]), max(size, len(batch))
			}
		}
		items = append(items, batch...)
		if len(batch) < size {
			break
		}
	}
	return json.Marshal(items)
}
