package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	douyinTestAwemeID        = "7656266840415001957"
	douyinTestRevision       = "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
	douyinTestLatestRevision = "abc1234def567890abc1234def567890abc1234d"
)

func TestParseDouyinShareTextFollowsRedirectAndChoosesHighestBitrate(t *testing.T) {
	var shortRequests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/FtEtnpSrLic/":
			shortRequests++
			http.Redirect(w, r, "https://www.iesdouyin.com/share/video/"+douyinTestAwemeID, http.StatusFound)
		case "/share/video/" + douyinTestAwemeID:
			assertDouyinRequestHeaders(t, r)
			writeDouyinRouterData(t, w, map[string]any{
				"aweme_id": douyinTestAwemeID,
				"desc":     "雷部来",
				"video": map[string]any{
					"bit_rate": []map[string]any{
						{"bit_rate": 900, "play_addr": map[string]any{"url_list": []string{"https://video.example/low.mp4"}}},
						{"bit_rate": 1800, "play_addr": map[string]any{"url_list": []string{"ftp://invalid.example/high.mp4", "https://video.example/high.mp4"}}},
					},
					"play_addr": map[string]any{"url_list": []string{"https://video.example/fallback.mp4"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := newDouyinTestService(t, server.URL)
	raw := "1.28 是老鼠就应该藏着，非要雷部来# 翻坛伐庙 # 道家文化  https://v.douyin.com/FtEtnpSrLic/ 复制此链接，打开抖音搜索，直接观看视频！ 04/26 f@O.Kj Ymq:/ :5pm"
	resources, err := svc.Parse(context.Background(), []string{raw})
	if err != nil {
		t.Fatalf("parse Douyin share text: %v", err)
	}
	if shortRequests != 1 {
		t.Fatalf("expected one short-link request, got %d", shortRequests)
	}
	if len(resources) != 1 {
		t.Fatalf("expected one video resource, got %d: %+v", len(resources), resources)
	}
	got := resources[0]
	if got.Platform != "douyin" || got.Type != "video" || got.URL != "https://video.example/high.mp4" {
		t.Fatalf("unexpected resource: %+v", got)
	}
	if got.Title != "雷部来" || got.Suffix != ".mp4" || got.ContentType != "video/mp4" {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	if got.Headers["Referer"] != "https://www.douyin.com/" || !strings.Contains(got.Headers["User-Agent"], "Mobile") {
		t.Fatalf("unexpected download headers: %+v", got.Headers)
	}
}

func TestParseDouyinDirectWorkUsesIesdouyinSharePage(t *testing.T) {
	tests := []struct {
		name string
		kind string
		item map[string]any
	}{
		{
			name: "video",
			kind: "video",
			item: map[string]any{
				"aweme_id": douyinTestAwemeID,
				"desc":     "直链视频",
				"video": map[string]any{
					"play_addr": map[string]any{"url_list": []string{"https://v.douyinvod.com/direct.mp4"}},
				},
			},
		},
		{
			name: "note",
			kind: "note",
			item: map[string]any{
				"aweme_id":   douyinTestAwemeID,
				"aweme_type": 68,
				"desc":       "直链图文",
				"images": []map[string]any{
					{"url_list": []string{"https://p.douyinpic.com/direct.jpg"}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requestedPath string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestedPath = r.URL.Path
				if requestedPath != "/share/"+tt.kind+"/"+douyinTestAwemeID+"/" {
					http.NotFound(w, r)
					return
				}
				writeDouyinRouterData(t, w, tt.item)
			}))
			defer server.Close()

			resources, err := newDouyinTestService(t, server.URL).Parse(context.Background(), []string{
				"https://www.douyin.com/" + tt.kind + "/" + douyinTestAwemeID,
			})
			if err != nil {
				t.Fatalf("parse direct %s: %v (requested %q)", tt.kind, err, requestedPath)
			}
			if len(resources) != 1 || resources[0].Type != map[string]string{"video": "video", "note": "image"}[tt.kind] {
				t.Fatalf("unexpected resources: %+v", resources)
			}
		})
	}
}

func TestParseDouyinSkipsDuplicateInputBeforeRequest(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id":   douyinTestAwemeID,
			"aweme_type": 68,
			"desc":       "重复输入",
			"images": []map[string]any{
				{"url_list": []string{"https://p.douyinpic.com/duplicate.jpg"}},
			},
		})
	}))
	defer server.Close()

	link := "https://www.douyin.com/note/" + douyinTestAwemeID
	resources, err := newDouyinTestService(t, server.URL).Parse(context.Background(), []string{link, link + "?from=batch"})
	if err != nil {
		t.Fatalf("parse duplicate Douyin input: %v", err)
	}
	if requests != 1 {
		t.Fatalf("expected one upstream request for duplicate input, got %d", requests)
	}
	if len(resources) != 1 || resources[0].URL != "https://p.douyinpic.com/duplicate.jpg" {
		t.Fatalf("unexpected resources: %+v", resources)
	}
}

func TestParseDouyinBatchUsesBoundedConcurrencyAndKeepsOrder(t *testing.T) {
	const total = 200
	links := make([]string, 0, total)
	bodies := make(map[string]string, total)
	for index := 0; index < total; index++ {
		id := strconv.FormatInt(7656266840415001900+int64(index), 10)
		links = append(links, "https://www.douyin.com/note/"+id)
		bodies[id] = douyinRouterHTML(t, map[string]any{
			"aweme_id":   id,
			"aweme_type": 68,
			"desc":       "批量" + id,
			"images": []map[string]any{
				{"url_list": []string{"https://p.douyinpic.com/" + id + ".jpg"}},
			},
		})
	}

	started := make(chan struct{}, total)
	release := make(chan struct{})
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := inFlight.Add(1)
		defer inFlight.Add(-1)
		for current > maxInFlight.Load() && !maxInFlight.CompareAndSwap(maxInFlight.Load(), current) {
		}
		started <- struct{}{}
		<-release

		segments := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		id := segments[len(segments)-1]
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, bodies[id])
	}))
	defer server.Close()

	type parseResult struct {
		resources []Resource
		err       error
	}
	resultCh := make(chan parseResult, 1)
	baselineGoroutines := runtime.NumGoroutine()
	go func() {
		resources, err := newDouyinTestService(t, server.URL).Parse(context.Background(), links)
		resultCh <- parseResult{resources: resources, err: err}
	}()

	for count := 0; count < 2; count++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			<-resultCh
			t.Fatalf("expected concurrent Douyin requests, only %d started", count)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if added := runtime.NumGoroutine() - baselineGoroutines; added > 50 {
		close(release)
		<-resultCh
		t.Fatalf("expected fixed worker count, goroutines increased by %d", added)
	}
	select {
	case <-started:
		close(release)
		<-resultCh
		t.Fatal("expected at most two concurrent Douyin requests")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	result := <-resultCh
	if result.err != nil {
		t.Fatalf("parse Douyin batch: %v", result.err)
	}
	if max := maxInFlight.Load(); max != 2 {
		t.Fatalf("expected concurrency 2, got %d", max)
	}
	if len(result.resources) != total {
		t.Fatalf("expected %d resources, got %d", total, len(result.resources))
	}
	for index, resource := range result.resources {
		id := strconv.FormatInt(7656266840415001900+int64(index), 10)
		if resource.URL != "https://p.douyinpic.com/"+id+".jpg" {
			t.Fatalf("resource %d out of order: %+v", index, resource)
		}
	}
}

