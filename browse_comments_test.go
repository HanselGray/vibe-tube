package main

// Tests for the parts of browse.go that sit behind itPost: the comments parser, webSearch
// and the "more" pagers. They run without a network. httpClient is a package variable, so
// the tests swap its Transport for a function that serves canned JSON and records the
// request; production code is untouched. These tests change a global and must not use
// t.Parallel.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type btRoundTripper func(*http.Request) (*http.Response, error)

func (f btRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// btRequest is one recorded outbound call.
type btRequest struct {
	URL  string
	Host string
	Body map[string]any
}

// btServe makes every outbound request return handler's (status, body) and records it.
func btServe(t *testing.T, handler func(req btRequest) (int, string)) *[]btRequest {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []btRequest
	)
	old := httpClient.Transport
	httpClient.Transport = btRoundTripper(func(r *http.Request) (*http.Response, error) {
		rec := btRequest{URL: r.URL.String(), Host: r.URL.Hostname()}
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &rec.Body)
		}
		mu.Lock()
		calls = append(calls, rec)
		mu.Unlock()
		status, body := handler(rec)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { httpClient.Transport = old })
	return &calls
}

func btServeJSON(t *testing.T, body string) *[]btRequest {
	return btServe(t, func(btRequest) (int, string) { return 200, body })
}

// ---------------------------------------------------------------- comments

func btCommentBody(id, author, text, toolbarExtra string) string {
	return `{"payload":{"commentEntityPayload":{
	  "properties":{"commentId":"` + id + `","content":{"content":"` + text + `"},"publishedTime":"1 day ago"},
	  "author":{"displayName":"` + author + `","channelId":"UCSMOQeBJ2RAnuFungnQOxLg"},
	  "toolbar":{"likeCountNotliked":" 5 ","replyCount":"2"` + toolbarExtra + `}}}}`
}

func btThread(id, extra string) string {
	return `{"commentThreadRenderer":{"commentViewModel":{"commentViewModel":{"commentId":"` + id + `"}}` + extra + `}}`
}

func btCommentsResp(items string, bodies ...string) string {
	return `{"onResponseReceivedEndpoints":[{"reloadContinuationItemsCommand":{"continuationItems":[` + items + `]}}],
	  "frameworkUpdates":{"entityBatchUpdate":{"mutations":[` + strings.Join(bodies, ",") + `]}}}`
}

