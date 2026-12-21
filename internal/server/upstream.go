package server

// Outbound HTTP: the only code that talks to the network.
//
// HARD CONSTRAINT: the server never contacts a *.youtube.com (or youtube-nocookie.com)
// host. Every outbound URL, including each redirect hop, goes through checkHost.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"
)

const browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// UpstreamError is an outbound failure whose message is safe to log and show.
type UpstreamError struct {
	Msg    string
	Status int // HTTP status, 0 for network-level failures
}

func (e *UpstreamError) Error() string { return e.Msg }

func upstreamf(status int, format string, a ...any) *UpstreamError {
	return &UpstreamError{Msg: fmt.Sprintf(format, a...), Status: status}
}

func statusOf(err error) int {
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue.Status
	}
	return 0
}

var bannedHosts = []string{"youtube.com", "youtube-nocookie.com"}

func checkHost(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return upstreamf(0, "bad url")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for _, b := range bannedHosts {
		if host == b || strings.HasSuffix(host, "."+b) {
			return upstreamf(0, "refusing to contact %s (youtube.com hosts are off limits)", host)
		}
	}
	return nil
}

// apiTransport builds the transport for the JSON backends. A connection that cannot be
// opened in a few seconds will not open at all, so dialing gives up early and leaves
// time for a second try. HTTP/2 pings find a connection that died while idle (a VPN or
// NAT dropped it) before requests pile up on it.
func apiTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       5 * time.Minute,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		HTTP2:                 &http.HTTP2Config{SendPingTimeout: 10 * time.Second, PingTimeout: 3 * time.Second},
	}
}

// retryTransport has its own connection pool. A second try that goes through it cannot
// be handed the stalled connection the first try was waiting on.
var retryTransport = apiTransport()

var httpClient = &http.Client{
	Transport: apiTransport(),
	// A redirect must not be a way around the host guard.
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return checkHost(req.URL.String())
	},
}

// publicIP reports whether an address is on the public internet: not this machine,
// a private network, a link-local range, carrier-grade NAT or a multicast group.
func publicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 { // 100.64.0.0/10
		return false
	}
	return true
}

// The media address comes from a backend we do not control (a public Piped instance
// can name any host). mediaClient is the only client that fetches it. Every hop must
// pass mediaURLOK, and the dialer refuses any address that is not public, which also
// covers a public name that resolves inward. Behind an outbound proxy the dialer talks
// to the proxy, so the address check is left to it.
var mediaViaProxy = os.Getenv("HTTPS_PROXY")+os.Getenv("https_proxy")+os.Getenv("ALL_PROXY")+os.Getenv("all_proxy") != ""

func publicOnly(network, address string, _ syscall.RawConn) error {
	if mediaViaProxy {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !publicIP(net.ParseIP(host)) {
		return upstreamf(0, "refusing to fetch media from a non-public address")
	}
	return nil
}

var mediaClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: publicOnly}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       2 * time.Minute,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if err := checkHost(req.URL.String()); err != nil {
			return err
		}
		if !mediaURLOK(req.URL.String()) {
			return upstreamf(0, "refusing a media redirect to an address this server will not fetch")
		}
		return nil
	},
}

// openMedia fetches a media address chosen by a backend. See mediaClient.
func openMedia(ctx context.Context, rawURL string, headers map[string]string) (*http.Response, error) {
	if !mediaURLOK(rawURL) {
		return nil, upstreamf(0, "refusing a media address this server will not fetch")
	}
	return doRequest(mediaClient, ctx, http.MethodGet, rawURL, headers, nil)
}

// openURL performs a request and returns the response for any status; the caller
// closes the body. Only network-level failures are returned as errors.
func openURL(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) (*http.Response, error) {
	return doRequest(httpClient, ctx, method, rawURL, headers, body)
}

