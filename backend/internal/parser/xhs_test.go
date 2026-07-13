package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	xhsTestNoteID   = "64f0a1b2c3d4e5f678901234"
	xhsTestUserID   = "5f0a1b2c3d4e5f678901234a"
	xhsTestVideoURL = "https://sns-video-bd.xhscdn.com/stream/test-video.mp4"
	xhsTestImage1   = "https://sns-webpic-qc.xhscdn.com/notes_pre_post/1040g0k031abc.jpg"
	xhsTestImage2   = "https://sns-webpic-qc.xhscdn.com/notes_pre_post/1040g0k031def.png"
)

func TestIsXhsURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "explore note", raw: "https://www.xiaohongshu.com/explore/" + xhsTestNoteID, want: true},
		{name: "explore with query", raw: "https://www.xiaohongshu.com/explore/" + xhsTestNoteID + "?xsec_token=abc", want: true},
		{name: "discovery item", raw: "https://www.xiaohongshu.com/discovery/item/" + xhsTestNoteID, want: true},
		{name: "user profile note", raw: "https://www.xiaohongshu.com/user/profile/" + xhsTestUserID + "/" + xhsTestNoteID, want: true},
		{name: "short link", raw: "https://xhslink.com/m/AbcDef12", want: true},
		{name: "short link subdomain", raw: "https://www.xhslink.com/a/xyz123", want: true},
		{name: "explore without id", raw: "https://www.xiaohongshu.com/explore/", want: false},
		{name: "home page", raw: "https://www.xiaohongshu.com/", want: false},
		{name: "user profile without note", raw: "https://www.xiaohongshu.com/user/profile/" + xhsTestUserID, want: false},
		{name: "search page", raw: "https://www.xiaohongshu.com/search_result?keyword=test", want: false},
		{name: "other host", raw: "https://www.example.com/explore/" + xhsTestNoteID, want: false},
		{name: "empty short path", raw: "https://xhslink.com/", want: false},
		{name: "nil URL", raw: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var pageURL *url.URL
			if tt.raw != "" {
				var err error
				pageURL, err = url.Parse(tt.raw)
				if err != nil {
					t.Fatalf("parse URL: %v", err)
				}
			}
			if got := isXhsURL(pageURL); got != tt.want {
				t.Errorf("isXhsURL(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestExtractXhsNoteID(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		wantID string
		wantOK bool
	}{
		{name: "explore", raw: "https://www.xiaohongshu.com/explore/" + xhsTestNoteID, wantID: xhsTestNoteID, wantOK: true},
		{name: "discovery item", raw: "https://www.xiaohongshu.com/discovery/item/" + xhsTestNoteID + "/", wantID: xhsTestNoteID, wantOK: true},
		{name: "user profile note", raw: "https://www.xiaohongshu.com/user/profile/" + xhsTestUserID + "/" + xhsTestNoteID, wantID: xhsTestNoteID, wantOK: true},
		{name: "short link no id", raw: "https://xhslink.com/m/AbcDef", wantID: "", wantOK: false},
		{name: "user only", raw: "https://www.xiaohongshu.com/user/profile/" + xhsTestUserID, wantID: "", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pageURL, err := url.Parse(tt.raw)
			if err != nil {
				t.Fatalf("parse URL: %v", err)
			}
			gotID, gotOK := extractXhsNoteID(pageURL)
			if gotID != tt.wantID || gotOK != tt.wantOK {
				t.Errorf("extractXhsNoteID(%q) = (%q, %v), want (%q, %v)",
					tt.raw, gotID, gotOK, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestParseXhsRedirectAllowAndDeny(t *testing.T) {
	t.Run("allow short link redirect to explore", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasPrefix(r.URL.Path, "/m/"):
				http.Redirect(w, r, "/explore/"+xhsTestNoteID, http.StatusFound)
			case strings.HasPrefix(r.URL.Path, "/explore/"):
				assertXhsRequestHeaders(t, r)
				writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "测试视频", xhsTestVideoURL))
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		// Override host checks by using a test helper service with rewired client
		// that rewrites request host for isXhsHost acceptance.
		// Practical approach: call parseXhs through Service with a custom client
		// is not enough because isXhsHost rejects httptest host.
		// Use parseXhsNote extraction unit tests for media, and dedicated redirect tests
		// that invoke CheckRedirect policy directly via exported helpers.
		// Here we verify policy function via a mini client with isXhsHost-compatible hosts
		// by temporarily using real xhs hosts resolved through httptest redirect simulation
		// with custom Transport that rewrites hosts.
		svc := newXhsTestService(t, server)
		raw := "https://xhslink.com/m/shortok"
		// Transport maps xhslink.com and www.xiaohongshu.com to the test server.
		resources, err := svc.Parse(context.Background(), []string{raw})
		if err != nil {
			t.Fatalf("parse short link: %v", err)
		}
		if len(resources) != 1 || resources[0].Type != "video" || resources[0].URL != xhsTestVideoURL {
			t.Fatalf("unexpected resources: %+v", resources)
		}
		if resources[0].Platform != "xhs" {
			t.Fatalf("platform = %q, want xhs", resources[0].Platform)
		}
		if resources[0].Headers["Referer"] != xhsReferer {
			t.Fatalf("headers = %+v", resources[0].Headers)
		}
	})

	t.Run("deny non-xhs redirect target", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example.com/phish", http.StatusFound)
		}))
		defer server.Close()

		svc := newXhsTestService(t, server)
		_, err := svc.Parse(context.Background(), []string{"https://xhslink.com/m/bad"})
		if ErrorCode(err) != ErrorUpstreamRejected {
			t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorUpstreamRejected, err)
		}
	})

	t.Run("deny too many redirects", func(t *testing.T) {
		var hits atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			// Always bounce to another xhs short path to force limit.
			http.Redirect(w, r, "https://xhslink.com/m/loop"+strings.Repeat("a", int(hits.Load()%3)), http.StatusFound)
		}))
		defer server.Close()

		svc := newXhsTestService(t, server)
		_, err := svc.Parse(context.Background(), []string{"https://xhslink.com/m/loop"})
		if ErrorCode(err) != ErrorUpstreamRejected {
			t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorUpstreamRejected, err)
		}
	})
}

