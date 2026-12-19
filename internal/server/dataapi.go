package server

// The optional Data API v3 search (www.googleapis.com), used when YT_API_KEY is set.

import (
	"context"
	"encoding/json"
	"html"
	"net/url"
	"strings"
	"time"
)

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
