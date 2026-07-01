# 抖音公开作品解析实施计划

> **已废弃：** 本计划基于单 Go 解析器，不包含已确认的双引擎 Sidecar、固定上游版本和反爬降级设计。不得执行；请使用 `docs/superpowers/plans/2026-06-28-douyin-dual-engine.md`。

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 NAS 后端从抖音分享文案或公开链接中解析公开视频和图文资源，并复用现有队列、动态状态和文件库完成下载管理。

**Architecture:** 通用解析入口负责从文本中提取链接并按平台分发；新建独立的 `douyin.go` 负责短链跳转、作品 ID、分享页 JSON、详情接口兜底和资源转换。前端与数据库结构保持不变，继续使用现有 `parser.Resource`、任务轮询和 `douyin` 渠道标签。

**Tech Stack:** Go 1.23 标准库、`net/http`、`encoding/json`、`httptest`、Vue 3、Docker Compose。

---

## 文件结构

- 新建 `backend/internal/parser/douyin.go`：抖音 HTTP 请求、JSON 模型、视频/图文资源转换。
- 新建 `backend/internal/parser/douyin_test.go`：短链、分享页视频、图文和接口兜底测试。
- 修改 `backend/internal/parser/parser.go`：分享文案链接提取、抖音平台分发、抖音失败时不生成页面任务。
- 修改 `backend/internal/parser/parser_test.go`：通用输入提取和分发回归测试。
- 修改 `docs/PROJECT_STATE.md`：记录实现状态、验收状态和下一步。
- 修改 `docs/DEVELOPMENT_LOG.md`：记录 TDD 证据、真实样例和浏览器按钮验收。

不修改数据库 schema、HTTP API 路由和前端页面结构。

### Task 1: 从完整分享文案提取链接

**Files:**
- Modify: `backend/internal/parser/parser_test.go`
- Modify: `backend/internal/parser/parser.go`

- [ ] **Step 1: 写入失败测试**

在 `parser_test.go` 增加：

```go
func TestExtractInputLinksFromShareText(t *testing.T) {
	input := "1.28 是老鼠就应该藏着 https://v.douyin.com/FtEtnpSrLic/ 复制此链接，打开抖音搜索"
	got := extractInputLinks(input)
	if len(got) != 1 || got[0] != "https://v.douyin.com/FtEtnpSrLic/" {
		t.Fatalf("unexpected links: %#v", got)
	}
}

func TestExtractInputLinksKeepsBareDomain(t *testing.T) {
	got := extractInputLinks("bilibili.com/video/BV1s9Ey6SE7i")
	if len(got) != 1 || got[0] != "https://bilibili.com/video/BV1s9Ey6SE7i" {
		t.Fatalf("unexpected links: %#v", got)
	}
}
```

- [ ] **Step 2: 运行测试并确认红灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -run TestExtractInputLinks -v
```

Expected: FAIL，提示 `undefined: extractInputLinks`。

- [ ] **Step 3: 实现最小输入提取**

在 `parser.go` 增加：

```go
var httpLinkPattern = regexp.MustCompile(`https?://[^\s<>"'，。！？；]+`)

func extractInputLinks(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if matches := httpLinkPattern.FindAllString(raw, -1); len(matches) > 0 {
		return matches
	}
	if normalized := normalizeLink(raw); normalized != raw || strings.HasPrefix(raw, "//") {
		return []string{normalized}
	}
	return []string{raw}
}
```

将 `Parse` 的单层输入循环改为遍历 `extractInputLinks(raw)`，后续 URL 校验、直链识别和平台分发保持原行为。

- [ ] **Step 4: 运行解析器测试并确认绿灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -v
```

Expected: PASS，已有直链、网页和 B 站测试不回归。

- [ ] **Step 5: 提交检查点（仅在老板明确授权 Git 提交后执行）**

```bash
git add backend/internal/parser/parser.go backend/internal/parser/parser_test.go
git commit -m "feat: extract links from shared text"
```

### Task 2: 解析抖音短链和公开视频

**Files:**
- Create: `backend/internal/parser/douyin.go`
- Create: `backend/internal/parser/douyin_test.go`
- Modify: `backend/internal/parser/parser.go`

- [ ] **Step 1: 写入短链和视频失败测试**

在 `douyin_test.go` 建立 `httptest.Server`：

