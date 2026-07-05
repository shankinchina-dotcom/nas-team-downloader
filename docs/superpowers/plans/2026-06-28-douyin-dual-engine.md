# 抖音双引擎解析实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 NAS Docker Compose 中提供 Go 分享页快速解析和 Python 反爬 Sidecar 兜底，支持抖音公开视频、图文、批量任务及可控上游更新。

**Architecture:** Go 后端优先读取 `iesdouyin.com` 分享页中的 `window._ROUTER_DATA`；失败后调用内部 `douyin-resolver`。Sidecar 固定安装 `jiji262/douyin-downloader` 提交 `b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2`，只负责签名、Cookie、资源候选和媒体流代理，现有 Go 队列、SQLite 和文件库继续负责业务状态。

**Tech Stack:** Go 1.23、Python 3.12、FastAPI、aiohttp、pytest、Vue 3、Vitest、Docker Compose。

---

## 文件结构

- 新建 `resolver/app.py`：Sidecar HTTP 路由与错误映射。
- 新建 `resolver/service.py`：固定上游调用、Cookie 解析、视频/图文标准化、媒体镜像代理。
- 新建 `resolver/requirements.txt`、`requirements-dev.txt`、`Dockerfile`、`upstream.txt`、`THIRD_PARTY_NOTICES.md`。
- 新建 `resolver/tests/test_app.py`、`test_service.py`：接口契约和资源结构测试。
- 新建 `backend/internal/parser/douyin.go`、`douyin_test.go`：Go SSR 快速路径和 Sidecar 客户端。
- 修改 `backend/internal/parser/parser.go`、`parser_test.go`：分享文案链接提取和抖音分发。
- 修改 `backend/internal/config/config.go`、`backend/cmd/server/main.go`：注入 Sidecar 内网地址。
- 修改 `backend/internal/download/downloader.go`、对应测试：完整性校验和有限重试。
- 修改 `backend/internal/httpapi/server.go`、`server_test.go`：Sidecar 状态和更新检查 API。
- 修改 `frontend/src/App.vue`，新建 `resolverStatus.ts` 与测试：展示 Sidecar 状态和上游更新提示。
- 修改 `deploy/docker-compose.yml`、`deploy/.env.example`、`docs/DEPLOY_NAS.md`：NAS Sidecar 部署和可选 Cookie。
- 修改 `docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md`：中文验证和交接记录。

不修改数据库 schema，不修改实际 `deploy/.env`，不自动更新生产容器。

### Task 1: 建立可固定升级的 Resolver Sidecar

**Files:**
- Create: `resolver/upstream.txt`
- Create: `resolver/requirements.txt`
- Create: `resolver/requirements-dev.txt`
- Create: `resolver/Dockerfile`
- Create: `resolver/THIRD_PARTY_NOTICES.md`
- Create: `resolver/app.py`
- Test: `resolver/tests/test_app.py`

- [ ] **Step 1: 写 Sidecar HTTP 契约失败测试**

```python
from fastapi.testclient import TestClient

from app import create_app


class FakeService:
    async def health(self):
        return {"status": "ok", "revision": "b73c22a"}

    async def resolve(self, url: str, base_url: str):
        return {"awemeId": "123", "title": "样例", "kind": "video", "media": []}

    async def check_upstream(self):
        return {"currentRevision": "b73c22a", "latestRevision": "abc", "updateAvailable": True}


def test_health_and_resolve_contract():
    client = TestClient(create_app(FakeService()))
    assert client.get("/health").json()["revision"] == "b73c22a"
    response = client.post("/resolve", json={"url": "https://www.douyin.com/video/123"})
    assert response.status_code == 200
    assert response.json()["awemeId"] == "123"


def test_upstream_check_is_read_only():
    client = TestClient(create_app(FakeService()))
    response = client.get("/upstream-check")
    assert response.json()["updateAvailable"] is True
```

- [ ] **Step 2: 运行测试并确认红灯**

Run:

