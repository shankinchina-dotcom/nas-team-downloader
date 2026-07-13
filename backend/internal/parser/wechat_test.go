package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIsWechatSphURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "sph short link", raw: "https://weixin.qq.com/sph/A9j0TTkdIW", want: true},
		{name: "sph short link with trailing slash", raw: "https://weixin.qq.com/sph/A9j0TTkdIW/", want: true},
		{name: "channels preview with id query", raw: "https://channels.weixin.qq.com/finder-preview/pages/sph?id=A9j0TTkdIW", want: true},
		{name: "channels feed page", raw: "https://channels.weixin.qq.com/finder-preview/pages/feed?token=abc&eid=xyz", want: true},
		{name: "channels share page", raw: "https://channels.weixin.qq.com/share/feed/123", want: true},
		{name: "legacy channels dot com rejected", raw: "https://channels.weixin.com/finder-preview/pages/feed?id=A9j0TTkdIW", want: false},
		{name: "weixin non-sph path rejected", raw: "https://weixin.qq.com/some/other/path", want: false},
		{name: "weixin non-sph query rejected", raw: "https://weixin.qq.com/other?id=A9j0TTkdIW", want: false},
		{name: "mp public account rejected", raw: "https://mp.weixin.qq.com/s/abc123", want: false},
		{name: "mp public account with query", raw: "https://mp.weixin.qq.com/s?__biz=xxxx", want: false},
		{name: "open platform rejected", raw: "https://open.weixin.qq.com/connect/oauth2", want: false},
		{name: "weixin root rejected", raw: "https://weixin.qq.com/", want: false},
		{name: "weixin non-channels query", raw: "https://weixin.qq.com/cgi-bin/appmsg?action=list", want: false},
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
			if got := isWechatSphURL(pageURL); got != tt.want {
				t.Errorf("isWechatSphURL(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestExtractWechatExportID(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		wantID string
		wantOK bool
	}{
		{name: "sph path segment", raw: "https://weixin.qq.com/sph/A9j0TTkdIW", wantID: "A9j0TTkdIW", wantOK: true},
		{name: "sph path with trailing slash", raw: "https://weixin.qq.com/sph/abc123/", wantID: "abc123", wantOK: true},
		{name: "id query param", raw: "https://channels.weixin.qq.com/finder-preview/pages/sph?id=xyz789", wantID: "xyz789", wantOK: true},
		{name: "no sph segment and no id query", raw: "https://weixin.qq.com/other", wantID: "", wantOK: false},
		{name: "sph without following ID", raw: "https://weixin.qq.com/sph/", wantID: "", wantOK: false},
		{name: "sph as last segment with empty next", raw: "https://weixin.qq.com/sph", wantID: "", wantOK: false},
		{name: "nil URL", raw: "", wantID: "", wantOK: false},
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
			gotID, gotOK := extractWechatExportID(pageURL)
			if gotID != tt.wantID || gotOK != tt.wantOK {
				t.Errorf("extractWechatExportID(%q) = (%q, %v), want (%q, %v)",
					tt.raw, gotID, gotOK, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestParseLinkDoesNotRoutePublicAccountToWechat(t *testing.T) {
	svc, resolverCalls := newWechatRoutingTestService()

	_, err := svc.Parse(context.Background(), []string{"https://mp.weixin.qq.com/s/abc123"})
	if err != nil {
		t.Fatalf("public account link should not fail: %v", err)
	}
	if got := resolverCalls.Load(); got != 0 {
		t.Fatalf("public account link called wechat video resolver %d times", got)
	}
}

func TestParseLinkDoesNotRouteNonSphWeixinToWechat(t *testing.T) {
	svc, resolverCalls := newWechatRoutingTestService()

	_, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/cgi-bin/appmsg?action=list"})
	if err != nil {
		t.Fatalf("non-sph weixin.qq.com link should not fail: %v", err)
	}
	if got := resolverCalls.Load(); got != 0 {
		t.Fatalf("non-sph weixin.qq.com link called wechat video resolver %d times", got)
	}
}

func TestParseLinkDoesNotRouteWeixinQueryIDToWechat(t *testing.T) {
	svc, resolverCalls := newWechatRoutingTestService()

	_, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/other?id=A9j0TTkdIW"})
	if err != nil {
		t.Fatalf("non-sph weixin.qq.com query link should not fail: %v", err)
	}
	if got := resolverCalls.Load(); got != 0 {
		t.Fatalf("non-sph weixin.qq.com query link called wechat video resolver %d times", got)
	}
}

func TestParseWechatResolverKeepsRawURLHeadersAndContract(t *testing.T) {
	rawVideoURL := "https://finder-video.example/video.mp4?encfilekey=enc%2Bvalue&token=abc&X-Amz-Signature=signature&keep=all"
	var requests int
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.URL.Path != "/wechat/resolve" {
			t.Fatalf("unexpected resolver request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("unexpected content type: %q", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode resolver payload: %v", err)
		}
		if payload["url"] != "https://weixin.qq.com/sph/A9j0TTkdIW" {
			t.Fatalf("unexpected resolver URL payload: %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"exportId":"A9j0TTkdIW","title":"Video title","type":"video","media":[{"index":0,"type":"video","title":"Video title","url":"`+rawVideoURL+`","suffix":".mp4","contentType":"video/mp4","candidates":["https://finder-video.example/video.mp4?token=abc","`+rawVideoURL+`"]}]}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetWechatResolverURL(resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/sph/A9j0TTkdIW"})
	if err != nil {
		t.Fatalf("parse wechat resolver success response: %v", err)
	}
	if requests != 1 || len(resources) != 1 {
		t.Fatalf("unexpected resolver result: requests=%d resources=%+v", requests, resources)
	}
	resource := resources[0]
	if resource.URL != rawVideoURL {
		t.Fatalf("raw resolver URL must be preserved: got %q want %q", resource.URL, rawVideoURL)
	}
	if resource.Platform != "wechat" || resource.Type != "video" || resource.Title != "Video title" || resource.Suffix != ".mp4" || resource.ContentType != "video/mp4" {
		t.Fatalf("unexpected resource contract: %+v", resource)
	}
	if resource.Headers["Referer"] != "https://channels.weixin.qq.com/" || resource.Headers["Accept"] != "*/*" || !strings.Contains(resource.Headers["User-Agent"], "Mozilla/") {
		t.Fatalf("unexpected download headers: %+v", resource.Headers)
	}
}

func TestParseWechatResolverRetries429AndServerErrorsThreeTimes(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var attempts int
			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"detail":"upstream_unavailable"}`)
			}))
			defer resolver.Close()

			svc := NewService(stubRules{}, "")
			svc.SetWechatResolverURL(resolver.URL)
			_, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/sph/A9j0TTkdIW"})
			if got := ErrorCode(err); got != ErrorResolverUnavailable {
				t.Fatalf("expected resolver unavailable, got %q: %v", got, err)
			}
			if attempts != 3 {
				t.Fatalf("expected three resolver attempts for HTTP %d, got %d", status, attempts)
			}
		})
	}
}

func TestParseWechatResolverDoesNotRetryExplicitBusinessError(t *testing.T) {
	var attempts int
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"detail":"cookie_required"}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetWechatResolverURL(resolver.URL)
	_, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/sph/A9j0TTkdIW"})
	if got := ErrorCode(err); got != ErrorCookieRequired {
		t.Fatalf("expected cookie required, got %q: %v", got, err)
	}
	if attempts != 1 {
		t.Fatalf("explicit resolver business error must not retry, got %d attempts", attempts)
	}
}

func TestParseWechatResolverRejectsInvalidSuccessResponse(t *testing.T) {
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"exportId":"A9j0TTkdIW","title":"Video title","type":"video","media":[{"index":0,"type":"image","url":"https://finder-video.example/video.mp4"}]}`)
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, "")
	svc.SetWechatResolverURL(resolver.URL)
	_, err := svc.Parse(context.Background(), []string{"https://weixin.qq.com/sph/A9j0TTkdIW"})
	if got := ErrorCode(err); got != ErrorDetailUnavailable {
		t.Fatalf("expected detail unavailable, got %q: %v", got, err)
	}
}

func newWechatRoutingTestService() (*Service, *atomic.Int32) {
	svc := NewService(stubRules{}, "")
	svc.SetWechatResolverURL("https://resolver.internal")
	svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
			Body: io.NopCloser(strings.NewReader(
				`<html><head><title>WeChat page</title></head><body><img src="https://res.wx.qq.com/test.png"></body></html>`,
			)),
			Request: req,
		}, nil
	})

	var resolverCalls atomic.Int32
	svc.resolverClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resolverCalls.Add(1)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"exportId":"test","title":"test","type":"video","media":[{"index":0,"type":"video","url":"https://example.com/test.mp4"}]}`,
			)),
			Request: req,
		}, nil
	})
	return svc, &resolverCalls
}