func TestParseDouyinGalleryStructuresPreferImagesOverVideo(t *testing.T) {
	tests := []struct {
		name      string
		awemeType int
		field     map[string]any
	}{
		{name: "type 2 images", awemeType: 2, field: map[string]any{"images": douyinTestImages()}},
		{name: "type 68 image_list", awemeType: 68, field: map[string]any{"image_list": douyinTestImages()}},
		{name: "type 150 image_post_info images", awemeType: 150, field: map[string]any{"image_post_info": map[string]any{"images": douyinTestImages()}}},
		{name: "type 68 image_post_info image_list", awemeType: 68, field: map[string]any{"image_post_info": map[string]any{"image_list": douyinTestImages()}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := map[string]any{
				"aweme_id":   douyinTestAwemeID,
				"aweme_type": tt.awemeType,
				"desc":       "图文标题",
				"video": map[string]any{
					"play_addr": map[string]any{"url_list": []string{"https://video.example/should-not-win.mp4"}},
				},
			}
			for key, value := range tt.field {
				item[key] = value
			}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertDouyinRequestHeaders(t, r)
				writeDouyinRouterData(t, w, item)
			}))
			defer server.Close()

			svc := newDouyinTestService(t, server.URL)
			resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
			if err != nil {
				t.Fatalf("parse Douyin gallery: %v", err)
			}
			if len(resources) != 2 {
				t.Fatalf("expected two image resources, got %d: %+v", len(resources), resources)
			}
			if resources[0].Type != "image" || resources[0].URL != "https://image.example/first.jpeg?x=1" || resources[0].Title != "图文标题_01" || resources[0].Suffix != ".jpeg" || resources[0].ContentType != "image/jpeg" {
				t.Fatalf("unexpected first image: %+v", resources[0])
			}
			if resources[1].Type != "image" || resources[1].URL != "https://image.example/second" || resources[1].Title != "图文标题_02" || resources[1].Suffix != ".jpg" || resources[1].ContentType != "image/jpeg" {
				t.Fatalf("unexpected second image: %+v", resources[1])
			}
		})
	}
}

func TestParseDouyinRecognizesWorkIDQuery(t *testing.T) {
	for _, queryKey := range []string{"aweme_id", "modal_id"} {
		t.Run(queryKey, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeDouyinRouterData(t, w, map[string]any{
					"aweme_id": douyinTestAwemeID,
					"desc":     "查询参数作品",
					"video": map[string]any{
						"play_addr_h264": map[string]any{"url_list": []string{"https://video.example/query.mp4"}},
					},
				})
			}))
			defer server.Close()

			svc := newDouyinTestService(t, server.URL)
			resources, err := svc.Parse(context.Background(), []string{"https://www.iesdouyin.com/share?" + queryKey + "=" + douyinTestAwemeID})
			if err != nil {
				t.Fatalf("parse %s query: %v", queryKey, err)
			}
			if len(resources) != 1 || resources[0].URL != "https://video.example/query.mp4" {
				t.Fatalf("unexpected resources: %+v", resources)
			}
		})
	}
}

func TestReadDouyinHTMLLimit(t *testing.T) {
	t.Run("accepts exactly four MiB", func(t *testing.T) {
		body := bytes.Repeat([]byte{'a'}, douyinHTMLLimit)
		got, err := readDouyinHTML(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("read exact limit: %v", err)
		}
		if len(got) != douyinHTMLLimit {
			t.Fatalf("expected %d bytes, got %d", douyinHTMLLimit, len(got))
		}
	})

	t.Run("rejects more than four MiB", func(t *testing.T) {
		body := bytes.Repeat([]byte{'a'}, douyinHTMLLimit+1)
		got, err := readDouyinHTML(bytes.NewReader(body))
		if err == nil {
			t.Fatalf("expected size limit error, got %d bytes", len(got))
		}
		if got != nil {
			t.Fatalf("oversized HTML must not be returned: %d bytes", len(got))
		}
	})
}

