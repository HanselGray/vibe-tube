package main

// Browsing data from innertube's WEB client on youtubei.googleapis.com: search with
// filters and paging, watch-page details, comments, channels, playlists, and search
// suggestions. Nothing here contacts a *.youtube.com host.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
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

// Entry is one thing in a list: a video, a Short, a channel or a playlist.
type Entry struct {
	Kind       string  `json:"kind"`
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Author     string  `json:"author,omitempty"`
	ChannelID  string  `json:"channelId,omitempty"`
	Duration   *int64  `json:"duration,omitempty"`
	Views      *string `json:"views,omitempty"`
	Published  *string `json:"published,omitempty"`
	Live       bool    `json:"live,omitempty"`
	Verified   bool    `json:"verified,omitempty"`
	Desc       string  `json:"desc,omitempty"`
	Count      string  `json:"count,omitempty"`      // playlist: "17 videos"; channel: video count
	Subs       string  `json:"subs,omitempty"`       // channel: "1.26M subscribers"
	Handle     string  `json:"handle,omitempty"`     // channel: "@name"
	FirstVideo string  `json:"firstVideo,omitempty"` // playlist: id of its first video
}

// Page is a list of entries plus the token for the next page.
type Page struct {
	Items        []Entry `json:"items"`
	Continuation string  `json:"continuation,omitempty"`
}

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

// ---------------------------------------------------------------- tree helpers

// walk visits every object value in the tree: arrays in order, object keys sorted
// (list order always comes from arrays, so sorting keys keeps results stable).
// fn returns true to stop descending into that value.
func walk(v any, fn func(key string, val any) bool) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !fn(k, x[k]) {
				walk(x[k], fn)
			}
		}
	case []any:
		for _, e := range x {
			walk(e, fn)
		}
	}
}

// findKey returns the first value stored under key anywhere below v.
func findKey(v any, key string) any {
	var out any
	walk(v, func(k string, val any) bool {
		if out != nil {
			return true
		}
		if k == key {
			out = val
			return true
		}
		return false
	})
	return out
}

// path walks nested objects: dig(v, "a", "b") is v.a.b.
func dig(v any, keys ...string) any {
	for _, k := range keys {
		v = obj(v)[k]
	}
	return v
}

// content reads view-model text ({content: "..."}) or classic text objects.
func content(v any) string {
	if m := obj(v); m != nil {
		if s, ok := m["content"].(string); ok {
			return s
		}
	}
	return ytText(v)
}

// channelIDIn finds the first channel browse id below v.
func channelIDIn(v any) string {
	out := ""
	walk(v, func(k string, val any) bool {
		if out != "" {
			return true
		}
		if k == "browseId" {
			if s := str(val); channelIDRe.MatchString(s) {
				out = s
			}
		}
		return false
	})
	return out
}

func hasBadge(v any, want string) bool {
	found := false
	walk(v, func(k string, val any) bool {
		if found {
			return true
		}
		if (k == "style" || k == "tooltip" || k == "label" || k == "iconType" || k == "imageName") && strings.Contains(strings.ToUpper(str(val)), want) {
			found = true
		}
		return false
	})
	return found
}

var (
	viewsRe = regexp.MustCompile(`(?i)\b(views?|watching|waiting)\b`)
	whenRe  = regexp.MustCompile(`(?i)\b(ago|streamed|premiere[sd]?|scheduled|updated)\b`)
)

// ---------------------------------------------------------------- entry parsing

var entryKeys = map[string]bool{
	"videoRenderer": true, "compactVideoRenderer": true, "gridVideoRenderer": true,
	"playlistVideoRenderer": true, "playlistPanelVideoRenderer": true,
	"lockupViewModel": true, "shortsLockupViewModel": true, "reelItemRenderer": true,
	"channelRenderer": true, "gridChannelRenderer": true,
	"playlistRenderer": true, "gridPlaylistRenderer": true,
}

// entriesIn collects every entry below v in document order, without duplicates.
func entriesIn(v any) []Entry {
	out, seen := []Entry{}, map[string]bool{}
	walk(v, func(k string, val any) bool {
		if !entryKeys[k] {
			return false
		}
		if e, ok := parseEntry(k, obj(val)); ok && !seen[e.Kind+e.ID] {
			seen[e.Kind+e.ID] = true
			out = append(out, e)
		}
		return true
	})
	return out
}