```go
func TestResolveDouyinURLFollowsRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/share/video/7656266840415001957/", http.StatusFound)
	}))
	defer server.Close()

	svc := NewService(stubRules{})
	resolved, err := svc.resolveDouyinURL(context.Background(), server.URL+"/short")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.HasSuffix(resolved, "/share/video/7656266840415001957/") {
		t.Fatalf("unexpected resolved URL: %s", resolved)
	}
}

func TestParseDouyinVideoFromRouterData(t *testing.T) {
	server := newDouyinTestServer(t, `{"loaderData":{"video_(id)/page":{"videoInfoRes":{"item_list":[{"aweme_id":"7656266840415001957","desc":"翻坛伐庙","video":{"bit_rate":[{"bit_rate":958000,"play_addr":{"url_list":["https://aweme.example.com/aweme/v1/playwm/?video_id=demo"]}}]}}]}}}}`)
	defer server.Close()

	svc := NewService(stubRules{})
	svc.douyinShareBase = server.URL
	resources, err := svc.parseDouyin(context.Background(), mustURLForTest(t, "https://www.douyin.com/video/7656266840415001957"))
	if err != nil {
		t.Fatalf("parse douyin: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected one resource, got %+v", resources)
	}
	got := resources[0]
	if got.Platform != "douyin" || got.Type != "video" || got.Title != "翻坛伐庙" {
		t.Fatalf("unexpected resource: %+v", got)
	}
	if !strings.Contains(got.URL, "/aweme/v1/play/") || strings.Contains(got.URL, "playwm") {
		t.Fatalf("watermarked URL was not converted: %s", got.URL)
	}
	if got.Headers["Referer"] == "" || got.Headers["User-Agent"] == "" {
		t.Fatalf("missing headers: %+v", got.Headers)
	}
}
```

辅助函数 `newDouyinTestServer` 返回包含 `<script>window._ROUTER_DATA = ...</script>` 的 HTML；`mustURLForTest` 负责测试 URL 解析。

- [ ] **Step 2: 运行测试并确认红灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -run 'TestResolveDouyinURL|TestParseDouyinVideo' -v
```

Expected: FAIL，提示缺少 `resolveDouyinURL`、`parseDouyin` 或 `douyinShareBase`。

- [ ] **Step 3: 建立抖音模型和服务配置**

在 `parser.go` 的 `Service` 增加：

```go
douyinShareBase     string
douyinDetailAPIBase string
```

在 `NewService` 设置：

```go
douyinShareBase:     "https://www.iesdouyin.com",
douyinDetailAPIBase: "https://www.iesdouyin.com",
```

在 `douyin.go` 定义最小 JSON 模型：

```go
type douyinURLList struct {
	URLList []string `json:"url_list"`
}

type douyinBitRate struct {
	BitRate  int64         `json:"bit_rate"`
	PlayAddr douyinURLList `json:"play_addr"`
}

type douyinAweme struct {
	AwemeID string `json:"aweme_id"`
	Desc    string `json:"desc"`
	Video   struct {
		BitRate  []douyinBitRate `json:"bit_rate"`
		PlayAddr douyinURLList   `json:"play_addr"`
	} `json:"video"`
	Images []douyinURLList `json:"images"`
}

type douyinRouterData struct {
	LoaderData map[string]struct {
		VideoInfoRes struct {
			ItemList []douyinAweme `json:"item_list"`
		} `json:"videoInfoRes"`
	} `json:"loaderData"`
}

type douyinWorkRef struct {
	ID   string
	Kind string
}
```

- [ ] **Step 4: 实现短链、作品 ID 和分享页视频解析**

在 `douyin.go` 实现以下边界：

```go
func (s *Service) resolveDouyinURL(ctx context.Context, rawURL string) (string, error)
func extractDouyinWorkRef(pageURL *url.URL) (douyinWorkRef, bool)
func (s *Service) parseDouyin(ctx context.Context, pageURL *url.URL) ([]Resource, error)
func (s *Service) fetchDouyinShareAweme(ctx context.Context, work douyinWorkRef) (douyinAweme, error)
func resourcesFromDouyinAweme(aweme douyinAweme, referer string) ([]Resource, error)
func douyinHeaders(referer string) map[string]string
```

实现要求：

```go
func watermarkFreeDouyinURL(raw string) string {
	return strings.Replace(raw, "/aweme/v1/playwm/", "/aweme/v1/play/", 1)
}
```

- 跳转最大 5 次，超出返回 `douyin redirect limit exceeded`。
- `extractDouyinWorkRef` 从 `/video/`、`/share/video/`、`/note/`、`/share/note/` 提取 ID 和 `video` / `note` 类型；只有查询参数时默认使用 `video`，分享页失败后由详情接口兜底。
- `fetchDouyinShareAweme` 根据 `Kind` 请求 `/share/video/{id}/` 或 `/share/note/{id}/`。
- HTML 最多读取 4 MiB。
- 使用正则定位 `window._ROUTER_DATA = ` 到后续 `</script>`，再用 `json.Decoder` 解析。
- 遍历 `LoaderData`，返回第一个非空 `VideoInfoRes.ItemList`。
- 视频按 `BitRate` 从高到低选择第一个非空 URL；没有码率地址时使用 `Video.PlayAddr.URLList`。
- 视频资源固定 `.mp4` 和 `video/mp4`。

- [ ] **Step 5: 在通用入口分发抖音**

在 `Parse` 中缓存平台检测结果，并在 B 站分支之后加入：

```go
if platform == "douyin" {
	items, err := s.parseDouyin(ctx, parsed)
	if err != nil {
		continue
	}
	appendUniqueResources(&resources, seen, items)
	continue
}
```

抽取 `appendUniqueResources` 仅用于消除现有三处相同的 URL 去重代码；不要改变其他平台行为。抖音失败时直接跳过，最终无资源则返回 `no supported resources found`，不得生成 `page` 任务。

- [ ] **Step 6: 运行测试并确认绿灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -v
```