func TestExtractDouyinItemMatchesExpectedAwemeIDAcrossRoutesAndItems(t *testing.T) {
	wrongItem := map[string]any{
		"aweme_id": "1111111111111111111",
		"desc":     "错误作品",
		"video": map[string]any{
			"play_addr": map[string]any{"url_list": []string{"https://video.example/wrong.mp4"}},
		},
	}
	targetItem := map[string]any{
		"aweme_id": douyinTestAwemeID,
		"desc":     "目标作品",
		"video": map[string]any{
			"play_addr": map[string]any{"url_list": []string{"https://video.example/target.mp4"}},
		},
	}
	body := douyinRouterHTMLWithLoaderData(t, map[string]any{
		"route_z_wrong":  douyinRouteDataFixture(wrongItem),
		"route_a_target": douyinRouteDataFixture(wrongItem, targetItem),
	})

	item, err := extractDouyinItem([]byte(body), douyinTestAwemeID)
	if err != nil {
		t.Fatalf("extract expected item: %v", err)
	}
	if item.AwemeID != douyinTestAwemeID || item.Description != "目标作品" {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestExtractDouyinItemSupportsRealRouteLevelVideoInfoRes(t *testing.T) {
	item := map[string]any{
		"aweme_id": douyinTestAwemeID,
		"desc":     "真实路由层级",
		"video": map[string]any{
			"play_addr": map[string]any{"url_list": []string{"https://v.douyinvod.com/real.mp4"}},
		},
	}
	body := []byte(douyinRouterHTMLWithLoaderData(t, map[string]any{
		"video_layout": nil,
		"video_(id)/page": map[string]any{
			"videoInfoRes": map[string]any{"item_list": []map[string]any{item}},
		},
	}))

	got, err := extractDouyinItem(body, douyinTestAwemeID)
	if err != nil {
		t.Fatalf("extract real route-level item: %v", err)
	}
	if got.AwemeID != douyinTestAwemeID || got.Description != "真实路由层级" {
		t.Fatalf("unexpected item: %+v", got)
	}
}

func TestExtractDouyinItemFailsWhenAwemeIDDoesNotMatch(t *testing.T) {
	body := douyinRouterHTMLWithLoaderData(t, map[string]any{
		"route_1": douyinRouteDataFixture(map[string]any{"aweme_id": "1111111111111111111"}),
		"route_2": douyinRouteDataFixture(map[string]any{"aweme_id": "2222222222222222222"}),
	})

	item, err := extractDouyinItem([]byte(body), douyinTestAwemeID)
	if err == nil {
		t.Fatalf("expected ID mismatch error, got item: %+v", item)
	}
}

func TestExtractDouyinItemAllowsJavaScriptAfterRouterData(t *testing.T) {
	payload := map[string]any{
		"loaderData": map[string]any{
			"random_route_key": douyinRouteDataFixture(map[string]any{
				"aweme_id": douyinTestAwemeID,
				"desc":     "后续脚本作品",
			}),
		},
	}
	body := fmt.Sprintf(
		`<html><script>window._ROUTER_DATA = %s; window.foo = {"enabled": true};</script></html>`,
		mustJSON(t, payload),
	)

	item, err := extractDouyinItem([]byte(body), douyinTestAwemeID)
	if err != nil {
		t.Fatalf("extract router data followed by JavaScript: %v", err)
	}
	if item.AwemeID != douyinTestAwemeID || item.Description != "后续脚本作品" {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestExtractDouyinItemTriesEveryRouterDataMarkerInScript(t *testing.T) {
	payload := map[string]any{
		"loaderData": map[string]any{
			"real_route": douyinRouteDataFixture(map[string]any{
				"aweme_id": douyinTestAwemeID,
				"desc":     "第二个赋值",
			}),
		},
	}
	body := fmt.Sprintf(
		`<html><script>window._ROUTER_DATA; window._ROUTER_DATA = invalid; window._ROUTER_DATA = %s;</script></html>`,
		mustJSON(t, payload),
	)

	item, err := extractDouyinItem([]byte(body), douyinTestAwemeID)
	if err != nil {
		t.Fatalf("extract later router data assignment: %v", err)
	}
	if item.AwemeID != douyinTestAwemeID || item.Description != "第二个赋值" {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestParseDouyinCapsRequestTimeoutWithoutExpandingShorterTimeout(t *testing.T) {
	tests := []struct {
		name          string
		clientTimeout time.Duration
		maxDeadline   time.Duration
	}{
		{name: "unset timeout", clientTimeout: 0, maxDeadline: 15 * time.Second},
		{name: "long timeout", clientTimeout: 30 * time.Second, maxDeadline: 15 * time.Second},
		{name: "short timeout", clientTimeout: 2 * time.Second, maxDeadline: 2 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := douyinRouterHTML(t, map[string]any{
				"aweme_id": douyinTestAwemeID,
				"video": map[string]any{
					"play_addr": map[string]any{"url_list": []string{"https://video.example/timeout.mp4"}},
				},
			})
			svc := NewService(stubRules{}, "")
			svc.client.Timeout = tt.clientTimeout
			svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				deadline, ok := req.Context().Deadline()
				if !ok {
					t.Error("request context has no deadline")
				} else if remaining := time.Until(deadline); remaining <= 0 || remaining > tt.maxDeadline+500*time.Millisecond {
					t.Errorf("request deadline %s exceeds expected maximum %s", remaining, tt.maxDeadline)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html"}},
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    req,
				}, nil
			})

			started := time.Now()
			resources, err := svc.parseDouyin(context.Background(), mustURL(t, "https://www.douyin.com/video/"+douyinTestAwemeID))
			if err != nil {
				t.Fatalf("parse with timeout %s: %v", tt.clientTimeout, err)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("timeout test waited unexpectedly: %s", elapsed)
			}
			if len(resources) != 1 || resources[0].URL != "https://video.example/timeout.mp4" {
				t.Fatalf("unexpected resources: %+v", resources)
			}
		})
	}
}

func TestDouyinVideoFallbackOrder(t *testing.T) {
	tests := []struct {
		name  string
		video douyinVideo
		want  string
	}{
		{name: "h264", video: douyinVideo{PlayAddrH264: douyinURLList{URLList: []string{"ftp://invalid/h264", "https://video.example/h264.mp4"}}}, want: "https://video.example/h264.mp4"},
		{name: "h265", video: douyinVideo{PlayAddrH265: douyinURLList{URLList: []string{"https://video.example/h265.mp4"}}}, want: "https://video.example/h265.mp4"},
		{name: "h256", video: douyinVideo{PlayAddrH256: douyinURLList{URLList: []string{"https://video.example/h256.mp4"}}}, want: "https://video.example/h256.mp4"},
		{name: "play address", video: douyinVideo{PlayAddr: douyinURLList{URLList: []string{"https://video.example/play.mp4"}}}, want: "https://video.example/play.mp4"},
		{name: "download address", video: douyinVideo{DownloadAddr: douyinURLList{URLList: []string{"https://video.example/download.mp4"}}}, want: "https://video.example/download.mp4"},
		{
			name: "fallback priority",
			video: douyinVideo{
				PlayAddrH264: douyinURLList{URLList: []string{"ftp://invalid/h264"}},
				PlayAddrH265: douyinURLList{URLList: []string{"https://video.example/h265.mp4"}},
				PlayAddrH256: douyinURLList{URLList: []string{"https://video.example/h256.mp4"}},
				PlayAddr:     douyinURLList{URLList: []string{"https://video.example/play.mp4"}},
				DownloadAddr: douyinURLList{URLList: []string{"https://video.example/download.mp4"}},
			},
			want: "https://video.example/h265.mp4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := douyinVideoURL(tt.video); got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestDouyinGalleryTypesFallBackToVideoWithoutValidImages(t *testing.T) {
	for _, awemeType := range []int{2, 68, 150} {
		t.Run(fmt.Sprintf("type %d", awemeType), func(t *testing.T) {
			resources, err := douyinResources(douyinItem{
				AwemeID:   douyinTestAwemeID,
				AwemeType: awemeType,
				Images: []douyinImage{{
					URLList: []string{"ftp://invalid.example/image.jpg"},
				}},
				Video: douyinVideo{
					PlayAddr: douyinURLList{URLList: []string{"https://video.example/fallback.mp4"}},
				},
			})
			if err != nil {
				t.Fatalf("gallery type should fall back to video: %v", err)
			}
			if len(resources) != 1 || resources[0].Type != "video" || resources[0].URL != "https://video.example/fallback.mp4" {
				t.Fatalf("unexpected resources: %+v", resources)
			}
		})
	}
}

func TestDouyinImageResourcesPreferNonWatermarkedNonWebPURL(t *testing.T) {
	resources := douyinImageResources([]douyinImage{{
		URLList: []string{
			"ftp://invalid.example/image.jpg",
			"https://image.example/photo.jpg?watermark=1",
			"https://image.example/photo.webp",
			"https://image.example/photo.jpg",
		},
	}}, "图文")

	if len(resources) != 1 {
		t.Fatalf("expected one image resource, got %d: %+v", len(resources), resources)
	}
	if resources[0].URL != "https://image.example/photo.jpg" {
		t.Fatalf("expected clean non-WebP URL, got %q", resources[0].URL)
	}
}

func TestParseDouyinStopsAfterFiveRedirects(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var current int
		_, _ = fmt.Sscanf(r.URL.Path, "/redirect/%d", &current)
		http.Redirect(w, r, fmt.Sprintf("https://v.iesdouyin.com/redirect/%d", current+1), http.StatusFound)
	}))
	defer server.Close()

	svc := newDouyinTestService(t, server.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://v.iesdouyin.com/redirect/0?aweme_id=" + douyinTestAwemeID})
	if err == nil {
		t.Fatalf("expected redirect limit error, got resources: %+v", resources)
	}
	if len(resources) != 0 {
		t.Fatalf("redirect failure must not create resources: %+v", resources)
	}
	if requests != 6 {
		t.Fatalf("expected initial request plus five redirects, got %d requests", requests)
	}
}

func TestParseDouyinRejectsRedirectOutsideDouyinBeforeRequest(t *testing.T) {
	for _, target := range []string{
		"http://127.0.0.1/private?aweme_id=" + douyinTestAwemeID,
		"https://evil.example/private?aweme_id=" + douyinTestAwemeID,
	} {
		t.Run(target, func(t *testing.T) {
			targetRequests := 0
			svc := NewService(stubRules{}, "")
			svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Hostname() != "v.douyin.com" {
					targetRequests++
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/html"}},
						Body: io.NopCloser(strings.NewReader(douyinRouterHTML(t, map[string]any{
							"aweme_id": douyinTestAwemeID,
							"video": map[string]any{"play_addr": map[string]any{
								"url_list": []string{"https://video.example/ssrf.mp4"},
							}},
						}))),
						Request: req,
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{target}},
					Body:       io.NopCloser(strings.NewReader("redirect")),
					Request:    req,
				}, nil
			})

			resources, err := svc.Parse(context.Background(), []string{"https://v.douyin.com/start?aweme_id=" + douyinTestAwemeID})
			if ErrorCode(err) != ErrorDetailUnavailable {
				t.Fatalf("expected detail unavailable error, got %v", err)
			}
			if len(resources) != 0 {
				t.Fatalf("malicious redirect must not create resources: %+v", resources)
			}
			if targetRequests != 0 {
				t.Fatalf("redirect target was requested %d times", targetRequests)
			}
		})
	}
}