// continuationIn finds the "load more" token of a list (not of a nested panel).
func continuationIn(v any) string {
	out := ""
	walk(v, func(k string, val any) bool {
		if out != "" {
			return true
		}
		switch k {
		case "continuationItemRenderer":
			out = str(dig(val, "continuationEndpoint", "continuationCommand", "token"))
			return true
		case "continuationItemViewModel":
			out = str(dig(val, "continuationCommand", "innertubeCommand", "continuationCommand", "token"))
			return true
		}
		return entryKeys[k] // tokens inside an entry belong to its menus
	})
	return out
}

func parseEntry(key string, r J) (Entry, bool) {
	if r == nil {
		return Entry{}, false
	}
	switch key {
	case "lockupViewModel":
		return parseLockup(r)
	case "shortsLockupViewModel":
		id := str(dig(r, "onTap", "innertubeCommand", "reelWatchEndpoint", "videoId"))
		title := content(dig(r, "overlayMetadata", "primaryText"))
		if !videoIDRe.MatchString(id) || title == "" {
			return Entry{}, false
		}
		return Entry{Kind: "short", ID: id, Title: title, Views: strPtr(firstNonEmpty(content(dig(r, "overlayMetadata", "secondaryText")), content(findKey(dig(r, "overlayMetadata", "secondRow"), "text"))))}, true
	case "reelItemRenderer":
		id, title := str(r["videoId"]), ytText(r["headline"])
		if !videoIDRe.MatchString(id) || title == "" {
			return Entry{}, false
		}
		return Entry{Kind: "short", ID: id, Title: title, Views: strPtr(ytText(r["viewCountText"]))}, true
	case "channelRenderer", "gridChannelRenderer":
		id, title := str(r["channelId"]), ytText(r["title"])
		if !channelIDRe.MatchString(id) || title == "" {
			return Entry{}, false
		}
		e := Entry{Kind: "channel", ID: id, Title: title, Desc: ytText(r["descriptionSnippet"]), Verified: hasBadge(r["ownerBadges"], "VERIFIED")}
		// The two count fields swap meaning between responses: sort them by content.
		for _, t := range []string{ytText(r["subscriberCountText"]), ytText(r["videoCountText"])} {
			switch {
			case strings.HasPrefix(t, "@"):
				e.Handle = t
			case strings.Contains(t, "subscriber"):
				e.Subs = t
			case t != "":
				e.Count = t
			}
		}
		return e, true
	case "playlistRenderer", "gridPlaylistRenderer":
		id, title := str(r["playlistId"]), ytText(r["title"])
		if id == "" || title == "" {
			return Entry{}, false
		}
		count := firstNonEmpty(ytText(r["videoCountText"]), ytText(r["videoCountShortText"]), str(r["videoCount"]))
		return Entry{Kind: "playlist", ID: id, Title: title, Count: count,
			Author:     firstNonEmpty(ytText(r["longBylineText"]), ytText(r["shortBylineText"])),
			ChannelID:  channelIDIn(firstNonNil(r["longBylineText"], r["shortBylineText"])),
			FirstVideo: str(dig(r, "navigationEndpoint", "watchEndpoint", "videoId"))}, true
	}
	// Classic video renderers.
	id, title := str(r["videoId"]), firstNonEmpty(ytText(r["title"]), ytText(r["headline"]))
	if !videoIDRe.MatchString(id) || title == "" {
		return Entry{}, false
	}
	byline := firstNonNil(r["longBylineText"], r["shortBylineText"], r["ownerText"])
	e := Entry{
		Kind: "video", ID: id, Title: title, Author: ytText(byline), ChannelID: channelIDIn(byline),
		Duration:  parseClock(ytText(r["lengthText"])),
		Views:     strPtr(firstNonEmpty(ytText(r["shortViewCountText"]), ytText(r["viewCountText"]))),
		Published: strPtr(ytText(r["publishedTimeText"])),
		Verified:  hasBadge(r["ownerBadges"], "VERIFIED"),
		Live:      hasBadge(r["badges"], "LIVE") || hasBadge(r["thumbnailOverlays"], "LIVE"),
	}
	if e.Duration == nil {
		e.Duration = intPtr(r["lengthSeconds"])
	}
	for _, s := range arr(r["detailedMetadataSnippets"]) {
		e.Desc = ytText(obj(s)["snippetText"])
		break
	}
	if e.Desc == "" {
		e.Desc = ytText(r["descriptionSnippet"])
	}
	return e, true
}

