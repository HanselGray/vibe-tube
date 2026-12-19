package server

// Browsing data comes from innertube's WEB client on youtubei.googleapis.com.
// This file holds the client, the request helper and the limits on ids and tokens.
// Nothing here contacts a *.youtube.com host.

import (
	"context"
	"encoding/json"
	"regexp"
)

const (
	innertubeBase    = "https://youtubei.googleapis.com/youtubei/v1/"
	suggestURL       = "https://suggestqueries.google.com/complete/search"
	maxTokenLen      = 8000
	channelTabVideos = "EgZ2aWRlb3PyBgQKAjoA"
)

// Bump the version when YouTube starts refusing the client.
var webClient = itClient{"WEB", 1, browserUA, J{
	"clientName": "WEB", "clientVersion": "2.20261208.01.00", "hl": "en", "gl": "US"}}

var (
	channelIDRe  = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	playlistIDRe = regexp.MustCompile(`^(PL|UU|UUSH|UULF|UULV|OLAK5uy_|RD|FL|LL|EL)[A-Za-z0-9_-]{2,60}$`)
	handleRe     = regexp.MustCompile(`^@[A-Za-z0-9_.\-·]{3,60}$`)
	tokenRe      = regexp.MustCompile(`^[A-Za-z0-9_\-=%]+$`)
)

func itPost(ctx context.Context, endpoint string, extra J) (J, error) {
	raw, err := innertubePost(ctx, innertubeBase+endpoint+"?prettyPrint=false", extra, webClient)
	if err != nil {
		return nil, err
	}
	var data J
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, upstreamf(0, "bad %s JSON", endpoint)
	}
	return data, nil
}