func doRequest(client *http.Client, ctx context.Context, method, rawURL string, headers map[string]string, body []byte) (*http.Response, error) {
	if err := checkHost(rawURL); err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return nil, upstreamf(0, "bad request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *UpstreamError
		if errors.As(err, &ue) {
			return nil, ue
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, upstreamf(0, "timed out")
		}
		if errors.Is(err, context.Canceled) {
			return nil, upstreamf(0, "canceled")
		}
		return nil, upstreamf(0, "network error: %s", scrub(err.Error(), rawURL))
	}
	return resp, nil
}

// scrub keeps full URLs (which may carry API keys or signatures) out of messages.
func scrub(msg, rawURL string) string {
	msg = strings.ReplaceAll(msg, rawURL, "<url>")
	if u, err := url.Parse(rawURL); err == nil && u.RawQuery != "" {
		msg = strings.ReplaceAll(msg, u.RawQuery, "<query>")
	}
	return msg
}

// firstTry is how long a request may wait for response headers before it is tried again.
// The backends answer in 0.5 to 3 s. A request that has seen nothing by then is almost
// always stuck on a connection that will never answer: one that died while idle, or a
// handshake whose first packets were lost.
var firstTry = 4500 * time.Millisecond

// connectFailed reports whether err says the request never reached the backend: a failed
// dial or handshake, as opposed to an answer with an error status or a refused host.
func connectFailed(err error) bool {
	var ue *UpstreamError
	// A dial that runs into the dialer's own time limit is reported as "timed out" too.
	return errors.As(err, &ue) && ue.Status == 0 && (strings.HasPrefix(ue.Msg, "network error") || ue.Msg == "timed out")
}

// openWithRetry opens the URL and, when no response headers arrive within firstTry or
// the connection could not be made, tries once more on a fresh connection with the time
// that is left. Every caller reads
// data, so sending the request twice is safe. A request that cannot afford a second
// try (a short timeout) gets one try.
func openWithRetry(ctx context.Context, method, rawURL string, h map[string]string, body []byte, timeout time.Duration) (*http.Response, error) {
	if timeout < firstTry+2*time.Second {
		return openURL(ctx, method, rawURL, h, body)
	}
	tryCtx, stop := context.WithCancel(ctx)
	timer := time.AfterFunc(firstTry, stop)
	resp, err := openURL(tryCtx, method, rawURL, h, body)
	if timer.Stop() && !connectFailed(err) {
		// Headers came in time, or the backend refused the request. The body is read under
		// the caller's deadline, so the first try's context is released when that ends.
		context.AfterFunc(ctx, stop)
		return resp, err
	}
	stop()
	if err == nil {
		resp.Body.Close() // the timer fired as the headers arrived, so this body can no longer be read
	}
	if ctx.Err() != nil {
		if err == nil {
			err = upstreamf(0, "timed out")
		}
		return nil, err
	}
	again := *httpClient
	if t, ok := httpClient.Transport.(*http.Transport); ok {
		t.CloseIdleConnections()
		again.Transport = retryTransport
	}
	return doRequest(&again, ctx, method, rawURL, h, body)
}

// fetchJSON GETs (or POSTs payload as JSON) and returns the raw JSON body.
func fetchJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	h := map[string]string{"Accept": "application/json"}
	for k, v := range headers {
		h[k] = v
	}
	method := http.MethodGet
	var body []byte
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, upstreamf(0, "encode: %v", err)
		}
		body, method = b, http.MethodPost
		h["Content-Type"] = "application/json"
	}
	resp, err := openWithRetry(ctx, method, rawURL, h, body, timeout)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, upstreamf(0, "read failed: %v", err)
	}
	if resp.StatusCode >= 400 {
		// Surface Google's own error message (e.g. quota exceeded) when there is one.
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			return nil, upstreamf(resp.StatusCode, "HTTP %d: %s", resp.StatusCode, truncate(e.Error.Message, 160))
		}
		return nil, upstreamf(resp.StatusCode, "HTTP %d", resp.StatusCode)
	}
	if !json.Valid(raw) {
		// Dead Piped instances often answer 200 with a plain-text notice.
		return nil, upstreamf(0, "non-JSON response (%q)", truncate(strings.TrimSpace(string(raw)), 60))
	}
	return raw, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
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