```bash
cd resolver && python3 -m pytest tests/test_app.py -v
```

Expected: FAIL，提示 `app` 或 `create_app` 不存在。

- [ ] **Step 3: 写最小 FastAPI 应用**

`resolver/app.py` 必须使用可注入服务，路由只做验证和错误映射：

```python
from fastapi import FastAPI, HTTPException, Request
from pydantic import BaseModel, HttpUrl


class ResolveRequest(BaseModel):
    url: HttpUrl


def create_app(service):
    app = FastAPI(title="Douyin Resolver", version="1.0")

    @app.get("/health")
    async def health():
        return await service.health()

    @app.post("/resolve")
    async def resolve(payload: ResolveRequest, request: Request):
        try:
            return await service.resolve(str(payload.url), str(request.base_url).rstrip("/"))
        except ValueError as exc:
            raise HTTPException(status_code=400, detail=str(exc)) from exc

    @app.get("/upstream-check")
    async def upstream_check():
        return await service.check_upstream()

    return app
```

- [ ] **Step 4: 固定上游和容器版本**

`resolver/upstream.txt` 只包含完整 SHA：

```text
b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2
```

`resolver/requirements.txt` 使用固定归档 URL，避免跟随分支：

```text
douyin-downloader @ https://github.com/jiji262/douyin-downloader/archive/b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2.zip
fastapi==0.138.1
uvicorn==0.40.0
pydantic==2.12.5
```

`resolver/requirements-dev.txt`：

```text
-r requirements.txt
pytest==9.1.1
httpx==0.28.1
```

`resolver/Dockerfile`：

```dockerfile
FROM python:3.12-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY app.py service.py upstream.txt THIRD_PARTY_NOTICES.md ./
EXPOSE 8090
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8090"]
```

`THIRD_PARTY_NOTICES.md` 记录项目 URL、固定 SHA 和 MIT 许可证，不复制无关上游文档。

- [ ] **Step 5: 运行测试并确认绿灯**

Run: `cd resolver && python3 -m pytest tests/test_app.py -v`

Expected: PASS。

### Task 2: 实现 Sidecar 上游适配和媒体代理

**Files:**
- Create: `resolver/service.py`
- Modify: `resolver/app.py`
- Test: `resolver/tests/test_service.py`

- [ ] **Step 1: 写视频、图文、Cookie 和镜像失败测试**

测试 fixture 必须覆盖：

```python
VIDEO = {
    "aweme_id": "123", "aweme_type": 0, "desc": "视频",
    "video": {"bit_rate": [{"bit_rate": 900, "play_addr": {"url_list": ["https://v.example/a.mp4"]}}]},
}
GALLERY = {
    "aweme_id": "456", "aweme_type": 68, "desc": "图文",
    "image_post_info": {"images": [
        {"display_image": {"url_list": ["https://bad.example/1.webp", "https://good.example/1.jpg"]}},
        {"origin_image": {"url_list": ["https://good.example/2.jpg"]}},
    ]},
}

def test_normalize_video_prefers_highest_bitrate():
    result = normalize_aweme(VIDEO, "http://resolver")
    assert result["kind"] == "video"
    assert result["media"][0]["type"] == "video"

def test_normalize_gallery_keeps_order():
    result = normalize_aweme(GALLERY, "http://resolver")
    assert [item["title"] for item in result["media"]] == ["图文_01", "图文_02"]
    assert result["media"][0]["candidates"] == ["https://good.example/1.jpg", "https://bad.example/1.webp"]

def test_cookie_parser_does_not_echo_secret():
    parsed = parse_cookie_header("msToken=secret; ttwid=value")
    assert parsed == {"msToken": "secret", "ttwid": "value"}
```

- [ ] **Step 2: 运行测试并确认红灯**

Run: `cd resolver && python3 -m pytest tests/test_service.py -v`

Expected: FAIL，提示 `normalize_aweme` 和 `parse_cookie_header` 不存在。

- [ ] **Step 3: 实现窄上游边界**