func btFixtureString(t *testing.T, name string) string {
	t.Helper()
	b, err := json.Marshal(btFixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func btCommentByID(t *testing.T, c *Comments, id string) Comment {
	t.Helper()
	for _, it := range c.Items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("comment %s not in result: %s", id, btJSON(c.Items))
	return Comment{}
}

func TestCommentsParsesARealResponse(t *testing.T) {
	btServeJSON(t, btFixtureString(t, "comments_page.json"))
	got, err := comments(t.Context(), "TOKEN")
	if err != nil {
		t.Fatal(err)
	}

	if got.Count != "5,262" {
		t.Errorf("count = %q, want 5,262 (the \" Comments\" suffix is dropped)", got.Count)
	}
	wantSort := []sortOption{
		{"Top", "Eg0SC2Fxei1LRS1icEtRGAYyJSIRIgthcXotS0UtYnBLUTAAeAJCEGNvbW1lbnRzLXNlY3Rpb24%3D", true},
		{"Newest", "Eg0SC2Fxei1LRS1icEtRGAYyJSIRIgthcXotS0UtYnBLUTABeAJCEGNvbW1lbnRzLXNlY3Rpb24%3D", false},
	}
	if !reflect.DeepEqual(got.Sort, wantSort) {
		t.Errorf("sort = %s, want %s", btJSON(got.Sort), btJSON(wantSort))
	}
	if !strings.HasPrefix(got.Continuation, "Eg0SC2Fxei1LRS1icEtRGAYy_gIK1AJnZXRfcmFua2Vk") {
		t.Errorf("continuation = %.60q, want the token of the trailing continuation item", got.Continuation)
	}

	first := btCommentByID(t, got, "UgzrXz18R8jmeI5i-el4AaABAg")
	if first.Author != "@BergsArt" || first.ChannelID != "UCK40BkhHK2_YfdRZHuqJaqQ" {
		t.Errorf("author = %q / %q", first.Author, first.ChannelID)
	}
	if first.Time != "7 years ago" || first.Likes != "2.7K" || first.Replies != "21" {
		t.Errorf("time/likes/replies = %q / %q / %q", first.Time, first.Likes, first.Replies)
	}
	if !strings.HasPrefix(first.Text, "Comments\n90% - Big Chungus\n9% - Remembering this as a kid") {
		t.Errorf("text = %q", first.Text)
	}
	const wantReplies = "Eg0SC2Fxei1LRS1icEtRGAYygwEaUBIaVWd6clh6MThSOGptZUk1aS1lbDRBYUFCQWciAggAKhhVQ1NNT1FlQkoyUkFudUZ1bmduUU94TGcyC2Fxei1LRS1icEtRQAFICoIBAggBQi9jb21tZW50LXJlcGxpZXMtaXRlbS1VZ3pyWHoxOFI4am1lSTVpLWVsNEFhQUJBZw%3D%3D"
	if first.RepliesToken != wantReplies {
		t.Errorf("replies token = %q", first.RepliesToken)
	}
	if first.Pinned || first.Hearted || first.Creator || first.Verified {
		t.Errorf("flags should be unset for a plain comment: %s", btJSON(first))
	}

	third := btCommentByID(t, got, "UgyQsP_JLpRjPQq6EzJ4AaABAg")
	if third.Author != "@SmarginClassics" || third.Likes != "1.9K" || third.Replies != "13" {
		t.Errorf("third comment = %s", btJSON(third))
	}
	if third.RepliesToken == first.RepliesToken {
		t.Error("each thread must keep its own replies token")
	}
	// Every comment in the sample carries heartActiveTooltip, the label of the heart button,
	// whether or not the creator hearted it, so that alone must not set Hearted.
	for _, c := range got.Items {
		if c.Hearted {
			t.Errorf("comment %s is marked hearted without a creator heart in its thread", c.ID)
		}
	}
}

func TestCommentsKeepsACommentWhoseAuthorNameIsEmpty(t *testing.T) {
	btServeJSON(t, btFixtureString(t, "comments_page.json"))
	got, err := comments(t.Context(), "TOKEN")
	if err != nil {
		t.Fatal(err)
	}
	c := btCommentByID(t, got, "Ugyy2G5xdRISEhCQmNZ4AaABAg")
	if c.Text != "Ah.. The classic test video" {
		t.Errorf("text = %q", c.Text)
	}
}

func TestCommentsSendsTheTokenToTheNextEndpoint(t *testing.T) {
	calls := btServeJSON(t, `{}`)
	if _, err := comments(t.Context(), "MY_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("made %d requests, want 1", len(*calls))
	}
	c := (*calls)[0]
	if c.Host != "youtubei.googleapis.com" || !strings.Contains(c.URL, "/youtubei/v1/next") {
		t.Errorf("url = %s", c.URL)
	}
	if c.Body["continuation"] != "MY_TOKEN" {
		t.Errorf("continuation = %v", c.Body["continuation"])
	}
	client := obj(dig(c.Body, "context", "client"))
	if client["clientName"] != "WEB" {
		t.Errorf("client = %v, want the WEB client", client)
	}
}

func TestCommentsOnAnEmptyResponseReturnsAnEmptyList(t *testing.T) {
	btServeJSON(t, `{}`)
	got, err := comments(t.Context(), "T")
	if err != nil {
		t.Fatal(err)
	}
	if got.Items == nil || len(got.Items) != 0 {
		t.Errorf("items = %#v, want empty non-nil slice", got.Items)
	}
	if got.Continuation != "" || got.Count != "" || len(got.Sort) != 0 {
		t.Errorf("unexpected extras: %s", btJSON(got))
	}
}

func TestCommentsPropagatesUpstreamFailures(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   int // statusOf(err)
	}{
		{"HTTP 403", 403, `{"error":{"message":"denied"}}`, 403},
		{"HTTP 500", 500, `{}`, 500},
		{"200 with a non-JSON body", 200, `<html>blocked</html>`, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			btServe(t, func(btRequest) (int, string) { return tc.status, tc.body })
			got, err := comments(t.Context(), "T")
			if err == nil {
				t.Fatalf("want an error, got %s", btJSON(got))
			}
			if statusOf(err) != tc.want {
				t.Errorf("status = %d, want %d (%v)", statusOf(err), tc.want, err)
			}
		})
	}
}