func firstNonNil(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}

func parseLockup(r J) (Entry, bool) {
	id := str(r["contentId"])
	md := obj(dig(r, "metadata", "lockupMetadataViewModel"))
	title := content(md["title"])
	if id == "" || title == "" {
		return Entry{}, false
	}
	e := Entry{ID: id, Title: title, ChannelID: channelIDIn(md)}
	ctype := str(r["contentType"])
	switch {
	case strings.Contains(ctype, "PLAYLIST"), strings.Contains(ctype, "PODCAST"), strings.Contains(ctype, "ALBUM"):
		e.Kind = "playlist"
	case strings.Contains(ctype, "VIDEO"):
		e.Kind = "video"
		if !videoIDRe.MatchString(id) {
			return Entry{}, false
		}
	default:
		return Entry{}, false
	}

	// Thumbnail badges carry the duration ("11:46"), "LIVE", or a playlist's "17 videos".
	walk(r["contentImage"], func(k string, val any) bool {
		if k != "thumbnailBadgeViewModel" {
			return false
		}
		t := str(obj(val)["text"])
		switch {
		case parseClock(t) != nil:
			e.Duration = parseClock(t)
		case strings.EqualFold(t, "LIVE"):
			e.Live = true
		case e.Kind == "playlist" && e.Count == "":
			e.Count = t
		}
		return true
	})

	rows := arr(dig(md, "metadata", "contentMetadataViewModel", "metadataRows"))
	for ri, row := range rows {
		for _, p := range arr(obj(row)["metadataParts"]) {
			part := obj(p)
			text := content(part["text"])
			label := firstNonEmpty(str(part["accessibilityLabel"]), text)
			if text == "" {
				continue
			}
			switch {
			case e.Kind == "playlist":
				if ri == 0 && e.Author == "" && text != "Playlist" {
					e.Author = text
				}
			case viewsRe.MatchString(label):
				if !viewsRe.MatchString(text) {
					text += " views"
				}
				e.Views = strPtr(text)
				if strings.Contains(strings.ToLower(label), "watching") {
					e.Live = true
				}
			case whenRe.MatchString(label):
				e.Published = strPtr(text)
			case e.Author == "" && ri == 0:
				e.Author = text
				e.Verified = hasBadge(part, "CHECK_CIRCLE")
			}
		}
	}
	if e.Kind == "playlist" {
		e.FirstVideo = str(dig(findKey(r["rendererContext"], "watchEndpoint"), "videoId"))
		if e.FirstVideo == "" {
			e.FirstVideo = str(dig(findKey(r, "watchEndpoint"), "videoId"))
		}
	}
	return e, true
}

// ---------------------------------------------------------------- search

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

// ---------------------------------------------------------------- watch page

// Watch is everything the watch page shows besides the player.
type Watch struct {
	partial       bool    // one of the two upstream calls failed: do not cache
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Author        string  `json:"author"`
	ChannelID     string  `json:"channelId,omitempty"`
	Subs          string  `json:"subs,omitempty"`
	Verified      bool    `json:"verified,omitempty"`
	Views         string  `json:"views,omitempty"`
	Date          string  `json:"date,omitempty"`
	Likes         string  `json:"likes,omitempty"`
	Description   string  `json:"description"`
	Duration      *int64  `json:"duration"`
	Live          bool    `json:"live,omitempty"`
	Related       []Entry `json:"related"`
	RelatedMore   string  `json:"relatedMore,omitempty"`
	CommentsToken string  `json:"commentsToken,omitempty"`
}