`ResolverService.resolve` 只调用上游公开导出的三个入口：

```python
from core import DouyinAPIClient, LoginRequiredError, URLParser

async with DouyinAPIClient(self.cookies) as client:
    resolved = await client.resolve_short_url(url) if "v.douyin.com" in url else url
    parsed = URLParser.parse(resolved or "")
    if not parsed or not parsed.get("aweme_id"):
        raise ValueError("unsupported douyin URL")
    detail = await client.get_video_detail(parsed["aweme_id"])
```

没有详情时：无 Cookie 返回 `ResolverError("cookie_required")`；有 Cookie 返回 `ResolverError("upstream_rejected")`。异常信息和日志不得拼接 Cookie。

服务实现完成后在 `app.py` 底部装配生产对象，确保 Docker 命令 `uvicorn app:app` 可以启动：

```python
from service import ResolverService

app = create_app(ResolverService.from_env())
```

- [ ] **Step 4: 实现资源标准化**

- 视频检查 `bit_rate`、`play_addr_h264`、`play_addr_265`、`play_addr_256`、`play_addr`、`download_addr`。
- 图文识别 `aweme_type` 2/68/150，遍历 `image_post_info.images`、`image_post_info.image_list`、`images`、`image_list`。
- 每个媒体保留去重后的 `candidates`；无水印、直连 CDN、非 WebP 转码地址优先。
- 返回给 Go 的 `url` 指向 Sidecar 内网媒体接口：`{baseURL}/media/{aweme_id}/{index}`。

- [ ] **Step 5: 实现流式媒体镜像切换**

在 `app.py` 增加：

```python
@app.get("/media/{aweme_id}/{index}")
async def media(aweme_id: str, index: int):
    return await service.stream_media(aweme_id, index)
```

`stream_media` 每次下载前重新获取作品详情，依次请求候选 URL。`403`、`404`、`429`、5xx 或连接失败时尝试下一个；成功后用 `StreamingResponse` 逐块转发，不把完整文件读入内存。保留上游 `Content-Type` 和已知 `Content-Length`。

- [ ] **Step 6: 实现限速和只读更新检查**

- `asyncio.Semaphore(2)` 控制详情并发。
- 请求间隔至少 500ms。
- 详情失败使用上游已有 1/2/5 秒重试，不在适配器外重复无限重试。
- `/upstream-check` 请求 GitHub commit API；失败返回 `checkError`，不得影响 `/health` 和 `/resolve`。

- [ ] **Step 7: 运行 Sidecar 全量测试**

Run: `cd resolver && python3 -m pytest -v`

Expected: PASS；测试中不访问真实抖音和 GitHub。

### Task 3: 实现 Go SSR 快速路径和分享文案解析

**Files:**
- Create: `backend/internal/parser/douyin.go`
- Create: `backend/internal/parser/douyin_test.go`
- Modify: `backend/internal/parser/parser.go`
- Modify: `backend/internal/parser/parser_test.go`

- [ ] **Step 1: 写失败测试**

覆盖完整分享文案、短链跳转、`window._ROUTER_DATA` 视频、图文顺序，以及抖音失败不产生 `page` 资源。fixture 路径使用真实结构：

```go
loaderData.video_(id)/page.videoInfoRes.item_list[0]
```

断言视频为 `douyin/video/.mp4`，图文标题为 `标题_01`、`标题_02`。

- [ ] **Step 2: 运行测试并确认红灯**

Run:

```bash
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -run 'Test.*Douyin|TestExtractInputLinks' -v
```

Expected: FAIL，缺少抖音解析函数。

- [ ] **Step 3: 实现通用链接提取和抖音分发**

```go
var httpLinkPattern = regexp.MustCompile(`https?://[^\s<>"'，。！？；]+`)

