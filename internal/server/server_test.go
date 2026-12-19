package server

// Tests for the small helpers in server.go, handlers.go and stream.go: token and id validation, response writers,
// environment and address helpers, and the HTML-body sniffer.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func btQuietLog(t *testing.T) {
	t.Helper()
	prev := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(prev) })
}

// ---------------------------------------------------------------- validToken

func TestValidToken(t *testing.T) {
	tests := []struct {
		name  string
		token string
		want  bool
	}{
		{"real continuation token", "4qmFsgJgEhhVQ1NNT1FlQkoyUkFudUZ1bmduUU94TGcaRDhnWXJHaW1h", true},
		{"percent-encoded padding", "Eg0SC2Fxei1L%3D%3D", true},
		{"single character", "a", true},
		{"exactly the maximum length", strings.Repeat("a", maxTokenLen), true},
		{"one over the maximum length", strings.Repeat("a", maxTokenLen+1), false},
		{"empty", "", false},
		{"space", "abc def", false},
		{"slash", "abc/def", false},
		{"plus", "abc+def", false},
		{"angle bracket", "<script>", false},
		{"newline", "abc\n", false},
		{"non-ASCII letter", "abcé", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			got := validToken(rec, tc.token)
			if got != tc.want {
				t.Fatalf("validToken = %v, want %v", got, tc.want)
			}
			if tc.want {
				if rec.Body.Len() != 0 || rec.Code != 200 {
					t.Errorf("a valid token must not write a response, got %d %q", rec.Code, rec.Body.String())
				}
				return
			}
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] != "Invalid continuation token." {
				t.Errorf("body = %q (%v), want the JSON error message", rec.Body.String(), err)
			}
		})
	}
}

// ---------------------------------------------------------------- validID

func TestValidID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"dQw4w9WgXcQ", true},
		{"WhWc3b3KhnY", true},
		{"-_-_-_-_-_-", true},
		{"", false},
		{"dQw4w9WgXc", false},
		{"dQw4w9WgXcQQ", false},
		{"dQw4w9WgXc!", false},
		{"dQw4w9WgXc ", false},
		{"dQw4w9WgXc\n", false},
		{"../../etc/p", false},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if got := validID(rec, tc.id); got != tc.want {
				t.Errorf("validID(%q) = %v, want %v", tc.id, got, tc.want)
			}
			if !tc.want && rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if tc.want && rec.Body.Len() != 0 {
				t.Errorf("a valid id must not write a response, got %q", rec.Body.String())
			}
		})
	}
}

// ---------------------------------------------------------------- writeJSON, writeError

func TestWriteJSONSetsHeadersAndDoesNotEscapeHTML(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusCreated, map[string]string{"title": "Tom & Jerry <live>"})
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("content type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("cache control = %q", cc)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"title":"Tom & Jerry <live>"}` {
		t.Errorf("body = %s, want unescaped & < >", got)
	}
}

func TestWriteError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string // "" means no body is written
	}{
		{"API error keeps its status and message", &APIError{404, "Channel not found."}, 404, "Channel not found."},
		{"API 400", &APIError{400, "Bad."}, 400, "Bad."},
		{"wrapped API error is still found", errors.Join(errors.New("ctx"), &APIError{404, "Gone."}), 404, "Gone."},
		{"upstream failure becomes 502 with its message", &UpstreamError{Msg: "HTTP 429", Status: 429}, 502, "HTTP 429"},
		{"upstream network failure becomes 502", upstreamf(0, "timed out"), 502, "timed out"},
		{"unknown error becomes a generic 500 that hides the cause", errors.New("secret db password"), 500, "Internal server error."},
		{"server-side API error is still sent to the client", &APIError{500, "Oops."}, 500, "Oops."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			btQuietLog(t)
			rec := httptest.NewRecorder()
			writeError(rec, tc.err)
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q is not JSON: %v", rec.Body.String(), err)
			}
			if body["error"] != tc.wantBody {
				t.Errorf("error = %q, want %q", body["error"], tc.wantBody)
			}
			if strings.Contains(rec.Body.String(), "secret") {
				t.Error("internal error text leaked to the client")
			}
		})
	}
}

func TestWriteErrorSaysNothingWhenTheClientWentAway(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, context.Canceled)
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want none for a canceled request", rec.Body.String())
	}
}

// ---------------------------------------------------------------- envOr, displayAddr

func TestEnvOr(t *testing.T) {
	const key = "VIBETUBE_TEST_ENVOR"
	tests := []struct {
		name  string
		value string
		set   bool
		want  string
	}{
		{"unset uses the default", "", false, "fallback"},
		{"empty uses the default", "", true, "fallback"},
		{"whitespace only uses the default", "  \t ", true, "fallback"},
		{"set value wins", "9000", true, "9000"},
		{"surrounding whitespace is trimmed", "  9000\n", true, "9000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set {
				t.Setenv(key, tc.value)
			}
			if got := envOr(key, "fallback"); got != tc.want {
				t.Errorf("envOr = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDisplayAddr(t *testing.T) {
	tests := []struct {
		name, host, addr, want string
	}{
		{"all IPv4 interfaces show as localhost", "0.0.0.0", "0.0.0.0:8000", "localhost:8000"},
		{"all IPv6 interfaces show as localhost", "::", "[::]:8000", "localhost:8000"},
		{"loopback shows as localhost", "127.0.0.1", "127.0.0.1:8000", "localhost:8000"},
		{"a LAN address is shown as it is", "192.168.1.5", "192.168.1.5:8000", "192.168.1.5:8000"},
		{"a host name is shown as it is", "box.lan", "box.lan:80", "box.lan:80"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := displayAddr(tc.host, tc.addr); got != tc.want {
				t.Errorf("displayAddr(%q, %q) = %q, want %q", tc.host, tc.addr, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------- looksLikeHTML

func TestLooksLikeHTML(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"html without a doctype", "<html><title>Notification</title>", true},
		{"html tag in any case", "<HTML><body>", true},
		{"html doctype", "<!DOCTYPE html><html>", true},
		{"lowercase doctype", "<!doctype html>", true},
		{"plain text is not html", "access denied", false},
		{"mp4 data", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", false},
		{"plain JSON error from the CDN", `{"error":"forbidden"}`, false},
		{"empty body", "", false},
		{"marker after the first 200 bytes is ignored", strings.Repeat("x", 200) + "<html>", false},
		{"marker inside the first 200 bytes is found", strings.Repeat("x", 150) + "<html>", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := looksLikeHTML(strings.NewReader(tc.body)); got != tc.want {
				t.Errorf("looksLikeHTML = %v, want %v", got, tc.want)
			}
		})
	}
}
