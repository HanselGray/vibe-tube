// VibeTube: a small YouTube-style test app. Go backend (stdlib only) serving a
// Svelte SPA that is embedded into the binary at build time.
//
// HARD CONSTRAINT: this process never contacts any *.youtube.com host (see upstream.go).
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"
)

//go:embed all:web/dist
var webDist embed.FS

const notVideoMessage = "The video CDN (googlevideo.com) answered with a web page instead of video. " +
	"It is not reachable from here: set STREAM_RELAY to a relay.py that can reach it, or play in embed mode."

type config struct {
	addr       string
	relayBase  string
	relayToken string
}

var cfg config

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	host := envOr("HOST", "127.0.0.1")
	cfg = config{
		addr:       net.JoinHostPort(host, envOr("PORT", "8000")),
		relayBase:  strings.TrimRight(strings.TrimSpace(os.Getenv("STREAM_RELAY")), "/"),
		relayToken: strings.TrimSpace(os.Getenv("STREAM_RELAY_TOKEN")),
	}
	if cfg.relayBase != "" {
		if !regexp.MustCompile(`^https?://[^/\s]+$`).MatchString(cfg.relayBase) {
			log.Fatal("Bad STREAM_RELAY: must look like http(s)://host[:port] (no path)")
		}
		if err := checkHost(cfg.relayBase); err != nil {
			log.Fatalf("Bad STREAM_RELAY: %v", err)
		}
	}

	dist, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/search", handleSearch)
	mux.HandleFunc("GET /api/suggest", handleSuggest)
	mux.HandleFunc("GET /api/watch", handleWatch)
	mux.HandleFunc("GET /api/warm", handleWarm)
	mux.HandleFunc("GET /api/more", handleMore)
	mux.HandleFunc("GET /api/comments", handleComments)
	mux.HandleFunc("GET /api/channel", handleChannel)
	mux.HandleFunc("GET /api/playlist", handlePlaylist)
	mux.HandleFunc("GET /api/feed", handleFeed)
	mux.HandleFunc("GET /api/meta", handleMeta)
	mux.HandleFunc("GET /api/resolve", handleResolve)
	mux.HandleFunc("GET /stream/{id}", handleStream)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, &APIError{http.StatusNotFound, "Not found."})
	})
	mux.Handle("/", spaHandler(dist))

	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           securityHeaders(localOnly(logRequests(mux))),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: /stream responses are long-lived by design.
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("VibeTube running at http://%s", displayAddr(host, cfg.addr))
	if cfg.relayBase != "" {
		tok := ""
		if cfg.relayToken != "" {
			tok = " (token set)"
		}
		log.Printf("Streaming video via relay %s%s", cfg.relayBase, tok)
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func displayAddr(host, addr string) string {
	if host == "0.0.0.0" || host == "::" || host == "127.0.0.1" {
		_, port, _ := net.SplitHostPort(addr)
		return "localhost:" + port
	}
	return addr
}

// ---------------------------------------------------------------- API handlers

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

// ---------------------------------------------------------------- /stream relay

func handleStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(w, id) {
		return
	}
	var resp *http.Response
	var err error
	if cfg.relayBase != "" {
		resp, err = openViaRelay(r, id)
	} else {
		resp, err = openUpstream(r, id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	defer resp.Body.Close()

	h := w.Header()
	// The upstream's type is passed on only when it is media. Anything else (a web page
	// from a misbehaving fallback host) must not be served from this origin as itself.
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "video/") && !strings.HasPrefix(ct, "audio/") {
		ct = "video/mp4"
	}
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", "inline; filename=video.mp4")
	for _, k := range []string{"Content-Length", "Content-Range"} {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	h.Set("Accept-Ranges", firstNonEmpty(resp.Header.Get("Accept-Ranges"), "bytes"))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	buf := make([]byte, 64<<10)
	if _, err := io.CopyBuffer(w, resp.Body, buf); err != nil && r.Context().Err() == nil {
		log.Printf("stream: copy for %s ended early: %v", id, err)
	}
}

// openUpstream resolves and opens the media URL, re-resolving once on 403/404/410.
func openUpstream(r *http.Request, id string) (*http.Response, error) {
	var lastStatus int
	for attempt := 0; attempt < 2; attempt++ {
		info, err := resolve(r.Context(), id)
		if err != nil {
			return nil, err
		}
		hdr := map[string]string{"User-Agent": browserUA, "Accept": "*/*"}
		if rg := r.Header.Get("Range"); rg != "" {
			hdr["Range"] = rg
		}
		if !mediaURLOK(info.URL) {
			return nil, &APIError{http.StatusBadGateway, "The backend returned a media address this server will not fetch."}
		}
		resp, err := openMedia(r.Context(), info.URL, hdr)
		if err != nil {
			return nil, &APIError{http.StatusBadGateway, "Could not reach the video CDN (" + err.Error() + ")."}
		}
		if resp.StatusCode < 400 || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return resp, nil
		}
		lastStatus = resp.StatusCode
		notVideo := resp.StatusCode == http.StatusForbidden && looksLikeHTML(resp.Body)
		resp.Body.Close()
		if notVideo {
			log.Printf("stream: googlevideo.com answered with an HTML page for %s", id)
			return nil, &APIError{http.StatusBadGateway, notVideoMessage}
		}
		if attempt == 0 && (lastStatus == 403 || lastStatus == 404 || lastStatus == 410) {
			log.Printf("stream: upstream %d for %s, re-resolving", lastStatus, id)
			dropResolution(id, info.URL)
			continue
		}
		break
	}
	return nil, &APIError{http.StatusBadGateway, fmt.Sprintf("Upstream refused the video stream (HTTP %d).", lastStatus)}
}

// looksLikeHTML: the body starts like a web page. The CDN itself refuses with a short
// plain-text or JSON body, so an HTML page means something else answered for it.
func looksLikeHTML(body io.Reader) bool {
	head := make([]byte, 512)
	n, _ := io.ReadFull(body, head)
	t := strings.ToLower(string(head[:min(n, 200)]))
	return strings.Contains(t, "<!doctype html") || strings.Contains(t, "<html")
}

// openViaRelay asks relay.py for /stream/<id> (optional token).
func openViaRelay(r *http.Request, id string) (*http.Response, error) {
	hdr := map[string]string{"User-Agent": "VibeTube", "Accept": "*/*"}
	if rg := r.Header.Get("Range"); rg != "" {
		hdr["Range"] = rg
	}
	if cfg.relayToken != "" {
		hdr["X-Relay-Token"] = cfg.relayToken
	}
	resp, err := openURL(r.Context(), r.Method, cfg.relayBase+"/stream/"+id, hdr, nil)
	if err != nil {
		return nil, &APIError{http.StatusBadGateway, "Could not reach the stream relay (" + err.Error() + ")."}
	}
	if resp.StatusCode < 400 || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return resp, nil
	}
	defer resp.Body.Close()
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&e)
	msg := firstNonEmpty(e.Error, fmt.Sprintf("Relay returned HTTP %d.", resp.StatusCode))
	switch resp.StatusCode {
	case 401, 403:
		return nil, &APIError{http.StatusBadGateway, "Relay refused the request (check STREAM_RELAY_TOKEN): " + msg}
	case 400, 404:
		return nil, &APIError{resp.StatusCode, msg}
	}
	return nil, &APIError{http.StatusBadGateway, msg}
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