func TestParseXhsVideoFixture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertXhsRequestHeaders(t, r)
		writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "海边日落", xhsTestVideoURL))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse video: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource, got %d: %+v", len(resources), resources)
	}
	got := resources[0]
	if got.Platform != "xhs" || got.Type != "video" || got.URL != xhsTestVideoURL {
		t.Fatalf("unexpected resource: %+v", got)
	}
	if got.Title != "海边日落" || got.Suffix != ".mp4" || got.ContentType != "video/mp4" {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	if got.Headers["User-Agent"] == "" || got.Headers["Referer"] != xhsReferer {
		t.Fatalf("unexpected headers: %+v", got.Headers)
	}
}

func TestParseXhsImageFixture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertXhsRequestHeaders(t, r)
		writeXhsHTML(w, xhsImageFixtureHTML(xhsTestNoteID, "旅行相册", []string{xhsTestImage1, xhsTestImage2}))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/discovery/item/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse images: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 images, got %d: %+v", len(resources), resources)
	}
	for i, got := range resources {
		if got.Platform != "xhs" || got.Type != "image" {
			t.Fatalf("resource[%d] unexpected: %+v", i, got)
		}
		if got.Headers["Referer"] != xhsReferer {
			t.Fatalf("resource[%d] headers: %+v", i, got.Headers)
		}
	}
	if resources[0].URL != xhsTestImage1 || resources[1].URL != xhsTestImage2 {
		t.Fatalf("image URLs = %q, %q", resources[0].URL, resources[1].URL)
	}
	if resources[0].Title != "旅行相册_01" || resources[1].Title != "旅行相册_02" {
		t.Fatalf("titles = %q, %q", resources[0].Title, resources[1].Title)
	}
	if resources[0].Suffix != ".jpg" || resources[1].Suffix != ".png" {
		t.Fatalf("suffixes = %q, %q", resources[0].Suffix, resources[1].Suffix)
	}
}

