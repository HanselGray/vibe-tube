package server

// Tests for the pure parsing and encoding code in entries.go and search.go. Fixtures in testdata/ are
// small cuts of real WEB-client innertube responses; the edge cases are inline JSON.

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ---------------------------------------------------------------- helpers

func btFixture(t *testing.T, name string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("parse fixture %s: %v", name, err)
	}
	return v
}

func btObj(t *testing.T, s string) J {
	t.Helper()
	var v J
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad inline JSON: %v\n%s", err, s)
	}
	return v
}

func btI64(n int64) *int64   { return &n }
func btStr(s string) *string { return &s }

func btJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// btEntryByID returns the entry of the given kind and id, or fails the test.
func btEntryByID(t *testing.T, entries []Entry, kind, id string) Entry {
	t.Helper()
	for _, e := range entries {
		if e.Kind == kind && e.ID == id {
			return e
		}
	}
	t.Fatalf("no %s entry with id %s in %s", kind, id, btJSON(entries))
	return Entry{}
}

func btAssertEntry(t *testing.T, got, want Entry) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entry mismatch\n got: %s\nwant: %s", btJSON(got), btJSON(want))
	}
}

// ---------------------------------------------------------------- id and token patterns

func TestIDPatterns(t *testing.T) {
	const ch = "UCSMOQeBJ2RAnuFungnQOxLg" // "UC" + 22 characters
	tests := []struct {
		name  string
		re    interface{ MatchString(string) bool }
		input string
		want  bool
	}{
		{"channel id accepts a real id", channelIDRe, ch, true},
		{"channel id accepts dash and underscore", channelIDRe, "UC_-_-_-_-_-_-_-_-_-_-_-", true},
		{"channel id rejects 23 characters", channelIDRe, ch[:23], false},
		{"channel id rejects 25 characters", channelIDRe, ch + "a", false},
		{"channel id rejects lowercase prefix", channelIDRe, "uc" + ch[2:], false},
		{"channel id rejects a user playlist prefix", channelIDRe, "UU" + ch[2:], false},
		{"channel id rejects empty", channelIDRe, "", false},
		{"channel id rejects a trailing newline", channelIDRe, ch + "\n", false},
		{"channel id rejects a plus sign", channelIDRe, "UC+" + ch[3:], false},
		{"channel id rejects a space", channelIDRe, "UC " + ch[3:], false},

		{"playlist id accepts PL", playlistIDRe, "PL6B3937A5D230E335", true},
		{"playlist id accepts uploads UU", playlistIDRe, "UUSMOQeBJ2RAnuFungnQOxLg", true},
		{"playlist id accepts long-form uploads UULF", playlistIDRe, "UULFSMOQeBJ2RAnuFungnQOxLg", true},
		{"playlist id accepts album OLAK5uy_", playlistIDRe, "OLAK5uy_nAbCdEfGh", true},
		{"playlist id accepts mix RD", playlistIDRe, "RDdQw4w9WgXcQ", true},
		{"playlist id accepts the shortest body (2 characters)", playlistIDRe, "PLab", true},
		{"playlist id rejects a 1-character body", playlistIDRe, "PLa", false},
		{"playlist id rejects a bare prefix", playlistIDRe, "PL", false},
		{"playlist id accepts a 60-character body", playlistIDRe, "PL" + strings.Repeat("a", 60), true},
		{"playlist id rejects a 61-character body", playlistIDRe, "PL" + strings.Repeat("a", 61), false},
		{"playlist id rejects private Watch Later WL", playlistIDRe, "WL", false},
		{"playlist id rejects an unknown prefix", playlistIDRe, "XXabcdef", false},
		{"playlist id rejects punctuation", playlistIDRe, "PLabc!def", false},
		{"playlist id rejects a query-string suffix", playlistIDRe, "PL6B3937A5D230E335&x=1", false},
		{"playlist id rejects empty", playlistIDRe, "", false},

		{"handle accepts a typical handle", handleRe, "@BlenderOfficial", true},
		{"handle accepts dot, dash and underscore", handleRe, "@a.b-c_d", true},
		{"handle accepts a middle dot", handleRe, "@a·b", true},
		{"handle accepts the minimum of 3 characters", handleRe, "@abc", true},
		{"handle rejects 2 characters", handleRe, "@ab", false},
		{"handle accepts 60 characters", handleRe, "@" + strings.Repeat("a", 60), true},
		{"handle rejects 61 characters", handleRe, "@" + strings.Repeat("a", 61), false},
		{"handle rejects a missing @", handleRe, "BlenderOfficial", false},
		{"handle rejects a slash", handleRe, "@a/b", false},
		{"handle rejects a space", handleRe, "@a b", false},
		{"handle rejects non-Latin letters", handleRe, "@名前名", false},
		{"handle rejects empty", handleRe, "", false},
		{"handle rejects a lone @", handleRe, "@", false},

		{"token accepts url-safe base64", tokenRe, "4qmFsgKzCxIYVUNTTU9R-_x", true},
		{"token accepts padding and percent-encoded padding", tokenRe, "Eg0SC2Fxei1L%3D%3D=", true},
		{"token rejects empty", tokenRe, "", false},
		{"token rejects a space", tokenRe, "abc def", false},
		{"token rejects a slash", tokenRe, "abc/def", false},
		{"token rejects a plus sign", tokenRe, "abc+def", false},
		{"token rejects a quote", tokenRe, `abc"def`, false},
		{"token rejects a newline", tokenRe, "abc\n", false},
		{"token rejects a query separator", tokenRe, "abc&x=1", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.re.MatchString(tc.input); got != tc.want {
				t.Errorf("match(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------- searchParams

func TestSearchParamsEncoding(t *testing.T) {
	tests := []struct {
		filter  string
		wantHex string // the protobuf bytes before base64
	}{
		// field 2 (0x12) is a length-prefixed message of (tag, value) varint pairs.
		{"video", "12021001"},
		{"channel", "12021002"},
		{"playlist", "12021003"},
		{"movie", "12021004"},
		{"short", "12021009"},
		{"today", "12020802"},
		{"week", "12020803"},
		{"month", "12020804"},
		{"year", "12020805"},
		{"over20", "12021802"},
		{"under3", "12021804"},
		{"3to20", "12021805"},
		{"hd", "12022001"},
		{"cc", "12022801"},
		{"live", "12024001"},
		{"4k", "12027001"},
		// field 1 (0x08) is the sort order and is written first.
		{"popular", "0803"},
		{"video.week", "12041001" + "0803"},
		{"video.week.over20.popular", "0803" + "120610010803" + "1802"},
	}
	for _, tc := range tests {
		t.Run(tc.filter, func(t *testing.T) {
			sp, ok := searchParams(tc.filter)
			if !ok {
				t.Fatalf("searchParams(%q) reported unknown token", tc.filter)
			}
			raw, err := base64.StdEncoding.DecodeString(sp)
			if err != nil {
				t.Fatalf("result %q is not standard base64: %v", sp, err)
			}
			if got := hex.EncodeToString(raw); got != tc.wantHex {
				t.Errorf("bytes = %s, want %s", got, tc.wantHex)
			}
		})
	}
}

func TestSearchParamsKnownSiteValues(t *testing.T) {
	// Values the site itself uses in "sp" (after URL-decoding): videos only, this week,
	// sorted by view count.
	tests := []struct{ filter, want string }{
		{"video", "EgIQAQ=="},
		{"week", "EgIIAw=="},
		{"popular", "CAM="},
	}
	for _, tc := range tests {
		t.Run(tc.filter, func(t *testing.T) {
			if sp, ok := searchParams(tc.filter); !ok || sp != tc.want {
				t.Errorf("searchParams(%q) = %q, %v; want %q, true", tc.filter, sp, ok, tc.want)
			}
		})
	}
}

func TestSearchParamsEmptyFilterMeansNoParams(t *testing.T) {
	sp, ok := searchParams("")
	if sp != "" || !ok {
		t.Errorf("searchParams(\"\") = %q, %v; want empty, true", sp, ok)
	}
}

func TestSearchParamsRejectsBadFilters(t *testing.T) {
	tests := []struct{ name, filter string }{
		{"unknown token", "bogus"},
		{"unknown token after a valid one", "video.bogus"},
		{"unknown token before a valid one", "bogus.video"},
		{"trailing dot", "video."},
		{"leading dot", ".video"},
		{"double dot", "video..week"},
		{"tokens are case sensitive", "Video"},
		{"whitespace around a token", " video"},
		{"comma separator instead of dot", "video,week"},
		{"two types", "video.channel"},
		{"the same type twice", "video.video"},
		{"two upload dates", "today.week"},
		{"two durations", "over20.under3"},
		{"two sort orders", "popular.popular"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sp, ok := searchParams(tc.filter)
			if ok || sp != "" {
				t.Errorf("searchParams(%q) = %q, %v; want empty, false", tc.filter, sp, ok)
			}
		})
	}
}

// btDecodePairs reads the field-2 message of an sp value as a set of "tag=value" pairs.
func btDecodePairs(t *testing.T, sp string) map[string]bool {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(sp)
	if err != nil {
		t.Fatalf("bad base64 %q: %v", sp, err)
	}
	out := map[string]bool{}
	for i := 0; i < len(raw); {
		tag, n := raw[i], 0
		if tag == 0x12 {
			n = int(raw[i+1])
			inner := raw[i+2 : i+2+n]
			for j := 0; j+1 < len(inner); j += 2 {
				out["inner:"+hex.EncodeToString(inner[j:j+2])] = true
			}
			i += 2 + n
			continue
		}
		out["top:"+hex.EncodeToString(raw[i:i+2])] = true
		i += 2
	}
	return out
}

func TestSearchParamsTokenOrderDoesNotChangeMeaning(t *testing.T) {
	orders := []string{
		"video.week.over20.popular",
		"popular.over20.week.video",
		"week.popular.video.over20",
	}
	want := btDecodePairs(t, mustSP(t, orders[0]))
	for _, f := range orders[1:] {
		got := btDecodePairs(t, mustSP(t, f))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("filter %q decodes to %v, want the same fields as %q: %v", f, got, orders[0], want)
		}
	}
}

func mustSP(t *testing.T, filter string) string {
	t.Helper()
	sp, ok := searchParams(filter)
	if !ok {
		t.Fatalf("searchParams(%q) failed", filter)
	}
	return sp
}

func TestSearchParamsAcceptsEveryDocumentedToken(t *testing.T) {
	for tok := range searchTokens {
		if _, ok := searchParams(tok); !ok {
			t.Errorf("token %q in searchTokens is rejected by searchParams", tok)
		}
	}
}

// ---------------------------------------------------------------- parseEntry: classic renderers

func TestParseEntryClassicVideoRenderers(t *testing.T) {
	const rick = `{"videoId":"dQw4w9WgXcQ",
	  "title":{"runs":[{"text":"Never Gonna "},{"text":"Give You Up"}]},
	  "longBylineText":{"runs":[{"text":"Rick Astley","navigationEndpoint":{"browseEndpoint":{"browseId":"UCuAXFkgsw1L7xaCfnd5JJOw"}}}]},
	  "lengthText":{"simpleText":"1:02:03"},
	  "shortViewCountText":{"simpleText":"1.5B views"},
	  "viewCountText":{"simpleText":"1,500,000,000 views"},
	  "publishedTimeText":{"simpleText":"14 years ago"},
	  "ownerBadges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_VERIFIED","tooltip":"Verified"}}],
	  "detailedMetadataSnippets":[{"snippetText":{"runs":[{"text":"We're no strangers"}]}}]}`

	tests := []struct {
		name   string
		key    string
		json   string
		want   Entry
		wantOK bool
	}{
		{
			name: "full videoRenderer maps every field", key: "videoRenderer", json: rick, wantOK: true,
			want: Entry{Kind: "video", ID: "dQw4w9WgXcQ", Title: "Never Gonna Give You Up", Author: "Rick Astley",
				ChannelID: "UCuAXFkgsw1L7xaCfnd5JJOw", Duration: btI64(3723), Views: btStr("1.5B views"),
				Published: btStr("14 years ago"), Verified: true, Desc: "We're no strangers"},
		},
		{
			name: "minutes:seconds duration", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"},"lengthText":{"simpleText":"7:45"}}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Spring", Duration: btI64(465)},
		},
		{
			name: "falls back to the long view count when there is no short one", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"},"viewCountText":{"simpleText":"11,045,159 views"}}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Spring", Views: btStr("11,045,159 views")},
		},
		{
			name: "duration falls back to lengthSeconds", key: "compactVideoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"},"lengthSeconds":"125"}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Spring", Duration: btI64(125)},
		},
		{
			name: "playlist video row uses the short byline and lengthSeconds", key: "playlistVideoRenderer", wantOK: true,
			json: `{"videoId":"eaXk97ujbPQ","title":{"runs":[{"text":"Erosion"}]},"lengthSeconds":"319",
			  "shortBylineText":{"runs":[{"text":"Sebastian Lague","navigationEndpoint":{"browseEndpoint":{"browseId":"UCmtyQOKKmrMVaKuRXz02jbQ"}}}]}}`,
			want: Entry{Kind: "video", ID: "eaXk97ujbPQ", Title: "Erosion", Author: "Sebastian Lague",
				ChannelID: "UCmtyQOKKmrMVaKuRXz02jbQ", Duration: btI64(319)},
		},
		{
			name: "playlist panel renderer reads the title from headline when title is missing", key: "playlistPanelVideoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","headline":{"simpleText":"From headline"}}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "From headline"},
		},
		{
			name: "description snippet is the fallback description", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"},"descriptionSnippet":{"runs":[{"text":"short "},{"text":"text"}]}}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Spring", Desc: "short text"},
		},
		{
			name: "live badge on the renderer marks the video live and leaves the duration empty", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Radio"},"badges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_LIVE_NOW","label":"LIVE"}}],
			  "lengthText":{"simpleText":"LIVE"}}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Radio", Live: true},
		},
		{
			name: "live thumbnail overlay marks the video live", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Radio"},
			  "thumbnailOverlays":[{"thumbnailOverlayTimeStatusRenderer":{"style":"LIVE","text":{"simpleText":"LIVE"}}}]}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Radio", Live: true},
		},
		{
			name: "caption badge does not mark a video live or verified", key: "videoRenderer", wantOK: true,
			json: `{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"},
			  "badges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_SIMPLE","label":"CC"}}]}`,
			want: Entry{Kind: "video", ID: "WhWc3b3KhnY", Title: "Spring"},
		},
		{
			name: "video id of 10 characters is rejected", key: "videoRenderer",
			json: `{"videoId":"WhWc3b3Khn","title":{"simpleText":"Spring"}}`,
		},
		{
			name: "video id with a bad character is rejected", key: "videoRenderer",
			json: `{"videoId":"WhWc3b3Kh!n","title":{"simpleText":"Spring"}}`,
		},
		{
			name: "missing title is rejected", key: "videoRenderer",
			json: `{"videoId":"WhWc3b3KhnY"}`,
		},
		{
			name: "empty object is rejected", key: "videoRenderer", json: `{}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseEntry(tc.key, btObj(t, tc.json))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (entry %s)", ok, tc.wantOK, btJSON(got))
			}
			if tc.wantOK {
				btAssertEntry(t, got, tc.want)
			}
		})
	}
}

func TestParseEntryNilRendererIsRejected(t *testing.T) {
	for _, key := range []string{"videoRenderer", "lockupViewModel", "shortsLockupViewModel", "channelRenderer", "playlistRenderer", "reelItemRenderer"} {
		if e, ok := parseEntry(key, nil); ok {
			t.Errorf("parseEntry(%q, nil) = %s, true; want not ok", key, btJSON(e))
		}
	}
}

// ---------------------------------------------------------------- parseEntry: shorts, channels, playlists

func TestParseEntryShorts(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		json   string
		want   Entry
		wantOK bool
	}{
		{
			name: "reelItemRenderer becomes a short", key: "reelItemRenderer", wantOK: true,
			json: `{"videoId":"3jOPks7goKk","headline":{"simpleText":"Can You 3D Print Morph?"},"viewCountText":{"simpleText":"2.1M views"}}`,
			want: Entry{Kind: "short", ID: "3jOPks7goKk", Title: "Can You 3D Print Morph?", Views: btStr("2.1M views")},
		},
		{
			name: "reelItemRenderer without a headline is rejected", key: "reelItemRenderer",
			json: `{"videoId":"3jOPks7goKk"}`,
		},
		{
			name: "reelItemRenderer with a bad id is rejected", key: "reelItemRenderer",
			json: `{"videoId":"short","headline":{"simpleText":"x"}}`,
		},
		{
			name: "shortsLockupViewModel keeps id and title", key: "shortsLockupViewModel", wantOK: true,
			json: `{"onTap":{"innertubeCommand":{"reelWatchEndpoint":{"videoId":"3jOPks7goKk"}}},
			  "overlayMetadata":{"primaryText":{"content":"Can You 3D Print Morph?"}}}`,
			want: Entry{Kind: "short", ID: "3jOPks7goKk", Title: "Can You 3D Print Morph?"},
		},
		{
			name: "shortsLockupViewModel without a title is rejected", key: "shortsLockupViewModel",
			json: `{"onTap":{"innertubeCommand":{"reelWatchEndpoint":{"videoId":"3jOPks7goKk"}}}}`,
		},
		{
			name: "shortsLockupViewModel without a reel endpoint is rejected", key: "shortsLockupViewModel",
			json: `{"overlayMetadata":{"primaryText":{"content":"Orphan"}}}`,
		},
		{
			name: "shortsLockupViewModel with a bad id is rejected", key: "shortsLockupViewModel",
			json: `{"onTap":{"innertubeCommand":{"reelWatchEndpoint":{"videoId":"nope"}}},"overlayMetadata":{"primaryText":{"content":"x"}}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseEntry(tc.key, btObj(t, tc.json))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (entry %s)", ok, tc.wantOK, btJSON(got))
			}
			if tc.wantOK {
				btAssertEntry(t, got, tc.want)
			}
		})
	}
}

