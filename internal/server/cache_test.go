package server

// Tests for cache.go: ageSeconds, the TTL cache, withTimeout and the subscriptions feed.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---------------------------------------------------------------- ageSeconds

func TestAgeSeconds(t *testing.T) {
	const unknown = int64(1 << 40)
	tests := []struct {
		name string
		in   *string
		want int64
	}{
		{"nil sorts last", nil, unknown},
		{"seconds", btStr("45 seconds ago"), 45},
		{"one second, singular", btStr("1 second ago"), 1},
		{"minutes", btStr("5 minutes ago"), 300},
		{"one hour, singular", btStr("1 hour ago"), 3600},
		{"days", btStr("3 days ago"), 3 * 86400},
		{"one day, singular", btStr("1 day ago"), 86400},
		{"weeks", btStr("2 weeks ago"), 2 * 604800},
		{"months use 30.4375 days", btStr("1 month ago"), 2629800},
		{"several months", btStr("11 months ago"), 11 * 2629800},
		{"years use 365.25 days", btStr("2 years ago"), 2 * 31557600},
		{"Streamed prefix", btStr("Streamed 2 weeks ago"), 2 * 604800},
		{"Premiered prefix", btStr("Premiered 5 minutes ago"), 300},
		{"Streamed with a year", btStr("Streamed 1 year ago"), 31557600},
		{"case is ignored", btStr("10 DAYS AGO"), 10 * 86400},
		{"no space between number and unit", btStr("3days ago"), 3 * 86400},
		{"several spaces before ago", btStr("3 days   ago"), 3 * 86400},
		{"zero is allowed", btStr("0 seconds ago"), 0},
		{"large counts", btStr("120 days ago"), 120 * 86400},
		{"empty text sorts last", btStr(""), unknown},
		{"yesterday has no number", btStr("yesterday"), unknown},
		{"scheduled premiere has no age", btStr("Scheduled for 12/12/2026"), unknown},
		{"views text is not an age", btStr("12M views"), unknown},
		{"unit without ago", btStr("3 days"), unknown},
		{"ago without a unit", btStr("3 ago"), unknown},
		{"unknown unit", btStr("3 decades ago"), unknown},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ageSeconds(tc.in); got != tc.want {
				t.Errorf("ageSeconds = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAgeSecondsOrdersNewestFirst(t *testing.T) {
	ages := []string{"30 seconds ago", "5 minutes ago", "2 hours ago", "1 day ago", "6 days ago",
		"2 weeks ago", "1 month ago", "11 months ago", "1 year ago", "3 years ago"}
	for i := 1; i < len(ages); i++ {
		older, newer := ages[i], ages[i-1]
		if ageSeconds(&older) <= ageSeconds(&newer) {
			t.Errorf("%q (%d) should be older than %q (%d)", older, ageSeconds(&older), newer, ageSeconds(&newer))
		}
	}
	unknown := "sometime"
	if ageSeconds(&unknown) <= ageSeconds(&ages[len(ages)-1]) {
		t.Error("unparseable text must sort after every known age")
	}
}

// ---------------------------------------------------------------- ttlCache

func TestTTLCacheComputesOnceWithinTheTTL(t *testing.T) {
	c := newCache[int](time.Hour, 10)
	var calls int
	fn := func() (int, error) { calls++; return 42, nil }
	for i := 0; i < 3; i++ {
		v, err := c.get("k", fn)
		if err != nil || v != 42 {
			t.Fatalf("get = %d, %v", v, err)
		}
	}
	if calls != 1 {
		t.Errorf("fn ran %d times, want 1", calls)
	}
}

func TestTTLCacheKeepsKeysApart(t *testing.T) {
	c := newCache[string](time.Hour, 10)
	a, _ := c.get("a", func() (string, error) { return "A", nil })
	b, _ := c.get("b", func() (string, error) { return "B", nil })
	a2, _ := c.get("a", func() (string, error) { return "changed", nil })
	if a != "A" || b != "B" || a2 != "A" {
		t.Errorf("a=%q b=%q a2=%q", a, b, a2)
	}
}

func TestTTLCacheDoesNotCacheErrors(t *testing.T) {
	c := newCache[int](time.Hour, 10)
	boom := errors.New("boom")
	var calls int
	_, err := c.get("k", func() (int, error) { calls++; return 0, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	v, err := c.get("k", func() (int, error) { calls++; return 7, nil })
	if err != nil || v != 7 {
		t.Errorf("second get = %d, %v; want 7, nil", v, err)
	}
	if calls != 2 {
		t.Errorf("fn ran %d times, want 2 (the error must not be cached)", calls)
	}
}

func TestTTLCacheRecomputesAfterTheTTL(t *testing.T) {
	c := newCache[int](time.Minute, 10)
	if _, err := c.get("k", func() (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}
	// Age the entry past the TTL instead of sleeping.
	c.mu.Lock()
	e := c.m["k"]
	e.at = time.Now().Add(-2 * time.Minute)
	c.m["k"] = e
	c.mu.Unlock()

	v, _ := c.get("k", func() (int, error) { return 2, nil })
	if v != 2 {
		t.Errorf("value = %d, want the recomputed 2", v)
	}
	v, _ = c.get("k", func() (int, error) { return 3, nil })
	if v != 2 {
		t.Errorf("value = %d, want the refreshed entry 2 to be cached again", v)
	}
}

func TestTTLCacheKeepsAFreshEntryJustInsideTheTTL(t *testing.T) {
	c := newCache[int](time.Minute, 10)
	_, _ = c.get("k", func() (int, error) { return 1, nil })
	c.mu.Lock()
	e := c.m["k"]
	e.at = time.Now().Add(-59 * time.Second)
	c.m["k"] = e
	c.mu.Unlock()
	if v, _ := c.get("k", func() (int, error) { return 2, nil }); v != 1 {
		t.Errorf("value = %d, want the cached 1", v)
	}
}

// btBackdate moves a cached entry's timestamp into the past.
func btBackdate[V any](c *ttlCache[V], key string, age time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.m[key]
	e.at = time.Now().Add(-age)
	c.m[key] = e
}

func btCacheKeys[V any](c *ttlCache[V]) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	for k := range c.m {
		out[k] = true
	}
	return out
}

func TestTTLCacheEvictsExpiredEntriesBeforeFreshOnes(t *testing.T) {
	c := newCache[string](time.Hour, 3)
	for _, k := range []string{"stale", "b", "c"} {
		_, _ = c.get(k, func() (string, error) { return k, nil })
	}
	btBackdate(c, "stale", 2*time.Hour)

	_, _ = c.get("d", func() (string, error) { return "d", nil }) // full: the expired entry goes, the fresh ones stay

	got := btCacheKeys(c)
	for _, k := range []string{"b", "c", "d"} {
		if !got[k] {
			t.Errorf("fresh entry %q was evicted; cache holds %v", k, got)
		}
	}
	if got["stale"] {
		t.Errorf("expired entry was kept; cache holds %v", got)
	}
}

func TestTTLCacheEvictsTheOldestQuarterWhenFullOfFreshEntries(t *testing.T) {
	c := newCache[string](time.Hour, 4)
	for i, k := range []string{"a", "b", "c", "d"} {
		_, _ = c.get(k, func() (string, error) { return k, nil })
		btBackdate(c, k, time.Duration(10-i)*time.Minute) // a is the oldest, d the newest
	}

	_, _ = c.get("e", func() (string, error) { return "e", nil })

	got := btCacheKeys(c)
	if got["a"] || got["b"] {
		t.Errorf("the oldest entries should have been dropped; cache holds %v", got)
	}
	for _, k := range []string{"c", "d", "e"} {
		if !got[k] {
			t.Errorf("entry %q should have survived; cache holds %v", k, got)
		}
	}
}

func TestTTLCacheNeverExceedsItsMaximum(t *testing.T) {
	c := newCache[int](time.Hour, 5)
	for i := 0; i < 100; i++ {
		_, _ = c.get(fmt.Sprint(i), func() (int, error) { return i, nil })
		if n := len(btCacheKeys(c)); n > 5 {
			t.Fatalf("cache holds %d entries after %d inserts, max is 5", n, i+1)
		}
	}
}

func TestTTLCacheRefreshingAnExpiredEntryKeepsItsFreshNeighbours(t *testing.T) {
	c := newCache[int](time.Hour, 2)
	_, _ = c.get("a", func() (int, error) { return 1, nil })
	_, _ = c.get("b", func() (int, error) { return 2, nil })
	btBackdate(c, "a", 2*time.Hour)

	if v, _ := c.get("a", func() (int, error) { return 10, nil }); v != 10 {
		t.Fatalf("a = %d, want the recomputed 10", v)
	}
	if v, _ := c.get("b", func() (int, error) { return 99, nil }); v != 2 {
		t.Errorf("b = %d, want the cached 2 (refreshing a must not drop b)", v)
	}
}

func TestTTLCacheSharesOneComputationBetweenConcurrentCallers(t *testing.T) {
	c := newCache[int](time.Hour, 10)
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64
	fn := func() (int, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return 7, nil
	}

	var wg sync.WaitGroup
	results := make([]int, 10)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := c.get("k", fn)
			if err != nil {
				t.Errorf("get: %v", err)
			}
			results[i] = v
		}()
	}
	<-started
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Errorf("fn ran %d times for 10 concurrent callers, want 1", calls.Load())
	}
	for i, v := range results {
		if v != 7 {
			t.Errorf("caller %d got %d, want 7", i, v)
		}
	}
}

func TestTTLCacheKeepPredicateDecidesWhatIsStored(t *testing.T) {
	c := newCache[int](time.Hour, 10)
	c.keep = func(v int) bool { return v >= 0 }
	var calls int

	v, err := c.get("k", func() (int, error) { calls++; return -1, nil })
	if err != nil || v != -1 {
		t.Fatalf("a rejected value must still be returned: got %d, %v", v, err)
	}
	if _, _ = c.get("k", func() (int, error) { calls++; return 5, nil }); calls != 2 {
		t.Errorf("fn ran %d times, want 2 (the rejected value must not be cached)", calls)
	}
	if v, _ := c.get("k", func() (int, error) { calls++; return 6, nil }); v != 5 || calls != 2 {
		t.Errorf("got %d after %d calls, want the cached 5 after 2", v, calls)
	}
}

func TestTTLCacheIsSafeForConcurrentUse(t *testing.T) {
	c := newCache[int](time.Hour, 50)
	var calls atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				key := fmt.Sprint(i % 20)
				v, err := c.get(key, func() (int, error) { calls.Add(1); return i % 20, nil })
				if err != nil || v != i%20 {
					t.Errorf("get(%s) = %d, %v", key, v, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if calls.Load() < 20 {
		t.Errorf("fn ran %d times, want at least once per key (20)", calls.Load())
	}
}

// ---------------------------------------------------------------- withTimeout

func TestWithTimeoutPassesADeadlineToTheCallee(t *testing.T) {
	_, err := withTimeout(t.Context(), 20*time.Millisecond, func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}

func TestWithTimeoutReturnsTheCalleesValue(t *testing.T) {
	v, err := withTimeout(t.Context(), time.Minute, func(ctx context.Context) (string, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("callee context has no deadline")
		}
		return "done", nil
	})
	if err != nil || v != "done" {
		t.Errorf("got %q, %v", v, err)
	}
}

func TestWithTimeoutInheritsCancellationFromTheParent(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := withTimeout(ctx, time.Minute, func(ctx context.Context) (int, error) { return 0, ctx.Err() })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want Canceled", err)
	}
}

// ---------------------------------------------------------------- feed

func btResetChannelCache(t *testing.T) {
	t.Helper()
	clearIt := func() {
		channelCache.mu.Lock()
		clear(channelCache.m)
		channelCache.mu.Unlock()
	}
	clearIt()
	t.Cleanup(clearIt)
}

func btVideo(id, published string) string {
	return `{"videoRenderer":{"videoId":"` + id + `","title":{"simpleText":"title ` + id + `"},"publishedTimeText":{"simpleText":"` + published + `"}}}`
}

func btChannelResponse(title string, videos ...string) string {
	return `{"metadata":{"channelMetadataRenderer":{"title":"` + title + `"}},
	  "contents":{"twoColumnBrowseResultsRenderer":{"tabs":[{"tabRenderer":{"title":"Videos","selected":true,
	    "content":{"richGridRenderer":{"contents":[` + strings.Join(videos, ",") + `]}}}}]}}}`
}

func TestFeedMergesChannelsNewestFirstWithoutDuplicates(t *testing.T) {
	btResetChannelCache(t)
	responses := map[string]string{
		"UCfeedtestchannelA": btChannelResponse("Chan A",
			btVideo("vidA0000001", "3 days ago"), btVideo("vidA0000002", "2 weeks ago"), btVideo("vidShared01", "5 hours ago")),
		"UCfeedtestchannelB": btChannelResponse("Chan B",
			btVideo("vidB0000001", "1 day ago"), btVideo("vidShared01", "5 hours ago"),
			btVideo("vidB0000002", "Streamed 1 month ago"), btVideo("vidB0000003", "Scheduled for later")),
	}
	btServe(t, func(r btRequest) (int, string) {
		if body, ok := responses[str(r.Body["browseId"])]; ok {
			return 200, body
		}
		return 404, `{"error":{"message":"not found"}}`
	})

	got := feed(t.Context(), []string{"UCfeedtestchannelA", "UCfeedtestchannelB", "UCfeedtestchannelGone"})

	var ids []string
	for _, e := range got.Items {
		ids = append(ids, e.ID)
	}
	want := []string{"vidShared01", "vidB0000001", "vidA0000001", "vidA0000002", "vidB0000002", "vidB0000003"}
	if fmt.Sprint(ids) != fmt.Sprint(want) {
		t.Errorf("order = %v\n  want %v", ids, want)
	}
	if fmt.Sprint(got.Failed) != "[UCfeedtestchannelGone]" {
		t.Errorf("failed = %v, want only the channel that returned 404", got.Failed)
	}
	// A video listed by two channels belongs to the first channel in the request order.
	if got.Items[0].Author != "Chan A" || got.Items[0].ChannelID != "UCfeedtestchannelA" {
		t.Errorf("shared video author = %q / %q, want Chan A", got.Items[0].Author, got.Items[0].ChannelID)
	}
}

func TestFeedTakesAtMostTwelveVideosPerChannel(t *testing.T) {
	btResetChannelCache(t)
	var videos []string
	for i := 0; i < 15; i++ {
		videos = append(videos, btVideo(fmt.Sprintf("vid%08d", i), "1 day ago"))
	}
	btServeJSON(t, btChannelResponse("Busy", videos...))
	got := feed(t.Context(), []string{"UCfeedtestbusychan"})
	if len(got.Items) != 12 {
		t.Errorf("got %d items, want 12", len(got.Items))
	}
}

func TestFeedKeepsRequestOrderForEqualAges(t *testing.T) {
	btResetChannelCache(t)
	btServe(t, func(r btRequest) (int, string) {
		id := str(r.Body["browseId"])
		return 200, btChannelResponse(id, btVideo("vid"+id[len(id)-8:], "2 days ago"))
	})
	got := feed(t.Context(), []string{"UCfeedtest-order-0001", "UCfeedtest-order-0002", "UCfeedtest-order-0003"})
	var ids []string
	for _, e := range got.Items {
		ids = append(ids, e.ID)
	}
	if fmt.Sprint(ids) != "[vidder-0001 vidder-0002 vidder-0003]" {
		t.Errorf("ids = %v, want the request order for equal ages", ids)
	}
}

func TestFeedWithNoChannelsIsEmptyNotNil(t *testing.T) {
	got := feed(t.Context(), nil)
	if got.Items == nil || len(got.Items) != 0 || len(got.Failed) != 0 {
		t.Errorf("feed = %s", btJSON(got))
	}
}

func TestFeedReportsEveryChannelAsFailedWhenUpstreamIsDown(t *testing.T) {
	btResetChannelCache(t)
	btServe(t, func(btRequest) (int, string) { return 503, `{}` })
	got := feed(t.Context(), []string{"UCfeedtestdown0001", "UCfeedtestdown0002"})
	if len(got.Items) != 0 || fmt.Sprint(got.Failed) != "[UCfeedtestdown0001 UCfeedtestdown0002]" {
		t.Errorf("feed = %s", btJSON(got))
	}
}

func TestWatchCacheSkipsPartialResponses(t *testing.T) {
	if watchCache.keep == nil {
		t.Fatal("watchCache has no keep predicate")
	}
	if watchCache.keep(&Watch{ID: "WhWc3b3KhnY", partial: true}) {
		t.Error("a watch response where one upstream call failed must not be cached")
	}
	if !watchCache.keep(&Watch{ID: "WhWc3b3KhnY"}) {
		t.Error("a complete watch response must be cached")
	}
}