func TestParseDouyinRejectsNonDouyinFinalResponseURL(t *testing.T) {
	svc := NewService(stubRules{}, "")
	svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body: io.NopCloser(strings.NewReader(douyinRouterHTML(t, map[string]any{
				"aweme_id": douyinTestAwemeID,
				"video": map[string]any{"play_addr": map[string]any{
					"url_list": []string{"https://video.example/final-url.mp4"},
				}},
			}))),
			Request: &http.Request{URL: mustURL(t, "https://evil.example/work?aweme_id="+douyinTestAwemeID)},
		}, nil
	})

	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("expected detail unavailable error, got %v", err)
	}
	if len(resources) != 0 {
		t.Fatalf("invalid final URL must not create resources: %+v", resources)
	}
}

func TestParseDouyinFailureDoesNotCreatePageResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><title>抖音页面</title></html>`))
	}))
	defer server.Close()

	svc := newDouyinTestService(t, server.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("expected detail unavailable error, got %v", err)
	}
	if len(resources) != 0 {
		t.Fatalf("Douyin failure must not create page resource: %+v", resources)
	}
}

func TestParseDouyinConfiguredResolverTakesPriorityOverSSR(t *testing.T) {
	resolverCalls := 0
	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "代理视频",
			"type":    "video",
			"media": []map[string]any{{
				"index": 0, "type": "video", "url": resolver.URL + "/internal/resolver/media/" + douyinTestAwemeID + "/0",
			}},
		})
	}))
	defer resolver.Close()

	shareCalls := 0
	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shareCalls++
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id": douyinTestAwemeID,
			"desc":     "SSR 视频",
			"video": map[string]any{
				"play_addr": map[string]any{"url_list": []string{"https://v.douyinvod.com/ssr.mp4"}},
			},
		})
	}))
	defer share.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL+"/internal/resolver")
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil {
		t.Fatalf("parse resolver resource: %v", err)
	}
	wantURL := resolver.URL + "/internal/resolver/media/" + douyinTestAwemeID + "/0"
	if len(resources) != 1 || resources[0].URL != wantURL {
		t.Fatalf("unexpected resources: %+v", resources)
	}
	if resolverCalls != 1 || shareCalls != 0 {
		t.Fatalf("resolver calls=%d share calls=%d, want 1 and 0", resolverCalls, shareCalls)
	}
}

func TestParseDouyinRetriesTransientResolverFailure(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	resolverCalls := 0
	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		if resolverCalls < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `{"detail":"temporary_failure"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "重试成功",
			"type":    "video",
			"media": []map[string]any{{
				"index": 0, "type": "video", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0",
			}},
		})
	}))
	defer resolver.Close()

	resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil || len(resources) != 1 {
		t.Fatalf("parse after transient failures: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 3 {
		t.Fatalf("resolver calls=%d, want 3", resolverCalls)
	}
}

func TestParseDouyinRetriesTransientNonJSONResolverStatus(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			resolverCalls := 0
			var resolver *httptest.Server
			resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				resolverCalls++
				if resolverCalls < 3 {
					w.Header().Set("Content-Type", "text/plain")
					w.WriteHeader(status)
					_, _ = io.WriteString(w, "temporary failure")
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"awemeId": douyinTestAwemeID,
					"title":   "非 JSON 状态重试成功",
					"type":    "video",
					"media": []map[string]any{{
						"index": 0, "type": "video", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0",
					}},
				})
			}))
			defer resolver.Close()

			resources, err := NewService(stubRules{}, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if err != nil || len(resources) != 1 {
				t.Fatalf("parse after non-JSON status: resources=%+v err=%v", resources, err)
			}
			if resolverCalls != 3 {
				t.Fatalf("resolver calls=%d, want 3", resolverCalls)
			}
		})
	}
}

func TestParseDouyinStopsAfterThreeTransientResolverFailures(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "still unavailable")
	}))
	defer resolver.Close()

	resources, err := NewService(stubRules{}, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorResolverUnavailable {
		t.Fatalf("persistent resolver failure: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 3 {
		t.Fatalf("resolver calls=%d, want 3", resolverCalls)
	}
}

func TestParseDouyinRetriesInterruptedResolverBody(t *testing.T) {
	resolverCalls := 0
	svc := NewService(stubRules{}, "https://resolver.internal")
	svc.resolverClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resolverCalls++
		body := io.ReadCloser(interruptedReadCloser{})
		if resolverCalls == 3 {
			body = io.NopCloser(strings.NewReader(fmt.Sprintf(`{"awemeId":%q,"title":"断流重试成功","type":"video","media":[{"index":0,"type":"video","url":"https://resolver.internal/media/%s/0"}]}`, douyinTestAwemeID, douyinTestAwemeID)))
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       body,
			Request:    req,
		}, nil
	})

	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil || len(resources) != 1 {
		t.Fatalf("parse after interrupted body: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 3 {
		t.Fatalf("resolver calls=%d, want 3", resolverCalls)
	}
}

func TestParseDouyinDoesNotRetryResolverBusinessErrors(t *testing.T) {
	tests := []struct {
		status int
		code   string
	}{
		{status: http.StatusConflict, code: ErrorCookieRequired},
		{status: http.StatusBadGateway, code: ErrorUpstreamRejected},
		{status: http.StatusBadGateway, code: ErrorDetailUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			resolverCalls := 0
			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				resolverCalls++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprintf(w, `{"detail":%q}`, tt.code)
			}))
			defer resolver.Close()

			resources, err := NewService(stubRules{}, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if len(resources) != 0 || ErrorCode(err) != tt.code {
				t.Fatalf("business error %s: resources=%+v err=%v", tt.code, resources, err)
			}
			if resolverCalls != 1 {
				t.Fatalf("resolver calls=%d, want 1", resolverCalls)
			}
		})
	}
}

func TestRetryableResolverStatus(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{status: http.StatusTooManyRequests, want: true},
		{status: http.StatusInternalServerError, want: true},
		{status: 599, want: true},
		{status: http.StatusBadRequest, want: false},
		{status: 600, want: false},
	}
	for _, tt := range tests {
		if got := retryableResolverStatus(tt.status); got != tt.want {
			t.Errorf("retryableResolverStatus(%d)=%t, want %t", tt.status, got, tt.want)
		}
	}
}