func watchInfo(ctx context.Context, id string) (*Watch, error) {
	type metaRes struct {
		desc string
		meta *Meta
	}
	metaCh := make(chan metaRes, 1)
	go func() {
		// The player response has the full plain-text description and the duration.
		var res metaRes
		raw, err := innertubePost(ctx, innertubePlayerURL, J{"videoId": id, "contentCheckOk": true, "racyCheckOk": true}, innertubeClients[0])
		if err == nil {
			var data J
			if json.Unmarshal(raw, &data) == nil {
				vd := obj(data["videoDetails"])
				if str(vd["title"]) != "" {
					res.desc = str(vd["shortDescription"])
					res.meta = &Meta{ID: id, Title: str(vd["title"]), Author: str(vd["author"]), Views: formatViews(vd["viewCount"]),
						Duration: intPtr(vd["lengthSeconds"]), Live: vd["isLive"] == true}
					if c := str(vd["channelId"]); channelIDRe.MatchString(c) {
						res.meta.ChannelID = c
					}
				}
			}
		}
		metaCh <- res
	}()

	data, nextErr := itPost(ctx, "next", J{"videoId": id, "contentCheckOk": true, "racyCheckOk": true})
	m := <-metaCh
	if nextErr != nil && m.meta == nil {
		return nil, nextErr
	}
	w := &Watch{ID: id, Related: []Entry{}, partial: nextErr != nil || m.meta == nil}
	if m.meta != nil {
		w.Title, w.Author, w.ChannelID, w.Duration, w.Live, w.Description = m.meta.Title, m.meta.Author, m.meta.ChannelID, m.meta.Duration, m.meta.Live, m.desc
		if m.meta.Views != nil {
			w.Views = *m.meta.Views
		}
		if w.Duration != nil && *w.Duration == 0 {
			w.Duration = nil
		}
	}
	if nextErr != nil {
		return w, nil
	}
	results := dig(data, "contents", "twoColumnWatchNextResults")
	if pi := obj(findKey(dig(results, "results"), "videoPrimaryInfoRenderer")); pi != nil {
		w.Title = firstNonEmpty(ytText(pi["title"]), w.Title)
		w.Views = firstNonEmpty(ytText(dig(pi, "viewCount", "videoViewCountRenderer", "viewCount")), w.Views)
		w.Date = ytText(pi["dateText"])
		if dig(pi, "viewCount", "videoViewCountRenderer", "isLive") == true {
			w.Live = true
		}
		if like := obj(findKey(pi["videoActions"], "likeButtonViewModel")); like != nil {
			if t := str(dig(findKey(like, "defaultButtonViewModel"), "buttonViewModel", "title")); t != "" && t != "Like" {
				w.Likes = t
			}
		}
	}
	if si := obj(findKey(dig(results, "results"), "videoSecondaryInfoRenderer")); si != nil {
		owner := obj(dig(si, "owner", "videoOwnerRenderer"))
		w.Author = firstNonEmpty(ytText(owner["title"]), w.Author)
		w.ChannelID = firstNonEmpty(channelIDIn(owner), w.ChannelID)
		w.Subs = ytText(owner["subscriberCountText"])
		w.Verified = hasBadge(owner["badges"], "VERIFIED")
		if w.Description == "" {
			w.Description = content(si["attributedDescription"])
		}
	}
	if w.Title == "" {
		return nil, &APIError{404, "Video not found."}
	}
	secondary := dig(results, "secondaryResults", "secondaryResults", "results")
	// Videos first: the Shorts shelf can sit anywhere in the list and has no channel data.
	var shorts []Entry
	for _, e := range entriesIn(secondary) {
		switch {
		case e.ID == id:
		case e.Kind == "short":
			shorts = append(shorts, e)
		default:
			w.Related = append(w.Related, e)
		}
	}
	w.Related = append(w.Related, shorts...)
	w.RelatedMore = continuationIn(secondary)
	// The comments section is a placeholder that holds the token for the first page.
	walk(dig(results, "results"), func(k string, val any) bool {
		if k == "itemSectionRenderer" && str(obj(val)["sectionIdentifier"]) == "comment-item-section" {
			w.CommentsToken = continuationIn(val)
			return true
		}
		return false
	})
	return w, nil
}

