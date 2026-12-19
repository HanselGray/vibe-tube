package server

// Channel pages, their tabs and handle lookup.

import (
	"context"
	"net/url"
	"strings"
)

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