Expected: PASS。

- [ ] **Step 7: 提交检查点（仅在老板明确授权 Git 提交后执行）**

```bash
git add backend/internal/parser/parser.go backend/internal/parser/douyin.go backend/internal/parser/douyin_test.go
git commit -m "feat: parse public douyin videos"
```

### Task 3: 解析抖音图文并增加详情接口兜底

**Files:**
- Modify: `backend/internal/parser/douyin.go`
- Modify: `backend/internal/parser/douyin_test.go`

- [ ] **Step 1: 写入图文失败测试**

```go
func TestParseDouyinImagesKeepsOrder(t *testing.T) {
	aweme := douyinAweme{AwemeID: "123", Desc: "图文标题"}
	aweme.Images = []douyinURLList{
		{URLList: []string{"https://p.example.com/one.jpeg"}},
		{URLList: []string{"https://p.example.com/two.webp"}},
	}
	resources, err := resourcesFromDouyinAweme(aweme, "https://www.iesdouyin.com/share/note/123/")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected two images, got %+v", resources)
	}
	if resources[0].Title != "图文标题_01" || resources[1].Title != "图文标题_02" {
		t.Fatalf("unexpected titles: %+v", resources)
	}
	if resources[0].Suffix != ".jpeg" || resources[1].Suffix != ".webp" {
		t.Fatalf("unexpected suffixes: %+v", resources)
	}
}
```

- [ ] **Step 2: 写入接口兜底失败测试**

```go
func TestParseDouyinFallsBackToDetailAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/share/video/123/":
			_, _ = io.WriteString(w, "<html>no router data</html>")
		case "/aweme/v1/web/aweme/detail/":
			if r.URL.Query().Get("aweme_id") != "123" {
				t.Fatalf("unexpected query: %s", r.URL.RawQuery)
			}
			writeJSONForTest(t, w, map[string]any{"aweme_detail": map[string]any{
				"aweme_id": "123", "desc": "接口视频",
				"video": map[string]any{"play_addr": map[string]any{"url_list": []string{"https://v.example.com/demo.mp4"}}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewService(stubRules{})
	svc.douyinShareBase = server.URL
	svc.douyinDetailAPIBase = server.URL
	resources, err := svc.parseDouyin(context.Background(), mustURLForTest(t, "https://www.douyin.com/video/123"))
	if err != nil || len(resources) != 1 || resources[0].Title != "接口视频" {
		t.Fatalf("unexpected fallback result: resources=%+v err=%v", resources, err)
	}
}
```

- [ ] **Step 3: 运行测试并确认红灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -run 'TestParseDouyinImages|TestParseDouyinFallsBack' -v
```

Expected: FAIL，图文资源为空或分享页错误直接返回，没有调用详情接口。

- [ ] **Step 4: 实现图文转换**

在 `resourcesFromDouyinAweme` 中优先判断 `len(aweme.Images) > 0`：

```go
for index, image := range aweme.Images {
	imageURL := firstNonEmpty(image.URLList...)
	if imageURL == "" {
		continue
	}
	suffix, contentType := douyinImageType(imageURL)
	resources = append(resources, Resource{
		Platform: "douyin", Type: "image", URL: imageURL,
		Title: fmt.Sprintf("%s_%02d", title, index+1),
		Suffix: suffix, ContentType: contentType,
		Headers: douyinHeaders(referer),
	})
}
```

`douyinImageType` 只接受 `.jpg`、`.jpeg`、`.png`、`.webp`、`.gif`、`.avif`；没有后缀时回退 `.jpg` / `image/jpeg`。

- [ ] **Step 5: 实现详情接口兜底**

增加：

```go
type douyinDetailResponse struct {
	AwemeDetail douyinAweme `json:"aweme_detail"`
}

