package server

// Piped, the last fallback for search and stream resolution.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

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
