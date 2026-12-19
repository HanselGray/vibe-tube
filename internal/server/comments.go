package server

// Comments and replies, read-only.

import (
	"context"
	"strings"
)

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
