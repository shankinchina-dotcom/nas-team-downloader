package parser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

const (
	xhsHTMLLimit      = 4 * 1024 * 1024
	xhsStateJSONLimit = 2 * 1024 * 1024
	xhsReferer        = "https://www.xiaohongshu.com/"
	xhsUserAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.0.0 Safari/537.36"
)

var (
	xhsScriptPattern = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script\s*>`)
	// Common note IDs are 24 hex chars; accept a slightly broader alphanumeric form
	// so fixture and real short-form IDs still parse.
	xhsNoteIDPattern = regexp.MustCompile(`(?i)^[0-9a-z]{8,64}$`)
	xhsUserIDPattern = regexp.MustCompile(`(?i)^[0-9a-z]{8,64}$`)
	xhsImageTypes    = map[string]string{
		".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
		".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif",
	}
	xhsStateMarkers = []string{
		"window.__INITIAL_STATE__",
		"window.__INITIAL_SSR_STATE__",
		"__INITIAL_STATE__",
	}
)

type xhsNotePayload struct {
	NoteID    string
	Title     string
	Desc      string
	Type      string
	ImageList []xhsImage
	Video     xhsVideo
}

type xhsImage struct {
	URLDefault string         `json:"urlDefault"`
	URLPre     string         `json:"urlPre"`
	URL        string         `json:"url"`
	InfoList   []xhsImageInfo `json:"infoList"`
}

type xhsImageInfo struct {
	URL        string `json:"url"`
	ImageScene string `json:"imageScene"`
}

type xhsVideo struct {
	URL      string          `json:"url"`
	Consumer *xhsConsumer    `json:"consumer"`
	Media    *xhsVideoMedia  `json:"media"`
	Stream   *xhsVideoStream `json:"stream"`
}

type xhsConsumer struct {
	OriginVideoKey string `json:"originVideoKey"`
}

type xhsVideoMedia struct {
	Stream *xhsVideoStream `json:"stream"`
	Video  *xhsVideoNested `json:"video"`
}

type xhsVideoNested struct {
	Stream *xhsVideoStream `json:"stream"`
}

type xhsVideoStream struct {
	H264 []xhsStreamItem `json:"h264"`
	H265 []xhsStreamItem `json:"h265"`
	AV1  []xhsStreamItem `json:"av1"`
	H266 []xhsStreamItem `json:"h266"`
}

type xhsStreamItem struct {
	MasterURL  string   `json:"masterUrl"`
	BackupURLs []string `json:"backupUrls"`
}

func isXhsURL(pageURL *url.URL) bool {
	if pageURL == nil {
		return false
	}
	scheme := strings.ToLower(pageURL.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if !isXhsHost(pageURL.Hostname()) {
		return false
	}
	// Short links: any non-empty path under xhslink.com is acceptable.
	if isXhsShortHost(pageURL.Hostname()) {
		return strings.Trim(pageURL.Path, "/") != ""
	}
	_, ok := extractXhsNoteID(pageURL)
	return ok
}

func isXhsHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "xiaohongshu.com" || strings.HasSuffix(host, ".xiaohongshu.com") ||
		isXhsShortHost(host)
}

func isXhsShortHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "xhslink.com" || strings.HasSuffix(host, ".xhslink.com")
}

func extractXhsNoteID(pageURL *url.URL) (string, bool) {
	if pageURL == nil {
		return "", false
	}
	segments := strings.Split(strings.Trim(pageURL.Path, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return "", false
	}

	// /explore/{noteId}
	if len(segments) >= 2 && strings.EqualFold(segments[0], "explore") && isXhsNoteID(segments[1]) {
		return segments[1], true
	}
	// /discovery/item/{noteId}
	if len(segments) >= 3 && strings.EqualFold(segments[0], "discovery") &&
		strings.EqualFold(segments[1], "item") && isXhsNoteID(segments[2]) {
		return segments[2], true
	}
	// /user/profile/{userId}/{noteId}
	if len(segments) >= 4 && strings.EqualFold(segments[0], "user") &&
		strings.EqualFold(segments[1], "profile") && isXhsUserID(segments[2]) && isXhsNoteID(segments[3]) {
		return segments[3], true
	}
	return "", false
}

func isXhsNoteID(value string) bool {
	return xhsNoteIDPattern.MatchString(value)
}

func isXhsUserID(value string) bool {
	return xhsUserIDPattern.MatchString(value)
}

func (s *Service) parseXhs(ctx context.Context, pageURL *url.URL) ([]Resource, error) {
	if pageURL == nil || !isXhsHost(pageURL.Hostname()) {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}
	scheme := strings.ToLower(pageURL.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}
	// Short links may omit note id until after redirect; non-short XHS hosts
	// without an extractable note id (home/search/empty explore) fail fast.
	if isXhsShortHost(pageURL.Hostname()) {
		if strings.Trim(pageURL.Path, "/") == "" {
			return nil, &ParseError{Code: ErrorDetailUnavailable}
		}
	} else if _, ok := extractXhsNoteID(pageURL); !ok {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}

	client := *s.client
	if client.Timeout <= 0 || client.Timeout > 15*time.Second {
		client.Timeout = 15 * time.Second
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("xhs redirect limit exceeded")
		}
		if !isXhsHost(req.URL.Hostname()) {
			return errors.New("xhs redirect target is not allowed")
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL.String(), nil)
	if err != nil {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}
	for key, value := range xhsHeaders() {
		req.Header.Set(key, value)
	}
	if cookie := strings.TrimSpace(s.xhsCookie); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		// Redirect policy failures and network errors map to detail unavailable
		// unless the body indicates a harder rejection (handled via status below).
		if isXhsRedirectPolicyError(err) {
			return nil, &ParseError{Code: ErrorUpstreamRejected}
		}
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized ||
		resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 451 {
		return nil, &ParseError{Code: ErrorUpstreamRejected}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}

	finalURL := pageURL
	if resp.Request != nil && resp.Request.URL != nil && isXhsHost(resp.Request.URL.Hostname()) {
		finalURL = resp.Request.URL
	}
	if !isXhsHost(finalURL.Hostname()) {
		return nil, &ParseError{Code: ErrorUpstreamRejected}
	}

	body, err := readXhsHTML(resp.Body)
	if err != nil {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}

	if isXhsNoteAccessBlocked(body, finalURL) {
		return nil, &ParseError{Code: ErrorCookieRequired}
	}

	noteID, ok := extractXhsNoteID(finalURL)
	if !ok {
		// Short link may land on a page without note path; still try state payload.
		noteID = ""
	}

	note, err := extractXhsNote(body, noteID)
	if err != nil {
		if isXhsNoteAccessBlocked(body, finalURL) {
			return nil, &ParseError{Code: ErrorCookieRequired}
		}
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}
	return xhsResources(note)
}

func isXhsRedirectPolicyError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "xhs redirect") || strings.Contains(msg, "redirect target is not allowed")
}

func readXhsHTML(reader io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, xhsHTMLLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read xhs page: %w", err)
	}
	if len(body) > xhsHTMLLimit {
		return nil, errors.New("xhs page exceeds 4 MiB")
	}
	return body, nil
}

func isXhsLoginWall(body []byte, pageURL *url.URL) bool {
	if pageURL != nil {
		lowerPath := strings.ToLower(pageURL.Path)
		if strings.Contains(lowerPath, "/login") || strings.Contains(lowerPath, "/signin") {
			return true
		}
	}
	lower := strings.ToLower(string(body))
	hasLoginHint := strings.Contains(lower, "login-container") ||
		strings.Contains(lower, "请先登录") ||
		strings.Contains(lower, "\"login\"") && strings.Contains(lower, "qrcode") ||
		strings.Contains(lower, "needlogin") ||
		strings.Contains(lower, "need_login")
	hasNoteState := strings.Contains(string(body), "noteDetailMap") ||
		strings.Contains(string(body), "\"noteId\"") ||
		strings.Contains(string(body), "\"note_id\"")
	return hasLoginHint && !hasNoteState
}

// isXhsNoteAccessBlocked covers login walls and anonymous anti-bot note 404s
// (error_code 300031 / 「当前笔记暂时无法浏览」) that require a Web Cookie.
func isXhsNoteAccessBlocked(body []byte, pageURL *url.URL) bool {
	if isXhsLoginWall(body, pageURL) {
		return true
	}
	if pageURL != nil {
		lowerPath := strings.ToLower(pageURL.Path)
		if strings.HasPrefix(lowerPath, "/404") || strings.Contains(lowerPath, "/404/") {
			return true
		}
	}
	text := string(body)
	if strings.Contains(text, "300031") ||
		strings.Contains(text, "暂时无法浏览") ||
		strings.Contains(text, "页面不见了") {
		return true
	}
	return false
}

const maxXhsCookieFileBytes = 64 * 1024

// LoadXhsCookie loads optional Web Cookie for XHS SSR. Prefers cookieFile path;
// falls back to envCookie. Empty means not configured. Never returns secret in error text.
func LoadXhsCookie(cookieFile, envCookie string) (string, error) {
	cookieFile = strings.TrimSpace(cookieFile)
	if cookieFile == "" {
		return strings.TrimSpace(envCookie), nil
	}
	raw, err := os.ReadFile(cookieFile)
	if err != nil {
		if os.IsNotExist(err) {
			return strings.TrimSpace(envCookie), nil
		}
		return "", errors.New("unable to read xhs cookie file")
	}
	if len(raw) > maxXhsCookieFileBytes {
		return "", errors.New("xhs cookie file too large")
	}
	cookie := string(raw)
	if strings.HasSuffix(cookie, "\r\n") {
		cookie = cookie[:len(cookie)-2]
	} else if strings.HasSuffix(cookie, "\n") {
		cookie = cookie[:len(cookie)-1]
	}
	if strings.ContainsAny(cookie, "\r\n") {
		return "", errors.New("invalid xhs cookie file")
	}
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return strings.TrimSpace(envCookie), nil
	}
	return cookie, nil
}

func extractXhsNote(body []byte, expectedNoteID string) (xhsNotePayload, error) {
	for _, match := range xhsScriptPattern.FindAllSubmatch(body, -1) {
		if len(match) < 2 {
			continue
		}
		script := string(match[1])
		for _, marker := range xhsStateMarkers {
			for searchFrom := 0; searchFrom < len(script); {
				markerOffset := strings.Index(script[searchFrom:], marker)
				if markerOffset < 0 {
					break
				}
				markerEnd := searchFrom + markerOffset + len(marker)
				searchFrom = markerEnd
				assignment := strings.TrimSpace(script[markerEnd:])
				// Accept optional assignment operator and surrounding whitespace.
				if strings.HasPrefix(assignment, "=") {
					assignment = strings.TrimSpace(strings.TrimPrefix(assignment, "="))
				}
				payload, ok := decodeXhsStateJSON(assignment)
				if !ok {
					continue
				}
				if note, ok := findXhsNoteInState(payload, expectedNoteID); ok {
					return note, nil
				}
			}
		}
	}

	// Fallback: whole-body search for markers outside <script> (some fixtures/SSR variants).
	html := string(body)
	for _, marker := range xhsStateMarkers {
		for searchFrom := 0; searchFrom < len(html); {
			markerOffset := strings.Index(html[searchFrom:], marker)
			if markerOffset < 0 {
				break
			}
			markerEnd := searchFrom + markerOffset + len(marker)
			searchFrom = markerEnd
			assignment := strings.TrimSpace(html[markerEnd:])
			if strings.HasPrefix(assignment, "=") {
				assignment = strings.TrimSpace(strings.TrimPrefix(assignment, "="))
			}
			payload, ok := decodeXhsStateJSON(assignment)
			if !ok {
				continue
			}
			if note, ok := findXhsNoteInState(payload, expectedNoteID); ok {
				return note, nil
			}
		}
	}
	return xhsNotePayload{}, errors.New("xhs note state not found")
}

func decodeXhsStateJSON(assignment string) (map[string]json.RawMessage, bool) {
	assignment = strings.TrimSpace(assignment)
	if assignment == "" {
		return nil, false
	}
	// Cap decode size to the first 2 MiB of the assignment prefix.
	if len(assignment) > xhsStateJSONLimit {
		assignment = assignment[:xhsStateJSONLimit]
	}
	// XHS embeds JS object literals; normalize common non-JSON tokens.
	cleaned := sanitizeXhsStateJSON(assignment)
	dec := json.NewDecoder(strings.NewReader(cleaned))
	var payload map[string]json.RawMessage
	if err := dec.Decode(&payload); err != nil {
		return nil, false
	}
	return payload, true
}

func sanitizeXhsStateJSON(raw string) string {
	// Replace bare undefined which appears in XHS SSR dumps.
	// Keep it simple: only token-level undefined, not string contents (good enough for fixtures).
	replacer := strings.NewReplacer(
		":undefined", ":null",
		": undefined", ": null",
		",undefined", ",null",
		", undefined", ", null",
		"[undefined", "[null",
		"[ undefined", "[ null",
	)
	return replacer.Replace(raw)
}

func findXhsNoteInState(state map[string]json.RawMessage, expectedNoteID string) (xhsNotePayload, bool) {
	// Prefer note.noteDetailMap[id].note
	if rawNote, ok := state["note"]; ok {
		if note, ok := parseXhsNoteContainer(rawNote, expectedNoteID); ok {
			return note, true
		}
	}
	// Some dumps put noteDetailMap at top level.
	if rawMap, ok := state["noteDetailMap"]; ok {
		if note, ok := parseXhsNoteDetailMap(rawMap, expectedNoteID); ok {
			return note, true
		}
	}
	// Walk one level of nested objects for flexibility.
	for _, raw := range state {
		var nested map[string]json.RawMessage
		if json.Unmarshal(raw, &nested) != nil {
			continue
		}
		if rawMap, ok := nested["noteDetailMap"]; ok {
			if note, ok := parseXhsNoteDetailMap(rawMap, expectedNoteID); ok {
				return note, true
			}
		}
		if rawNote, ok := nested["note"]; ok {
			if note, ok := parseXhsNoteContainer(rawNote, expectedNoteID); ok {
				return note, true
			}
		}
	}
	return xhsNotePayload{}, false
}

func parseXhsNoteContainer(raw json.RawMessage, expectedNoteID string) (xhsNotePayload, bool) {
	var container struct {
		NoteDetailMap json.RawMessage `json:"noteDetailMap"`
	}
	if json.Unmarshal(raw, &container) != nil {
		return xhsNotePayload{}, false
	}
	if len(container.NoteDetailMap) == 0 {
		return xhsNotePayload{}, false
	}
	return parseXhsNoteDetailMap(container.NoteDetailMap, expectedNoteID)
}

func parseXhsNoteDetailMap(raw json.RawMessage, expectedNoteID string) (xhsNotePayload, bool) {
	var detailMap map[string]json.RawMessage
	if json.Unmarshal(raw, &detailMap) != nil || len(detailMap) == 0 {
		return xhsNotePayload{}, false
	}

	// Without an expected note id, only accept a single-entry map to avoid
	// arbitrarily picking the first of multiple notes.
	if expectedNoteID == "" {
		if len(detailMap) != 1 {
			return xhsNotePayload{}, false
		}
		for key, entryRaw := range detailMap {
			if note, ok := parseXhsNoteEntry(entryRaw, key); ok {
				return note, true
			}
		}
		return xhsNotePayload{}, false
	}

	tryKeys := make([]string, 0, len(detailMap)+1)
	tryKeys = append(tryKeys, expectedNoteID)
	for key := range detailMap {
		if key != expectedNoteID {
			tryKeys = append(tryKeys, key)
		}
	}

	for _, key := range tryKeys {
		entryRaw, ok := detailMap[key]
		if !ok {
			continue
		}
		if note, ok := parseXhsNoteEntry(entryRaw, key); ok {
			if note.NoteID == expectedNoteID || note.NoteID == key {
				return note, true
			}
		}
	}
	return xhsNotePayload{}, false
}

func parseXhsNoteEntry(raw json.RawMessage, fallbackID string) (xhsNotePayload, bool) {
	var entry struct {
		Note json.RawMessage `json:"note"`
	}
	noteRaw := raw
	if json.Unmarshal(raw, &entry) == nil && len(entry.Note) > 0 {
		noteRaw = entry.Note
	}

	var note struct {
		NoteID    string     `json:"noteId"`
		NoteIDAlt string     `json:"note_id"`
		ID        string     `json:"id"`
		Title     string     `json:"title"`
		Desc      string     `json:"desc"`
		Type      string     `json:"type"`
		ImageList []xhsImage `json:"imageList"`
		Images    []xhsImage `json:"images"`
		Video     xhsVideo   `json:"video"`
	}
	if json.Unmarshal(noteRaw, &note) != nil {
		return xhsNotePayload{}, false
	}

	noteID := firstNonEmpty(note.NoteID, note.NoteIDAlt, note.ID, fallbackID)
	if noteID == "" {
		return xhsNotePayload{}, false
	}
	images := note.ImageList
	if len(images) == 0 {
		images = note.Images
	}
	return xhsNotePayload{
		NoteID:    noteID,
		Title:     note.Title,
		Desc:      note.Desc,
		Type:      strings.ToLower(strings.TrimSpace(note.Type)),
		ImageList: images,
		Video:     note.Video,
	}, true
}

func xhsResources(note xhsNotePayload) ([]Resource, error) {
	title := firstNonEmpty(strings.TrimSpace(note.Title), strings.TrimSpace(note.Desc), note.NoteID, "xhs")

	// Prefer real video streams when present.
	if videoURL := xhsVideoURL(note.Video); videoURL != "" {
		return []Resource{{
			Platform:    "xhs",
			Type:        "video",
			URL:         videoURL,
			Title:       title,
			Suffix:      ".mp4",
			ContentType: "video/mp4",
			Headers:     xhsHeaders(),
		}}, nil
	}

	// Video-typed notes must not fall back to cover images.
	if isXhsVideoType(note.Type) {
		return nil, &ParseError{Code: ErrorDetailUnavailable}
	}

	// Image / normal notes: one resource per image.
	if resources := xhsImageResources(note.ImageList, title); len(resources) > 0 {
		return resources, nil
	}

	return nil, &ParseError{Code: ErrorDetailUnavailable}
}

func isXhsVideoType(noteType string) bool {
	noteType = strings.ToLower(strings.TrimSpace(noteType))
	return noteType == "video" || strings.Contains(noteType, "video")
}

func xhsVideoURL(video xhsVideo) string {
	if candidate := firstHTTPURL([]string{video.URL}); candidate != "" {
		return candidate
	}
	streams := []*xhsVideoStream{video.Stream}
	if video.Media != nil {
		streams = append(streams, video.Media.Stream)
		if video.Media.Video != nil {
			streams = append(streams, video.Media.Video.Stream)
		}
	}
	for _, stream := range streams {
		if stream == nil {
			continue
		}
		for _, items := range [][]xhsStreamItem{stream.H264, stream.H265, stream.AV1, stream.H266} {
			for _, item := range items {
				candidates := append([]string{item.MasterURL}, item.BackupURLs...)
				if candidate := firstHTTPURL(candidates); candidate != "" {
					return candidate
				}
			}
		}
	}
	if video.Consumer != nil {
		key := strings.TrimSpace(video.Consumer.OriginVideoKey)
		if key != "" {
			// Historical CDN prefix used by public XHS video keys.
			if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
				if candidate := firstHTTPURL([]string{key}); candidate != "" {
					return candidate
				}
			} else {
				built := "https://sns-video-bd.xhscdn.com/" + strings.TrimPrefix(key, "/")
				if candidate := firstHTTPURL([]string{built}); candidate != "" {
					return candidate
				}
			}
		}
	}
	return ""
}

func xhsImageResources(images []xhsImage, title string) []Resource {
	resources := make([]Resource, 0, len(images))
	seen := make(map[string]bool)
	for _, image := range images {
		candidate := preferredXhsImageURL(image)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		suffix, contentType := xhsImageType(candidate)
		itemTitle := title
		if len(images) > 1 {
			itemTitle = fmt.Sprintf("%s_%02d", title, len(resources)+1)
		}
		// Each resource gets its own headers map (no shared pointer).
		resources = append(resources, Resource{
			Platform:    "xhs",
			Type:        "image",
			URL:         candidate,
			Title:       itemTitle,
			Suffix:      suffix,
			ContentType: contentType,
			Headers:     xhsHeaders(),
		})
	}
	return resources
}

func preferredXhsImageURL(image xhsImage) string {
	candidates := make([]string, 0, 4+len(image.InfoList))
	// Prefer original / default over preview.
	candidates = append(candidates, image.URLDefault, image.URL, image.URLPre)
	// Prefer WB_DFT / original scenes when present.
	var preferredScenes []string
	var otherScenes []string
	for _, info := range image.InfoList {
		scene := strings.ToUpper(strings.TrimSpace(info.ImageScene))
		if scene == "WB_DFT" || scene == "DEFAULT" || scene == "ORIGIN" || scene == "ORIGN" {
			preferredScenes = append(preferredScenes, info.URL)
		} else {
			otherScenes = append(otherScenes, info.URL)
		}
	}
	candidates = append(candidates, preferredScenes...)
	candidates = append(candidates, otherScenes...)
	return firstHTTPURL(candidates)
}

func xhsImageType(rawURL string) (string, string) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ".jpg", "image/jpeg"
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	// Strip CDN size suffixes like .jpg_ or query-less paths ending with format tokens.
	if idx := strings.Index(ext, "_"); idx > 0 {
		ext = ext[:idx]
	}
	if contentType, ok := xhsImageTypes[ext]; ok {
		return ext, contentType
	}
	// Path may embed format without standard extension (e.g. /format/jpg or !nd_dft_wgth_webp).
	lowerPath := strings.ToLower(parsed.Path)
	switch {
	case strings.Contains(lowerPath, "webp"):
		return ".webp", "image/webp"
	case strings.Contains(lowerPath, "png"):
		return ".png", "image/png"
	case strings.Contains(lowerPath, "gif"):
		return ".gif", "image/gif"
	case strings.Contains(lowerPath, "avif"):
		return ".avif", "image/avif"
	default:
		return ".jpg", "image/jpeg"
	}
}

func xhsHeaders() map[string]string {
	return map[string]string{
		"User-Agent": xhsUserAgent,
		"Referer":    xhsReferer,
		"Accept":     "*/*",
	}
}
