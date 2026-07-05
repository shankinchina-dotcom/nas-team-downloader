package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	douyinHTMLLimit = 4 * 1024 * 1024
	douyinReferer   = "https://www.douyin.com/"
	douyinUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148"
)

var (
	douyinScriptPattern   = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script\s*>`)
	douyinRevisionPattern = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)
	douyinImageTypes      = map[string]string{
		".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
		".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif",
	}
	douyinImageSuffixes = map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp",
		"image/gif": ".gif", "image/avif": ".avif",
	}
)

type douyinReference struct {
	ID   string
	Type string
}

type douyinRouterData struct {
	LoaderData map[string]json.RawMessage `json:"loaderData"`
}

type douyinRouteData struct {
	VideoInfoRes douyinVideoInfoRes `json:"videoInfoRes"`
	Page         struct {
		VideoInfoRes douyinVideoInfoRes `json:"videoInfoRes"`
	} `json:"page"`
}

type douyinVideoInfoRes struct {
	ItemList []douyinItem `json:"item_list"`
}

type douyinItem struct {
	AwemeID       string          `json:"aweme_id"`
	AwemeType     int             `json:"aweme_type"`
	Description   string          `json:"desc"`
	Video         douyinVideo     `json:"video"`
	Images        []douyinImage   `json:"images"`
	ImageList     []douyinImage   `json:"image_list"`
	ImagePostInfo douyinImagePost `json:"image_post_info"`
}

type douyinVideo struct {
	BitRate      []douyinBitRate `json:"bit_rate"`
	PlayAddrH264 douyinURLList   `json:"play_addr_h264"`
	PlayAddrH265 douyinURLList   `json:"play_addr_265"`
	PlayAddrH256 douyinURLList   `json:"play_addr_256"`
	PlayAddr     douyinURLList   `json:"play_addr"`
	DownloadAddr douyinURLList   `json:"download_addr"`
}

type douyinBitRate struct {
	BitRate  int64         `json:"bit_rate"`
	PlayAddr douyinURLList `json:"play_addr"`
}

type douyinURLList struct {
	URLList []string `json:"url_list"`
}

type douyinImage struct {
	URLList         []string      `json:"url_list"`
	DownloadURLList []string      `json:"download_url_list"`
	DisplayImage    douyinURLList `json:"display_image"`
	OriginalImage   douyinURLList `json:"original_image"`
}

type douyinImagePost struct {
	Images    []douyinImage `json:"images"`
	ImageList []douyinImage `json:"image_list"`
}

type douyinResolverResponse struct {
	AwemeID string                `json:"awemeId"`
	Title   string                `json:"title"`
	Type    string                `json:"type"`
	Media   []douyinResolverMedia `json:"media"`
}

type douyinResolverMedia struct {
	Index       *int   `json:"index"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Suffix      string `json:"suffix"`
	ContentType string `json:"contentType"`
}

func (s *Service) parseDouyin(ctx context.Context, pageURL *url.URL) ([]Resource, error) {
	if !isDouyinPageURL(pageURL) {
		return nil, errors.New("invalid Douyin share page URL")
	}
	requestURL := douyinSSRPageURL(pageURL)
	client := *s.client
	if client.Timeout <= 0 || client.Timeout > 15*time.Second {
		client.Timeout = 15 * time.Second
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("douyin redirect limit exceeded")
		}
		if !isDouyinPageURL(req.URL) {
			return errors.New("Douyin redirect target is not allowed")
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, err
	}
	for key, value := range douyinHeaders() {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request Douyin share page: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Douyin share page returned status %d", resp.StatusCode)
	}

	finalURL := requestURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
	}
	if !isDouyinPageURL(finalURL) {
		return nil, errors.New("invalid final Douyin share page URL")
	}
	reference, ok := extractDouyinReference(finalURL)
	if !ok {
		return nil, errors.New("Douyin work reference not found")
	}
	body, err := readDouyinHTML(resp.Body)
	if err != nil {
		return nil, err
	}
	item, err := extractDouyinItem(body, reference.ID)
	if err != nil {
		return nil, err
	}
	return s.douyinSSRResources(item)
}