func (s *Service) fetchDouyinDetailAweme(ctx context.Context, awemeID string) (douyinAweme, error)
```

请求路径：

```text
/aweme/v1/web/aweme/detail/?aweme_id={id}&aid=6383&version_name=23.5.0&device_platform=webapp&os_version=2333
```

只有分享页解析失败或作品对象为空时调用。响应非 2xx、JSON 无 `aweme_detail.aweme_id` 或没有媒体资源时返回明确错误。

- [ ] **Step 6: 运行解析器和后端全量测试**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...
```

Expected: PASS。

- [ ] **Step 7: 提交检查点（仅在老板明确授权 Git 提交后执行）**

```bash
git add backend/internal/parser/douyin.go backend/internal/parser/douyin_test.go
git commit -m "feat: parse douyin image posts"
```

### Task 4: 真实链接、构建和 Docker 验证

**Files:**
- No source changes expected

- [ ] **Step 1: 格式化并检查差异**

Run:

```bash
cd backend && /private/tmp/go/bin/gofmt -w internal/parser/parser.go internal/parser/parser_test.go internal/parser/douyin.go internal/parser/douyin_test.go
git diff --check
```

Expected: 无格式和空白错误。

- [ ] **Step 2: 运行后端、前端和 Compose 验证**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...
cd frontend && npm test -- --run
cd frontend && npm run build
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml config
```

Expected: Go 测试、Vitest、Vue 构建和 Compose 配置全部通过。

- [ ] **Step 3: 用真实公开视频做下载前探测**

使用公开样例 `https://v.douyin.com/FtEtnpSrLic/` 调用本地解析 API，仅用于诊断：

- 返回至少一个 `platform=douyin`、`type=video` 的资源。
- 媒体 URL 以 Range 请求返回 `206` 或完整请求返回 `200`。
- `Content-Type` 为 `video/mp4`。

- [ ] **Step 4: 准备公开图文样例**

从有效的公开抖音图文分享链接中验证：

- 解析结果包含至少两个 `douyin/image` 资源。
- 标题按 `_01`、`_02` 顺序编号。
- 至少第一张图片 URL 返回 `200` 或 `206` 且 Content-Type 为图片。

如果找不到仍有效的公开图文样例，不得宣称图文浏览器闭环通过；自动化 fixture 测试结果与真实样例缺口必须分别记录。

- [ ] **Step 5: 重建 Docker**

Run:

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

Expected: `backend` 和 `frontend` 容器启动，`http://localhost:8088/api/health` 正常。

### Task 5: 网页真实按钮闭环与中文交接

**Files:**
- Modify: `docs/PROJECT_STATE.md`
- Modify: `docs/DEVELOPMENT_LOG.md`

- [ ] **Step 1: 网页按钮验证公开视频**

在 `http://localhost:8088/`：

1. 点击“进入控制台”。
2. 粘贴老板提供的完整抖音分享文案。
3. 点击“自动识别”，确认出现 `douyin/video` 而不是 `page`。
4. 点击“加入下载队列”。
5. 不刷新页面，确认任务自动从 `queued` / `running` 变为 `done / 100%`。
6. 确认视频自动出现在文件库。
7. 点击“下载”，确认浏览器触发下载事件。
8. 点击“删除”，在确认对话框中确认，确认文件消失且配额回收。

- [ ] **Step 2: 网页按钮验证图文**

使用 Task 4 的公开图文样例重复识别和入队：

- 解析结果显示正确图片数量和编号标题。
- 所有图片任务无需刷新自动完成。
- 图片出现在文件库。
- 至少点击一张图片的“下载”并触发浏览器下载。
- 使用批量选择和批量删除确认图文文件可管理。

- [ ] **Step 3: 更新中文项目文档**

在 `docs/PROJECT_STATE.md` 记录：支持范围、真实样例、浏览器闭环结论、下一渠道为微信视频号。

在 `docs/DEVELOPMENT_LOG.md` 记录：

- 修改文件和解析路线。
- 每个红灯测试的失败原因与绿灯结果。
- Go、Vitest、Vue、Compose、Docker 验证结果。
- 视频和图文真实按钮验收证据。
- 任何仍存在的平台反爬限制。

- [ ] **Step 4: 最终验证**

Run:

```bash
git diff --check
git status --short
```

Expected: 只有本计划相关文件有改动；无空白错误。

- [ ] **Step 5: Git 与版本发布关口**

未经老板明确授权，不执行 commit、push、tag 或 GitHub Release。获得授权后，代码和最新 `docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md` 必须一起提交和推送；`v0.2.0` 只能在视频和图文均通过网页按钮闭环后发布。