func TestParseXhsLoginWallReturnsCookieRequired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
<div class="login-container">请先登录</div>
<script>window.__INITIAL_STATE__={"user":{"loggedIn":false}}</script>
</body></html>`))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorCookieRequired {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorCookieRequired, err)
	}
}

func TestParseXhsNoMediaNoPageFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// State present but empty media — must not degrade to type=page.
		writeXhsHTML(w, `<!DOCTYPE html><html><body>
<script>window.__INITIAL_STATE__={"note":{"noteDetailMap":{"`+xhsTestNoteID+`":{"note":{
  "noteId":"`+xhsTestNoteID+`",
  "title":"空媒体",
  "type":"video",
  "imageList":[],
  "video":{}
}}}}}</script>
</body></html>`)
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err == nil {
		t.Fatalf("expected error, got resources: %+v", resources)
	}
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorDetailUnavailable, err)
	}
	for _, res := range resources {
		if res.Type == "page" {
			t.Fatalf("must not return type=page fake success: %+v", res)
		}
	}
}

func TestParseXhsUserProfilePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "主页笔记", xhsTestVideoURL))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/user/profile/" + xhsTestUserID + "/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse profile note: %v", err)
	}
	if len(resources) != 1 || resources[0].Type != "video" {
		t.Fatalf("unexpected resources: %+v", resources)
	}
}

func TestParseXhsDedupesSameNoteDifferentPaths(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "去重", xhsTestVideoURL))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
		"https://www.xiaohongshu.com/discovery/item/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 deduped resource, got %d", len(resources))
	}
	// Only one network parse should run after link-key dedupe.
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream hit after dedupe, got %d", got)
	}
}

func TestParseXhsUpstreamRejectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorUpstreamRejected {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorUpstreamRejected, err)
	}
}

func TestParseLinkKeyXhs(t *testing.T) {
	u1, _ := url.Parse("https://www.xiaohongshu.com/explore/" + xhsTestNoteID + "?xsec_token=a")
	u2, _ := url.Parse("https://www.xiaohongshu.com/discovery/item/" + xhsTestNoteID)
	k1 := parseLinkKey(u1.String(), u1)
	k2 := parseLinkKey(u2.String(), u2)
	if k1 != "xhs:note:"+xhsTestNoteID || k1 != k2 {
		t.Fatalf("keys = %q, %q", k1, k2)
	}
}

func TestParseLinkXhsNonNoteNeverPage(t *testing.T) {
	// Non-note XHS hosts must route into parseXhs and fail with detail_unavailable,
	// never falling through to generic type=page.
	links := []string{
		"https://www.xiaohongshu.com/",
		"https://www.xiaohongshu.com/search_result?keyword=x",
		"https://www.xiaohongshu.com/explore/",
	}
	svc := NewService(stubRules{}, "")
	for _, link := range links {
		t.Run(link, func(t *testing.T) {
			resources, err := svc.Parse(context.Background(), []string{link})
			if err == nil {
				t.Fatalf("expected error, got resources: %+v", resources)
			}
			if ErrorCode(err) != ErrorDetailUnavailable {
				t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorDetailUnavailable, err)
			}
			for _, res := range resources {
				if res.Type == "page" {
					t.Fatalf("must not return type=page: %+v", res)
				}
			}
		})
	}
}

func TestParseXhsVideoTypeCoverOnlyFails(t *testing.T) {
	// type=video with empty video stream but non-empty cover imageList must fail.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeXhsHTML(w, `<!DOCTYPE html><html><body>