func extractInputLinks(raw string) []string {
	raw = strings.TrimSpace(raw)
	if links := httpLinkPattern.FindAllString(raw, -1); len(links) > 0 {
		return links
	}
	return []string{normalizeLink(raw)}
}
```

`Parse` 对每段输入遍历全部链接；检测到 `douyin` 时只走专用解析，失败不退回通用 HTML 页面任务。

- [ ] **Step 4: 实现 SSR 解析器**

- 最大跳转 5 次、请求超时 15 秒、HTML 上限 4 MiB。
- 作品引用同时保存 ID 和 `video`/`note`。
- 用 `json.RawMessage` 解析任意 `loaderData` 路由键。
- 视频优先最高码率；图文覆盖 `images` 和 `image_post_info`。
- 请求头使用移动端 User-Agent 和分享页 Referer。

- [ ] **Step 5: 运行解析器全量测试**

Run: `cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./internal/parser -v`

Expected: PASS，B 站与直链回归测试不失败。

### Task 4: 接入 Sidecar 降级和状态 API

**Files:**
- Modify: `backend/internal/config/config.go`
- Modify: `backend/cmd/server/main.go`
- Modify: `backend/internal/parser/douyin.go`
- Modify: `backend/internal/parser/douyin_test.go`
- Modify: `backend/internal/httpapi/server.go`
- Modify: `backend/internal/httpapi/server_test.go`

- [ ] **Step 1: 写 Sidecar 降级失败测试**

用 `httptest.Server` 让 SSR 返回无数据，让 `/resolve` 返回一个视频或两个图文资源；断言 Go 资源转换正确。再让 Sidecar 返回 `cookie_required`，断言 API 返回可理解错误且不包含 Cookie。

- [ ] **Step 2: 增加配置并注入**

```go
type Config struct {
	// existing fields...
	DouyinResolverURL string
}
```

`Load` 默认读取 `DOUYIN_RESOLVER_URL`，本机无 Sidecar 时默认为空；Compose 中显式设置 `http://douyin-resolver:8090`。

`parser.NewService` 改为接收 `resolverURL string`，所有调用点和测试明确传入，不在 parser 包内读取环境变量。

- [ ] **Step 3: 实现降级客户端**

- SSR 成功立即返回，不调用 Sidecar。
- SSR 失败且配置 Sidecar 时调用 `POST /resolve`。
- 总超时 20 秒，响应上限 4 MiB。
- 只接受 `douyin` 的 `video`、`image` 类型和 HTTP/HTTPS URL。
- Sidecar 不可用与 Cookie 失效使用不同错误码。

- [ ] **Step 4: 增加只读状态接口**

路由：

```text
GET  /api/resolvers/douyin/status
POST /api/resolvers/douyin/check-update
```

两者都需要登录；检查更新不修改文件、不拉取代码、不重启容器。状态接口返回 `configured`、`healthy`、`revision`；检查接口增加 `latestRevision`、`updateAvailable`、`checkError`。

- [ ] **Step 5: 运行 Go 测试**

Run: `cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...`

Expected: PASS。

### Task 5: 下载完整性、有限重试和前端状态

**Files:**
- Modify: `backend/internal/download/downloader.go`
- Modify: `backend/internal/download/downloader_test.go`
- Modify: `backend/internal/download/manager.go`
- Create: `frontend/src/resolverStatus.ts`
- Create: `frontend/src/resolverStatus.test.ts`
- Modify: `frontend/src/App.vue`

- [ ] **Step 1: 写下载失败测试**

测试服务第一次返回 `503`、第二次返回完整文件，断言最终成功；另一个服务声明 `Content-Length: 10` 但只返回 5 字节，断言任务失败而不是进入文件库。

- [ ] **Step 2: 实现有限重试和校验**

- 下载最多 3 次，等待 1 秒、2 秒后重试；取消立即停止。
- HTTP 408、429、5xx 和网络错误可重试；其他 4xx 直接失败。
- `downloaded == 0` 失败；已知 Content-Length 时必须相等。
- 每次重试用 `os.Create` 截断同一目标，不增加额外清理或删除行为。

- [ ] **Step 3: 写前端状态格式测试**

