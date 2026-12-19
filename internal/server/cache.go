package server

// Small TTL caches for browse data, and the subscriptions feed.

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxFeedChannels = 100

type ttlCache[V any] struct {
	mu  sync.Mutex
	m   map[string]ttlEntry[V]
	ttl time.Duration
	max int
	// keep reports whether a value is complete enough to cache (nil: always).
	keep     func(V) bool
	inflight map[string]*flight[V]
}

type flight[V any] struct {
	done chan struct{}
	v    V
	err  error
}

type ttlEntry[V any] struct {
	at time.Time
	v  V
}

func newCache[V any](ttl time.Duration, max int) *ttlCache[V] {
	return &ttlCache[V]{m: map[string]ttlEntry[V]{}, ttl: ttl, max: max, inflight: map[string]*flight[V]{}}
}

// get returns the cached value or computes it. Errors are not cached. Concurrent
// callers asking for the same key share one computation.
func (c *ttlCache[V]) get(key string, fn func() (V, error)) (V, error) {
	c.mu.Lock()
	if e, ok := c.m[key]; ok && time.Since(e.at) < c.ttl {
		c.mu.Unlock()
		return e.v, nil
	}
	if f := c.inflight[key]; f != nil {
		c.mu.Unlock()
		<-f.done
		return f.v, f.err
	}
	f := &flight[V]{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	f.v, f.err = fn()

	c.mu.Lock()
	delete(c.inflight, key)
	if f.err == nil && (c.keep == nil || c.keep(f.v)) {
		if len(c.m) >= c.max {
			c.evict()
		}
		c.m[key] = ttlEntry[V]{time.Now(), f.v}
	}
	c.mu.Unlock()
	close(f.done)
	return f.v, f.err
}

// evict drops expired entries, then the oldest quarter if the cache is still full.
// The caller holds the lock.
func (c *ttlCache[V]) evict() {
	for k, e := range c.m {
		if time.Since(e.at) >= c.ttl {
			delete(c.m, k)
		}
	}
	if len(c.m) < c.max {
		return
	}
	keys := make([]string, 0, len(c.m))
	for k := range c.m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return c.m[keys[i]].at.Before(c.m[keys[j]].at) })
	for _, k := range keys[:len(keys)/4+1] {
		delete(c.m, k)
	}
}

var (
	watchCache    = newCache[*Watch](10*time.Minute, 300)
	channelCache  = newCache[*Channel](10*time.Minute, 300)
	playlistCache = newCache[*Playlist](10*time.Minute, 200)
	suggestCache  = newCache[[]string](time.Hour, 2000)
	handleCache   = newCache[string](24*time.Hour, 2000)
)

func init() {
	// One half of a watch response failing must not hide related videos for ten minutes.
	watchCache.keep = func(w *Watch) bool { return !w.partial }
}

func withTimeout[V any](ctx context.Context, d time.Duration, fn func(context.Context) (V, error)) (V, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return fn(ctx)
}

func watchCached(ctx context.Context, id string) (*Watch, error) {
	return watchCache.get(id, func() (*Watch, error) {
		return withTimeout(ctx, 25*time.Second, func(ctx context.Context) (*Watch, error) { return watchInfo(ctx, id) })
	})
}

func channelCached(ctx context.Context, id, tab, query string) (*Channel, error) {
	return channelCache.get(id+"\x00"+tab+"\x00"+strings.ToLower(query), func() (*Channel, error) {
		return withTimeout(ctx, 25*time.Second, func(ctx context.Context) (*Channel, error) { return channelPage(ctx, id, tab, query) })
	})
}

func playlistCached(ctx context.Context, id string) (*Playlist, error) {
	return playlistCache.get(id, func() (*Playlist, error) {
		return withTimeout(ctx, 25*time.Second, func(ctx context.Context) (*Playlist, error) { return playlistPage(ctx, id) })
	})
}

func suggestCached(ctx context.Context, q string) ([]string, error) {
	return suggestCache.get(strings.ToLower(q), func() ([]string, error) { return suggest(ctx, q) })
}

func handleCached(ctx context.Context, handle string) (string, error) {
	return handleCache.get(strings.ToLower(handle), func() (string, error) {
		return withTimeout(ctx, 20*time.Second, func(ctx context.Context) (string, error) { return channelByHandle(ctx, handle) })
	})
}

// ---------------------------------------------------------------- subscriptions feed

type Feed struct {
	Items  []Entry  `json:"items"`
	Failed []string `json:"failed,omitempty"` // channel ids that could not be loaded
}

var agoRe = regexp.MustCompile(`(\d+)\s*(second|minute|hour|day|week|month|year)s?\s+ago`)

var unitSeconds = map[string]int64{"second": 1, "minute": 60, "hour": 3600, "day": 86400, "week": 604800, "month": 2629800, "year": 31557600}

// ageSeconds turns "3 days ago" / "Streamed 2 weeks ago" into seconds; unknown text sorts last.
func ageSeconds(published *string) int64 {
	if published == nil {
		return 1 << 40
	}
	m := agoRe.FindStringSubmatch(strings.ToLower(*published))
	if m == nil {
		return 1 << 40
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n * unitSeconds[m[2]]
}

// feed loads each channel's newest videos (cached, six at a time) and merges them newest first.
// feedSem caps upstream calls across all feed requests, not per request.
var feedSem = make(chan struct{}, 8)

func feed(ctx context.Context, ids []string) Feed {
	type result struct {
		id    string
		items []Entry
		err   error
	}
	results := make([]result, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			feedSem <- struct{}{}
			defer func() { <-feedSem }()
			ch, err := channelCached(ctx, id, "videos", "")
			results[i] = result{id: id, err: err}
			if err == nil {
				n := min(len(ch.Items), 12)
				results[i].items = ch.Items[:n]
			}
		}()
	}
	wg.Wait()
	out := Feed{Items: []Entry{}}
	seen := map[string]bool{}
	for _, r := range results {
		if r.err != nil {
			out.Failed = append(out.Failed, r.id)
			continue
		}
		for _, e := range r.items {
			if !seen[e.ID] {
				seen[e.ID] = true
				out.Items = append(out.Items, e)
			}
		}
	}
	sort.SliceStable(out.Items, func(a, b int) bool { return ageSeconds(out.Items[a].Published) < ageSeconds(out.Items[b].Published) })
	return out
}