func TestCommentsRejectsAResponseThatIsValidJSONButNotAnObject(t *testing.T) {
	btServeJSON(t, `[1,2,3]`)
	if _, err := comments(t.Context(), "T"); err == nil {
		t.Error("want an error for a JSON array body")
	}
}

func TestCommentsFlags(t *testing.T) {
	tests := []struct {
		name string
		resp string
		id   string
		want func(c Comment) bool
		desc string
	}{
		{
			name: "pinned comment badge pins the thread",
			resp: btCommentsResp(btThread("c1", `,"pinnedCommentBadge":{"label":"Pinned by X"}`), btCommentBody("c1", "@a", "hi", "")),
			id:   "c1", want: func(c Comment) bool { return c.Pinned }, desc: "Pinned",
		},
		{
			name: "pinnedText also pins the thread",
			resp: btCommentsResp(btThread("c1", `,"pinnedText":{"simpleText":"Pinned"}`), btCommentBody("c1", "@a", "hi", "")),
			id:   "c1", want: func(c Comment) bool { return c.Pinned }, desc: "Pinned",
		},
		{
			name: "a thread without a pin marker is not pinned",
			resp: btCommentsResp(btThread("c1", ""), btCommentBody("c1", "@a", "hi", "")),
			id:   "c1", want: func(c Comment) bool { return !c.Pinned }, desc: "not Pinned",
		},
		{
			name: "creator heart plus the heart tooltip means hearted",
			resp: btCommentsResp(btThread("c1", `,"commentViewModel2":{"creatorHeart":{}}`),
				btCommentBody("c1", "@a", "hi", `,"heartActiveTooltip":"by @Creator"`)),
			id: "c1", want: func(c Comment) bool { return c.Hearted }, desc: "Hearted",
		},
		{
			name: "the heart tooltip alone does not mean hearted",
			resp: btCommentsResp(btThread("c1", ""), btCommentBody("c1", "@a", "hi", `,"heartActiveTooltip":"by @Creator"`)),
			id:   "c1", want: func(c Comment) bool { return !c.Hearted }, desc: "not Hearted",
		},
		{
			name: "a creator heart without the tooltip does not mean hearted",
			resp: btCommentsResp(btThread("c1", `,"commentViewModel2":{"creatorHeart":{}}`), btCommentBody("c1", "@a", "hi", "")),
			id:   "c1", want: func(c Comment) bool { return !c.Hearted }, desc: "not Hearted",
		},
		{
			name: "creator and verified author flags come from the entity",
			resp: btCommentsResp(btThread("c1", ""),
				`{"payload":{"commentEntityPayload":{"properties":{"commentId":"c1","content":{"content":"hi"}},
				  "author":{"displayName":"@a","isCreator":true,"isVerified":true},"toolbar":{}}}}`),
			id: "c1", want: func(c Comment) bool { return c.Creator && c.Verified }, desc: "Creator and Verified",
		},
		{
			name: "like count is trimmed",
			resp: btCommentsResp(btThread("c1", ""), btCommentBody("c1", "@a", "hi", "")),
			id:   "c1", want: func(c Comment) bool { return c.Likes == "5" && c.Replies == "2" && c.Time == "1 day ago" }, desc: "Likes 5, Replies 2, Time 1 day ago",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			btServeJSON(t, tc.resp)
			got, err := comments(t.Context(), "T")
			if err != nil {
				t.Fatal(err)
			}
			if c := btCommentByID(t, got, tc.id); !tc.want(c) {
				t.Errorf("want %s, got %s", tc.desc, btJSON(c))
			}
		})
	}
}