func relatedMore(ctx context.Context, token string) (*Page, error) {
	data, err := itPost(ctx, "next", J{"continuation": token})
	if err != nil {
		return nil, err
	}
	root := data["onResponseReceivedEndpoints"]
	return &Page{Items: entriesIn(root), Continuation: continuationIn(root)}, nil
}

// ---------------------------------------------------------------- comments

type Comment struct {
	ID           string `json:"id"`
	Author       string `json:"author"`
	ChannelID    string `json:"channelId,omitempty"`
	Text         string `json:"text"`
	Time         string `json:"time,omitempty"`
	Likes        string `json:"likes,omitempty"`
	Replies      string `json:"replies,omitempty"`
	RepliesToken string `json:"repliesToken,omitempty"`
	Pinned       bool   `json:"pinned,omitempty"`
	Hearted      bool   `json:"hearted,omitempty"`
	Creator      bool   `json:"creator,omitempty"`
	Verified     bool   `json:"verified,omitempty"`
}

type sortOption struct {
	Title    string `json:"title"`
	Token    string `json:"token"`
	Selected bool   `json:"selected"`
}

type Comments struct {
	Items        []Comment    `json:"items"`
	Continuation string       `json:"continuation,omitempty"`
	Count        string       `json:"count,omitempty"`
	Sort         []sortOption `json:"sort,omitempty"`
}

