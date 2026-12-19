package server

// The watch page: details of one video and its related list.

import (
	"context"
	"encoding/json"
)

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
