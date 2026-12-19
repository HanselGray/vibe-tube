package server

// Search with filters and paging, and search suggestions.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// Search filter tokens, joined with "." in the API ("video.week.over20"). Each maps to
// a field of the site's "sp" protobuf: field 1 is the sort order, field 2 holds the filters.
var searchTokens = map[string][2]byte{
	"video": {0x10, 1}, "channel": {0x10, 2}, "playlist": {0x10, 3}, "movie": {0x10, 4}, "short": {0x10, 9},
	"today": {0x08, 2}, "week": {0x08, 3}, "month": {0x08, 4}, "year": {0x08, 5},
	"over20": {0x18, 2}, "under3": {0x18, 4}, "3to20": {0x18, 5},
	"hd": {0x20, 1}, "cc": {0x28, 1}, "live": {0x40, 1}, "4k": {0x70, 1},
	"popular": {0, 3},
}

// searchParams encodes a filter string; ok is false when a token is unknown.
func searchParams(filter string) (sp string, ok bool) {
	if filter == "" {
		return "", true
	}
	var sortBy byte
	var inner []byte
	seen := map[byte]bool{}
	for _, tok := range strings.Split(filter, ".") {
		t, known := searchTokens[tok]
		if !known || seen[t[0]] {
			return "", false
		}
		seen[t[0]] = true
		if t[0] == 0 {
			sortBy = t[1]
		} else {
			inner = append(inner, t[0], t[1])
		}
	}
	var msg []byte
	if sortBy != 0 {
		msg = append(msg, 0x08, sortBy)
	}
	if len(inner) > 0 {
		msg = append(append(msg, 0x12, byte(len(inner))), inner...)
	}
	return base64.StdEncoding.EncodeToString(msg), true
}

func webSearch(ctx context.Context, q, filter, token string) (*Page, error) {
	req := J{"query": q}
	if token != "" {
		req = J{"continuation": token}
	} else if sp, _ := searchParams(filter); sp != "" {
		req["params"] = sp
	}
	data, err := itPost(ctx, "search", req)
	if err != nil {
		return nil, err
	}
	var root any = data["contents"]
	if token != "" {
		root = data["onResponseReceivedCommands"]
	}
	return &Page{Items: entriesIn(root), Continuation: continuationIn(root)}, nil
}

func suggest(ctx context.Context, q string) ([]string, error) {
	u := suggestURL + "?" + url.Values{"client": {"firefox"}, "ds": {"yt"}, "hl": {"en"}, "q": {q}}.Encode()
	raw, err := fetchJSON(ctx, u, nil, map[string]string{"User-Agent": browserUA}, 5*time.Second)
	if err != nil {
		return nil, err
	}
	var data []any
	if err := json.Unmarshal(raw, &data); err != nil || len(data) < 2 {
		return []string{}, nil
	}
	out := []string{}
	for _, s := range arr(data[1]) {
		if t := str(s); t != "" && len(out) < 10 {
			out = append(out, t)
		}
	}
	return out, nil
}
