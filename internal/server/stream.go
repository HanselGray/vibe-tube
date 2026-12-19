package server

// GET /stream/{id}: the muxed mp4 of a video, fetched from the CDN or through STREAM_RELAY.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

const notVideoMessage = "The video CDN (googlevideo.com) answered with a web page instead of video. " +
	"It is not reachable from here: set STREAM_RELAY to a relay.py that can reach it, or play in embed mode."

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
