package parser

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const parseBatchConcurrency = 2

type RuleProvider interface {
	Current(context.Context) (RuleSet, error)
}

type RuleSet struct {
	Version   string                  `json:"version"`
	Platforms map[string]PlatformRule `json:"platforms"`
}

type PlatformRule struct {
	Domains []string `json:"domains"`
}

type Resource struct {
	Platform    string            `json:"platform"`
	Type        string            `json:"type"`
	URL         string            `json:"url"`
	Title       string            `json:"title"`
	Suffix      string            `json:"suffix"`
	ContentType string            `json:"contentType"`
	SizeBytes   int64             `json:"sizeBytes"`
	Headers     map[string]string `json:"headers,omitempty"`
}

type Service struct {
	rules             RuleProvider
	client            *http.Client
	resolverClient    *http.Client
	resolverURL       string
	wechatResolverURL string
	xhsResolverURL    string
	bilibiliAPIBase   string
	xhsCookie         string
}

const (
	ErrorCookieRequired      = "cookie_required"
	ErrorUpstreamRejected    = "upstream_rejected"
	ErrorResolverUnavailable = "resolver_unavailable"
	ErrorDetailUnavailable   = "detail_unavailable"
)

type ParseError struct {
	Code string
}

func (e *ParseError) Error() string {
	return e.Code
}

func ErrorCode(err error) string {
	var parseErr *ParseError
	if errors.As(err, &parseErr) {
		return parseErr.Code
	}
	return ""
}

type ResolverStatus struct {
	Configured bool   `json:"configured"`
	Healthy    bool   `json:"healthy"`
	Revision   string `json:"revision"`
}

type ResolverUpdateStatus struct {
	ResolverStatus
	LatestRevision  string `json:"latestRevision"`
	UpdateAvailable bool   `json:"updateAvailable"`
	CheckError      string `json:"checkError"`
}

func NewService(rules RuleProvider, resolverURL string) *Service {
	return &Service{
		rules: rules,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		resolverClient: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		resolverURL:     strings.TrimRight(strings.TrimSpace(resolverURL), "/"),
		bilibiliAPIBase: "https://api.bilibili.com",
	}
}

func (s *Service) SetWechatResolverURL(url string) {
	s.wechatResolverURL = strings.TrimRight(strings.TrimSpace(url), "/")
}

func (s *Service) SetXhsResolverURL(url string) {
	s.xhsResolverURL = strings.TrimRight(strings.TrimSpace(url), "/")
}

func (s *Service) SetXhsCookie(cookie string) {
	s.xhsCookie = strings.TrimSpace(cookie)
}

func (s *Service) Parse(ctx context.Context, rawLinks []string) ([]Resource, error) {
	rules, err := s.rules.Current(ctx)
	if err != nil {
		return nil, err
	}
	type parseRequest struct {
		link   string
		parsed *url.URL
	}
	type parseResult struct {
		resources []Resource
		err       error
	}

	seenLinks := map[string]bool{}
	requests := make([]parseRequest, 0, len(rawLinks))
	for _, raw := range rawLinks {
		for _, extracted := range extractInputLinks(raw) {
			link := normalizeLink(strings.TrimSpace(extracted))
			if link == "" {
				continue
			}
			parsed, err := url.Parse(link)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" {
				continue
			}
			linkKey := parseLinkKey(link, parsed)
			if seenLinks[linkKey] {
				continue
			}
			seenLinks[linkKey] = true
			requests = append(requests, parseRequest{link: link, parsed: parsed})
		}
	}

	results := make([]parseResult, len(requests))
	jobs := make(chan int)
	var workers sync.WaitGroup
	workerCount := min(parseBatchConcurrency, len(requests))
	for range workerCount {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				request := requests[index]
				results[index].resources, results[index].err = s.parseLink(ctx, request.link, request.parsed, rules)
			}
		}()
	}
	for index := range requests {
		jobs <- index
	}
	close(jobs)
	workers.Wait()

	var resources []Resource
	seen := map[string]bool{}
	var douyinErr error
	for _, result := range results {
		if parseErrorPriority(ErrorCode(result.err)) > parseErrorPriority(ErrorCode(douyinErr)) {
			douyinErr = result.err
		}
		for _, item := range result.resources {
			if !seen[item.URL] {
				seen[item.URL] = true
				resources = append(resources, item)
			}
		}
	}
	if len(resources) == 0 {
		if douyinErr != nil {
			return nil, douyinErr
		}
		return nil, errors.New("no supported resources found")
	}
	return resources, nil
}

func parseLinkKey(link string, parsed *url.URL) string {
	if parsed != nil && isDouyinHost(parsed.Hostname()) {
		if reference, ok := extractDouyinReference(parsed); ok {
			return "douyin:" + reference.Type + ":" + reference.ID
		}
	}
	if parsed != nil && isWechatSphURL(parsed) {
		if id, ok := extractWechatExportID(parsed); ok {
			return "wechat:sph:" + id
		}
	}
	if parsed != nil && isXhsHost(parsed.Hostname()) {
		if id, ok := extractXhsNoteID(parsed); ok {
			return "xhs:note:" + id
		}
	}
	return link
}

