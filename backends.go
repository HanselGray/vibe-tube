package main

// Video backends: innertube (youtubei.googleapis.com, primary), the optional Data API v3,
// and Piped (fallback). None of them is a *.youtube.com host.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var videoIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

const (
	innertubePlayerURL = "https://youtubei.googleapis.com/youtubei/v1/player?prettyPrint=false"
	innertubeSearchURL = "https://youtubei.googleapis.com/youtubei/v1/search?prettyPrint=false"
	dataAPISearchURL   = "https://www.googleapis.com/youtube/v3/search"
	pipedInstancesURL  = "https://piped-instances.kavin.rocks/"
	pipedFallback      = "https://api.piped.private.coffee"

	noMuxedMessage = "No muxed (video+audio) mp4 is available for this video; only separate video/audio tracks were returned."
)

// Item is one search result.
type Item struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Author    string  `json:"author"`
	Duration  *int64  `json:"duration"`
	Views     *string `json:"views"`
	Published *string `json:"published"`
}

// StreamInfo is a resolved, directly playable muxed stream plus metadata.
type StreamInfo struct {
	Title    string  `json:"title"`
	Author   string  `json:"author"`
	Duration *int64  `json:"duration"`
	Views    *string `json:"views"`
	URL      string  `json:"-"`
	MimeType string  `json:"mimeType"`
	Quality  string  `json:"quality"`
	Expires  int64   `json:"expires"`
	Source   string  `json:"source"`
}

// ---------------------------------------------------------------- innertube

type itClient struct {
	name     string
	attempts int
	ua       string
	client   J
}

// Bump these versions when YouTube starts refusing a client.
var innertubeClients = []itClient{
	{"ANDROID", 2, "com.google.android.youtube/20.10.38 (Linux; U; Android 14) gzip", J{
		"clientName": "ANDROID", "clientVersion": "20.10.38", "androidSdkVersion": 34, "hl": "en", "gl": "US"}},
	// 19.09.3 began to get HTTP 400 in December 2026.
	{"IOS", 1, "com.google.ios.youtube/20.10.4 (iPhone16,2; U; CPU iOS 18_3_2 like Mac OS X;)", J{
		"clientName": "IOS", "clientVersion": "20.10.4", "deviceMake": "Apple", "deviceModel": "iPhone16,2",
		"osName": "iPhone", "osVersion": "18.3.2.22D82", "hl": "en", "gl": "US"}},
}

func innertubePost(ctx context.Context, endpoint string, extra J, c itClient) ([]byte, error) {
	payload := J{"context": J{"client": c.client}}
	for k, v := range extra {
		payload[k] = v
	}
	return fetchJSON(ctx, endpoint, payload, map[string]string{"User-Agent": c.ua}, 15*time.Second)
}

// findRenderers collects videoRenderer / compactVideoRenderer objects in document
// order. Their path changes between client versions, so it streams the whole tree
// (a token walk keeps the order that Go maps would lose).
func findRenderers(raw []byte) ([]J, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var out []J
	var walk func() error
	walk = func() error {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		d, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch d {
		case '{':
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return err
				}
				if k, _ := kt.(string); k == "videoRenderer" || k == "compactVideoRenderer" {
					var v any
					if err := dec.Decode(&v); err != nil {
						return err
					}
					if m := obj(v); m != nil {
						out = append(out, m)
					}
					continue
				}
				if err := walk(); err != nil {
					return err
				}
			}
		case '[':
			for dec.More() {
				if err := walk(); err != nil {
					return err
				}
			}
		}
		_, err = dec.Token() // closing delimiter
		return err
	}
	return out, walk()
}

