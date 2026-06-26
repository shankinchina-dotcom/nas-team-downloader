package parser

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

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
	Platform    string `json:"platform"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Suffix      string `json:"suffix"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

type Service struct {
	rules  RuleProvider
	client *http.Client
}

func NewService(rules RuleProvider) *Service {
	return &Service{
		rules: rules,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (s *Service) Parse(ctx context.Context, rawLinks []string) ([]Resource, error) {
	rules, err := s.rules.Current(ctx)
	if err != nil {
		return nil, err
	}
	var resources []Resource
	seen := map[string]bool{}
	for _, raw := range rawLinks {
		link := strings.TrimSpace(raw)
		if link == "" {
			continue
		}
		parsed, err := url.Parse(link)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			continue
		}
		if direct, ok := directResource(link, "direct"); ok {
			if !seen[direct.URL] {
				seen[direct.URL] = true
				resources = append(resources, direct)
			}
			continue
		}
		pageResources, err := s.parsePage(ctx, parsed, rules)
		if err != nil {
			platform := detectPlatform(parsed.Host, rules)
			candidate := Resource{Platform: platform, Type: "page", URL: link, Title: parsed.Host, Suffix: "", ContentType: "text/html"}
			if !seen[candidate.URL] {
				seen[candidate.URL] = true
				resources = append(resources, candidate)
			}
			continue
		}
		for _, item := range pageResources {
			if !seen[item.URL] {
				seen[item.URL] = true
				resources = append(resources, item)
			}
		}
	}
	if len(resources) == 0 {
		return nil, errors.New("no supported resources found")
	}
	return resources, nil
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