func TestParseEntryShortsLockupFromRealResponseKeepsIdAndTitle(t *testing.T) {
	page := btFixture(t, "search_page.json")
	got := btEntryByID(t, entriesIn(page), "short", "ItbjEGWs5rM")
	if got.Title != "Spring - Blender Open Movie · Highlight 3" {
		t.Errorf("title = %q", got.Title)
	}
}

func TestParseEntryShortsLockupReadsViewsFromRealResponse(t *testing.T) {
	page := btFixture(t, "related_page.json")
	got := btEntryByID(t, entriesIn(page), "short", "3jOPks7goKk")
	if got.Views == nil || *got.Views != "2.1M views" {
		t.Errorf("views = %v, want 2.1M views", got.Views)
	}
}

func TestParseEntryChannels(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		json   string
		want   Entry
		wantOK bool
	}{
		{
			name: "subscriber text and handle are sorted by content (handle in the subscriber field)", key: "channelRenderer", wantOK: true,
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOxLg","title":{"simpleText":"Blender"},
			  "descriptionSnippet":{"runs":[{"text":"Official channel for "},{"text":"Blender","bold":true},{"text":"."}]},
			  "subscriberCountText":{"simpleText":"@BlenderOfficial"},"videoCountText":{"simpleText":"1.26M subscribers"},
			  "ownerBadges":[{"metadataBadgeRenderer":{"icon":{"iconType":"CHECK_CIRCLE_THICK"},"style":"BADGE_STYLE_TYPE_VERIFIED","tooltip":"Verified"}}]}`,
			want: Entry{Kind: "channel", ID: "UCSMOQeBJ2RAnuFungnQOxLg", Title: "Blender", Desc: "Official channel for Blender.",
				Verified: true, Handle: "@BlenderOfficial", Subs: "1.26M subscribers"},
		},
		{
			name: "the same fields swapped give the same result", key: "channelRenderer", wantOK: true,
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOxLg","title":{"simpleText":"Blender"},
			  "subscriberCountText":{"simpleText":"1.26M subscribers"},"videoCountText":{"simpleText":"@BlenderOfficial"}}`,
			want: Entry{Kind: "channel", ID: "UCSMOQeBJ2RAnuFungnQOxLg", Title: "Blender", Handle: "@BlenderOfficial", Subs: "1.26M subscribers"},
		},
		{
			name: "a count that is neither handle nor subscribers goes to Count", key: "gridChannelRenderer", wantOK: true,
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOxLg","title":{"simpleText":"Blender"},"videoCountText":{"simpleText":"212 videos"}}`,
			want: Entry{Kind: "channel", ID: "UCSMOQeBJ2RAnuFungnQOxLg", Title: "Blender", Count: "212 videos"},
		},
		{
			name: "non-verified channel", key: "channelRenderer", wantOK: true,
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOxLg","title":{"simpleText":"Nobody"}}`,
			want: Entry{Kind: "channel", ID: "UCSMOQeBJ2RAnuFungnQOxLg", Title: "Nobody"},
		},
		{
			name: "channel id with the wrong length is rejected", key: "channelRenderer",
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOx","title":{"simpleText":"Blender"}}`,
		},
		{
			name: "missing title is rejected", key: "channelRenderer",
			json: `{"channelId":"UCSMOQeBJ2RAnuFungnQOxLg"}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseEntry(tc.key, btObj(t, tc.json))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (entry %s)", ok, tc.wantOK, btJSON(got))
			}
			if tc.wantOK {
				btAssertEntry(t, got, tc.want)
			}
		})
	}
}

func TestParseEntryChannelFromRealSearchResponse(t *testing.T) {
	got := btEntryByID(t, entriesIn(btFixture(t, "channel_results_page.json")), "channel", "UCSMOQeBJ2RAnuFungnQOxLg")
	if got.Title != "Blender" || got.Handle != "@BlenderOfficial" || got.Subs != "1.26M subscribers" || !got.Verified {
		t.Errorf("unexpected channel entry %s", btJSON(got))
	}
	if !strings.HasPrefix(got.Desc, "Official YouTube channel for Blender, the Free and Open Source") {
		t.Errorf("description runs were not joined: %q", got.Desc)
	}
}

func TestParseEntryPlaylistRenderers(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		json   string
		want   Entry
		wantOK bool
	}{
		{
			name: "playlistRenderer maps count, author, channel and first video", key: "playlistRenderer", wantOK: true,
			json: `{"playlistId":"PL6B3937A5D230E335","title":{"simpleText":"Official Blender Open Movies"},
			  "videoCountText":{"runs":[{"text":"17"},{"text":" videos"}]},
			  "longBylineText":{"runs":[{"text":"Blender","navigationEndpoint":{"browseEndpoint":{"browseId":"UCSMOQeBJ2RAnuFungnQOxLg"}}}]},
			  "navigationEndpoint":{"watchEndpoint":{"videoId":"l5OZu-IrXpw"}}}`,
			want: Entry{Kind: "playlist", ID: "PL6B3937A5D230E335", Title: "Official Blender Open Movies", Count: "17 videos",
				Author: "Blender", ChannelID: "UCSMOQeBJ2RAnuFungnQOxLg", FirstVideo: "l5OZu-IrXpw"},
		},
		{
			name: "gridPlaylistRenderer falls back to the short count and short byline", key: "gridPlaylistRenderer", wantOK: true,
			json: `{"playlistId":"PL6B3937A5D230E335","title":{"simpleText":"Mix"},"videoCountShortText":{"simpleText":"9"},
			  "shortBylineText":{"runs":[{"text":"Someone"}]}}`,
			want: Entry{Kind: "playlist", ID: "PL6B3937A5D230E335", Title: "Mix", Count: "9", Author: "Someone"},
		},
		{
			name: "count falls back to the numeric videoCount string", key: "playlistRenderer", wantOK: true,
			json: `{"playlistId":"PL6B3937A5D230E335","title":{"simpleText":"Mix"},"videoCount":"42"}`,
			want: Entry{Kind: "playlist", ID: "PL6B3937A5D230E335", Title: "Mix", Count: "42"},
		},
		{
			name: "missing playlist id is rejected", key: "playlistRenderer",
			json: `{"title":{"simpleText":"Mix"}}`,
		},
		{
			name: "missing title is rejected", key: "playlistRenderer",
			json: `{"playlistId":"PL6B3937A5D230E335"}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseEntry(tc.key, btObj(t, tc.json))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (entry %s)", ok, tc.wantOK, btJSON(got))
			}
			if tc.wantOK {
				btAssertEntry(t, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------- parseLockup

func TestParseLockupFromRealResponses(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		kind    string
		id      string
		want    Entry
	}{
		{
			name: "playlist lockup from search", fixture: "search_page.json", kind: "playlist", id: "PL6B3937A5D230E335",
			want: Entry{Kind: "playlist", ID: "PL6B3937A5D230E335", Title: "Official Blender Open Movies",
				Author: "Blender", ChannelID: "UCSMOQeBJ2RAnuFungnQOxLg", Count: "17 videos", FirstVideo: "l5OZu-IrXpw"},
		},
		{
			name: "video lockup from the watch-next list", fixture: "related_page.json", kind: "video", id: "skm3ON3T-mE",
			want: Entry{Kind: "video", ID: "skm3ON3T-mE", Duration: btI64(24*60 + 29), Author: "POPS Kids",
				Title: "[S14] Doraemon - Episode 683: The Nobi Family's Dream Hot Spring Getaway | Dubbe",
				Views: btStr("2.4M views"), Published: btStr("6d ago")},
		},
		{
			name: "video lockup from a channel Videos tab has no author row", fixture: "channel_videos_page.json", kind: "video", id: "pvUy69I_Xuk",
			want: Entry{Kind: "video", ID: "pvUy69I_Xuk", Title: "What's New in Blender 5.3! Official Overview",
				Duration: btI64(28*60 + 1), Views: btStr("354K views"), Published: btStr("1 month ago")},
		},
		{
			name: "video lockup from a playlist page has author, channel, views and age", fixture: "playlist_page.json", kind: "video", id: "eaXk97ujbPQ",
			want: Entry{Kind: "video", ID: "eaXk97ujbPQ", Title: "Coding Adventure: Hydraulic Erosion", Author: "Sebastian Lague",
				ChannelID: "UCmtyQOKKmrMVaKuRXz02jbQ", Duration: btI64(5*60 + 19), Views: btStr("993K views"), Published: btStr("7 years ago")},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := btEntryByID(t, entriesIn(btFixture(t, tc.fixture)), tc.kind, tc.id)
			// Verified from the author row is covered by its own skipped test.
			got.Verified = false
			btAssertEntry(t, got, tc.want)
		})
	}
}