func (s *Service) parseLink(ctx context.Context, link string, parsed *url.URL, rules RuleSet) ([]Resource, error) {
	if isDouyinHost(parsed.Hostname()) {
		return s.parseDouyinWithFallback(ctx, parsed)
	}
	if isWechatSphURL(parsed) {
		return s.parseWechatWithFallback(ctx, parsed)
	}
	if isXhsHost(parsed.Hostname()) {
		return s.parseXhs(ctx, parsed)
	}
	if direct, ok := directResource(link, "direct"); ok {
		return []Resource{direct}, nil
	}
	if detectPlatform(parsed.Host, rules) == "bilibili" {
		items, err := s.parseBilibili(ctx, parsed)
		if err == nil {
			return items, nil
		}
		return []Resource{{Platform: "bilibili", Type: "page", URL: link, Title: parsed.Host, ContentType: "text/html"}}, nil
	}
	pageResources, err := s.parsePage(ctx, parsed, rules)
	if err == nil {
		return pageResources, nil
	}
	return []Resource{{
		Platform:    detectPlatform(parsed.Host, rules),
		Type:        "page",
		URL:         link,
		Title:       parsed.Host,
		ContentType: "text/html",
	}}, nil
}

func parseErrorPriority(code string) int {
	switch code {
	case ErrorCookieRequired:
		return 4
	case ErrorUpstreamRejected:
		return 3
	case ErrorResolverUnavailable:
		return 2
	case ErrorDetailUnavailable:
		return 1
	default:
		return 0
	}
}

var httpLinkPattern = regexp.MustCompile(`https?://[^\s<>"'，。！？；]+`)

func extractInputLinks(raw string) []string {
	raw = strings.TrimSpace(raw)
	if links := httpLinkPattern.FindAllString(raw, -1); len(links) > 0 {
		for index := range links {
			links[index] = trimLinkTrailingPunctuation(links[index])
		}
		return links
	}
	return []string{normalizeLink(raw)}
}

func trimLinkTrailingPunctuation(link string) string {
	var openingCounts [3]int
	var closingCounts [3]int
	for index := 0; index < len(link); index++ {
		switch link[index] {
		case '(':
			openingCounts[0]++
		case ')':
			closingCounts[0]++
		case '[':
			openingCounts[1]++
		case ']':
			closingCounts[1]++
		case '{':
			openingCounts[2]++
		case '}':
			closingCounts[2]++
		}
	}
	var excessClosings [3]int
	for index := range excessClosings {
		if closingCounts[index] > openingCounts[index] {
			excessClosings[index] = closingCounts[index] - openingCounts[index]
		}
	}

	end := len(link)
	for end > 0 {
		switch link[end-1] {
		case '.', ',', ';', ':', '!', '?':
			end--
		case ')':
			if excessClosings[0] == 0 {
				return link[:end]
			}
			excessClosings[0]--
			end--
		case ']':
			if excessClosings[1] == 0 {
				return link[:end]
			}
			excessClosings[1]--
			end--
		case '}':
			if excessClosings[2] == 0 {
				return link[:end]
			}
			excessClosings[2]--
			end--
		default:
			return link[:end]
		}
	}
	return link[:end]
}

func normalizeLink(raw string) string {
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" {
		return raw
	}
	host := strings.SplitN(raw, "/", 2)[0]
	if strings.Contains(host, ".") && !strings.ContainsAny(host, " \t\r\n") {
		return "https://" + raw
	}
	return raw
}

