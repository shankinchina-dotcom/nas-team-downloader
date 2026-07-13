package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

const wechatResolverLimit = 4 * 1024 * 1024

// isWechatSphURL performs host + path validation so that only genuine
// WeChat Channels share-links are routed to the resolver.
//
//   - channels.weixin.qq.com is exclusively Channels content — always accept.
//   - weixin.qq.com requires exactly a /sph/<id> path. Other paths, including
//     arbitrary ?id= query strings, stay with the generic page parser.
func isWechatSphURL(pageURL *url.URL) bool {
	if pageURL == nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(pageURL.Hostname(), "."))
	if host == "channels.weixin.qq.com" {
		return true
	}
	if host == "weixin.qq.com" {
		segments := strings.Split(strings.Trim(pageURL.Path, "/"), "/")
		return len(segments) == 2 && strings.EqualFold(segments[0], "sph") && segments[1] != ""
	}
	return false
}

// wechat resolver response models match the Python sidecar contract.
type wechatResolverResponse struct {
	ExportID string                `json:"exportId"`
	Title    string                `json:"title"`
	Type     string                `json:"type"`
	Media    []wechatResolverMedia `json:"media"`
}

type wechatResolverMedia struct {
	Index       *int   `json:"index"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Suffix      string `json:"suffix"`
	ContentType string `json:"contentType"`
}

func (s *Service) parseWechatWithFallback(ctx context.Context, pageURL *url.URL) ([]Resource, error) {
	if s.wechatResolverURL == "" {
		return nil, &ParseError{Code: ErrorResolverUnavailable}
	}
	return s.resolveWechat(ctx, pageURL.String())
}

func (s *Service) resolveWechat(ctx context.Context, rawURL string) ([]Resource, error) {
	for attempt := 0; attempt < 3; attempt++ {
		status, body, err := s.requestWechatJSON(ctx, http.MethodPost, "/wechat/resolve", map[string]string{"url": rawURL})
		if err != nil {
			if (!retryableResolverStatus(status) && !retryableResolverRequestError(err)) || attempt == 2 {
				return nil, &ParseError{Code: ErrorResolverUnavailable}
			}
			continue
		}
		if status < http.StatusOK || status >= http.StatusMultipleChoices {
			if code := allowedResolverErrorCode(body); code != "" {
				return nil, &ParseError{Code: code}
			}
			if !retryableResolverStatus(status) || attempt == 2 {
				return nil, &ParseError{Code: ErrorResolverUnavailable}
			}
			continue
		}

		var resolved wechatResolverResponse
		if err := json.Unmarshal(body, &resolved); err != nil {
			return nil, &ParseError{Code: ErrorResolverUnavailable}
		}
		resources, ok := s.wechatResources(resolved)
		if !ok {
			return nil, &ParseError{Code: ErrorDetailUnavailable}
		}
		return resources, nil
	}
	return nil, &ParseError{Code: ErrorResolverUnavailable}
}

func (s *Service) wechatResources(resolved wechatResolverResponse) ([]Resource, bool) {
	resolved.Type = strings.ToLower(strings.TrimSpace(resolved.Type))
	if resolved.Type != "video" {
		return nil, false
	}
	if len(resolved.Media) != 1 {
		return nil, false
	}

	media := resolved.Media[0]
	if media.Index == nil || *media.Index < 0 {
		return nil, false
	}
	mediaType := strings.ToLower(strings.TrimSpace(media.Type))
	if mediaType != "video" {
		return nil, false
	}

	mediaURL := strings.TrimSpace(media.URL)
	if mediaURL == "" {
		return nil, false
	}
	parsed, err := url.Parse(mediaURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, false
	}

	title := firstNonEmpty(strings.TrimSpace(resolved.Title), strings.TrimSpace(media.Title), "wechat_video")
	headers := map[string]string{
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36",
		"Referer":    "https://channels.weixin.qq.com/",
		"Accept":     "*/*",
	}

	return []Resource{{
		Platform:    "wechat",
		Type:        "video",
		URL:         mediaURL,
		Title:       title,
		Suffix:      ".mp4",
		ContentType: "video/mp4",
		Headers:     headers,
	}}, true
}

// requestWechatJSON mirrors requestResolverJSON but uses s.wechatResolverURL.
func (s *Service) requestWechatJSON(ctx context.Context, method, endpointPath string, payload any) (int, []byte, error) {
	endpoint, err := s.wechatResolverEndpoint(endpointPath)
	if err != nil {
		return 0, nil, err
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.resolverClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || (mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
		return resp.StatusCode, nil, errors.New("resolver returned non-JSON response")
	}
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, wechatResolverLimit+1))
	if err != nil {
		return resp.StatusCode, nil, &url.Error{Op: "read", URL: endpoint, Err: err}
	}
	if len(responseBody) > wechatResolverLimit {
		return resp.StatusCode, nil, errors.New("resolver response exceeds 4 MiB")
	}
	return resp.StatusCode, responseBody, nil
}

func (s *Service) wechatResolverEndpoint(endpointPath string) (string, error) {
	base, err := url.Parse(s.wechatResolverURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.User != nil {
		return "", errors.New("invalid wechat resolver URL")
	}
	base.RawQuery = ""
	base.Fragment = ""
	base.RawPath = ""
	base.Path = strings.TrimRight(base.Path, "/") + endpointPath
	return base.String(), nil
}

func extractWechatExportID(pageURL *url.URL) (string, bool) {
	if pageURL == nil {
		return "", false
	}
	segments := strings.Split(strings.Trim(pageURL.Path, "/"), "/")
	for i, seg := range segments {
		if strings.EqualFold(seg, "sph") && i+1 < len(segments) && segments[i+1] != "" {
			return segments[i+1], true
		}
	}
	if id := pageURL.Query().Get("id"); id != "" {
		return id, true
	}
	return "", false
}