func TestParseDouyinConfiguredResolverFailureDoesNotFallBackToSSRVideo(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"detail":"upstream_rejected"}`)
	}))
	defer resolver.Close()

	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id": douyinTestAwemeID,
			"desc":     "非白名单视频",
			"video": map[string]any{
				"play_addr": map[string]any{"url_list": []string{
					"https://video.example/direct.mp4",
					"https://cdn.video.example/backup.mp4",
				}},
			},
		})
	}))
	defer share.Close()

	resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorUpstreamRejected {
		t.Fatalf("configured resolver failure fell back to SSR: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 1 {
		t.Fatalf("resolver calls=%d, want 1", resolverCalls)
	}
}

func TestParseDouyinSSRWithoutResolverKeepsDirectVideoURL(t *testing.T) {
	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id": douyinTestAwemeID,
			"desc":     "直链视频",
			"video": map[string]any{
				"play_addr": map[string]any{"url_list": []string{"https://video.example/direct.mp4", "https://video.example/backup.mp4"}},
			},
		})
	}))
	defer share.Close()

	resources, err := newDouyinTestService(t, share.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil || len(resources) != 1 {
		t.Fatalf("parse direct SSR video: resources=%+v err=%v", resources, err)
	}
	if resources[0].URL != "https://video.example/direct.mp4" || resources[0].Headers["Referer"] == "" {
		t.Fatalf("unconfigured resolver changed direct resource: %+v", resources[0])
	}
}

func TestParseDouyinInvalidResolverBaseDoesNotFallBackToSSRVideo(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		http.Error(w, "invalid resolver base must not be called", http.StatusInternalServerError)
	}))
	defer resolver.Close()

	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id": douyinTestAwemeID,
			"desc":     "非法 resolver base",
			"video": map[string]any{
				"play_addr": map[string]any{"url_list": []string{"https://video.example/direct-invalid-base.mp4"}},
			},
		})
	}))
	defer share.Close()

	invalidResolverURL := strings.Replace(resolver.URL, "http://", "http://user:secret@", 1)
	resources, err := newDouyinTestServiceWithResolver(t, share.URL, invalidResolverURL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorResolverUnavailable {
		t.Fatalf("invalid resolver base fell back to SSR: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 0 {
		t.Fatalf("invalid resolver base called resolver %d times", resolverCalls)
	}
}

func TestParseDouyinConfiguredResolverFailureDoesNotFallBackToSSRGallery(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"detail":"upstream_rejected"}`)
	}))
	defer resolver.Close()

	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id":   douyinTestAwemeID,
			"aweme_type": 68,
			"desc":       "SSR 图集",
			"image_post_info": map[string]any{
				"images": []map[string]any{
					{"url_list": []string{"https://p.douyinpic.com/first.jpg", "https://img.byteimg.com/first.jpg"}},
					{"display_image": map[string]any{"url_list": []string{"https://p.douyinpic.com/second.png", "https://img.byteimg.com/second.png"}}},
				},
			},
			"images": []map[string]any{{"url_list": []string{"https://fallback.example/must-not-win.jpg"}}},
		})
	}))
	defer share.Close()

	resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorUpstreamRejected {
		t.Fatalf("configured resolver failure fell back to SSR gallery: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 1 {
		t.Fatalf("resolver calls=%d, want 1", resolverCalls)
	}
}

func TestParseDouyinConfiguredResolverRejectionDoesNotPersistGalleryDirectURLs(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"detail":"upstream_rejected"}`)
	}))
	defer resolver.Close()

	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id":   douyinTestAwemeID,
			"aweme_type": 68,
			"desc":       "非白名单图集",
			"image_post_info": map[string]any{
				"images": []map[string]any{
					{"url_list": []string{"https://image.example/first.jpg", "https://cdn.image.example/first.jpg"}},
					{"display_image": map[string]any{"url_list": []string{"https://image.example/second.png", "https://cdn.image.example/second.png"}}},
				},
			},
		})
	}))
	defer share.Close()

	resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorUpstreamRejected {
		t.Fatalf("resolver rejection persisted direct gallery URLs: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 1 {
		t.Fatalf("resolver calls=%d, want 1", resolverCalls)
	}
}

func TestParseDouyinConfiguredResolverFailureDoesNotUseUnprovenGalleryIndex(t *testing.T) {
	resolverCalls := 0
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolverCalls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"detail":"detail_unavailable"}`)
	}))
	defer resolver.Close()

	share := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeDouyinRouterData(t, w, map[string]any{
			"aweme_id":   douyinTestAwemeID,
			"aweme_type": 68,
			"desc":       "窄化图集",
			"image_post_info": map[string]any{
				"images": []map[string]any{{"download_url": "https://sidecar-only.example/first.jpg"}},
			},
			"images": []map[string]any{{"url_list": []string{"https://image.example/direct-fallback.jpg"}}},
		})
	}))
	defer share.Close()

	resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorDetailUnavailable {
		t.Fatalf("resolver failure used unproven gallery index: resources=%+v err=%v", resources, err)
	}
	if resolverCalls != 1 {
		t.Fatalf("resolver calls=%d, want 1", resolverCalls)
	}
}

func TestParseDouyinFallsBackToResolverVideo(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/resolve" {
			t.Fatalf("unexpected resolver request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("unexpected content type: %q", got)
		}
		var request struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode resolver request: %v", err)
		}
		if request.URL != "https://www.douyin.com/video/"+douyinTestAwemeID {
			t.Fatalf("unexpected resolver URL: %q", request.URL)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "Sidecar 视频",
			"type":    "video",
			"media": []map[string]any{{
				"index": 0, "type": "video", "title": "Sidecar 视频",
				"url":    resolver.URL + "/media/" + douyinTestAwemeID + "/0",
				"suffix": ".mp4", "contentType": "video/mp4",
			}},
		})
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil {
		t.Fatalf("parse resolver video: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected one video, got %+v", resources)
	}
	got := resources[0]
	if got.Platform != "douyin" || got.Type != "video" || got.URL != resolver.URL+"/media/"+douyinTestAwemeID+"/0" {
		t.Fatalf("unexpected resolver video: %+v", got)
	}
	if got.Title != "Sidecar 视频" || got.Suffix != ".mp4" || got.ContentType != "video/mp4" || len(got.Headers) != 0 {
		t.Fatalf("unexpected resolver metadata: %+v", got)
	}
}

func TestParseDouyinFallsBackToResolverGalleryInOrder(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "Sidecar 图文",
			"type":    "gallery",
			"media": []map[string]any{
				{"index": 0, "type": "image", "title": "Sidecar 图文_01", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0", "suffix": ".jpg", "contentType": "image/jpeg"},
				{"index": 1, "type": "image", "title": "Sidecar 图文_02", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/1", "suffix": ".png", "contentType": "image/png"},
			},
		})
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
	if err != nil {
		t.Fatalf("parse resolver gallery: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected two images, got %+v", resources)
	}
	if resources[0].Title != "Sidecar 图文_01" || resources[0].URL != resolver.URL+"/media/"+douyinTestAwemeID+"/0" {
		t.Fatalf("unexpected first image: %+v", resources[0])
	}
	if resources[1].Title != "Sidecar 图文_02" || resources[1].URL != resolver.URL+"/media/"+douyinTestAwemeID+"/1" {
		t.Fatalf("unexpected second image: %+v", resources[1])
	}
}

