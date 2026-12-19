package server

// Package server is the VibeTube backend: a JSON API over YouTube's public
// endpoints, the /stream relay and the embedded single-page app. Stdlib only.
//
// HARD CONSTRAINT: this process never contacts any *.youtube.com host (see upstream.go).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type config struct {
	addr       string
	relayBase  string
	relayToken string
}

var cfg config

// Run serves the app until the process is told to stop. dist holds the built
// frontend. With "healthcheck" as the first argument it probes a running server
// and exits.
func Run(dist fs.FS) {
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
