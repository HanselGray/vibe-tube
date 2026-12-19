package server

// Entry and Page, the helpers that walk an innertube response, and the parsers that
// turn its renderers into entries.

import (
	"regexp"
	"sort"
	"strings"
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