func TestParseDouyinResolverSortsGalleryByUniqueIndex(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()
	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "乱序图集",
			"type":    "gallery",
			"media": []map[string]any{
				{"index": 2, "type": "image", "title": "第三张", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/2"},
				{"index": 0, "type": "image", "title": "第一张", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0"},
				{"index": 1, "type": "image", "title": "第二张", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/1"},
			},
		})
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
	if err != nil || len(resources) != 3 {
		t.Fatalf("parse sorted gallery: resources=%+v err=%v", resources, err)
	}
	for index, wantTitle := range []string{"第一张", "第二张", "第三张"} {
		if resources[index].Title != wantTitle || !strings.HasSuffix(resources[index].URL, "/"+strconv.Itoa(index)) {
			t.Fatalf("resource %d not sorted by media index: %+v", index, resources[index])
		}
	}
}

func TestParseDouyinResolverRejectsInconsistentMediaContract(t *testing.T) {
	tests := []struct {
		name    string
		topType string
		media   func(resolverURL string) []map[string]any
	}{
		{
			name: "unknown top type", topType: "image",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{{"index": 0, "type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"}}
			},
		},
		{
			name: "video contains image", topType: "video",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{{"index": 0, "type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"}}
			},
		},
		{
			name: "gallery contains video", topType: "gallery",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{{"index": 0, "type": "video", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"}}
			},
		},
		{
			name: "video has multiple resources", topType: "video",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{
					{"index": 0, "type": "video", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"},
					{"index": 1, "type": "video", "url": resolverURL + "/media/" + douyinTestAwemeID + "/1"},
				}
			},
		},
		{
			name: "duplicate index", topType: "gallery",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{
					{"index": 0, "type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"},
					{"index": 0, "type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"},
				}
			},
		},
		{
			name: "negative index", topType: "gallery",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{{"index": -1, "type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/-1"}}
			},
		},
		{
			name: "missing index", topType: "gallery",
			media: func(resolverURL string) []map[string]any {
				return []map[string]any{{"type": "image", "url": resolverURL + "/media/" + douyinTestAwemeID + "/0"}}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			share := newEmptyDouyinShareServer()
			defer share.Close()
			var resolver *httptest.Server
			resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"awemeId": douyinTestAwemeID,
					"type":    tt.topType,
					"media":   tt.media(resolver.URL),
				})
			}))
			defer resolver.Close()

			svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
			resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if len(resources) != 0 || ErrorCode(err) != ErrorDetailUnavailable {
				t.Fatalf("expected invalid contract rejection, resources=%+v err=%v", resources, err)
			}
		})
	}
}

func TestParseDouyinResolverNormalizesMediaMetadata(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	t.Run("video is always mp4", func(t *testing.T) {
		var resolver *httptest.Server
		resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"awemeId": douyinTestAwemeID,
				"type":    "video",
				"media": []map[string]any{{
					"index": 0, "type": "video", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0", "suffix": ".webm", "contentType": "video/webm",
				}},
			})
		}))
		defer resolver.Close()

		resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
		if err != nil || len(resources) != 1 || resources[0].Suffix != ".mp4" || resources[0].ContentType != "video/mp4" {
			t.Fatalf("video metadata not normalized: resources=%+v err=%v", resources, err)
		}
	})

	t.Run("image suffix and content type stay consistent", func(t *testing.T) {
		var resolver *httptest.Server
		resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"awemeId": douyinTestAwemeID,
				"type":    "gallery",
				"media": []map[string]any{
					{"index": 0, "type": "image", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/0", "suffix": ".png", "contentType": "image/jpeg"},
					{"index": 1, "type": "image", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/1", "suffix": ".bmp", "contentType": "image/webp"},
					{"index": 2, "type": "image", "url": resolver.URL + "/media/" + douyinTestAwemeID + "/2", "suffix": ".bmp", "contentType": "application/octet-stream"},
				},
			})
		}))
		defer resolver.Close()

		resources, err := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL).Parse(context.Background(), []string{"https://www.douyin.com/note/" + douyinTestAwemeID})
		if err != nil || len(resources) != 3 {
			t.Fatalf("parse metadata gallery: resources=%+v err=%v", resources, err)
		}
		want := [][2]string{{".png", "image/png"}, {".webp", "image/webp"}, {".jpg", "image/jpeg"}}
		for index := range want {
			if resources[index].Suffix != want[index][0] || resources[index].ContentType != want[index][1] {
				t.Fatalf("resource %d metadata mismatch: %+v", index, resources[index])
			}
		}
	})
}

func TestParseDouyinResolverErrorsAreStableAndDoNotLeakResponse(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		wantCode    string
	}{
		{name: "cookie required", status: http.StatusConflict, contentType: "application/json", body: `{"detail":"cookie_required","secret":"DOUYIN_COOKIE=do-not-leak"}`, wantCode: ErrorCookieRequired},
		{name: "cookie required from gateway", status: http.StatusBadGateway, contentType: "application/json", body: `{"detail":"cookie_required","secret":"DOUYIN_COOKIE=do-not-leak"}`, wantCode: ErrorCookieRequired},
		{name: "upstream rejected", status: http.StatusBadGateway, contentType: "application/json", body: `{"detail":"upstream_rejected","secret":"DOUYIN_COOKIE=do-not-leak"}`, wantCode: ErrorUpstreamRejected},
		{name: "detail unavailable", status: http.StatusBadGateway, contentType: "application/json", body: `{"detail":"detail_unavailable","secret":"DOUYIN_COOKIE=do-not-leak"}`, wantCode: ErrorDetailUnavailable},
		{name: "unknown conflict detail", status: http.StatusConflict, contentType: "application/json", body: `{"detail":"token=do-not-leak"}`, wantCode: ErrorResolverUnavailable},
		{name: "server failure", status: http.StatusBadGateway, contentType: "application/json", body: `{"detail":"token=do-not-leak"}`, wantCode: ErrorResolverUnavailable},
		{name: "non json", status: http.StatusOK, contentType: "text/html", body: `<html>DOUYIN_COOKIE=do-not-leak</html>`, wantCode: ErrorResolverUnavailable},
		{name: "no valid media", status: http.StatusOK, contentType: "application/json", body: `{"awemeId":"123","media":[{"type":"audio","url":"https://example.com/a.mp3"}]}`, wantCode: ErrorDetailUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer resolver.Close()

			svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
			resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if len(resources) != 0 {
				t.Fatalf("error response created resources: %+v", resources)
			}
			if got := ErrorCode(err); got != tt.wantCode {
				t.Fatalf("expected error code %q, got %q from %v", tt.wantCode, got, err)
			}
			if strings.Contains(err.Error(), "do-not-leak") || strings.Contains(err.Error(), "DOUYIN_COOKIE") {
				t.Fatalf("sensitive resolver response leaked: %q", err)
			}
		})
	}
}

func TestParseDouyinResolverRejectsOversizedJSON(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(bytes.Repeat([]byte{'x'}, douyinHTMLLimit+1))
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	_, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if got := ErrorCode(err); got != ErrorResolverUnavailable {
		t.Fatalf("expected resolver unavailable for oversized response, got %q: %v", got, err)
	}
}