```ts
expect(formatResolverStatus({ configured: true, healthy: true, revision: 'b73c22a' }))
  .toBe('抖音解析器正常 · b73c22a')
expect(formatResolverUpdate({ updateAvailable: true, latestRevision: 'abc1234' }))
  .toBe('发现抖音解析器上游更新 abc1234')
```

- [ ] **Step 4: 增加前端只读状态**

规则状态区域增加“抖音解析器”状态文本和“检查解析器更新”按钮。不增加自动更新按钮，不在页面接收或显示 Cookie。

- [ ] **Step 5: 运行测试与构建**

```bash
cd frontend && npm test -- --run
cd frontend && npm run build
```

Expected: Vitest 和 Vue 构建通过。

### Task 6: Docker Compose 和 NAS 部署

**Files:**
- Modify: `deploy/docker-compose.yml`
- Modify: `deploy/.env.example`
- Modify: `docs/DEPLOY_NAS.md`

- [ ] **Step 1: 增加内部 Sidecar 服务**

Compose 要求：

```yaml
douyin-resolver:
  build:
    context: ../resolver
  restart: unless-stopped
  environment:
    DOUYIN_COOKIE: ${DOUYIN_COOKIE:-}
  healthcheck:
    test: ["CMD", "python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/health')"]
    interval: 30s
    timeout: 5s
    retries: 3
  networks:
    - nas_downloader
```

不得添加 `ports`。后端增加 `DOUYIN_RESOLVER_URL: http://douyin-resolver:8090`，并依赖 Sidecar 健康状态。

- [ ] **Step 2: 更新环境模板和 NAS 文档**

`.env.example` 只增加空值 `DOUYIN_COOKIE=` 和中文注释说明，不写真实 Cookie。`DEPLOY_NAS.md` 修正现有“命名卷”过时描述，明确当前是 `../data:/data` 绑定目录，并写明 Mac 测试与 NAS 部署命令。

- [ ] **Step 3: 验证 Compose**

Run:

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml config
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

Expected: 三个容器健康；宿主机只暴露前端端口 `8088`。

### Task 7: 真实批量、网页按钮和中文交接

**Files:**
- Modify: `docs/PROJECT_STATE.md`
- Modify: `docs/DEVELOPMENT_LOG.md`

- [ ] **Step 1: 自动化验证**

```bash
cd resolver && python3 -m pytest -v
cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...
cd frontend && npm test -- --run
cd frontend && npm run build
git diff --check
```

- [ ] **Step 2: 真实链接诊断**

- 视频：`https://v.douyin.com/FtEtnpSrLic/`。
- 图文候选：`https://www.douyin.com/note/7536825496672701738`；失效时重新选择仍有效的公开图文链接并记录来源。
- 验证视频响应为 `video/mp4`，图片响应为图片 Content-Type。

- [ ] **Step 3: 网页按钮闭环**

在 `http://localhost:8088/` 通过真实按钮完成：登录、粘贴完整分享文案、自动识别、加入队列、无需刷新自动完成、文件自动出现、下载事件、单项删除、图文批量删除和配额回收。

- [ ] **Step 4: 批量稳定性闭环**

在同一输入框粘贴 20 条公开视频/图文公开链接，点击一次“自动识别”和一次“加入下载队列”。连续执行 3 轮；记录每轮成功数、失败数、错误类型，确认单条失败不阻断整批且没有任务卡死、空文件或损坏文件。

- [ ] **Step 5: 更新中文项目文档**

记录上游 SHA、反爬限制、Cookie 是否使用、测试命令结果、Docker 容器状态、网页按钮证据和下一渠道“微信视频号”。

- [ ] **Step 6: Git 和版本关口**

未经老板明确授权，不执行 commit、push、tag 或 Release。获得授权后，代码、`docs/PROJECT_STATE.md` 和 `docs/DEVELOPMENT_LOG.md` 必须一起提交；只有视频、图文和批量网页闭环全部通过后才能准备 `v0.2.0`。