func douyinSSRPageURL(pageURL *url.URL) *url.URL {
	if pageURL == nil {
		return pageURL
	}
	reference, ok := extractDouyinReference(pageURL)
	host := strings.ToLower(strings.TrimSuffix(pageURL.Hostname(), "."))
	segments := strings.Split(strings.Trim(pageURL.Path, "/"), "/")
	isDirectWorkPath := len(segments) >= 2 && strings.EqualFold(segments[0], reference.Type) && segments[1] == reference.ID
	if !ok || !isDirectWorkPath || (host != "douyin.com" && !strings.HasSuffix(host, ".douyin.com")) {
		return pageURL
	}
	target := *pageURL
	target.Scheme = "https"
	target.Host = "www.iesdouyin.com"
	target.Path = "/share/" + reference.Type + "/" + reference.ID + "/"
	target.RawPath = ""
	target.RawQuery = ""
	target.Fragment = ""
	return &target
}

func (s *Service) parseDouyinWithFallback(ctx context.Context, pageURL *url.URL) ([]Resource, error) {
	if s.resolverURL == "" {
		resources, err := s.parseDouyin(ctx, pageURL)
		if err != nil {
			return nil, &ParseError{Code: ErrorDetailUnavailable}
		}
		return resources, nil
	}
	return s.resolveDouyin(ctx, pageURL.String())
}

func (s *Service) resolveDouyin(ctx context.Context, rawURL string) ([]Resource, error) {
	for attempt := 0; attempt < 3; attempt++ {
		status, body, err := s.requestResolverJSON(ctx, http.MethodPost, "/resolve", map[string]string{"url": rawURL})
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

		var resolved douyinResolverResponse
		if err := json.Unmarshal(body, &resolved); err != nil {
			return nil, &ParseError{Code: ErrorResolverUnavailable}
		}
		resources, ok := s.resolverResources(resolved)
		if !ok {
			return nil, &ParseError{Code: ErrorDetailUnavailable}
		}
		return resources, nil
	}
	return nil, &ParseError{Code: ErrorResolverUnavailable}
}

func retryableResolverStatus(status int) bool {
	return status == http.StatusTooManyRequests ||
		(status >= http.StatusInternalServerError && status <= 599)
}