func TestParseDouyinResolverRejectsInvalidMediaURLs(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"awemeId":"123","media":[
			{"type":"video","url":"javascript:alert(1)"},
			{"type":"image","url":"https:///missing-host.jpg"},
			{"type":"image","url":"https://user:password@example.com/private.jpg"}
		]}`)
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	_, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if got := ErrorCode(err); got != ErrorDetailUnavailable {
		t.Fatalf("expected invalid media URLs to be rejected, got %q: %v", got, err)
	}
}

func TestParseDouyinResolverTimeoutIsClassifiedWithoutWaiting(t *testing.T) {
	svc := NewService(stubRules{}, "https://resolver.internal")
	svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("SSR unavailable")
	})
	svc.resolverClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) > 20*time.Second+500*time.Millisecond {
			t.Errorf("resolver request missing 20 second timeout: %v %v", ok, deadline)
		}
		return nil, context.DeadlineExceeded
	})

	started := time.Now()
	_, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("fake timeout waited unexpectedly: %s", elapsed)
	}
	if got := ErrorCode(err); got != ErrorResolverUnavailable {
		t.Fatalf("expected resolver unavailable, got %q: %v", got, err)
	}
}

func TestDouyinResolverClientDoesNotFollowRedirects(t *testing.T) {
	for _, redirectStatus := range []int{http.StatusFound, http.StatusTemporaryRedirect} {
		t.Run(http.StatusText(redirectStatus), func(t *testing.T) {
			share := newEmptyDouyinShareServer()
			defer share.Close()

			targetRequests := 0
			targetBody := ""
			var target *httptest.Server
			target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				targetRequests++
				body, _ := io.ReadAll(r.Body)
				targetBody = string(body)
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"awemeId": douyinTestAwemeID,
					"title":   "redirected",
					"type":    "video",
					"media": []map[string]any{{
						"index": 0, "type": "video", "url": target.URL + "/media/" + douyinTestAwemeID + "/0",
					}},
				})
			}))
			defer target.Close()

			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/resolve" {
					t.Fatalf("unexpected resolver request: %s %s", r.Method, r.URL.Path)
				}
				http.Redirect(w, r, target.URL+"/capture", redirectStatus)
			}))
			defer resolver.Close()

			svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
			_, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if got := ErrorCode(err); got != ErrorResolverUnavailable {
				t.Fatalf("expected resolver unavailable, got %q: %v", got, err)
			}
			if targetRequests != 0 || targetBody != "" {
				t.Fatalf("redirect target received %d requests and body %q", targetRequests, targetBody)
			}
		})
	}
}

func TestParseDouyinResolverAcceptsMediaUnderConfiguredBasePath(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()

	var resolver *httptest.Server
	resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/resolver/resolve" {
			t.Fatalf("unexpected resolver path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"awemeId": douyinTestAwemeID,
			"title":   "base path",
			"type":    "video",
			"media": []map[string]any{{
				"index": 0, "type": "video", "url": resolver.URL + "/internal/resolver/media/" + douyinTestAwemeID + "/0",
			}},
		})
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL+"/internal/resolver")
	resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if err != nil || len(resources) != 1 {
		t.Fatalf("expected valid base-path media, resources=%+v err=%v", resources, err)
	}
}

func TestParseDouyinResolverRejectsMediaOutsideConfiguredOriginAndPath(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer other.Close()

	tests := []struct {
		name      string
		candidate func(resolverURL string) string
	}{
		{name: "localhost alias", candidate: func(string) string { return "http://localhost/internal/resolver/media/" + douyinTestAwemeID + "/0" }},
		{name: "other origin", candidate: func(string) string { return other.URL + "/internal/resolver/media/" + douyinTestAwemeID + "/0" }},
		{name: "different port", candidate: func(string) string { return "http://127.0.0.1:1/internal/resolver/media/" + douyinTestAwemeID + "/0" }},
		{name: "false base prefix", candidate: func(resolverURL string) string {
			return resolverURL + "/internal/resolver-evil/media/" + douyinTestAwemeID + "/0"
		}},
		{name: "wrong aweme id", candidate: func(resolverURL string) string { return resolverURL + "/internal/resolver/media/1111111111111111111/0" }},
		{name: "userinfo", candidate: func(resolverURL string) string {
			return strings.Replace(resolverURL, "http://", "http://user:secret@", 1) + "/internal/resolver/media/" + douyinTestAwemeID + "/0"
		}},
		{name: "fragment", candidate: func(resolverURL string) string {
			return resolverURL + "/internal/resolver/media/" + douyinTestAwemeID + "/0#secret"
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resolver *httptest.Server
			resolver = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"awemeId": douyinTestAwemeID,
					"type":    "video",
					"media": []map[string]any{{
						"index": 0, "type": "video", "url": tt.candidate(resolver.URL),
					}},
				})
			}))
			defer resolver.Close()

			svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL+"/internal/resolver")
			resources, err := svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
			if len(resources) != 0 || ErrorCode(err) != ErrorDetailUnavailable {
				t.Fatalf("expected rejected media URL, resources=%+v err=%v", resources, err)
			}
		})
	}
}

func TestParseIsolatesDouyinErrorAndReturnsSpecificErrorWhenNothingSucceeds(t *testing.T) {
	share := newEmptyDouyinShareServer()
	defer share.Close()
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"detail":"cookie_required"}`)
	}))
	defer resolver.Close()

	svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
	resources, err := svc.Parse(context.Background(), []string{
		"https://www.douyin.com/video/" + douyinTestAwemeID,
		"https://cdn.example.com/working.mp4",
	})
	if err != nil || len(resources) != 1 || resources[0].URL != "https://cdn.example.com/working.mp4" {
		t.Fatalf("one Douyin failure blocked successful link: resources=%+v err=%v", resources, err)
	}

	resources, err = svc.Parse(context.Background(), []string{"https://www.douyin.com/video/" + douyinTestAwemeID})
	if len(resources) != 0 || ErrorCode(err) != ErrorCookieRequired {
		t.Fatalf("expected specific cookie error, resources=%+v err=%v", resources, err)
	}
}