func innertubeSearch(ctx context.Context, q string) ([]Item, error) {
	raw, err := innertubePost(ctx, innertubeSearchURL, J{"query": q}, innertubeClients[0])
	if err != nil {
		return nil, err
	}
	rs, err := findRenderers(raw)
	if err != nil {
		return nil, upstreamf(0, "bad search JSON: %v", err)
	}
	items, seen := []Item{}, map[string]bool{}
	for _, r := range rs {
		id := str(r["videoId"])
		title := ytText(r["title"])
		if !videoIDRe.MatchString(id) || seen[id] || title == "" {
			continue
		}
		seen[id] = true
		author := firstNonEmpty(ytText(r["longBylineText"]), ytText(r["shortBylineText"]), ytText(r["ownerText"]))
		items = append(items, Item{
			ID: id, Title: title, Author: author,
			Duration:  parseClock(ytText(r["lengthText"])),
			Views:     strPtr(firstNonEmpty(ytText(r["shortViewCountText"]), ytText(r["viewCountText"]))),
			Published: strPtr(ytText(r["publishedTimeText"])),
		})
	}
	return items, nil
}

// pickMuxed returns the best muxed (video+audio) format with a plain url, preferring
// mp4, then height, then bitrate. adaptiveFormats are separate tracks and are ignored.
func pickMuxed(sd J) J {
	var best J
	better := func(a, b J) bool {
		am, bm := strings.HasPrefix(str(a["mimeType"]), "video/mp4"), strings.HasPrefix(str(b["mimeType"]), "video/mp4")
		if am != bm {
			return am
		}
		if ha, hb := heightOf(a), heightOf(b); ha != hb {
			return ha > hb
		}
		ra, _ := toInt(a["bitrate"])
		rb, _ := toInt(b["bitrate"])
		return ra > rb
	}
	for _, f := range arr(sd["formats"]) {
		m := obj(f)
		if m == nil || str(m["url"]) == "" {
			continue
		}
		if best == nil || better(m, best) {
			best = m
		}
	}
	return best
}

func qualityOf(f J) string {
	if q := str(f["qualityLabel"]); q != "" {
		return q
	}
	if h := heightOf(f); h > 0 {
		return fmt.Sprintf("%dp", h)
	}
	return str(f["quality"])
}

func innertubeResolve(ctx context.Context, id string) (*StreamInfo, error) {
	// The muxed list is sometimes empty (adaptive-only response): ask each client in
	// turn (ANDROID twice), then give up so resolve() can fall back to Piped.
	firstReason, sawOK := "", false
	for i, c := range innertubeClients {
		for attempt := 0; attempt < c.attempts; attempt++ {
			raw, err := innertubePost(ctx, innertubePlayerURL, J{"videoId": id, "contentCheckOk": true, "racyCheckOk": true}, c)
			if err != nil {
				if statusOf(err) == 0 {
					return nil, err // network-level failure: another client will not help
				}
				if firstReason == "" {
					firstReason = c.name + ": " + err.Error()
				}
				break
			}
			var data J
			if err := json.Unmarshal(raw, &data); err != nil {
				return nil, upstreamf(0, "bad player JSON")
			}
			ps := obj(data["playabilityStatus"])
			if str(ps["status"]) != "OK" {
				if firstReason == "" {
					firstReason = truncate(firstNonEmpty(str(ps["reason"]), str(ps["status"]), "not playable"), 200)
				}
				break
			}
			sawOK = true
			sd := obj(data["streamingData"])
			if best := pickMuxed(sd); best != nil {
				vd := obj(data["videoDetails"])
				ttl, ok := toInt(sd["expiresInSeconds"])
				if !ok || ttl <= 0 {
					ttl = 21600
				}
				src := "innertube"
				if i > 0 {
					src += "-" + strings.ToLower(c.name)
				}
				return &StreamInfo{
					Title: str(vd["title"]), Author: str(vd["author"]),
					Duration: intPtr(vd["lengthSeconds"]), Views: formatViews(vd["viewCount"]),
					URL: str(best["url"]), MimeType: str(best["mimeType"]), Quality: qualityOf(best),
					Expires: time.Now().Unix() + ttl, Source: src,
				}, nil
			}
			log.Printf("resolve: innertube %s returned no muxed format (attempt %d/%d)", c.name, attempt+1, c.attempts)
		}
	}
	if sawOK {
		return nil, upstreamf(0, noMuxedMessage)
	}
	return nil, upstreamf(0, "%s", firstNonEmpty(firstReason, "not playable"))
}