func retryableResolverRequestError(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

func (s *Service) douyinSSRResources(item douyinItem) ([]Resource, error) {
	return douyinResources(item)
}

func (s *Service) resolverResources(resolved douyinResolverResponse) ([]Resource, bool) {
	resolved.Type = strings.ToLower(strings.TrimSpace(resolved.Type))
	if !isDigits(resolved.AwemeID) || len(resolved.Media) == 0 {
		return nil, false
	}
	switch resolved.Type {
	case "video":
		if len(resolved.Media) != 1 {
			return nil, false
		}
	case "gallery":
	default:
		return nil, false
	}

	mediaItems := append([]douyinResolverMedia(nil), resolved.Media...)
	seenIndexes := make(map[int]bool, len(mediaItems))
	for _, media := range mediaItems {
		mediaType := strings.ToLower(strings.TrimSpace(media.Type))
		if media.Index == nil || *media.Index < 0 || seenIndexes[*media.Index] ||
			(resolved.Type == "video" && mediaType != "video") ||
			(resolved.Type == "gallery" && mediaType != "image") {
			return nil, false
		}
		seenIndexes[*media.Index] = true
	}
	sort.Slice(mediaItems, func(i, j int) bool {
		return *mediaItems[i].Index < *mediaItems[j].Index
	})

	resources := make([]Resource, 0, len(mediaItems))
	for _, media := range mediaItems {
		resource, ok := s.resolverMediaResource(resolved, media, len(resources))
		if !ok {
			return nil, false
		}
		resources = append(resources, resource)
	}
	return resources, true
}

func allowedResolverErrorCode(body []byte) string {
	var responseError struct {
		Detail string `json:"detail"`
	}
	if json.Unmarshal(body, &responseError) != nil {
		return ""
	}
	switch responseError.Detail {
	case ErrorCookieRequired, ErrorUpstreamRejected, ErrorDetailUnavailable:
		return responseError.Detail
	default:
		return ""
	}
}

func (s *Service) resolverMediaResource(resolved douyinResolverResponse, media douyinResolverMedia, resultIndex int) (Resource, bool) {
	mediaType := strings.ToLower(strings.TrimSpace(media.Type))
	if mediaType != "video" && mediaType != "image" {
		return Resource{}, false
	}
	mediaURL, err := url.Parse(strings.TrimSpace(media.URL))
	if err != nil || media.Index == nil || !s.isResolverMediaURL(mediaURL, resolved.AwemeID, *media.Index) {
		return Resource{}, false
	}

	baseTitle := firstNonEmpty(strings.TrimSpace(resolved.Title), strings.TrimSpace(resolved.AwemeID), "douyin")
	title := strings.TrimSpace(media.Title)
	if title == "" {
		title = baseTitle
		if mediaType == "image" && len(resolved.Media) > 1 {
			title = fmt.Sprintf("%s_%02d", baseTitle, resultIndex+1)
		}
	}
	suffix, contentType := resolverMediaMetadata(mediaType, media.Suffix, media.ContentType)
	return Resource{
		Platform:    "douyin",
		Type:        mediaType,
		URL:         mediaURL.String(),
		Title:       title,
		Suffix:      suffix,
		ContentType: contentType,
	}, true
}

func (s *Service) isResolverMediaURL(mediaURL *url.URL, awemeID string, index int) bool {
	if mediaURL == nil || !isDigits(awemeID) || index < 0 || mediaURL.User != nil || mediaURL.Fragment != "" || mediaURL.RawPath != "" {
		return false
	}
	base, err := url.Parse(s.resolverURL)
	if err != nil || base.User != nil || base.RawPath != "" {
		return false
	}
	if !strings.EqualFold(mediaURL.Scheme, base.Scheme) || !strings.EqualFold(mediaURL.Host, base.Host) {
		return false
	}
	expectedPath := strings.TrimRight(base.Path, "/") + "/media/" + awemeID + "/" + strconv.Itoa(index)
	return mediaURL.Path == expectedPath
}

func resolverMediaMetadata(mediaType, suffix, contentType string) (string, string) {
	suffix = strings.ToLower(strings.TrimSpace(suffix))
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if mediaType == "video" {
		return ".mp4", "video/mp4"
	}
	if canonicalContentType, ok := douyinImageTypes[suffix]; ok {
		return suffix, canonicalContentType
	}
	if canonicalSuffix, ok := douyinImageSuffixes[contentType]; ok {
		return canonicalSuffix, contentType
	}
	return ".jpg", "image/jpeg"
}

func (s *Service) Status(ctx context.Context) ResolverStatus {
	status := ResolverStatus{Configured: s.resolverURL != ""}
	if !status.Configured {
		return status
	}
	responseStatus, body, err := s.requestResolverJSON(ctx, http.MethodGet, "/health", nil)
	if err != nil || responseStatus < http.StatusOK || responseStatus >= http.StatusMultipleChoices {
		return status
	}
	var health struct {
		Status   string `json:"status"`
		Revision string `json:"revision"`
	}
	if json.Unmarshal(body, &health) != nil {
		return status
	}
	health.Revision = strings.TrimSpace(health.Revision)
	if health.Status != "ok" || !isDouyinRevision(health.Revision) {
		return status
	}
	status.Healthy = true
	status.Revision = health.Revision
	return status
}

func (s *Service) CheckUpdate(ctx context.Context) ResolverUpdateStatus {
	result := ResolverUpdateStatus{ResolverStatus: ResolverStatus{Configured: s.resolverURL != ""}}
	if !result.Configured {
		return result
	}
	status, body, err := s.requestResolverJSON(ctx, http.MethodGet, "/upstream-check", nil)
	if err != nil || status < http.StatusOK || status >= http.StatusMultipleChoices {
		result.CheckError = ErrorResolverUnavailable
		return result
	}
	var update struct {
		CurrentRevision string `json:"currentRevision"`
		LatestRevision  string `json:"latestRevision"`
		UpdateAvailable bool   `json:"updateAvailable"`
		CheckError      string `json:"checkError"`
	}
	if json.Unmarshal(body, &update) != nil {
		result.CheckError = ErrorResolverUnavailable
		return result
	}
	update.CurrentRevision = strings.TrimSpace(update.CurrentRevision)
	update.LatestRevision = strings.TrimSpace(update.LatestRevision)
	if !isDouyinRevision(update.CurrentRevision) || (update.LatestRevision != "" && !isDouyinRevision(update.LatestRevision)) {
		result.CheckError = ErrorResolverUnavailable
		return result
	}
	if update.CheckError == "" {
		if update.LatestRevision == "" || update.UpdateAvailable != (update.LatestRevision != update.CurrentRevision) {
			result.CheckError = ErrorResolverUnavailable
			return result
		}
	} else {
		if (update.LatestRevision == "" && update.UpdateAvailable) ||
			(update.LatestRevision != "" && update.UpdateAvailable != (update.LatestRevision != update.CurrentRevision)) {
			result.CheckError = ErrorResolverUnavailable
			return result
		}
	}
	result.Healthy = true
	result.Revision = update.CurrentRevision
	result.LatestRevision = update.LatestRevision
	result.UpdateAvailable = update.UpdateAvailable
	if update.CheckError != "" {
		result.CheckError = "upstream_check_failed"
	}
	return result
}

func isDouyinRevision(revision string) bool {
	return douyinRevisionPattern.MatchString(revision)
}

func (s *Service) requestResolverJSON(ctx context.Context, method, endpointPath string, payload any) (int, []byte, error) {
	endpoint, err := s.resolverEndpoint(endpointPath)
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
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, douyinHTMLLimit+1))
	if err != nil {
		return resp.StatusCode, nil, &url.Error{Op: "read", URL: endpoint, Err: err}
	}
	if len(responseBody) > douyinHTMLLimit {
		return resp.StatusCode, nil, errors.New("resolver response exceeds 4 MiB")
	}
	return resp.StatusCode, responseBody, nil
}