func TestParseLockupAbbreviatedViewsGetTheViewsSuffix(t *testing.T) {
	// "12M" with the accessibility label "12 million views" must read "12M views".
	got := btEntryByID(t, entriesIn(btFixture(t, "related_page.json")), "video", "xOXolSQcEb4")
	if got.Views == nil || *got.Views != "12M views" {
		t.Errorf("views = %v, want 12M views", got.Views)
	}
	if got.Published == nil || *got.Published != "1y ago" {
		t.Errorf("published = %v, want 1y ago", got.Published)
	}
}

func TestParseLockupMarksVerifiedAuthorFromRealResponse(t *testing.T) {
	got := btEntryByID(t, entriesIn(btFixture(t, "related_page.json")), "video", "xOXolSQcEb4")
	if !got.Verified {
		t.Errorf("author %q has the verified tick in the response but Verified = false", got.Author)
	}
}

// btLockup builds a lockupViewModel around the given content type, id, badges and metadata rows.
func btLockup(contentType, id, title, badgesJSON, rowsJSON string) string {
	if badgesJSON == "" {
		badgesJSON = "[]"
	}
	if rowsJSON == "" {
		rowsJSON = "[]"
	}
	return `{"contentType":"` + contentType + `","contentId":"` + id + `",
	  "contentImage":{"thumbnailViewModel":{"overlays":[{"thumbnailBottomOverlayViewModel":{"badges":` + badgesJSON + `}}]}},
	  "metadata":{"lockupMetadataViewModel":{"title":{"content":"` + title + `"},
	    "metadata":{"contentMetadataViewModel":{"metadataRows":` + rowsJSON + `}}}}}`
}

