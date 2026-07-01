package parser

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubRules struct{}

func (stubRules) Current(context.Context) (RuleSet, error) {
	return RuleSet{
		Version: "test",
		Platforms: map[string]PlatformRule{
			"bilibili": {Domains: []string{"bilibili.com", "b23.tv"}},
			"douyin":   {Domains: []string{"douyin.com"}},
			"xhs":      {Domains: []string{"xiaohongshu.com", "xhslink.com"}},
			"wechat":   {Domains: []string{"mp.weixin.qq.com", "channels.weixin.qq.com"}},
		},
	}, nil
}

func TestParseDirectVideoLink(t *testing.T) {
	svc := NewService(stubRules{}, "")
	resources, err := svc.Parse(context.Background(), []string{"https://cdn.example.com/a/video.mp4?token=1"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource, got %d", len(resources))
	}
	if resources[0].Platform != "direct" || resources[0].Type != "video" || resources[0].Suffix != ".mp4" {
		t.Fatalf("unexpected resource: %+v", resources[0])
	}
}

func TestParseM3U8Link(t *testing.T) {
	svc := NewService(stubRules{}, "")
	resources, err := svc.Parse(context.Background(), []string{"https://cdn.example.com/live/index.m3u8"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource, got %d", len(resources))
	}
	if resources[0].Type != "m3u8" || resources[0].Suffix != ".m3u8" {
		t.Fatalf("unexpected resource: %+v", resources[0])
	}
}

func TestExtractInputLinks(t *testing.T) {
	raw := "1.28 是老鼠就应该藏着 https://v.douyin.com/FtEtnpSrLic/ 直接观看；备用 https://www.douyin.com/video/7656266840415001957，结束"

	links := extractInputLinks(raw)

	want := []string{
		"https://v.douyin.com/FtEtnpSrLic/",
		"https://www.douyin.com/video/7656266840415001957",
	}
	if len(links) != len(want) {
		t.Fatalf("expected %d links, got %d: %#v", len(want), len(links), links)
	}
	for index := range want {
		if links[index] != want[index] {
			t.Fatalf("link %d: expected %q, got %q", index, want[index], links[index])
		}
	}

	bare := extractInputLinks("bilibili.com/video/BV1s9Ey6SE7i")
	if len(bare) != 1 || bare[0] != "https://bilibili.com/video/BV1s9Ey6SE7i" {
		t.Fatalf("bare domain compatibility lost: %#v", bare)
	}
}

func TestExtractInputLinksTrimsASCIIProsePunctuation(t *testing.T) {
	raw := "Watch (https://www.douyin.com/video/7656266840415001957). Then https://www.douyin.com/note/7536825496672701738.,;:!? Finally https://example.com/path_(legal)?q=(value)"

	links := extractInputLinks(raw)

	want := []string{
		"https://www.douyin.com/video/7656266840415001957",
		"https://www.douyin.com/note/7536825496672701738",
		"https://example.com/path_(legal)?q=(value)",
	}
	if len(links) != len(want) {
		t.Fatalf("expected %d links, got %d: %#v", len(want), len(links), links)
	}
	for index := range want {
		if links[index] != want[index] {
			t.Fatalf("link %d: expected %q, got %q", index, want[index], links[index])
		}
	}
}

func TestExtractInputLinksTrimsOnlyUnpairedClosingDelimiters(t *testing.T) {
	raw := "Wrapped https://example.com/resource)]} paired https://example.com/a_(b)/items_[c]?query={value}"

	links := extractInputLinks(raw)

	want := []string{
		"https://example.com/resource",
		"https://example.com/a_(b)/items_[c]?query={value}",
	}
	if len(links) != len(want) {
		t.Fatalf("expected %d links, got %d: %#v", len(want), len(links), links)
	}
	for index := range want {
		if links[index] != want[index] {
			t.Fatalf("link %d: expected %q, got %q", index, want[index], links[index])
		}
	}
}

func TestTrimLinkTrailingPunctuationHandlesLargeClosingTail(t *testing.T) {
	const excessClosings = 100_000
	base := "https://example.com/path_(legal)"
	input := base + strings.Repeat(")", excessClosings) + "?!"

	if got := trimLinkTrailingPunctuation(input); got != base {
		t.Fatalf("expected large closing tail to be removed: got length %d, want %d", len(got), len(base))
	}
}

func BenchmarkTrimLinkTrailingPunctuation100K(b *testing.B) {
	input := "https://example.com/path_(legal)" + strings.Repeat(")", 100_000) + "?!"
	b.ReportAllocs()
	b.SetBytes(int64(len(input)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		benchmarkTrimmedLink = trimLinkTrailingPunctuation(input)
	}
}

var benchmarkTrimmedLink string

func TestParsePublicPageFindsMedia(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><video src="/media/demo.mp4"></video><img src="https://img.example.com/pic.jpg"></html>`))
	}))
	defer page.Close()

	svc := NewService(stubRules{}, "")
	resources, err := svc.Parse(context.Background(), []string{page.URL + "/post"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 resources, got %d: %+v", len(resources), resources)
	}
	if !strings.HasPrefix(resources[0].URL, page.URL) {
		t.Fatalf("relative video URL was not resolved: %+v", resources[0])
	}
}

func TestParseBilibiliVideoUsesPlayURL(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/view":
			if r.URL.Query().Get("bvid") != "BV1mWVg6CEd1" {
				t.Fatalf("unexpected bvid query: %s", r.URL.RawQuery)
			}
			writeJSONForTest(t, w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"cid":   38714476230,
					"title": "影视二创/口播剪辑：AI粗剪全包了！",
				},
			})
		case "/x/player/playurl":
			if r.URL.Query().Get("bvid") != "BV1mWVg6CEd1" || r.URL.Query().Get("cid") != "38714476230" {
				t.Fatalf("unexpected playurl query: %s", r.URL.RawQuery)
			}
			writeJSONForTest(t, w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"durl": []map[string]any{{
						"url":  "https://upos.example.com/video.mp4",
						"size": 15594904,
					}},
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer api.Close()

	svc := NewService(stubRules{}, "")
	svc.bilibiliAPIBase = api.URL

	resources, err := svc.Parse(context.Background(), []string{"https://www.bilibili.com/video/BV1mWVg6CEd1"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource, got %d: %+v", len(resources), resources)
	}
	got := resources[0]
	if got.Platform != "bilibili" || got.Type != "video" || got.URL != "https://upos.example.com/video.mp4" {
		t.Fatalf("unexpected resource: %+v", got)
	}
	if got.Title != "影视二创/口播剪辑：AI粗剪全包了！" || got.Suffix != ".mp4" || got.ContentType != "video/mp4" || got.SizeBytes != 15594904 {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	if got.Headers["Referer"] != "https://www.bilibili.com/video/BV1mWVg6CEd1" {
		t.Fatalf("missing referer header: %+v", got.Headers)
	}
	if got.Headers["User-Agent"] == "" {
		t.Fatalf("missing user agent header: %+v", got.Headers)
	}
}

func TestParseBilibiliBareDomainAddsHTTPS(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/view":
			writeJSONForTest(t, w, map[string]any{
				"code": 0,
				"data": map[string]any{"bvid": "BV1s9Ey6SE7i", "cid": 456, "title": "裸链接视频"},
			})
		case "/x/player/playurl":
			writeJSONForTest(t, w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"durl": []map[string]any{{"url": "https://upos.example.com/bare.mp4", "size": 1024}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	svc := NewService(stubRules{}, "")
	svc.bilibiliAPIBase = api.URL

	resources, err := svc.Parse(context.Background(), []string{"bilibili.com/video/BV1s9Ey6SE7i/?spm_id_from=333.1007"})
	if err != nil {
		t.Fatalf("parse bare Bilibili URL: %v", err)
	}
	if len(resources) != 1 || resources[0].URL != "https://upos.example.com/bare.mp4" {
		t.Fatalf("unexpected resources: %+v", resources)
	}
}

func TestPlatformDetectionFromRules(t *testing.T) {
	svc := NewService(stubRules{}, "")
	resources, err := svc.Parse(context.Background(), []string{"https://www.bilibili.com/video/BV123"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected page candidate, got %d", len(resources))
	}
	if resources[0].Platform != "bilibili" || resources[0].Type != "page" {
		t.Fatalf("unexpected resource: %+v", resources[0])
	}
}

func writeJSONForTest(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("write json: %v", err)
	}
}