func (s *Service) parseBilibili(ctx context.Context, pageURL *url.URL) ([]Resource, error) {
	bvid := extractBVID(pageURL.String())
	if bvid == "" {
		return nil, errors.New("bilibili bvid not found")
	}
	viewURL := s.bilibiliAPIBase + "/x/web-interface/view?bvid=" + url.QueryEscape(bvid)
	var view struct {
		Code int `json:"code"`
		Data struct {
			CID   int64  `json:"cid"`
			Title string `json:"title"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := s.getJSON(ctx, viewURL, "", &view); err != nil {
		return nil, err
	}
	if view.Code != 0 || view.Data.CID == 0 {
		return nil, errors.New(firstNonEmpty(view.Message, "bilibili view request failed"))
	}
	referer := "https://www.bilibili.com/video/" + bvid
	playURL := s.bilibiliAPIBase + "/x/player/playurl?bvid=" + url.QueryEscape(bvid) + "&cid=" + strconv.FormatInt(view.Data.CID, 10) + "&qn=80&fnval=0&fourk=1"
	var play struct {
		Code int `json:"code"`
		Data struct {
			DURL []struct {
				URL  string `json:"url"`
				Size int64  `json:"size"`
			} `json:"durl"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := s.getJSON(ctx, playURL, referer, &play); err != nil {
		return nil, err
	}
	if play.Code != 0 || len(play.Data.DURL) == 0 || play.Data.DURL[0].URL == "" {
		return nil, errors.New(firstNonEmpty(play.Message, "bilibili playurl not found"))
	}
	return []Resource{{
		Platform:    "bilibili",
		Type:        "video",
		URL:         play.Data.DURL[0].URL,
		Title:       view.Data.Title,
		Suffix:      ".mp4",
		ContentType: "video/mp4",
		SizeBytes:   play.Data.DURL[0].Size,
		Headers:     bilibiliHeaders(referer),
	}}, nil
}

func (s *Service) getJSON(ctx context.Context, endpoint, referer string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	for key, value := range bilibiliHeaders(referer) {
		req.Header.Set(key, value)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("bilibili api request failed")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(dst)
}

func (s *Service) parsePage(ctx context.Context, pageURL *url.URL, rules RuleSet) ([]Resource, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 NASDownloader/1.0")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("page request failed")
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "html") && !strings.Contains(contentType, "json") && !strings.Contains(contentType, "text") {
		return nil, errors.New("unsupported page content type")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}
	platform := detectPlatform(pageURL.Host, rules)
	title := extractTitle(string(body))
	matches := extractMediaLinks(string(body))
	resources := make([]Resource, 0, len(matches))
	for _, match := range matches {
		resolved := resolveURL(pageURL, match)
		if item, ok := directResource(resolved, platform); ok {
			item.Title = title
			resources = append(resources, item)
		}
	}
	if len(resources) == 0 {
		return []Resource{{Platform: platform, Type: "page", URL: pageURL.String(), Title: title, ContentType: contentType}}, nil
	}
	return resources, nil
}

func directResource(rawURL, platform string) (Resource, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return Resource{}, false
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	switch ext {
	case ".mp4", ".mov", ".webm", ".flv", ".avi", ".mkv":
		return Resource{Platform: platform, Type: "video", URL: rawURL, Title: path.Base(parsed.Path), Suffix: ext, ContentType: "video/" + strings.TrimPrefix(ext, ".")}, true
	case ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg":
		return Resource{Platform: platform, Type: "audio", URL: rawURL, Title: path.Base(parsed.Path), Suffix: ext, ContentType: "audio/" + strings.TrimPrefix(ext, ".")}, true
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return Resource{Platform: platform, Type: "image", URL: rawURL, Title: path.Base(parsed.Path), Suffix: ext, ContentType: "image/" + strings.TrimPrefix(ext, ".")}, true
	case ".m3u8":
		return Resource{Platform: platform, Type: "m3u8", URL: rawURL, Title: path.Base(parsed.Path), Suffix: ext, ContentType: "application/vnd.apple.mpegurl"}, true
	default:
		return Resource{}, false
	}
}

func detectPlatform(host string, rules RuleSet) string {
	host = strings.ToLower(host)
	for name, rule := range rules.Platforms {
		for _, domain := range rule.Domains {
			domain = strings.ToLower(domain)
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return name
			}
		}
	}
	return "webpage"
}

var mediaLinkPattern = regexp.MustCompile(`(?i)(?:src|href|url)\s*=\s*["']([^"']+\.(?:mp4|mov|webm|flv|m3u8|mp3|m4a|jpg|jpeg|png|webp|gif|avif)(?:\?[^"']*)?)["']|https?://[^\s"'<>]+?\.(?:mp4|mov|webm|flv|m3u8|mp3|m4a|jpg|jpeg|png|webp|gif|avif)(?:\?[^\s"'<>]*)?`)
var titlePattern = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
var bvidPattern = regexp.MustCompile(`(?i)BV[0-9A-Za-z]{10}`)

func extractMediaLinks(body string) []string {
	matches := mediaLinkPattern.FindAllStringSubmatch(body, -1)
	var links []string
	for _, match := range matches {
		if len(match) > 1 && match[1] != "" {
			links = append(links, htmlUnescape(match[1]))
			continue
		}
		links = append(links, htmlUnescape(match[0]))
	}
	return links
}

func extractTitle(body string) string {
	match := titlePattern.FindStringSubmatch(body)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(stripTags(htmlUnescape(match[1])))
}

func resolveURL(base *url.URL, raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(parsed).String()
}

func htmlUnescape(value string) string {
	replacer := strings.NewReplacer("&amp;", "&", "&quot;", `"`, "&#39;", "'", "&lt;", "<", "&gt;", ">")
	return replacer.Replace(value)
}

func stripTags(value string) string {
	tag := regexp.MustCompile(`<[^>]*>`)
	return tag.ReplaceAllString(value, "")
}

func extractBVID(value string) string {
	match := bvidPattern.FindString(value)
	if match == "" {
		return ""
	}
	return match
}

func bilibiliHeaders(referer string) map[string]string {
	headers := map[string]string{
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36",
		"Accept":     "*/*",
	}
	if referer != "" {
		headers["Referer"] = referer
		headers["Origin"] = "https://www.bilibili.com"
	}
	return headers
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