func comments(ctx context.Context, token string) (*Comments, error) {
	data, err := itPost(ctx, "next", J{"continuation": token})
	if err != nil {
		return nil, err
	}
	// Comment bodies arrive as entity payloads; the thread list gives order and reply tokens.
	bodies := map[string]J{}
	for _, m := range arr(dig(data, "frameworkUpdates", "entityBatchUpdate", "mutations")) {
		if p := obj(dig(m, "payload", "commentEntityPayload")); p != nil {
			bodies[str(dig(p, "properties", "commentId"))] = p
		}
	}
	out := &Comments{Items: []Comment{}}
	build := func(id string, thread J) {
		p := bodies[id]
		if p == nil {
			return
		}
		props, author, bar := obj(p["properties"]), obj(p["author"]), obj(p["toolbar"])
		c := Comment{
			ID: id, Author: str(author["displayName"]), ChannelID: str(author["channelId"]),
			Text: content(props["content"]), Time: str(props["publishedTime"]),
			Likes: strings.TrimSpace(str(bar["likeCountNotliked"])), Replies: str(bar["replyCount"]),
			Creator: author["isCreator"] == true, Verified: author["isVerified"] == true,
			Hearted: str(bar["heartActiveTooltip"]) != "" && thread != nil && findKey(thread, "creatorHeart") != nil,
		}
		if thread != nil {
			c.RepliesToken = continuationIn(thread["replies"])
			c.Pinned = findKey(thread, "pinnedText") != nil || findKey(thread, "pinnedCommentBadge") != nil
		}
		if c.Text != "" {
			out.Items = append(out.Items, c)
		}
	}
	header := func(h J) {
		out.Count = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(ytText(h["countText"])), "Comments"), "Comment"))
		for _, s := range arr(dig(h, "sortMenu", "sortFilterSubMenuRenderer", "subMenuItems")) {
			it := obj(s)
			if tok := str(dig(it, "serviceEndpoint", "continuationCommand", "token")); tok != "" {
				out.Sort = append(out.Sort, sortOption{str(it["title"]), tok, it["selected"] == true})
			}
		}
	}
	var topLevel []any
	walk(data["onResponseReceivedEndpoints"], func(k string, val any) bool {
		if k == "continuationItems" {
			topLevel = append(topLevel, arr(val)...)
			return true
		}
		return false
	})
	for _, it := range topLevel {
		m := obj(it)
		if h := obj(m["commentsHeaderRenderer"]); h != nil {
			header(h)
		} else if t := obj(m["commentThreadRenderer"]); t != nil {
			build(str(dig(t, "commentViewModel", "commentViewModel", "commentId")), t)
		} else if v := obj(m["commentViewModel"]); v != nil { // replies come without a thread
			build(str(v["commentId"]), nil)
		} else if c := obj(m["continuationItemRenderer"]); c != nil {
			out.Continuation = firstNonEmpty(
				str(dig(c, "continuationEndpoint", "continuationCommand", "token")),
				str(dig(c, "button", "buttonRenderer", "command", "continuationCommand", "token")))
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- channels

type channelTab struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type shelf struct {
	Title string  `json:"title"`
	Items []Entry `json:"items"`
}

type Channel struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Handle       string       `json:"handle,omitempty"`
	Subs         string       `json:"subs,omitempty"`
	VideoCount   string       `json:"videoCount,omitempty"`
	Description  string       `json:"description,omitempty"`
	Verified     bool         `json:"verified,omitempty"`
	Tabs         []channelTab `json:"tabs"`
	Tab          string       `json:"tab"`
	Items        []Entry      `json:"items"`
	Shelves      []shelf      `json:"shelves,omitempty"`
	Sort         []sortOption `json:"sort,omitempty"`
	Continuation string       `json:"continuation,omitempty"`
}

// Tab ids we expose, mapped to the browse params the site uses.
var channelTabs = map[string]string{
	"home":      "EghmZWF0dXJlZPIGBAoCMgA%3D",
	"videos":    "EgZ2aWRlb3PyBgQKAjoA",
	"shorts":    "EgZzaG9ydHPyBgUKA5oBAA%3D%3D",
	"live":      "EgdzdHJlYW1z8gYECgJ6AA%3D%3D",
	"playlists": "EglwbGF5bGlzdHPyBgoKCEIGCgIQaCIA",
	"search":    "EgZzZWFyY2jyBgQKAloA",
}

var tabTitles = map[string]string{"Home": "home", "Videos": "videos", "Shorts": "shorts", "Live": "live", "Playlists": "playlists"}

func channelPage(ctx context.Context, id, tab, query string) (*Channel, error) {
	params, ok := channelTabs[tab]
	if !ok {
		return nil, &APIError{400, "Unknown channel tab."}
	}
	params, _ = url.QueryUnescape(params)
	req := J{"browseId": id, "params": params}
	if tab == "search" {
		req["query"] = query
	}
	data, err := itPost(ctx, "browse", req)
	if statusOf(err) == 400 || statusOf(err) == 404 {
		return nil, &APIError{404, "Channel not found."}
	}
	if err != nil {
		return nil, err
	}
	md := obj(dig(data, "metadata", "channelMetadataRenderer"))
	if md == nil {
		return nil, &APIError{404, "Channel not found."}
	}
	ch := &Channel{ID: id, Title: str(md["title"]), Description: strings.TrimSpace(str(md["description"])), Tab: tab, Items: []Entry{}, Tabs: []channelTab{}}
	if u := str(md["vanityChannelUrl"]); strings.Contains(u, "/@") {
		ch.Handle = u[strings.LastIndex(u, "/@")+1:]
	}
	header := dig(data, "header", "pageHeaderRenderer", "content", "pageHeaderViewModel")
	ch.Verified = hasBadge(dig(header, "title"), "CHECK_CIRCLE") || findKey(dig(header, "title"), "attachmentRuns") != nil
	for _, row := range arr(dig(header, "metadata", "contentMetadataViewModel", "metadataRows")) {
		for _, p := range arr(obj(row)["metadataParts"]) {
			t := content(obj(p)["text"])
			switch {
			case strings.HasPrefix(t, "@"):
				ch.Handle = t
			case strings.Contains(t, "subscriber"):
				ch.Subs = t
			case strings.Contains(t, "video"):
				ch.VideoCount = t
			}
		}
	}
	var selected any
	for _, t := range arr(dig(data, "contents", "twoColumnBrowseResultsRenderer", "tabs")) {
		tr := obj(obj(t)["tabRenderer"])
		if tr == nil {
			if obj(t)["expandableTabRenderer"] != nil && tab == "search" {
				selected = dig(t, "expandableTabRenderer", "content")
			}
			continue
		}
		if tid := tabTitles[str(tr["title"])]; tid != "" {
			ch.Tabs = append(ch.Tabs, channelTab{tid, str(tr["title"])})
		}
		if tr["selected"] == true && tr["content"] != nil {
			selected = tr["content"]
		}
	}
	if selected == nil {
		return ch, nil
	}
	if tab == "home" {
		walk(selected, func(k string, val any) bool {
			if k != "shelfRenderer" && k != "reelShelfRenderer" && k != "richShelfRenderer" {
				return false
			}
			if items := entriesIn(val); len(items) > 0 {
				ch.Shelves = append(ch.Shelves, shelf{firstNonEmpty(ytText(obj(val)["title"]), "Videos"), items})
			}
			return true
		})
		if len(ch.Shelves) == 0 {
			ch.Items = entriesIn(selected)
		}
		return ch, nil
	}
	ch.Items = entriesIn(selected)
	ch.Continuation = continuationIn(selected)
	walk(selected, func(k string, val any) bool {
		if k != "chipViewModel" {
			return false
		}
		c := obj(val)
		if tok := str(dig(c, "tapCommand", "innertubeCommand", "continuationCommand", "token")); tok != "" {
			ch.Sort = append(ch.Sort, sortOption{str(c["text"]), tok, c["selected"] == true})
		}
		return true
	})
	fillAuthor(ch.Items, ch.Title, ch.ID)
	return ch, nil
}

// fillAuthor sets the owner on entries from a channel's own lists, which omit it.
func fillAuthor(items []Entry, author, channelID string) {
	for i := range items {
		if items[i].Kind != "channel" && items[i].Author == "" {
			items[i].Author, items[i].ChannelID = author, channelID
		}
	}
}

// browseMore pages through a channel tab or a playlist.
func browseMore(ctx context.Context, token string) (*Page, error) {
	data, err := itPost(ctx, "browse", J{"continuation": token})
	if err != nil {
		return nil, err
	}
	root := firstNonNil(data["onResponseReceivedActions"], data["onResponseReceivedEndpoints"], data["continuationContents"])
	return &Page{Items: entriesIn(root), Continuation: continuationIn(root)}, nil
}

// channelByHandle finds a channel id from "@handle" through a channel search.
func channelByHandle(ctx context.Context, handle string) (string, error) {
	page, err := webSearch(ctx, handle, "channel", "")
	if err != nil {
		return "", err
	}
	for _, e := range page.Items {
		if e.Kind == "channel" && strings.EqualFold(e.Handle, handle) {
			return e.ID, nil
		}
	}
	return "", &APIError{404, "Channel not found."}
}

// ---------------------------------------------------------------- playlists

type Playlist struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Author       string  `json:"author,omitempty"`
	ChannelID    string  `json:"channelId,omitempty"`
	Count        string  `json:"count,omitempty"`
	Views        string  `json:"views,omitempty"`
	Description  string  `json:"description,omitempty"`
	Items        []Entry `json:"items"`
	Continuation string  `json:"continuation,omitempty"`
}

