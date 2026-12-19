package server

// Search and resolve with caching. Concurrent resolves of the same id share one
// upstream call (the browser fires several range requests at once).

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// APIError maps straight to an HTTP status + JSON message.
type APIError struct {
	Status int
	Msg    string
}

func (e *APIError) Error() string { return e.Msg }

const (
	searchTTL      = time.Hour
	searchCacheMax = 200
	resolveMargin  = 5 * time.Minute // stop using a cached stream URL this long before it expires
)

type SearchResult struct {
	Source       string  `json:"source"`
	Cached       bool    `json:"cached"`
	Items        []Entry `json:"items"`
	Continuation string  `json:"continuation,omitempty"`
}

type searchEntry struct {
	expires time.Time
	used    time.Time
	res     SearchResult
}

var searchCache = struct {
	sync.Mutex
	m map[string]*searchEntry
}{m: map[string]*searchEntry{}}

func itemsToEntries(items []Item) []Entry {
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		out = append(out, Entry{Kind: "video", ID: it.ID, Title: it.Title, Author: it.Author, Duration: it.Duration, Views: it.Views, Published: it.Published})
	}
	return out
}

func search(ctx context.Context, q, filter string) (SearchResult, error) {
	key := filter + "\x00" + strings.Join(strings.Fields(strings.ToLower(q)), " ")
	searchCache.Lock()
	if e := searchCache.m[key]; e != nil && time.Now().Before(e.expires) {
		e.used = time.Now()
		r := e.res
		searchCache.Unlock()
		r.Cached = true
		return r, nil
	}
	searchCache.Unlock()

	type backend struct {
		name string
		fn   func() (*Page, error)
	}
	plain := func(fn func() ([]Item, error)) func() (*Page, error) {
		return func() (*Page, error) {
			items, err := fn()
			if err != nil {
				return nil, err
			}
			return &Page{Items: itemsToEntries(items)}, nil
		}
	}
	// The WEB client is the only backend with channels, playlists, filters and paging.
	backends := []backend{{"innertube", func() (*Page, error) { return webSearch(ctx, q, filter, "") }}}
	if filter == "" {
		if key := strings.TrimSpace(os.Getenv("YOUTUBE_API_KEY")); key != "" {
			backends = append(backends, backend{"dataapi", plain(func() ([]Item, error) { return dataAPISearch(ctx, q, key) })})
		}
		backends = append(backends,
			backend{"innertube-android", plain(func() ([]Item, error) { return innertubeSearch(ctx, q) })},
			backend{"piped", plain(func() ([]Item, error) { return pipedSearch(ctx, q) })})
	}

	var errs []string
	emptyFrom := ""
	for _, b := range backends {
		page, err := b.fn()
		if err != nil {
			log.Printf("search failed: %s: %v", b.name, err)
			errs = append(errs, b.name+": "+err.Error())
			continue
		}
		if len(page.Items) > 0 {
			res := SearchResult{Source: b.name, Items: page.Items, Continuation: page.Continuation}
			searchCache.Lock()
			searchCache.m[key] = &searchEntry{expires: time.Now().Add(searchTTL), used: time.Now(), res: res}
			for len(searchCache.m) > searchCacheMax {
				var oldK string
				var oldT time.Time
				for k, e := range searchCache.m {
					if oldK == "" || e.used.Before(oldT) {
						oldK, oldT = k, e.used
					}
				}
				delete(searchCache.m, oldK)
			}
			searchCache.Unlock()
			return res, nil
		}
		log.Printf("search: %s: no results", b.name)
		if emptyFrom == "" {
			emptyFrom = b.name
		}
	}
	if emptyFrom != "" && len(errs) < len(backends) {
		// Somebody answered properly but had nothing: a genuine empty result.
		return SearchResult{Source: emptyFrom, Items: []Entry{}}, nil
	}
	return SearchResult{}, &APIError{http.StatusBadGateway, "Search failed on all backends. " + strings.Join(errs, "; ")}
}

type resolveCall struct {
	done chan struct{}
	info *StreamInfo
	err  error
}