// ---------------------------------------------------------------- Data API v3

func dataAPISearch(ctx context.Context, q, key string) ([]Item, error) {
	u := dataAPISearchURL + "?" + url.Values{"part": {"snippet"}, "type": {"video"}, "maxResults": {"20"}, "q": {q}, "key": {key}}.Encode()
	raw, err := fetchJSON(ctx, u, nil, nil, 15*time.Second)
	if err != nil {
		// Never let the key leak into logs or responses.
		return nil, upstreamf(statusOf(err), "%s", strings.ReplaceAll(err.Error(), key, "***"))
	}
	var data J
	_ = json.Unmarshal(raw, &data)
	items := []Item{}
	for _, it := range arr(data["items"]) {
		m := obj(it)
		id := str(obj(m["id"])["videoId"])
		if !videoIDRe.MatchString(id) {
			continue
		}
		sn := obj(m["snippet"])
		pub := str(sn["publishedAt"])
		if len(pub) > 10 {
			pub = pub[:10]
		}
		items = append(items, Item{ID: id, Title: html.UnescapeString(str(sn["title"])),
			Author: html.UnescapeString(str(sn["channelTitle"])), Published: strPtr(pub)})
	}
	return items, nil
}

// ---------------------------------------------------------------- Piped (fallback)

const (
	pipedMaxInstances = 8
	pipedTimeout      = 4 * time.Second
	pipedBudget       = 8 * time.Second
)

var piped struct {
	sync.Mutex
	at       time.Time
	urls     []string
	lastGood string
}

func pipedInstances(ctx context.Context) []string {
	var urls []string
	for _, u := range strings.Split(os.Getenv("PIPED_API"), ",") {
		if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
			urls = append(urls, u)
		}
	}
	piped.Lock()
	if len(urls) == 0 {
		if time.Since(piped.at) > time.Hour {
			// Cache failures too, so a dead list host is not retried per request.
			piped.at, piped.urls = time.Now(), nil
			if raw, err := fetchJSON(ctx, pipedInstancesURL, nil, nil, 5*time.Second); err == nil {
				var list []J
				if json.Unmarshal(raw, &list) == nil {
					for _, d := range list {
						if u := strings.TrimRight(str(d["api_url"]), "/"); strings.HasPrefix(u, "https://") {
							piped.urls = append(piped.urls, u)
						}
					}
				}
			} else {
				log.Printf("piped instance list failed: %v", err)
			}
		}
		urls = append(append(urls, piped.urls...), pipedFallback)
	}
	last := piped.lastGood
	piped.Unlock()

	seen, out := map[string]bool{}, []string{}
	if last != "" {
		for _, u := range urls {
			if u == last {
				out, seen[last] = append(out, last), true
			}
		}
	}
	for _, u := range urls {
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	if len(out) > pipedMaxInstances {
		out = out[:pipedMaxInstances]
	}
	return out
}

func pipedGet(ctx context.Context, path string) (J, error) {
	var errs []string
	deadline := time.Now().Add(pipedBudget)
	for _, base := range pipedInstances(ctx) {
		if time.Now().After(deadline) {
			errs = append(errs, "time budget exhausted")
			break
		}
		raw, err := fetchJSON(ctx, base+path, nil, map[string]string{"User-Agent": browserUA}, pipedTimeout)
		var data J
		if err == nil {
			if json.Unmarshal(raw, &data) != nil || data == nil {
				err = upstreamf(0, "unexpected JSON shape")
			} else if e := data["error"]; e != nil && e != false {
				err = upstreamf(0, "error: %s", truncate(firstNonEmpty(str(data["message"]), fmt.Sprint(e)), 100))
			}
		}
		if err == nil {
			piped.Lock()
			piped.lastGood = base
			piped.Unlock()
			return data, nil
		}
		host := base
		if u, perr := url.Parse(base); perr == nil {
			host = u.Hostname()
		}
		errs = append(errs, host+": "+err.Error())
	}
	if len(errs) == 0 {
		return nil, upstreamf(0, "no instances available")
	}
	msg := strings.Join(errs[:min(3, len(errs))], "; ")
	if len(errs) > 3 {
		msg += fmt.Sprintf(" (+%d more)", len(errs)-3)
	}
	return nil, upstreamf(0, "%s", msg)
}

