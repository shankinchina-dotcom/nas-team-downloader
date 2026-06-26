package parser

import (
	"context"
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
	svc := NewService(stubRules{})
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
	svc := NewService(stubRules{})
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

func TestParsePublicPageFindsMedia(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><video src="/media/demo.mp4"></video><img src="https://img.example.com/pic.jpg"></html>`))
	}))
	defer page.Close()

	svc := NewService(stubRules{})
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

func TestPlatformDetectionFromRules(t *testing.T) {
	svc := NewService(stubRules{})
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
