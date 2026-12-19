package server

// The JSON API handlers and the response helpers they share.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
)

func handleSearch(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	q, filter, token := strings.TrimSpace(qs.Get("q")), qs.Get("filter"), qs.Get("c")
	if token != "" {
		if !validToken(w, token) {
			return
		}
		page, err := webSearch(r.Context(), "", "", token)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, SearchResult{Source: "innertube", Items: page.Items, Continuation: page.Continuation})
		return
	}
	switch {
	case q == "":
		writeError(w, &APIError{http.StatusBadRequest, "Missing search query (use ?q=...)."})
		return
	case len([]rune(q)) > 200:
		writeError(w, &APIError{http.StatusBadRequest, "Search query is too long (max 200 characters)."})
		return
	}
	if _, ok := searchParams(filter); !ok || len(filter) > 80 {
		writeError(w, &APIError{http.StatusBadRequest, "Unknown search filter."})
		return
	}
	res, err := search(r.Context(), q, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func validToken(w http.ResponseWriter, token string) bool {
	if token == "" || len(token) > maxTokenLen || !tokenRe.MatchString(token) {
		writeError(w, &APIError{http.StatusBadRequest, "Invalid continuation token."})
		return false
	}
	return true
}

func handleSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len([]rune(q)) > 100 {
		writeJSON(w, http.StatusOK, []string{})
		return
	}
	out, err := suggestCached(r.Context(), q)
	if err != nil {
		writeJSON(w, http.StatusOK, []string{}) // suggestions are a nicety: never an error
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func handleWatch(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validID(w, id) {
		return
	}
	out, err := watchCached(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleMore pages through related videos (kind=next) or a channel tab / playlist (kind=browse).
func handleMore(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("c")
	if !validToken(w, token) {
		return
	}
	var page *Page
	var err error
	switch r.URL.Query().Get("kind") {
	case "next":
		page, err = relatedMore(r.Context(), token)
	case "browse":
		page, err = browseMore(r.Context(), token)
	default:
		err = &APIError{http.StatusBadRequest, "Unknown list kind."}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func handleComments(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("c")
	if !validToken(w, token) {
		return
	}
	out, err := comments(r.Context(), token)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func handleChannel(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	id, tab, query := qs.Get("id"), qs.Get("tab"), strings.TrimSpace(qs.Get("q"))
	if tab == "" {
		tab = "videos"
	}
	if handleRe.MatchString(id) {
		resolved, err := handleCached(r.Context(), id)
		if err != nil {
			writeError(w, err)
			return
		}
		id = resolved
	}
	if !channelIDRe.MatchString(id) {
		writeError(w, &APIError{http.StatusBadRequest, "Invalid channel id."})
		return
	}
	if tab != "search" {
		query = "" // only the search tab uses it; keep it out of the cache key
	}
	if tab == "search" && (query == "" || len([]rune(query)) > 200) {
		writeError(w, &APIError{http.StatusBadRequest, "Missing or too long channel search query."})
		return
	}
	out, err := channelCached(r.Context(), id, tab, query)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func handlePlaylist(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !playlistIDRe.MatchString(id) {
		writeError(w, &APIError{http.StatusBadRequest, "Invalid playlist id."})
		return
	}
	out, err := playlistCached(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleFeed merges the latest videos of the given channels (the subscriptions feed).
func handleFeed(w http.ResponseWriter, r *http.Request) {
	var ids []string
	seen := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if channelIDRe.MatchString(id) && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > maxFeedChannels {
		writeError(w, &APIError{http.StatusBadRequest, fmt.Sprintf("Give 1 to %d channel ids.", maxFeedChannels)})
		return
	}
	writeJSON(w, http.StatusOK, feed(r.Context(), ids))
}

func validID(w http.ResponseWriter, id string) bool {
	if !videoIDRe.MatchString(id) {
		writeError(w, &APIError{http.StatusBadRequest, "Invalid video id (expected 11 characters: letters, digits, - or _)."})
		return false
	}
	return true
}

// handleMeta serves title/author/duration/views; it does not need a playable stream.
func handleMeta(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validID(w, id) {
		return
	}
	m, err := getMeta(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// handleResolve serves metadata plus a playable URL (testing aid; warms the stream cache).
func handleResolve(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validID(w, id) {
		return
	}
	info, err := resolve(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	out := map[string]any{"id": id, "title": info.Title, "author": info.Author, "duration": info.Duration, "views": info.Views}
	{
		u, src := info.URL, info.Source
		if cfg.relayBase != "" {
			// With a relay configured the bytes come from it: hand out the relay's URL,
			// or the local proxy when the relay needs a token.
			u, src = cfg.relayBase+"/stream/"+id, "relay"
			if cfg.relayToken != "" {
				u = "/stream/" + id
			}
		}
		out["url"], out["source"], out["mimeType"], out["quality"], out["expires"] = u, src, info.MimeType, info.Quality, info.Expires
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- responses

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var ae *APIError
	var ue *UpstreamError
	switch {
	case errors.As(err, &ae):
		if ae.Status >= 500 {
			log.Printf("error %d: %s", ae.Status, ae.Msg)
		}
		writeJSON(w, ae.Status, map[string]string{"error": ae.Msg})
	case errors.Is(err, context.Canceled):
		// Client went away; nothing useful to send.
	case errors.As(err, &ue):
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": ue.Msg})
	default:
		log.Printf("internal error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
	}
}
