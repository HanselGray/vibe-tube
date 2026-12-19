package server

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"
)

// Opening a TLS connection to an upstream costs about 0.3 s, and idle connections are
// closed after a few minutes. The page calls /api/warm when the user is about to
// search (the box gets focus, the tab comes back), so the first real request finds a
// connection ready. Nothing is fetched: the answer of each probe is thrown away.
var warmHosts = []string{
	"https://youtubei.googleapis.com/",
	"https://suggestqueries.google.com/",
}

var warmState struct {
	sync.Mutex
	last time.Time
}

const warmEvery = 20 * time.Second

func handleWarm(w http.ResponseWriter, r *http.Request) {
	warmState.Lock()
	due := time.Since(warmState.last) >= warmEvery
	if due {
		warmState.last = time.Now()
	}
	warmState.Unlock()
	if due {
		for _, u := range warmHosts {
			go warmHost(u)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func warmHost(u string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := openURL(ctx, http.MethodHead, u, nil, nil)
	if err != nil {
		return
	}
	// Drain and close so the connection goes back to the pool.
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
}