func TestCommentsRepliesArriveWithoutAThread(t *testing.T) {
	items := `{"commentViewModel":{"commentId":"r1"}},{"commentViewModel":{"commentId":"r2"}},
	  {"continuationItemRenderer":{"button":{"buttonRenderer":{"command":{"continuationCommand":{"token":"MORE_REPLIES"}}}}}}`
	btServeJSON(t, btCommentsResp(items,
		btCommentBody("r1", "@a", "first", `,"heartActiveTooltip":"by @Creator"`),
		btCommentBody("r2", "@b", "second", "")))
	got, err := comments(t.Context(), "T")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range got.Items {
		ids = append(ids, c.ID)
		if c.Pinned || c.Hearted || c.RepliesToken != "" {
			t.Errorf("reply %s must have no thread-derived data: %s", c.ID, btJSON(c))
		}
	}
	if !reflect.DeepEqual(ids, []string{"r1", "r2"}) {
		t.Errorf("ids = %v, want [r1 r2] in response order", ids)
	}
	if got.Continuation != "MORE_REPLIES" {
		t.Errorf("continuation = %q, want the button's token", got.Continuation)
	}
}

func TestCommentsContinuationPrefersTheEndpointTokenOverTheButtonToken(t *testing.T) {
	items := `{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"ENDPOINT"}},
	  "button":{"buttonRenderer":{"command":{"continuationCommand":{"token":"BUTTON"}}}}}}`
	btServeJSON(t, btCommentsResp(items))
	got, err := comments(t.Context(), "T")
	if err != nil {
		t.Fatal(err)
	}
	if got.Continuation != "ENDPOINT" {
		t.Errorf("continuation = %q, want ENDPOINT", got.Continuation)
	}
}

func TestCommentsDropsUnusableComments(t *testing.T) {
	tests := []struct {
		name  string
		items string
		body  []string
	}{
		{"thread whose body entity is missing", btThread("c1", ""), nil},
		{"thread whose body belongs to another id", btThread("c1", ""), []string{btCommentBody("other", "@a", "hi", "")}},
		{"comment with empty text", btThread("c1", ""), []string{btCommentBody("c1", "@a", "", "")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			btServeJSON(t, btCommentsResp(tc.items, tc.body...))
			got, err := comments(t.Context(), "T")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Items) != 0 {
				t.Errorf("items = %s, want none", btJSON(got.Items))
			}
		})
	}
}

func TestCommentsCountHandlesBothCountTextShapes(t *testing.T) {
	tests := []struct{ name, count, want string }{
		{"runs", `{"runs":[{"text":"5,262"},{"text":" Comments"}]}`, "5,262"},
		{"simple text", `{"simpleText":"1,204 Comments"}`, "1,204"},
		{"surrounding spaces", `{"simpleText":"  42 Comments  "}`, "42"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			btServeJSON(t, btCommentsResp(`{"commentsHeaderRenderer":{"countText":`+tc.count+`}}`))
			got, err := comments(t.Context(), "T")
			if err != nil {
				t.Fatal(err)
			}
			if got.Count != tc.want {
				t.Errorf("count = %q, want %q", got.Count, tc.want)
			}
		})
	}
}

func TestCommentsSortMenuSkipsItemsWithoutAToken(t *testing.T) {
	header := `{"commentsHeaderRenderer":{"countText":{"simpleText":"3 Comments"},
	  "sortMenu":{"sortFilterSubMenuRenderer":{"subMenuItems":[
	    {"title":"Top","selected":true,"serviceEndpoint":{"continuationCommand":{"token":"T1"}}},
	    {"title":"Broken","selected":false}]}}}}`
	btServeJSON(t, btCommentsResp(header))
	got, err := comments(t.Context(), "T")
	if err != nil {
		t.Fatal(err)
	}
	want := []sortOption{{"Top", "T1", true}}
	if !reflect.DeepEqual(got.Sort, want) {
		t.Errorf("sort = %s, want %s", btJSON(got.Sort), btJSON(want))
	}
}

func TestCommentsCountDropsThePluralSuffixForASingleComment(t *testing.T) {
	btServeJSON(t, btCommentsResp(`{"commentsHeaderRenderer":{"countText":{"simpleText":"1 Comment"}}}`))
	got, err := comments(t.Context(), "T")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != "1" {
		t.Errorf("count = %q, want 1", got.Count)
	}
}

// ---------------------------------------------------------------- webSearch

