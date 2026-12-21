package server

// Tests for the guard around media addresses, which a fallback backend chooses, and
// for the short memory of failed resolves. No network is used.

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPublicIPRejectsEverythingThatIsNotOnTheInternet(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "::1", "10.1.2.3", "172.17.0.1", "192.168.1.1", "169.254.169.254", "fe80::1", "0.0.0.0", "::", "100.64.0.1", "100.127.255.254", "224.0.0.1", "fd00::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1"} {
		if publicIP(net.ParseIP(s)) {
			t.Errorf("publicIP(%s) = true, want false", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "142.250.0.1", "100.63.255.255", "100.128.0.1", "2607:f8b0::1"} {
		if !publicIP(net.ParseIP(s)) {
			t.Errorf("publicIP(%s) = false, want true", s)
		}
	}
	if publicIP(nil) {
		t.Error("publicIP(nil) = true")
	}
}

func TestMediaURLOK(t *testing.T) {
	bad := []string{"http://rr1.googlevideo.com/x", "file:///etc/passwd", "https://127.0.0.1/x", "https://[::1]/x", "https://localhost/x", "https://a.localhost/x",
		"https://printer.local/x", "https://db.internal/x", "https://100.64.0.1/x", "https://169.254.169.254/latest", "https://192.168.0.1:8443/x", "", "https:///x", "ftp://example.com/x"}
	for _, u := range bad {
		if mediaURLOK(u) {
			t.Errorf("mediaURLOK(%q) = true, want false", u)
		}
	}
	for _, u := range []string{"https://rr1---sn-abc.googlevideo.com/videoplayback?x=1", "https://pipedproxy.example.org/videoplayback"} {
		if !mediaURLOK(u) {
			t.Errorf("mediaURLOK(%q) = false, want true", u)
		}
	}
}

func TestMediaDialerRefusesNonPublicAddresses(t *testing.T) {
	if mediaViaProxy {
		t.Skip("an outbound proxy is configured")
	}
	for _, a := range []string{"127.0.0.1:443", "[::1]:443", "192.168.1.1:80", "172.17.0.1:8000", "169.254.169.254:80", "100.64.0.1:443", "not-an-address"} {
		if publicOnly("tcp", a, nil) == nil {
			t.Errorf("publicOnly(%s) allowed the dial", a)
		}
	}
	if err := publicOnly("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("publicOnly(8.8.8.8:443) = %v, want nil", err)
	}
}

func TestMediaRedirectsAreCheckedOnEveryHop(t *testing.T) {
	check := mediaClient.CheckRedirect
	hop := func(raw string) error {
		u, _ := url.Parse(raw)
		return check(&http.Request{URL: u}, []*http.Request{{}})
	}
	for _, raw := range []string{"http://192.168.1.1/admin", "https://127.0.0.1/x", "http://rr1.googlevideo.com/x", "https://www.youtube.com/x", "https://localhost/x"} {
		if hop(raw) == nil {
			t.Errorf("redirect to %s was allowed", raw)
		}
	}
	if err := hop("https://rr2---sn-abc.googlevideo.com/videoplayback"); err != nil {
		t.Errorf("redirect to another CDN host refused: %v", err)
	}
}

func TestOpenMediaRefusesABadAddressWithoutDialing(t *testing.T) {
	old := mediaClient.Transport
	mediaClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		t.Errorf("a request was sent to %s", r.URL)
		return nil, context.Canceled
	})
	t.Cleanup(func() { mediaClient.Transport = old })
	for _, raw := range []string{"http://127.0.0.1:8000/api/search", "https://10.0.0.5/x", "https://www.youtube.com/watch"} {
		if _, err := openMedia(context.Background(), raw, nil); err == nil {
			t.Errorf("openMedia(%s) succeeded", raw)
		}
	}
}

func TestResolveRemembersAFailureForAShortTime(t *testing.T) {
	const id = "AAAAAAAAAAA"
	want := &APIError{http.StatusBadGateway, "Could not resolve video. test"}
	resolver.Lock()
	resolver.failed[id] = resolveFailure{time.Now(), want}
	resolver.Unlock()
	t.Cleanup(func() { resolver.Lock(); delete(resolver.failed, id); resolver.Unlock() })

	// No transport is stubbed: a network call here would fail the test by reaching out.
	if _, err := resolve(context.Background(), id); err != want {
		t.Fatalf("resolve = %v, want the remembered failure", err)
	}

	resolver.Lock()
	resolver.failed[id] = resolveFailure{time.Now().Add(-resolveFailTTL - time.Second), want}
	resolver.Unlock()
	old := httpClient.Transport
	calls := 0
	httpClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		return nil, context.Canceled
	})
	t.Cleanup(func() { httpClient.Transport = old })
	if _, err := resolve(context.Background(), id); err == want {
		t.Fatal("an expired failure was served again")
	}
	if calls == 0 {
		t.Fatal("an expired failure did not lead to a new resolve")
	}
}

// A request that sees no response headers in time is sent once more, and the caller
// gets the second answer and no error.
func TestFetchJSONRetriesAStalledRequest(t *testing.T) {
	oldTry, oldTransport := firstTry, httpClient.Transport
	firstTry = 40 * time.Millisecond
	calls := 0
	httpClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			<-r.Context().Done() // a connection that never answers
			return nil, r.Context().Err()
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Request: r}, nil
	})
	t.Cleanup(func() { firstTry, httpClient.Transport = oldTry, oldTransport })

	raw, err := fetchJSON(context.Background(), "https://youtubei.googleapis.com/youtubei/v1/search", nil, nil, 10*time.Second)
	if err != nil || string(raw) != `{"ok":true}` || calls != 2 {
		t.Fatalf("got %q, %v after %d calls; want the second answer after 2 calls", raw, err, calls)
	}
}

// A short timeout leaves no room for a second try, so the request is sent once.
func TestFetchJSONDoesNotRetryOnAShortTimeout(t *testing.T) {
	oldTransport := httpClient.Transport
	calls := 0
	httpClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	t.Cleanup(func() { httpClient.Transport = oldTransport })

	_, err := fetchJSON(context.Background(), "https://suggestqueries.google.com/complete/search", nil, nil, 60*time.Millisecond)
	if err == nil || calls != 1 {
		t.Fatalf("got %v after %d calls; want a timeout after 1 call", err, calls)
	}
}

// A connection that cannot be made is tried once more, and a refused host is not.
func TestFetchJSONRetriesAFailedConnection(t *testing.T) {
	oldTransport := httpClient.Transport
	calls := 0
	httpClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded} // the dialer's own time limit
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Request: r}, nil
	})
	t.Cleanup(func() { httpClient.Transport = oldTransport })

	raw, err := fetchJSON(context.Background(), "https://youtubei.googleapis.com/youtubei/v1/next", nil, nil, 10*time.Second)
	if err != nil || string(raw) != `{"ok":true}` || calls != 2 {
		t.Fatalf("got %q, %v after %d calls; want the second answer after 2 calls", raw, err, calls)
	}
	calls = 0
	if _, err := fetchJSON(context.Background(), "https://www.youtube.com/youtubei/v1/next", nil, nil, 10*time.Second); err == nil || calls != 0 {
		t.Fatalf("got %v after %d calls; want the host guard to refuse without a request", err, calls)
	}
}