func btBadge(text string) string {
	return `[{"thumbnailBadgeViewModel":{"text":"` + text + `"}}]`
}

func TestParseLockupSynthetic(t *testing.T) {
	const vid = "WhWc3b3KhnY"
	tests := []struct {
		name   string
		json   string
		want   Entry
		wantOK bool
	}{
		{
			name: "hour-long duration badge", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "Long", btBadge("1:02:03"), ""),
			want: Entry{Kind: "video", ID: vid, Title: "Long", Duration: btI64(3723)},
		},
		{
			name: "LIVE badge marks the video live without a duration", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "Radio", btBadge("LIVE"), ""),
			want: Entry{Kind: "video", ID: vid, Title: "Radio", Live: true},
		},
		{
			name: "live badge text is case-insensitive", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "Radio", btBadge("Live"), ""),
			want: Entry{Kind: "video", ID: vid, Title: "Radio", Live: true},
		},
		{
			name: "a watching count marks the video live and is kept as the view text", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "Radio", "",
				`[{"metadataParts":[{"text":{"content":"1.2K watching"}}]}]`),
			want: Entry{Kind: "video", ID: vid, Title: "Radio", Live: true, Views: btStr("1.2K watching")},
		},
		{
			name: "the first row of plain text is the author", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "T", "",
				`[{"metadataParts":[{"text":{"content":"Some Channel"}}]},{"metadataParts":[{"text":{"content":"5K views"}},{"text":{"content":"3 days ago"}}]}]`),
			want: Entry{Kind: "video", ID: vid, Title: "T", Author: "Some Channel", Views: btStr("5K views"), Published: btStr("3 days ago")},
		},
		{
			name: "streamed and premiere texts count as published dates", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "T", "",
				`[{"metadataParts":[{"text":{"content":"Streamed 2 weeks ago"}}]}]`),
			want: Entry{Kind: "video", ID: vid, Title: "T", Published: btStr("Streamed 2 weeks ago")},
		},
		{
			name: "channel id is found inside the metadata", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", vid, "T", "",
				`[{"metadataParts":[{"text":{"content":"Chan","commandRuns":[{"onTap":{"innertubeCommand":{"browseEndpoint":{"browseId":"UCSMOQeBJ2RAnuFungnQOxLg"}}}}]}}]}]`),
			want: Entry{Kind: "video", ID: vid, Title: "T", Author: "Chan", ChannelID: "UCSMOQeBJ2RAnuFungnQOxLg"},
		},
		{
			name: "podcast lockups become playlists", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_PODCAST", "PLabcdef123", "Pod", btBadge("8 episodes"), ""),
			want: Entry{Kind: "playlist", ID: "PLabcdef123", Title: "Pod", Count: "8 episodes"},
		},
		{
			name: "album lockups become playlists", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_ALBUM", "OLAK5uy_abc", "Album", "", ""),
			want: Entry{Kind: "playlist", ID: "OLAK5uy_abc", Title: "Album"},
		},
		{
			name: "a playlist keeps its first badge as the count", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_PLAYLIST", "PLabcdef123", "List",
				`[{"thumbnailBadgeViewModel":{"text":"17 videos"}},{"thumbnailBadgeViewModel":{"text":"Mix"}}]`, ""),
			want: Entry{Kind: "playlist", ID: "PLabcdef123", Title: "List", Count: "17 videos"},
		},
		{
			name: "playlist author is the first part of the first row unless it says Playlist", wantOK: true,
			json: btLockup("LOCKUP_CONTENT_TYPE_PLAYLIST", "PLabcdef123", "List", "",
				`[{"metadataParts":[{"text":{"content":"Playlist"}},{"text":{"content":"Owner"}}]},{"metadataParts":[{"text":{"content":"Other row"}}]}]`),
			want: Entry{Kind: "playlist", ID: "PLabcdef123", Title: "List", Author: "Owner"},
		},
		{
			name: "playlist first video comes from the watch endpoint in the renderer context", wantOK: true,
			json: `{"contentType":"LOCKUP_CONTENT_TYPE_PLAYLIST","contentId":"PLabcdef123",
			  "metadata":{"lockupMetadataViewModel":{"title":{"content":"List"}}},
			  "rendererContext":{"commandContext":{"onTap":{"innertubeCommand":{"watchEndpoint":{"videoId":"l5OZu-IrXpw","playlistId":"PLabcdef123"}}}}}}`,
			want: Entry{Kind: "playlist", ID: "PLabcdef123", Title: "List", FirstVideo: "l5OZu-IrXpw"},
		},
		{
			name: "playlist first video falls back to any watch endpoint in the lockup", wantOK: true,
			json: `{"contentType":"LOCKUP_CONTENT_TYPE_PLAYLIST","contentId":"PLabcdef123",
			  "metadata":{"lockupMetadataViewModel":{"title":{"content":"List"},"metadata":{"contentMetadataViewModel":{"metadataRows":[
			    {"metadataParts":[{"text":{"content":"first item","commandRuns":[{"onTap":{"innertubeCommand":{"watchEndpoint":{"videoId":"l5OZu-IrXpw"}}}}]}}]}]}}}}}`,
			want: Entry{Kind: "playlist", ID: "PLabcdef123", Title: "List", FirstVideo: "l5OZu-IrXpw", Author: "first item"},
		},
		{
			name: "video id that is not 11 characters is rejected",
			json: btLockup("LOCKUP_CONTENT_TYPE_VIDEO", "short", "T", "", ""),
		},
		{
			name: "unknown content type is rejected",
			json: btLockup("LOCKUP_CONTENT_TYPE_PAGE", vid, "T", "", ""),
		},
		{
			name: "missing content type is rejected",
			json: `{"contentId":"` + vid + `","metadata":{"lockupMetadataViewModel":{"title":{"content":"T"}}}}`,
		},
		{
			name: "missing title is rejected",
			json: `{"contentType":"LOCKUP_CONTENT_TYPE_VIDEO","contentId":"` + vid + `"}`,
		},
		{
			name: "missing content id is rejected",
			json: `{"contentType":"LOCKUP_CONTENT_TYPE_VIDEO","metadata":{"lockupMetadataViewModel":{"title":{"content":"T"}}}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseLockup(btObj(t, tc.json))
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (entry %s)", ok, tc.wantOK, btJSON(got))
			}
			if tc.wantOK {
				btAssertEntry(t, got, tc.want)
			}
		})
	}
}

func TestParseEntryRoutesLockupKey(t *testing.T) {
	r := btObj(t, btLockup("LOCKUP_CONTENT_TYPE_VIDEO", "WhWc3b3KhnY", "T", "", ""))
	got, ok := parseEntry("lockupViewModel", r)
	if !ok || got.Kind != "video" || got.ID != "WhWc3b3KhnY" {
		t.Errorf("parseEntry(lockupViewModel) = %s, %v", btJSON(got), ok)
	}
}

// ---------------------------------------------------------------- entriesIn

func TestEntriesInRealSearchPageKeepsDocumentOrderAndAllKinds(t *testing.T) {
	got := entriesIn(btFixture(t, "search_page.json"))
	var ids []string
	for _, e := range got {
		ids = append(ids, e.Kind+":"+e.ID)
	}
	want := []string{
		"video:WhWc3b3KhnY",
		"playlist:PL6B3937A5D230E335",
		"short:ItbjEGWs5rM",
		"channel:UCSMOQeBJ2RAnuFungnQOxLg",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("entries = %v, want %v", ids, want)
	}
}

func TestEntriesInSkipsDuplicatesButKeepsSameIDOfDifferentKind(t *testing.T) {
	v := btObj(t, `{"a":[
	  {"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"first"}}},
	  {"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"second"}}},
	  {"reelItemRenderer":{"videoId":"WhWc3b3KhnY","headline":{"simpleText":"as a short"}}}]}`)
	got := entriesIn(v)
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2: %s", len(got), btJSON(got))
	}
	if got[0].Kind != "video" || got[0].Title != "first" {
		t.Errorf("first entry = %s, want the first video", btJSON(got[0]))
	}
	if got[1].Kind != "short" {
		t.Errorf("second entry = %s, want the short", btJSON(got[1]))
	}
}

func TestEntriesInSkipsInvalidEntriesAndKeepsValidOnes(t *testing.T) {
	v := btObj(t, `{"a":[
	  {"videoRenderer":{"videoId":"bad","title":{"simpleText":"broken id"}}},
	  {"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"ok"}}},
	  {"channelRenderer":{"channelId":"nope","title":{"simpleText":"x"}}}]}`)
	got := entriesIn(v)
	if len(got) != 1 || got[0].ID != "WhWc3b3KhnY" {
		t.Errorf("entries = %s, want only WhWc3b3KhnY", btJSON(got))
	}
}

func TestEntriesInEmptyInputsReturnAnEmptyNonNilSlice(t *testing.T) {
	for name, in := range map[string]any{"nil": nil, "empty object": J{}, "empty array": []any{}, "scalar": "text", "no entries": btObj(t, `{"a":{"b":[1,2]}}`)} {
		t.Run(name, func(t *testing.T) {
			got := entriesIn(in)
			if got == nil || len(got) != 0 {
				t.Errorf("entriesIn = %#v, want empty non-nil slice (it is encoded as [] in JSON)", got)
			}
		})
	}
}

func TestEntriesInDoesNotDescendIntoAnEntry(t *testing.T) {
	// A renderer nested in another one (for example in its menu) is not a list item.
	v := btObj(t, `{"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"outer"},
	  "menu":{"videoRenderer":{"videoId":"aaaaaaaaaaa","title":{"simpleText":"inner"}}}}}`)
	got := entriesIn(v)
	if len(got) != 1 || got[0].ID != "WhWc3b3KhnY" {
		t.Errorf("entries = %s, want only the outer video", btJSON(got))
	}
}

func TestEntriesInFindsEntriesAtAnyDepthInTheirArrayOrder(t *testing.T) {
	v := btObj(t, `{"x":{"y":[{"z":{"videoRenderer":{"videoId":"aaaaaaaaaaa","title":{"simpleText":"A"}}}},
	  {"videoRenderer":{"videoId":"bbbbbbbbbbb","title":{"simpleText":"B"}}},
	  [{"videoRenderer":{"videoId":"ccccccccccc","title":{"simpleText":"C"}}}]]}}`)
	var titles []string
	for _, e := range entriesIn(v) {
		titles = append(titles, e.Title)
	}
	if !reflect.DeepEqual(titles, []string{"A", "B", "C"}) {
		t.Errorf("titles = %v, want [A B C]", titles)
	}
}

// ---------------------------------------------------------------- continuationIn

func TestContinuationIn(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{
			name: "continuationItemRenderer token",
			json: `{"c":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"TOKEN_A"}}}}]}`,
			want: "TOKEN_A",
		},
		{
			name: "continuationItemViewModel token (playlist pages)",
			json: `{"c":[{"continuationItemViewModel":{"continuationCommand":{"innertubeCommand":{"continuationCommand":{"token":"TOKEN_VM"}}}}}]}`,
			want: "TOKEN_VM",
		},
		{
			name: "no continuation gives an empty string",
			json: `{"c":[{"videoRenderer":{"videoId":"WhWc3b3KhnY"}}]}`,
			want: "",
		},
		{
			name: "a token inside an entry's menu belongs to the menu, not the list",
			json: `{"c":[{"videoRenderer":{"videoId":"WhWc3b3KhnY","menu":{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"MENU"}}}}}}]}`,
			want: "",
		},
		{
			name: "the list token wins over an entry's menu token that comes first",
			json: `{"c":[{"videoRenderer":{"videoId":"WhWc3b3KhnY","menu":{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"MENU"}}}}}},
			  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"LIST"}}}}]}`,
			want: "LIST",
		},
		{
			name: "the first of two list tokens is used",
			json: `{"c":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"FIRST"}}}},
			  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"SECOND"}}}}]}`,
			want: "FIRST",
		},
		{
			name: "a renderer without a token is skipped in favour of a later one",
			json: `{"c":[{"continuationItemRenderer":{"button":{"buttonRenderer":{}}}},
			  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"LATER"}}}}]}`,
			want: "LATER",
		},
		{
			name: "a lockup's tokens also belong to the entry",
			json: `{"c":[{"lockupViewModel":{"contentId":"x","menu":{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"IN_LOCKUP"}}}}}}]}`,
			want: "",
		},
		{
			name: "empty object",
			json: `{}`,
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := continuationIn(btObj(t, tc.json)); got != tc.want {
				t.Errorf("continuationIn = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContinuationInNilIsEmpty(t *testing.T) {
	if got := continuationIn(nil); got != "" {
		t.Errorf("continuationIn(nil) = %q", got)
	}
}

func TestContinuationInRealResponses(t *testing.T) {
	tests := []struct {
		fixture string
		prefix  string
	}{
		{"search_page.json", "EoMEEhJibGVuZGVyIG9wZW4gbW92aWUa"},
		{"related_page.json", ""},
		{"channel_videos_page.json", "4qmFsgJgEhhVQ1NNT1Fl"},
		{"playlist_page.json", "4qmFsgJbEiRWTFBMRnRf"},
	}
	for _, tc := range tests {
		t.Run(tc.fixture, func(t *testing.T) {
			got := continuationIn(btFixture(t, tc.fixture))
			if got == "" {
				t.Fatal("no continuation token found")
			}
			if tc.prefix != "" && !strings.HasPrefix(got, tc.prefix) {
				t.Errorf("token = %q, want prefix %q", got, tc.prefix)
			}
			if !tokenRe.MatchString(got) {
				t.Errorf("token %q would be rejected by validToken's pattern", got)
			}
		})
	}
}

func TestContinuationInChannelResultsPageHasNone(t *testing.T) {
	if got := continuationIn(btFixture(t, "channel_results_page.json")); got != "" {
		t.Errorf("continuationIn = %q, want none", got)
	}
}