<script>window.__INITIAL_STATE__={"note":{"noteDetailMap":{"`+xhsTestNoteID+`":{"note":{
  "noteId":"`+xhsTestNoteID+`",
  "title":"封面伪视频",
  "type":"video",
  "imageList":[{"urlDefault":"`+xhsTestImage1+`","urlPre":"`+xhsTestImage1+`"}],
  "video":{}
}}}}}</script>
</body></html>`)
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err == nil {
		t.Fatalf("expected error, got resources: %+v", resources)
	}
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorDetailUnavailable, err)
	}
	for _, res := range resources {
		if res.Type == "image" || res.Type == "page" {
			t.Fatalf("video type must not fall back to cover/page: %+v", res)
		}
	}
}

func TestSanitizeXhsStateJSONArrayUndefined(t *testing.T) {
	raw := `{"a":[undefined,1],"b":[ undefined ,2],"c":undefined}`
	got := sanitizeXhsStateJSON(raw)
	want := `{"a":[null,1],"b":[ null ,2],"c":null}`
	if got != want {
		t.Fatalf("sanitize = %q, want %q", got, want)
	}
	// Ensure result is valid JSON after sanitize.
	var payload map[string]any
	if err := json.Unmarshal([]byte(got), &payload); err != nil {
		t.Fatalf("sanitized JSON decode failed: %v", err)
	}
}

func TestParseXhsNoteDetailMapMultiKeyWithoutExpectedFails(t *testing.T) {
	raw := json.RawMessage(`{
		"noteA":{"note":{"noteId":"noteA","title":"A","type":"normal","imageList":[{"urlDefault":"` + xhsTestImage1 + `"}]}},
		"noteB":{"note":{"noteId":"noteB","title":"B","type":"normal","imageList":[{"urlDefault":"` + xhsTestImage2 + `"}]}}
	}`)
	if _, ok := parseXhsNoteDetailMap(raw, ""); ok {
		t.Fatalf("expected multi-key map without expected id to fail")
	}
	// Exactly one key still succeeds.
	single := json.RawMessage(`{
		"noteA":{"note":{"noteId":"noteA","title":"A","type":"normal","imageList":[{"urlDefault":"` + xhsTestImage1 + `"}]}}
	}`)
	note, ok := parseXhsNoteDetailMap(single, "")
	if !ok || note.NoteID != "noteA" {
		t.Fatalf("single-key map should succeed, got ok=%v note=%+v", ok, note)
	}
	// With expected id, multi-key still resolves the matching entry.
	note, ok = parseXhsNoteDetailMap(raw, "noteB")
	if !ok || note.NoteID != "noteB" {
		t.Fatalf("expected noteB, got ok=%v note=%+v", ok, note)
	}
}

func TestXhsImageResourcesIndependentHeaders(t *testing.T) {
	resources := xhsImageResources([]xhsImage{
		{URLDefault: xhsTestImage1},
		{URLDefault: xhsTestImage2},
	}, "相册")
	if len(resources) != 2 {
		t.Fatalf("expected 2 resources, got %d", len(resources))
	}
	if resources[0].Headers == nil || resources[1].Headers == nil {
		t.Fatalf("headers missing")
	}
	// Mutating one map must not affect the other.
	resources[0].Headers["Referer"] = "https://evil.example/"
	if resources[1].Headers["Referer"] != xhsReferer {
		t.Fatalf("shared headers map leaked mutation: %+v", resources[1].Headers)
	}
}

func TestParseXhsSendsCookieHeader(t *testing.T) {
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "cookie头", xhsTestVideoURL))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	svc.SetXhsCookie("a1=test; web_session=abc")
	if _, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if gotCookie != "a1=test; web_session=abc" {
		t.Fatalf("Cookie header = %q, want configured cookie", gotCookie)
	}
}

func TestParseXhsError300031ReturnsCookieRequired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeXhsHTML(w, `<!DOCTYPE html><html><head><title>小红书 - 你访问的页面不见了</title></head>
<body><script>window.__INITIAL_STATE__={"error_code":"300031","error_msg":"当前笔记暂时无法浏览"}</script></body></html>`)
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorCookieRequired {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorCookieRequired, err)
	}
}

func TestLoadXhsCookieFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/xhs_cookie"
	if err := os.WriteFile(path, []byte("from_file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadXhsCookie(path, "from_env")
	if err != nil || got != "from_file" {
		t.Fatalf("file preferred: got %q err=%v", got, err)
	}
	got, err = LoadXhsCookie(dir+"/missing", "from_env")
	if err != nil || got != "from_env" {
		t.Fatalf("missing file falls back to env: got %q err=%v", got, err)
	}
	got, err = LoadXhsCookie("", "  env_only  ")
	if err != nil || got != "env_only" {
		t.Fatalf("env only: got %q err=%v", got, err)
	}
}

func TestResolveXhsViaDownloaderVideoSuccess(t *testing.T) {
	var requests int
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/xhs/detail" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("content-type = %q", got)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["url"] != "https://www.xiaohongshu.com/explore/"+xhsTestNoteID {
			t.Fatalf("url payload = %#v", payload["url"])
		}
		if payload["download"] != false {
			t.Fatalf("download = %#v, want false", payload["download"])
		}
		if payload["skip"] != false {
			t.Fatalf("skip = %#v, want false", payload["skip"])
		}
		if _, ok := payload["cookie"]; ok {
			t.Fatalf("cookie must be omitted when not configured: %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"message":"获取数据成功！",
			"params":{},
			"data":{
				"作品类型":"视频",
				"作品标题":"海边日落",
				"作品ID":"`+xhsTestNoteID+`",
				"下载地址":["`+xhsTestVideoURL+`"]
			}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if requests != 1 || len(resources) != 1 {
		t.Fatalf("requests=%d resources=%+v", requests, resources)
	}
	got := resources[0]
	if got.Platform != "xhs" || got.Type != "video" || got.URL != xhsTestVideoURL {
		t.Fatalf("resource = %+v", got)
	}
	if got.Title != "海边日落" || got.Suffix != ".mp4" || got.ContentType != "video/mp4" {
		t.Fatalf("metadata = %+v", got)
	}
	if got.Headers["User-Agent"] == "" || got.Headers["Referer"] != xhsReferer {
		t.Fatalf("headers = %+v", got.Headers)
	}
}

func TestResolveXhsViaDownloaderImageMultiSuccess(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"message":"获取数据成功！",
			"params":{},
			"data":{
				"作品类型":"图文",
				"作品标题":"旅行相册",
				"作品ID":"`+xhsTestNoteID+`",
				"下载地址":["`+xhsTestImage1+`","`+xhsTestImage2+`"]
			}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 images, got %d: %+v", len(resources), resources)
	}
	if resources[0].Type != "image" || resources[1].Type != "image" {
		t.Fatalf("types = %q, %q", resources[0].Type, resources[1].Type)
	}
	if resources[0].URL != xhsTestImage1 || resources[1].URL != xhsTestImage2 {
		t.Fatalf("urls = %q, %q", resources[0].URL, resources[1].URL)
	}
	if resources[0].Title != "旅行相册_01" || resources[1].Title != "旅行相册_02" {
		t.Fatalf("titles = %q, %q", resources[0].Title, resources[1].Title)
	}
	if resources[0].Headers["Referer"] != xhsReferer || resources[1].Headers["Referer"] != xhsReferer {
		t.Fatalf("headers missing referer")
	}
	// Independent header maps.
	resources[0].Headers["Referer"] = "https://evil.example/"
	if resources[1].Headers["Referer"] != xhsReferer {
		t.Fatalf("shared headers map leaked")
	}
}

func TestResolveXhsViaDownloaderNullDataError(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"message":"获取数据失败！","params":{},"data":null}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorDetailUnavailable, err)
	}
}

func TestResolveXhsViaDownloaderEmptyDownloadURLs(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"message":"获取数据成功！",
			"params":{},
			"data":{"作品类型":"图集","作品标题":"空","作品ID":"id1","下载地址":[]}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorDetailUnavailable, err)
	}
}

func TestResolveXhsViaDownloaderSendsCookie(t *testing.T) {
	var gotCookie any
	var gotHeaderCookie string
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaderCookie = r.Header.Get("Cookie")
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode: %v", err)
		}
		gotCookie = payload["cookie"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"message":"ok",
			"params":{},
			"data":{
				"作品类型":"视频",
				"作品标题":"带cookie",
				"作品ID":"`+xhsTestNoteID+`",
				"下载地址":["`+xhsTestVideoURL+`"]
			}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	svc.SetXhsCookie("a1=test; web_session=abc")
	if _, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if gotCookie != "a1=test; web_session=abc" {
		t.Fatalf("body cookie = %#v", gotCookie)
	}
	// Cookie is passed in JSON body per XHS-Downloader contract, not HTTP Cookie header.
	if gotHeaderCookie != "" {
		t.Fatalf("unexpected HTTP Cookie header: %q", gotHeaderCookie)
	}
}

func TestResolveXhsViaDownloaderSpaceJoinedDownloadURLs(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Upstream sometimes joins image URLs with spaces into one string.
		_, _ = io.WriteString(w, `{
			"message":"ok",
			"params":{},
			"data":{
				"作品类型":"图集",
				"作品标题":"拼接",
				"作品ID":"`+xhsTestNoteID+`",
				"下载地址":"`+xhsTestImage1+` `+xhsTestImage2+`"
			}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 images from space-joined string, got %d: %+v", len(resources), resources)
	}
	if resources[0].URL != xhsTestImage1 || resources[1].URL != xhsTestImage2 {
		t.Fatalf("urls = %q, %q", resources[0].URL, resources[1].URL)
	}
}