func (s *Service) resolverEndpoint(endpointPath string) (string, error) {
	base, err := url.Parse(s.resolverURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.User != nil {
		return "", errors.New("invalid resolver URL")
	}
	base.RawQuery = ""
	base.Fragment = ""
	base.RawPath = ""
	base.Path = strings.TrimRight(base.Path, "/") + endpointPath
	return base.String(), nil
}

func isDouyinPageURL(pageURL *url.URL) bool {
	if pageURL == nil {
		return false
	}
	scheme := strings.ToLower(pageURL.Scheme)
	return (scheme == "http" || scheme == "https") && isDouyinHost(pageURL.Hostname())
}

func isDouyinHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "douyin.com" || strings.HasSuffix(host, ".douyin.com") ||
		host == "iesdouyin.com" || strings.HasSuffix(host, ".iesdouyin.com")
}

func extractDouyinReference(pageURL *url.URL) (douyinReference, bool) {
	segments := strings.Split(strings.Trim(pageURL.Path, "/"), "/")
	for index := 0; index+1 < len(segments); index++ {
		kind := strings.ToLower(segments[index])
		if kind != "video" && kind != "note" {
			continue
		}
		if isDigits(segments[index+1]) {
			return douyinReference{ID: segments[index+1], Type: kind}, true
		}
	}
	for _, key := range []string{"aweme_id", "modal_id"} {
		if id := pageURL.Query().Get(key); isDigits(id) {
			return douyinReference{ID: id, Type: "video"}, true
		}
	}
	return douyinReference{}, false
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}

func readDouyinHTML(reader io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, douyinHTMLLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read Douyin share page: %w", err)
	}
	if len(body) > douyinHTMLLimit {
		return nil, errors.New("Douyin share page exceeds 4 MiB")
	}
	return body, nil
}

func extractDouyinItem(body []byte, expectedAwemeID string) (douyinItem, error) {
	for _, match := range douyinScriptPattern.FindAllSubmatch(body, -1) {
		if len(match) < 2 {
			continue
		}
		script := strings.TrimSpace(string(match[1]))
		const marker = "window._ROUTER_DATA"
		for searchFrom := 0; searchFrom < len(script); {
			markerOffset := strings.Index(script[searchFrom:], marker)
			if markerOffset < 0 {
				break
			}
			markerEnd := searchFrom + markerOffset + len(marker)
			searchFrom = markerEnd
			assignment := strings.TrimSpace(script[markerEnd:])
			if !strings.HasPrefix(assignment, "=") {
				continue
			}
			payload := strings.TrimSpace(strings.TrimPrefix(assignment, "="))
			var router douyinRouterData
			if err := json.NewDecoder(strings.NewReader(payload)).Decode(&router); err != nil {
				continue
			}
			for _, rawRoute := range router.LoaderData {
				var route douyinRouteData
				if err := json.Unmarshal(rawRoute, &route); err != nil {
					continue
				}
				for _, items := range [][]douyinItem{route.VideoInfoRes.ItemList, route.Page.VideoInfoRes.ItemList} {
					for _, item := range items {
						if item.AwemeID == expectedAwemeID {
							return item, nil
						}
					}
				}
			}
		}
	}
	return douyinItem{}, errors.New("matching Douyin router item not found")
}

