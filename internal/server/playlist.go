package server

// Playlist pages.

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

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