func TestResolveXhsViaDownloaderRetries429(t *testing.T) {
	var attempts int
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		if attempts < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"message":"rate limited","data":null}`)
			return
		}
		_, _ = io.WriteString(w, `{
			"message":"ok",
			"params":{},
			"data":{
				"作品类型":"视频",
				"作品标题":"重试成功",
				"作品ID":"`+xhsTestNoteID+`",
				"下载地址":["`+xhsTestVideoURL+`"]
			}
		}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("parse after retries: %v", err)
	}
	if attempts != 3 || len(resources) != 1 {
		t.Fatalf("attempts=%d resources=%+v", attempts, resources)
	}
}

func TestResolveXhsViaDownloaderCookieRequiredMessage(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"message":"请先登录后重试","params":{},"data":null}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetXhsResolverURL(resolver.URL)
	_, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if ErrorCode(err) != ErrorCookieRequired {
		t.Fatalf("error code = %q, want %q (err=%v)", ErrorCode(err), ErrorCookieRequired, err)
	}
}

func TestParseXhsFallsBackToSSRWhenResolverURLEmpty(t *testing.T) {
	// Existing SSR path still works when XHS_RESOLVER_URL is not configured.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertXhsRequestHeaders(t, r)
		writeXhsHTML(w, xhsVideoFixtureHTML(xhsTestNoteID, "SSR回退", xhsTestVideoURL))
	}))
	defer server.Close()

	svc := newXhsTestService(t, server)
	// Explicit empty resolver URL.
	svc.SetXhsResolverURL("")
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.xiaohongshu.com/explore/" + xhsTestNoteID,
	})
	if err != nil {
		t.Fatalf("SSR fallback parse: %v", err)
	}
	if len(resources) != 1 || resources[0].Type != "video" || resources[0].Title != "SSR回退" {
		t.Fatalf("unexpected SSR resources: %+v", resources)
	}
}