// ---------------------------------------------------------------- static SPA

// spaHandler serves the built frontend. Hashed assets are cached forever; anything
// that is not a file falls back to index.html (client-side routing).
func spaHandler(dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if st, err := fs.Stat(dist, name); err != nil || st.IsDir() {
			name = "index.html"
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, dist, name)
	})
}

// ---------------------------------------------------------------- middleware

// The page only talks to itself, plus the youtube-nocookie embed iframe. It may frame
// itself: the picture-in-picture window is a blank document that hosts /float.html, so
// the embed inside gets a referrer (without one it fails with error 153).
const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"media-src 'self'; connect-src 'self'; frame-src 'self' https://www.youtube-nocookie.com; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		// The embedded player refuses to play without a referrer (error 153).
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// allowedHosts are the names this server answers to. A request for any other Host is
// a DNS-rebinding attempt or a misrouted request. ALLOWED_HOSTS adds names (comma-separated).
var allowedHosts = func() map[string]bool {
	m := map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	for _, h := range strings.Split(os.Getenv("ALLOWED_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			m[h] = true
		}
	}
	return m
}()

// localOnly refuses requests addressed to another host name, and API or stream
// requests that another website makes through the user's browser.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		host := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			host = h
		}
		if !allowedHosts[strings.ToLower(strings.Trim(host, "[]"))] {
			writeError(w, &APIError{http.StatusForbidden, "This server only answers to localhost. Set ALLOWED_HOSTS to add a name."})
			return
		}
		api := strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/stream/")
		if site := r.Header.Get("Sec-Fetch-Site"); api && (site == "cross-site" || site == "same-site") {
			writeError(w, &APIError{http.StatusForbidden, "Cross-site requests are refused."})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mediaURLOK rejects media addresses that point at this machine or a private
// network. A fallback backend (a public Piped instance) chooses that address.
func mediaURLOK(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return publicIP(ip)
	}
	// A name is checked again when it is dialed (publicOnly in upstream.go).
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int)        { s.status = code; s.ResponseWriter.WriteHeader(code) }
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/stream/") {
			next.ServeHTTP(w, r)
			return
		}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, truncate(r.URL.Path, 60), sw.status, time.Since(start).Round(time.Millisecond))
	})
}

// healthcheck is for container HEALTHCHECK: the static base image has no shell or curl.
func healthcheck() int {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + envOr("PORT", "8000") + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