func pipedSearch(ctx context.Context, q string) ([]Item, error) {
	data, err := pipedGet(ctx, "/search?"+url.Values{"q": {q}, "filter": {"videos"}}.Encode())
	if err != nil {
		return nil, err
	}
	items := []Item{}
	for _, it := range arr(data["items"]) {
		m := obj(it)
		if str(m["type"]) != "stream" {
			continue
		}
		u, _ := url.Parse(str(m["url"]))
		id := ""
		if u != nil {
			id = u.Query().Get("v")
		}
		if !videoIDRe.MatchString(id) {
			continue
		}
		items = append(items, Item{ID: id, Title: str(m["title"]), Author: str(m["uploaderName"]),
			Duration: intPtr(m["duration"]), Views: formatViews(m["views"]), Published: strPtr(str(m["uploadedDate"]))})
	}
	return items, nil
}

func pipedResolve(ctx context.Context, id string) (*StreamInfo, error) {
	data, err := pipedGet(ctx, "/streams/"+id)
	if err != nil {
		return nil, err
	}
	var best J
	for _, s := range arr(data["videoStreams"]) {
		m := obj(s)
		if m == nil || m["videoOnly"] == true || str(m["url"]) == "" || !strings.HasPrefix(str(m["mimeType"]), "video/mp4") {
			continue
		}
		if best == nil || heightOf(m) > heightOf(best) {
			best = m
		}
	}
	if best == nil {
		return nil, upstreamf(0, "no muxed mp4 stream in response")
	}
	exp := time.Now().Unix() + 3600
	if u, err := url.Parse(str(best["url"])); err == nil {
		if n, ok := toInt(u.Query().Get("expire")); ok && n > 0 {
			exp = n
		}
	}
	return &StreamInfo{
		Title: str(data["title"]), Author: firstNonEmpty(str(data["uploader"]), str(data["uploaderName"])),
		Duration: intPtr(data["duration"]), Views: formatViews(data["views"]),
		URL: str(best["url"]), MimeType: str(best["mimeType"]), Quality: qualityOf(best),
		Expires: exp, Source: "piped",
	}, nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// Meta is video metadata only. Unlike a resolve it does not need a playable muxed
// stream, so live streams and adaptive-only videos still get a title.
type Meta struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Author    string  `json:"author"`
	ChannelID string  `json:"channelId,omitempty"`
	Duration  *int64  `json:"duration"`
	Views     *string `json:"views"`
	Live      bool    `json:"live"`
}

func innertubeMeta(ctx context.Context, id string) (*Meta, error) {
	raw, err := innertubePost(ctx, innertubePlayerURL, J{"videoId": id, "contentCheckOk": true, "racyCheckOk": true}, innertubeClients[0])
	if err != nil {
		return nil, err
	}
	var data J
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, upstreamf(0, "bad player JSON")
	}
	vd := obj(data["videoDetails"])
	if vd == nil || str(vd["title"]) == "" {
		ps := obj(data["playabilityStatus"])
		return nil, &APIError{404, firstNonEmpty(str(ps["reason"]), "Video not found.")}
	}
	m := &Meta{ID: id, Title: str(vd["title"]), Author: str(vd["author"]), Views: formatViews(vd["viewCount"]), Live: vd["isLiveContent"] == true || vd["isLive"] == true}
	if d := intPtr(vd["lengthSeconds"]); d != nil && *d > 0 {
		m.Duration = d
	}
	return m, nil
}
