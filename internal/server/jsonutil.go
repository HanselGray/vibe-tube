package server

// Helpers for walking loosely-typed JSON (innertube / Piped shapes change often).

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type J = map[string]any

func obj(v any) J {
	m, _ := v.(map[string]any)
	return m
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// toInt accepts JSON numbers and numeric strings (innertube sends counts as strings).
func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// intPtr returns a non-negative int or nil, for nullable JSON output.
func intPtr(v any) *int64 {
	if n, ok := toInt(v); ok && n >= 0 {
		return &n
	}
	return nil
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ytText turns an innertube text object ({simpleText} or {runs:[{text}]}) into a string.
func ytText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	m := obj(v)
	if m == nil {
		return ""
	}
	if s, ok := m["simpleText"].(string); ok {
		return s
	}
	var b strings.Builder
	for _, r := range arr(m["runs"]) {
		b.WriteString(str(obj(r)["text"]))
	}
	return b.String()
}

var clockRe = regexp.MustCompile(`^\d+(:\d{1,2}){1,2}$`)

// parseClock: '1:02:03' / '10:35' -> seconds; nil when it is not a clock (e.g. LIVE).
func parseClock(text string) *int64 {
	text = strings.TrimSpace(text)
	if !clockRe.MatchString(text) {
		return nil
	}
	var secs int64
	for _, p := range strings.Split(text, ":") {
		n, _ := strconv.ParseInt(p, 10, 64)
		secs = secs*60 + n
	}
	return &secs
}

// formatViews: 23617199 -> '23M views'.
func formatViews(v any) *string {
	n, ok := toInt(v)
	if !ok || n < 0 {
		return nil
	}
	if n == 1 {
		s := "1 view"
		return &s
	}
	for _, u := range []struct {
		div    float64
		suffix string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if float64(n) >= u.div {
			x := float64(n) / u.div
			var s string
			if x < 10 {
				s = strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", x), "0"), ".")
			} else {
				s = strconv.FormatInt(int64(x), 10)
			}
			out := s + u.suffix + " views"
			return &out
		}
	}
	out := strconv.FormatInt(n, 10) + " views"
	return &out
}

var heightRe = regexp.MustCompile(`^(\d+)p`)

func heightOf(f J) int64 {
	if h, ok := toInt(f["height"]); ok && h > 0 {
		return h
	}
	label := str(f["qualityLabel"])
	if label == "" {
		label = str(f["quality"])
	}
	if m := heightRe.FindStringSubmatch(label); m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n
	}
	return 0
}