func douyinResources(item douyinItem) ([]Resource, error) {
	title := firstNonEmpty(strings.TrimSpace(item.Description), item.AwemeID, "douyin")
	for _, images := range [][]douyinImage{
		item.ImagePostInfo.Images,
		item.ImagePostInfo.ImageList,
		item.Images,
		item.ImageList,
	} {
		if resources := douyinImageResources(images, title); len(resources) > 0 {
			return resources, nil
		}
	}

	videoURL := douyinVideoURL(item.Video)
	if videoURL == "" {
		return nil, errors.New("Douyin media URL not found")
	}
	return []Resource{{
		Platform:    "douyin",
		Type:        "video",
		URL:         videoURL,
		Title:       title,
		Suffix:      ".mp4",
		ContentType: "video/mp4",
		Headers:     douyinHeaders(),
	}}, nil
}

func douyinVideoURL(video douyinVideo) string {
	bitRates := append([]douyinBitRate(nil), video.BitRate...)
	sort.SliceStable(bitRates, func(i, j int) bool {
		return bitRates[i].BitRate > bitRates[j].BitRate
	})
	for _, bitRate := range bitRates {
		if candidate := firstHTTPURL(bitRate.PlayAddr.URLList); candidate != "" {
			return candidate
		}
	}
	for _, address := range []douyinURLList{
		video.PlayAddrH264,
		video.PlayAddrH265,
		video.PlayAddrH256,
		video.PlayAddr,
		video.DownloadAddr,
	} {
		if candidate := firstHTTPURL(address.URLList); candidate != "" {
			return candidate
		}
	}
	return ""
}

func douyinImageResources(images []douyinImage, title string) []Resource {
	resources := make([]Resource, 0, len(images))
	seen := make(map[string]bool)
	for _, image := range images {
		candidate := preferredDouyinImageURL(imageCandidates(image))
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		suffix, contentType := douyinImageType(candidate)
		resources = append(resources, Resource{
			Platform:    "douyin",
			Type:        "image",
			URL:         candidate,
			Title:       fmt.Sprintf("%s_%02d", title, len(resources)+1),
			Suffix:      suffix,
			ContentType: contentType,
			Headers:     douyinHeaders(),
		})
	}
	return resources
}

func preferredDouyinImageURL(candidates []string) string {
	bestURL := ""
	bestScore := int(^uint(0) >> 1)
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		parsed, err := url.Parse(candidate)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}
		score := douyinImageURLScore(parsed)
		if score < bestScore {
			bestURL = parsed.String()
			bestScore = score
		}
	}
	return bestURL
}

func douyinImageURLScore(candidate *url.URL) int {
	score := 0
	lowerPath := strings.ToLower(candidate.Path)
	query := candidate.Query()
	watermark := strings.ToLower(query.Get("watermark"))
	shortWatermark := strings.ToLower(query.Get("wm"))
	if strings.Contains(lowerPath, "watermark") || strings.Contains(lowerPath, "/wm/") ||
		(watermark != "" && watermark != "0" && watermark != "false") ||
		(shortWatermark != "" && shortWatermark != "0" && shortWatermark != "false") {
		score += 2
	}
	format := strings.ToLower(firstNonEmpty(query.Get("format"), query.Get("image_fmt"), query.Get("mime_type")))
	if strings.EqualFold(path.Ext(candidate.Path), ".webp") || strings.Contains(format, "webp") {
		score++
	}
	return score
}

func imageCandidates(image douyinImage) []string {
	candidates := make([]string, 0, len(image.URLList)+len(image.DownloadURLList)+len(image.OriginalImage.URLList)+len(image.DisplayImage.URLList))
	candidates = append(candidates, image.URLList...)
	candidates = append(candidates, image.DownloadURLList...)
	candidates = append(candidates, image.OriginalImage.URLList...)
	candidates = append(candidates, image.DisplayImage.URLList...)
	return candidates
}

func firstHTTPURL(candidates []string) string {
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		parsed, err := url.Parse(candidate)
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
			return parsed.String()
		}
	}
	return ""
}

func douyinImageType(rawURL string) (string, string) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ".jpg", "image/jpeg"
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".jpeg":
		return ".jpeg", "image/jpeg"
	case ".jpg":
		return ".jpg", "image/jpeg"
	case ".png":
		return ".png", "image/png"
	case ".webp":
		return ".webp", "image/webp"
	case ".gif":
		return ".gif", "image/gif"
	case ".avif":
		return ".avif", "image/avif"
	default:
		return ".jpg", "image/jpeg"
	}
}

func douyinHeaders() map[string]string {
	return map[string]string{
		"User-Agent": douyinUserAgent,
		"Referer":    douyinReferer,
		"Accept":     "*/*",
	}
}