func TestWebSearchSendsQueryAndEncodedFilter(t *testing.T) {
	tests := []struct {
		name       string
		filter     string
		wantParams string // "" means the key must be absent
	}{
		{"no filter sends no params", "", ""},
		{"filter becomes the sp protobuf", "video.week", mustSP(t, "video.week")},
		{"unknown filter is ignored here (the HTTP handler rejects it first)", "bogus", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := btServeJSON(t, btFixtureString(t, "search_page.json"))
			if _, err := webSearch(t.Context(), "blender open movie", tc.filter, ""); err != nil {
				t.Fatal(err)
			}
			c := (*calls)[0]
			if !strings.Contains(c.URL, "/youtubei/v1/search") {
				t.Errorf("url = %s", c.URL)
			}
			if c.Body["query"] != "blender open movie" {
				t.Errorf("query = %v", c.Body["query"])
			}
			p, has := c.Body["params"]
			if tc.wantParams == "" && has {
				t.Errorf("params = %v, want none", p)
			}
			if tc.wantParams != "" && p != tc.wantParams {
				t.Errorf("params = %v, want %s", p, tc.wantParams)
			}
			if _, has := c.Body["continuation"]; has {
				t.Error("a first-page search must not send a continuation")
			}
		})
	}
}

func TestWebSearchParsesEntriesAndContinuationFromTheFirstPage(t *testing.T) {
	btServeJSON(t, btFixtureString(t, "search_page.json"))
	page, err := webSearch(t.Context(), "blender", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 4 {
		t.Errorf("got %d items, want 4: %s", len(page.Items), btJSON(page.Items))
	}
	if !strings.HasPrefix(page.Continuation, "EoMEEhJibGVuZGVy") {
		t.Errorf("continuation = %.40q", page.Continuation)
	}
}

func TestWebSearchContinuationSendsOnlyTheTokenAndReadsTheAppendAction(t *testing.T) {
	items := `{"appendContinuationItemsAction":{"continuationItems":[
	  {"itemSectionRenderer":{"contents":[{"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"Spring"}}}]}},
	  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"NEXT_PAGE"}}}}]}}`
	calls := btServeJSON(t, `{"onResponseReceivedCommands":[`+items+`],
	  "contents":{"videoRenderer":{"videoId":"aaaaaaaaaaa","title":{"simpleText":"must be ignored"}}}}`)

	page, err := webSearch(t.Context(), "ignored query", "video", "PAGE_TOKEN")
	if err != nil {
		t.Fatal(err)
	}
	c := (*calls)[0]
	if c.Body["continuation"] != "PAGE_TOKEN" {
		t.Errorf("continuation = %v", c.Body["continuation"])
	}
	if _, has := c.Body["query"]; has {
		t.Error("a continuation request must not repeat the query")
	}
	if _, has := c.Body["params"]; has {
		t.Error("a continuation request must not repeat the filter")
	}
	if len(page.Items) != 1 || page.Items[0].ID != "WhWc3b3KhnY" {
		t.Errorf("items = %s, want only the video from onResponseReceivedCommands", btJSON(page.Items))
	}
	if page.Continuation != "NEXT_PAGE" {
		t.Errorf("continuation = %q", page.Continuation)
	}
}

func TestWebSearchReturnsUpstreamErrors(t *testing.T) {
	btServe(t, func(btRequest) (int, string) { return 429, `{"error":{"message":"quota"}}` })
	_, err := webSearch(t.Context(), "q", "", "")
	if statusOf(err) != 429 {
		t.Errorf("err = %v (status %d), want status 429", err, statusOf(err))
	}
}

func TestWebSearchOnAnEmptyResponseHasNoItems(t *testing.T) {
	btServeJSON(t, `{}`)
	page, err := webSearch(t.Context(), "q", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 || page.Continuation != "" {
		t.Errorf("page = %s", btJSON(page))
	}
}

// ---------------------------------------------------------------- relatedMore, browseMore

func TestRelatedMoreReadsOnResponseReceivedEndpoints(t *testing.T) {
	body := `{"onResponseReceivedEndpoints":[{"appendContinuationItemsAction":{"continuationItems":[
	  {"lockupViewModel":{"contentType":"LOCKUP_CONTENT_TYPE_VIDEO","contentId":"WhWc3b3KhnY","metadata":{"lockupMetadataViewModel":{"title":{"content":"T"}}}}},
	  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"REL_NEXT"}}}}]}}]}`
	calls := btServeJSON(t, body)
	page, err := relatedMore(t.Context(), "REL_TOKEN")
	if err != nil {
		t.Fatal(err)
	}
	c := (*calls)[0]
	if !strings.Contains(c.URL, "/youtubei/v1/next") || c.Body["continuation"] != "REL_TOKEN" {
		t.Errorf("request = %s %v", c.URL, c.Body)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "WhWc3b3KhnY" || page.Continuation != "REL_NEXT" {
		t.Errorf("page = %s", btJSON(page))
	}
}

func TestBrowseMoreReadsWhicheverResponseFieldIsPresent(t *testing.T) {
	list := `[{"appendContinuationItemsAction":{"continuationItems":[
	  {"videoRenderer":{"videoId":"WhWc3b3KhnY","title":{"simpleText":"T"}}},
	  {"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"B_NEXT"}}}}]}}]`
	tests := []struct{ name, field string }{
		{"channel tabs use onResponseReceivedActions", "onResponseReceivedActions"},
		{"playlists use onResponseReceivedEndpoints", "onResponseReceivedEndpoints"},
		{"older responses use continuationContents", "continuationContents"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := btServeJSON(t, `{"`+tc.field+`":`+list+`}`)
			page, err := browseMore(t.Context(), "B_TOKEN")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains((*calls)[0].URL, "/youtubei/v1/browse") {
				t.Errorf("url = %s", (*calls)[0].URL)
			}
			if len(page.Items) != 1 || page.Continuation != "B_NEXT" {
				t.Errorf("page = %s", btJSON(page))
			}
		})
	}
}

// ---------------------------------------------------------------- HTTP handlers (validation paths)

func TestHandlersRejectBadInputBeforeTouchingTheNetwork(t *testing.T) {
	calls := btServe(t, func(btRequest) (int, string) { return 500, `{}` })
	tests := []struct {
		name    string
		handler http.HandlerFunc
		url     string
		want    int
		errText string
	}{
		{"search without a query", handleSearch, "/api/search", 400, "Missing search query"},
		{"search with a blank query", handleSearch, "/api/search?q=%20%20", 400, "Missing search query"},
		{"search with a 201-character query", handleSearch, "/api/search?q=" + strings.Repeat("a", 201), 400, "too long"},
		{"search with an unknown filter", handleSearch, "/api/search?q=x&filter=bogus", 400, "Unknown search filter"},
		{"search with two types in the filter", handleSearch, "/api/search?q=x&filter=video.channel", 400, "Unknown search filter"},
		{"search continuation with an invalid token", handleSearch, "/api/search?c=bad%20token", 400, "Invalid continuation token"},
		{"more without a token", handleMore, "/api/more?kind=next", 400, "Invalid continuation token"},
		{"more with a token containing a slash", handleMore, "/api/more?kind=next&c=a/b", 400, "Invalid continuation token"},
		{"more with an unknown kind", handleMore, "/api/more?kind=other&c=abc", 400, "Unknown list kind"},
		{"comments without a token", handleComments, "/api/comments", 400, "Invalid continuation token"},
		{"comments with an over-long token", handleComments, "/api/comments?c=" + strings.Repeat("a", maxTokenLen+1), 400, "Invalid continuation token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, httptest.NewRequest("GET", tc.url, nil))
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.errText) {
				t.Errorf("body = %s, want it to mention %q", rec.Body.String(), tc.errText)
			}
		})
	}
	if len(*calls) != 0 {
		t.Errorf("rejected requests made %d outbound calls", len(*calls))
	}
}

func TestHandleCommentsServesTheParsedComments(t *testing.T) {
	btServeJSON(t, btFixtureString(t, "comments_page.json"))
	rec := httptest.NewRecorder()
	handleComments(rec, httptest.NewRequest("GET", "/api/comments?c=VALID_TOKEN-1%3D", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var out Comments
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Count != "5,262" || len(out.Items) == 0 {
		t.Errorf("response = %s", rec.Body.String())
	}
}