func TestParseDouyinErrorPriorityIsIndependentOfInputOrder(t *testing.T) {
	const (
		cookieID   = "7656266840415001957"
		resolverID = "7656266840415001958"
		detailID   = "7656266840415001959"
	)
	share := newEmptyDouyinShareServer()
	defer share.Close()
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode resolver request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(request.URL, cookieID):
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"detail":"cookie_required"}`)
		case strings.Contains(request.URL, resolverID):
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `{"detail":"unknown_upstream_failure"}`)
		case strings.Contains(request.URL, detailID):
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `{"detail":"detail_unavailable"}`)
		default:
			t.Fatalf("unexpected resolver URL: %s", request.URL)
		}
	}))
	defer resolver.Close()

	tests := []struct {
		name string
		ids  []string
		want string
	}{
		{name: "detail resolver cookie", ids: []string{detailID, resolverID, cookieID}, want: ErrorCookieRequired},
		{name: "resolver detail", ids: []string{resolverID, detailID}, want: ErrorResolverUnavailable},
		{name: "detail cookie resolver", ids: []string{detailID, cookieID, resolverID}, want: ErrorCookieRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			links := make([]string, 0, len(tt.ids))
			for _, id := range tt.ids {
				links = append(links, "https://www.douyin.com/video/"+id)
			}
			svc := newDouyinTestServiceWithResolver(t, share.URL, resolver.URL)
			resources, err := svc.Parse(context.Background(), links)
			if len(resources) != 0 || ErrorCode(err) != tt.want {
				t.Fatalf("expected priority error %q, resources=%+v err=%v", tt.want, resources, err)
			}
		})
	}
}

func TestDouyinResolverStatusAndCheckUpdate(t *testing.T) {
	requests := make([]string, 0, 2)
	resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			_, _ = fmt.Fprintf(w, `{"status":"ok","revision":%q}`, douyinTestRevision)
		case "/upstream-check":
			_, _ = fmt.Fprintf(w, `{"currentRevision":%q,"latestRevision":%q,"updateAvailable":true}`, douyinTestRevision, douyinTestLatestRevision)
		default:
			http.NotFound(w, r)
		}
	}))
	defer resolver.Close()

	svc := NewService(stubRules{}, resolver.URL)
	status := svc.Status(context.Background())
	if !status.Configured || !status.Healthy || status.Revision != douyinTestRevision {
		t.Fatalf("unexpected status: %+v", status)
	}
	update := svc.CheckUpdate(context.Background())
	if !update.Configured || !update.Healthy || update.Revision != douyinTestRevision || update.LatestRevision != douyinTestLatestRevision || !update.UpdateAvailable || update.CheckError != "" {
		t.Fatalf("unexpected update status: %+v", update)
	}
	want := []string{"GET /health", "GET /upstream-check"}
	if fmt.Sprint(requests) != fmt.Sprint(want) {
		t.Fatalf("unexpected status requests: got %v want %v", requests, want)
	}
}

func TestDouyinResolverStatusRequiresOKAndFullRevision(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty object", body: `{}`},
		{name: "wrong status", body: `{"status":"starting","revision":"` + douyinTestRevision + `"}`},
		{name: "empty revision", body: `{"status":"ok","revision":""}`},
		{name: "short revision", body: `{"status":"ok","revision":"b73c22a"}`},
		{name: "non hex revision", body: `{"status":"ok","revision":"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tt.body)
			}))
			defer resolver.Close()

			status := NewService(stubRules{}, resolver.URL).Status(context.Background())
			if !status.Configured || status.Healthy || status.Revision != "" {
				t.Fatalf("invalid health response marked healthy: %+v", status)
			}
		})
	}
}

func TestDouyinResolverCheckUpdateValidatesRevisionContract(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		wantHealthy    bool
		wantRevision   string
		wantLatest     string
		wantAvailable  bool
		wantCheckError string
	}{
		{name: "empty object", body: `{}`, wantCheckError: ErrorResolverUnavailable},
		{name: "short current", body: `{"currentRevision":"b73c22a","latestRevision":"` + douyinTestLatestRevision + `","updateAvailable":true}`, wantCheckError: ErrorResolverUnavailable},
		{name: "invalid latest", body: `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"not-a-sha","updateAvailable":true}`, wantCheckError: ErrorResolverUnavailable},
		{name: "missing latest without check error", body: `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"","updateAvailable":false}`, wantCheckError: ErrorResolverUnavailable},
		{name: "different revisions marked unavailable", body: `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"` + douyinTestLatestRevision + `","updateAvailable":false}`, wantCheckError: ErrorResolverUnavailable},
		{name: "same revision marked available", body: `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"` + douyinTestRevision + `","updateAvailable":true}`, wantCheckError: ErrorResolverUnavailable},
		{
			name:           "sanitized upstream check error",
			body:           `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"","updateAvailable":false,"checkError":"DOUYIN_COOKIE=do-not-leak"}`,
			wantHealthy:    true,
			wantRevision:   douyinTestRevision,
			wantCheckError: "upstream_check_failed",
		},
		{
			name:           "check error cannot claim update without latest",
			body:           `{"currentRevision":"` + douyinTestRevision + `","latestRevision":"","updateAvailable":true,"checkError":"DOUYIN_COOKIE=do-not-leak"}`,
			wantCheckError: ErrorResolverUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tt.body)
			}))
			defer resolver.Close()

			result := NewService(stubRules{}, resolver.URL).CheckUpdate(context.Background())
			if result.Healthy != tt.wantHealthy || result.Revision != tt.wantRevision || result.LatestRevision != tt.wantLatest || result.UpdateAvailable != tt.wantAvailable || result.CheckError != tt.wantCheckError {
				t.Fatalf("unexpected update result: %+v", result)
			}
			if strings.Contains(result.CheckError, "do-not-leak") || strings.Contains(result.CheckError, "DOUYIN_COOKIE") {
				t.Fatalf("sensitive check error leaked: %+v", result)
			}
		})
	}
}

func TestDouyinResolverStatusDoesNotRequestWhenUnconfigured(t *testing.T) {
	svc := NewService(stubRules{}, "")
	svc.resolverClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unconfigured resolver made request to %s", req.URL)
		return nil, errors.New("unexpected request")
	})

	status := svc.Status(context.Background())
	if status.Configured || status.Healthy || status.Revision != "" {
		t.Fatalf("unexpected unconfigured status: %+v", status)
	}
}

func douyinTestImages() []map[string]any {
	return []map[string]any{
		{"url_list": []string{"ftp://invalid.example/first.jpeg", "https://image.example/first.jpeg?x=1"}},
		{"url_list": []string{"https://image.example/second", "https://image.example/second"}},
	}
}

func writeDouyinRouterData(t *testing.T, w http.ResponseWriter, item map[string]any) {
	t.Helper()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, douyinRouterHTML(t, item))
}

func douyinRouterHTML(t *testing.T, item map[string]any) string {
	t.Helper()
	return douyinRouterHTMLWithLoaderData(t, map[string]any{
		"video_(dynamic-route-key)": douyinRouteDataFixture(item),
	})
}

func douyinRouterHTMLWithLoaderData(t *testing.T, loaderData map[string]any) string {
	t.Helper()
	payload := map[string]any{"loaderData": loaderData}
	return fmt.Sprintf(`<html><script type="application/json">window._ROUTER_DATA = %s;</script></html>`, mustJSON(t, payload))
}

func douyinRouteDataFixture(items ...map[string]any) map[string]any {
	return map[string]any{
		"page": map[string]any{
			"videoInfoRes": map[string]any{"item_list": items},
		},
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return string(data)
}

func assertDouyinRequestHeaders(t *testing.T, r *http.Request) {
	t.Helper()
	if !strings.Contains(r.Header.Get("User-Agent"), "Mobile") {
		t.Errorf("expected mobile user agent, got %q", r.Header.Get("User-Agent"))
	}
	if r.Header.Get("Referer") != "https://www.douyin.com/" {
		t.Errorf("unexpected referer: %q", r.Header.Get("Referer"))
	}
}

func newDouyinTestService(t *testing.T, serverURL string) *Service {
	return newDouyinTestServiceWithResolver(t, serverURL, "")
}

func newDouyinTestServiceWithResolver(t *testing.T, serverURL, resolverURL string) *Service {
	t.Helper()
	target, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	svc := NewService(stubRules{}, resolverURL)
	svc.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		clone.URL = cloneURL(req.URL)
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		resp, err := http.DefaultTransport.RoundTrip(clone)
		if resp != nil {
			resp.Request = req
		}
		return resp, err
	})
	return svc
}

func newEmptyDouyinShareServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><title>no router data</title></html>`)
	}))
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type interruptedReadCloser struct{}

func (interruptedReadCloser) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func (interruptedReadCloser) Close() error {
	return nil
}

func cloneURL(source *url.URL) *url.URL {
	clone := *source
	return &clone
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse URL %q: %v", raw, err)
	}
	return parsed
}