// --- helpers ---

func newXhsTestService(t *testing.T, server *httptest.Server) *Service {
	t.Helper()
	svc := NewService(stubRules{}, "")
	svc.client = &http.Client{
		Transport: &xhsHostRewriteTransport{base: http.DefaultTransport, target: server.URL},
	}
	return svc
}

// xhsHostRewriteTransport rewrites requests for xiaohongshu.com / xhslink.com
// to the httptest test server while preserving original path/query for the handler.
type xhsHostRewriteTransport struct {
	base   http.RoundTripper
	target string
}

func (t *xhsHostRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	host := strings.ToLower(req.URL.Hostname())
	if host == "xiaohongshu.com" || strings.HasSuffix(host, ".xiaohongshu.com") ||
		host == "xhslink.com" || strings.HasSuffix(host, ".xhslink.com") {
		target, err := url.Parse(t.target)
		if err != nil {
			return nil, err
		}
		clone := req.Clone(req.Context())
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		clone.Host = target.Host
		// Preserve original host in headers for assertions if needed.
		if clone.Header.Get("X-Original-Host") == "" {
			clone.Header.Set("X-Original-Host", host)
		}
		resp, err := base.RoundTrip(clone)
		if err != nil {
			return nil, err
		}
		// Preserve the caller's XHS request identity. httptest binds resp.Request to
		// the rewritten localhost URL, which would break final-URL host checks.
		resp.Request = req
		// Rewrite redirect Location back to xhs hosts so CheckRedirect validates
		// against isXhsHost, not the httptest host.
		if loc := resp.Header.Get("Location"); loc != "" {
			if rewritten := rewriteLocationToXhsHost(loc, req.URL); rewritten != loc {
				resp.Header.Set("Location", rewritten)
			}
		}
		return resp, nil
	}
	// Non-xhs targets (evil.example.com) must remain real so redirect policy rejects them.
	// For absolute non-xhs redirects issued by the test server, do not rewrite.
	return base.RoundTrip(req)
}