func playlistPage(ctx context.Context, id string) (*Playlist, error) {
	data, err := itPost(ctx, "browse", J{"browseId": "VL" + id})
	if statusOf(err) == 400 || statusOf(err) == 404 {
		return nil, &APIError{404, "Playlist not found, or it is private."}
	}
	if err != nil {
		return nil, err
	}
	md := obj(dig(data, "metadata", "playlistMetadataRenderer"))
	if md == nil {
		return nil, &APIError{404, "Playlist not found, or it is private."}
	}
	pl := &Playlist{ID: id, Title: str(md["title"]), Description: str(md["description"])}
	header := dig(data, "header", "pageHeaderRenderer", "content", "pageHeaderViewModel")
	pl.ChannelID = channelIDIn(header)
	walk(dig(header, "metadata"), func(k string, val any) bool {
		if k != "text" {
			return false
		}
		t := content(val)
		switch {
		case strings.HasPrefix(t, "by "):
			pl.Author = strings.TrimPrefix(t, "by ")
		case regexp.MustCompile(`^[\d,.KM]+ videos?$`).MatchString(t):
			pl.Count = t
		case strings.HasSuffix(t, " views"):
			pl.Views = t
		}
		return true
	})
	list := dig(data, "contents", "twoColumnBrowseResultsRenderer", "tabs")
	pl.Items = entriesIn(list)
	pl.Continuation = continuationIn(list)
	if pl.Count == "" {
		pl.Count = strconv.Itoa(len(pl.Items)) + " videos"
	}
	return pl, nil
}
