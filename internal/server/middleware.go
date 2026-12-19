package server

// The SPA file handler and the middleware around every request: security headers,
// the local-only check and the request log.

import (
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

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