func rewriteLocationToXhsHost(loc string, original *url.URL) string {
	parsed, err := url.Parse(loc)
	if err != nil {
		return loc
	}
	// Relative redirects from the test server should look like xhslink short → explore.
	if parsed.Host == "" {
		// Prefer keeping short-link host for /m/ paths; explore uses www.
		host := "www.xiaohongshu.com"
		if strings.HasPrefix(parsed.Path, "/m/") || strings.HasPrefix(parsed.Path, "/a/") {
			host = "xhslink.com"
		}
		if original != nil && isXhsShortHost(original.Hostname()) && !strings.HasPrefix(parsed.Path, "/explore") &&
			!strings.HasPrefix(parsed.Path, "/discovery") && !strings.HasPrefix(parsed.Path, "/user") {
			host = "xhslink.com"
		}
		parsed.Scheme = "https"
		parsed.Host = host
		return parsed.String()
	}
	// Absolute redirects already pointing at xhs hosts are fine; if they point at
	// the httptest host (when Go resolves relative against request URL after rewrite),
	// map them back.
	if !isXhsHost(parsed.Hostname()) {
		// Leave evil.example.com etc. untouched so deny tests work.
		// Only rewrite if it looks like our test server host (localhost / 127.0.0.1).
		h := parsed.Hostname()
		if h == "127.0.0.1" || h == "localhost" {
			parsed.Scheme = "https"
			if strings.HasPrefix(parsed.Path, "/m/") {
				parsed.Host = "xhslink.com"
			} else {
				parsed.Host = "www.xiaohongshu.com"
			}
			return parsed.String()
		}
	}
	return loc
}

func assertXhsRequestHeaders(t *testing.T, r *http.Request) {
	t.Helper()
	if r.Header.Get("User-Agent") == "" {
		t.Fatalf("missing User-Agent")
	}
	if r.Header.Get("Referer") != xhsReferer {
		t.Fatalf("Referer = %q, want %q", r.Header.Get("Referer"), xhsReferer)
	}
}

func writeXhsHTML(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(body))
}

func xhsVideoFixtureHTML(noteID, title, videoURL string) string {
	// Intentionally include a JS-style undefined token to exercise sanitization.
	return `<!DOCTYPE html><html><head><title>` + title + `</title></head><body>
<script>
window.__INITIAL_STATE__={
  "note":{
    "noteDetailMap":{
      "` + noteID + `":{
        "note":{
          "noteId":"` + noteID + `",
          "title":"` + title + `",
          "desc":"desc",
          "type":"video",
          "imageList":[],
          "video":{
            "media":{
              "stream":{
                "h264":[{"masterUrl":"` + videoURL + `","backupUrls":[]}],
                "h265":[]
              }
            },
            "consumer":{"originVideoKey":undefined}
          }
        }
      }
    }
  }
}
</script>
</body></html>`
}

func xhsImageFixtureHTML(noteID, title string, images []string) string {
	var items []string
	for _, img := range images {
		items = append(items, `{
          "urlDefault":"`+img+`",
          "urlPre":"`+img+`?preview=1",
          "infoList":[{"url":"`+img+`","imageScene":"WB_DFT"}]
        }`)
	}
	return `<!DOCTYPE html><html><body>
<script>
window.__INITIAL_STATE__={
  "note":{
    "noteDetailMap":{
      "` + noteID + `":{
        "note":{
          "noteId":"` + noteID + `",
          "title":"` + title + `",
          "type":"normal",
          "imageList":[` + strings.Join(items, ",") + `],
          "video":null
        }
      }
    }
  }
}
</script>
</body></html>`
}