var resolver = struct {
	sync.Mutex
	cache    map[string]*StreamInfo
	inflight map[string]*resolveCall
	failed   map[string]resolveFailure
}{cache: map[string]*StreamInfo{}, inflight: map[string]*resolveCall{}, failed: map[string]resolveFailure{}}

const resolveFailTTL = 45 * time.Second

type resolveFailure struct {
	at  time.Time
	err error
}

func fresh(i *StreamInfo) bool {
	return time.Unix(i.Expires, 0).Add(-resolveMargin).After(time.Now())
}

func resolve(ctx context.Context, id string) (*StreamInfo, error) {
	resolver.Lock()
	if i := resolver.cache[id]; i != nil && fresh(i) {
		resolver.Unlock()
		return i, nil
	}
	// A video that could not be resolved a moment ago will not resolve now. Without
	// this, each retry by the player costs the whole backend chain again.
	if f, ok := resolver.failed[id]; ok && time.Since(f.at) < resolveFailTTL {
		resolver.Unlock()
		return nil, f.err
	}
	call := resolver.inflight[id]
	if call == nil {
		call = &resolveCall{done: make(chan struct{})}
		resolver.inflight[id] = call
		resolver.Unlock()
		// Detached from the request: other waiters may still want the answer.
		go func() {
			call.info, call.err = resolveUncached(context.Background(), id)
			resolver.Lock()
			if call.err == nil {
				// Signed URLs expire: drop the stale ones so the map stays small.
				for k, i := range resolver.cache {
					if !fresh(i) {
						delete(resolver.cache, k)
					}
				}
				resolver.cache[id] = call.info
				delete(resolver.failed, id)
			} else {
				for k, f := range resolver.failed {
					if time.Since(f.at) >= resolveFailTTL {
						delete(resolver.failed, k)
					}
				}
				if len(resolver.failed) < 2000 {
					resolver.failed[id] = resolveFailure{time.Now(), call.err}
				}
			}
			delete(resolver.inflight, id)
			resolver.Unlock()
			close(call.done)
		}()
	} else {
		resolver.Unlock()
	}
	select {
	case <-call.done:
		return call.info, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func resolveUncached(ctx context.Context, id string) (*StreamInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var errs []string
	for _, b := range []struct {
		name string
		fn   func(context.Context, string) (*StreamInfo, error)
	}{{"innertube", innertubeResolve}, {"piped", pipedResolve}} {
		info, err := b.fn(ctx, id)
		if err == nil {
			return info, nil
		}
		log.Printf("resolve failed: %s: %v", b.name, err)
		errs = append(errs, b.name+": "+err.Error())
	}
	return nil, &APIError{http.StatusBadGateway, "Could not resolve video. " + strings.Join(errs, "; ")}
}

// dropResolution forgets a cached URL, but only if it is still the one that failed.
func dropResolution(id, badURL string) {
	resolver.Lock()
	if cur := resolver.cache[id]; cur != nil && cur.URL == badURL {
		delete(resolver.cache, id)
	}
	resolver.Unlock()
}

var metaCache = struct {
	sync.Mutex
	m map[string]metaEntry
}{m: map[string]metaEntry{}}

type metaEntry struct {
	at   time.Time
	meta *Meta
}

// getMeta prefers a fresh resolve (already paid for), then a cached or new metadata lookup.
func getMeta(ctx context.Context, id string) (*Meta, error) {
	resolver.Lock()
	if i := resolver.cache[id]; i != nil && fresh(i) {
		resolver.Unlock()
		return &Meta{ID: id, Title: i.Title, Author: i.Author, Duration: i.Duration, Views: i.Views}, nil
	}
	resolver.Unlock()
	metaCache.Lock()
	if e, ok := metaCache.m[id]; ok && time.Since(e.at) < 30*time.Minute {
		metaCache.Unlock()
		return e.meta, nil
	}
	metaCache.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	m, err := innertubeMeta(ctx, id)
	if err != nil {
		return nil, err
	}
	metaCache.Lock()
	if len(metaCache.m) > 1000 {
		clear(metaCache.m)
	}
	metaCache.m[id] = metaEntry{time.Now(), m}
	metaCache.Unlock()
	return m, nil
}
