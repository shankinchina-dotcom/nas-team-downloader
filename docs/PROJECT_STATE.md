# Project State

## 最新交接状态（2026-07-01）

当前开发位于隔离分支 `codex/douyin-dual-engine`。抖音双引擎计划 Task 1-6 已实现；Task 7 的单视频、单图文和文件管理按钮闭环已通过，但无 Cookie 的 20 条链接连续 3 轮稳定性验收未通过。工作区未提交、未推送，不能准备 `v0.2.0`。

### 已实现

- Python Resolver Sidecar 固定上游 SHA `b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2`，提供视频/图文标准化、候选切换、媒体代理、健康检查和只读更新检查。
- Go 优先解析 `iesdouyin.com` 分享页 `_ROUTER_DATA`；SSR 成功直接返回带请求头的 CDN 地址，不再错误改写为 Sidecar 媒体代理；SSR 失败才调用 Sidecar。
- `www.douyin.com/video/{id}` 和 `/note/{id}` 自动转换为官方分享页；短链仍按受控跳转处理。
- 批量解析先按规范化链接去重；同一抖音作品即使查询参数不同，也按作品类型和 ID 去重。
- 批量解析最多 2 路并发并保持输入顺序；对应测试覆盖并发上限、顺序和重复作品仅请求一次。
- 批量解析使用固定 2 worker，不再按输入数量创建等待 goroutine；200 条阻塞输入测试覆盖资源边界。
- 下载器支持最多 3 次有限重试、1/2 秒退避、取消、空文件与 Content-Length 校验；未发送 Range 时拒绝 `206`，避免分片入库。
- 无 Cookie 空详情返回 `cookie_required`，有 Cookie 仍被上游拒绝返回 `upstream_rejected`。
- 前端动态轮询任务、文件和配额；Resolver 状态后台加载，不拖住主工作流；非 JSON 代理错误显示明确 HTTP 状态码。
- Compose 使用三容器，Resolver 以 `uid=999(app)` 非 root 用户运行且不暴露宿主机端口；实际数据使用 `../data:/data` 绑定目录。

### Mac Docker 与按钮证据

- 独立 Compose 项目：`nas-downloader-douyin`；地址：`http://localhost:8089/`；实际 `deploy/.env` 未修改，`DOUYIN_COOKIE` 为空。
- 最终前端、后端和 Resolver 镜像已重建；`GET /api/health` 返回 `{"ok":true}`。
- 视频 `7656352827400293682`：点击“自动识别”和“加入下载队列”后，无刷新从运行进度更新为 `done / 100%`，文件库自动出现 123.5 MB 文件。
- 图文 `7656991689156214410`：识别出 1 张图片，点击加入队列后无刷新完成，文件库增加约 1023.8 KB，配额同步增加。
- 点击图文“下载”真实触发浏览器下载事件；单项删除后文件数和配额回收。
- 创建两个图文文件记录并勾选，点击“删除选中 (2)”出现确认框；确认后两项删除，配额从 125.5 MB 回到 123.5 MB。

### 批量验证真实结论

- 压测使用同一有效公开图文作品的 20 个输入变体，不代表 20 个不同作品覆盖率。
- 旧串行实现曾出现一轮 15 个候选全部下载成功、一轮 20 个候选全部下载成功；第三轮超过 Nginx 60 秒并返回 504。
- 并发优化后一轮 20 个候选在 15 秒内解析完成，20 个任务全部 `done / 100%`。
- 继续压测时，分享页 SSR 被反爬拦截，20 个请求全部降级到无 Cookie Sidecar；上游详情接口连续返回空 200，Sidecar 重试后 502，最终再次触发 Nginx 504。
- 结论：公开分享页的单条视频/图文可用，但无 Cookie 环境不能承诺稳定批量下载。继续验收需要有效 `DOUYIN_COOKIE` 和 20 个不同、仍公开的作品链接。

### 自动化验证

- Resolver：53 项通过；有 1 条 Starlette/httpx 弃用警告。
- 后端：`go test -count=1 ./...`、`go vet ./...` 通过；parser race 测试通过。
- 前端：4 个测试文件、12 项通过；生产构建通过。
- Compose 配置校验和最终三镜像重建通过。

### 已知剩余风险

- Sidecar 在响应头已经转发后若 CDN 流中断，HTTP 协议无法无损切换到另一候选；Go 会因长度不足拒绝入库并重试，但可能再次命中同一首选候选。当前作为可用性风险记录，不影响残片正确性保护。
- Mac 压测数据仍保留 61 条任务和 56 个文件；未经老板明确要求，不执行批量删除或任务清空。

### 下一步（严格按顺序）

1. 老板提供当前有效的抖音 Cookie；只写本机忽略的 `deploy/.env`，不得提交 Cookie。
2. 准备 20 个不同的公开视频/图文作品，重新执行连续 3 轮按钮验收，记录解析成功率、下载成功率和错误码。
3. 验收后删除测试文件、清空终态任务记录，确认配额回收。
4. 通过后更新本文档和开发日志，再请求老板授权 commit、push、tag 和 Release。
5. 未通过批量验收前，不发布 `v0.2.0`；下一渠道“微信视频号”暂不开始。

## 最新交接状态（2026-06-28）

PR #1 已合并到 `main`，v0.1.0 已定版发布。

- 已支持渠道：B 站公开视频、直链媒体。
- 核心功能：裸链接自动补全、动态任务轮询、渠道标签筛选与软清空、文件库下载与删除。
- 配额用量条：文件库显示"已用 X / 50 GB"进度条，下载增加用量、删除回收用量，实时更新。
- 批量文件管理：文件库支持多选勾选、分页（每页 10 条）、单页全选、批量下载（逐个触发浏览器下载）、批量删除（确认对话框）。
- Docker 数据卷改为 bind mount（`data/`），文件可从 Finder 直接管理。
- 浏览器闭环验证全部通过（Chrome 无痕模式，全程未手动刷新）。批量管理 UI 验收待手动确认。
- 后端 `go test ./...`、前端 `npm test -- --run`（7 项）、`npm run build` 均通过。
- GitHub Release: https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.1.0

## 下一步

按优先级实现剩余 v1 渠道，每完成一个渠道并通过浏览器闭环验证即定新版：

1. 抖音公开链接解析
2. 微信视频号公开链接解析
3. 小红书公开链接解析

每个渠道需要独立的解析路径，不能依赖通用页面抓取。完成后更新测试、Docker 重建、浏览器按钮验收，再升版和打 tag。

## Product

NAS Team Resource Downloader is a small-team Web platform deployed on a NAS. Team members sign in through a public domain, paste public resource links, and let the NAS parse, download, manage, and serve downloaded files.

## Current Architecture

- Backend: Go HTTP API under `backend/`.
- Database: SQLite stored under runtime `data/`.
- Files: downloaded files stored under runtime `data/downloads` or configured `DOWNLOAD_DIR`.
- Frontend: Vue management console under `frontend/`.
- Deployment: Docker Compose under `deploy/`.
- Development machine: Mac PC.
- Target runtime: NAS used as a server.

## Current Scope

- Public links only.
- Must-have platforms for v1: Douyin, WeChat Channels, Bilibili, Xiaohongshu.
- Optional platforms after the must-have set: WeChat public articles and other public webpages.
- Direct media links and public HTML/media extraction are v1 baseline.
- Login-only/private/QR/slider/app-only capture flows are out of scope.

## Current Implementation Status

- Project rules and base directories exist.
- Backend module and server entrypoint exist.
- SQLite schema, users, invites, resources, tasks, files, and parser rule persistence exist.
- Link parser supports direct media links, m3u8 links, public page media extraction, platform detection from built-in rules, and Bilibili public video parsing through the public `view`/`playurl` API.
- Bilibili parsing returns the actual video resource and stores required download headers with the resource; it no longer queues page images from Bilibili HTML as downloadable resources.
- Download worker supports queued tasks, progress, file persistence, retention expiry timestamps, and running-task cancellation.
- Download worker passes persisted per-resource HTTP headers to platform downloads.
- HTTP API covers auth, invites, parsing, batch creation, tasks, files, and rule checks/updates.
- Vue frontend covers login/register, link parsing, batch queueing, task table, file library download/delete buttons, invites, and rule status.
- Docker Compose and NAS deployment docs exist.
- Mac Docker Desktop was started and the first Compose build/start completed locally.
- A local smoke test confirmed admin login, direct media parsing, queued download, file persistence, and file download.
- Empty task/file list responses were fixed to return JSON arrays instead of `null`.
- Docker image was rebuilt after the empty-list fix; member isolation smoke confirmed new members receive `[]` for `/api/tasks` and `/api/files`.
- Rebuilt Docker smoke confirmed direct media parsing, queued download, file persistence, and file download via `http://host.docker.internal:10001/demo.mp4`.
- Bilibili smoke confirmed `https://www.bilibili.com/video/BV1mWVg6CEd1` parses to one `bilibili/video` resource, downloads to completion, and no longer produces Bilibili image tasks.
- User-facing browser verification must click the actual UI buttons for acceptance. API-only smoke is diagnostic and cannot be the final proof for download/delete/login flows.

## Handoff Notes

- GitHub repo is configured at `https://github.com/shankinchina-dotcom/nas-team-downloader`.
- Current branch is `main`.
- GitHub sync is already approved for this project; use it for agent handoff.
- Go is not installed globally in the local Codex environment. A temporary Go 1.23.2 toolchain was downloaded to `/private/tmp/go` for formatting and tests.
- Optimize deployment docs for NAS Docker Compose, but keep local Mac development commands separate.
- Docker Desktop is installed on the Mac development machine, but the CLI may need to be called as `/Applications/Docker.app/Contents/Resources/bin/docker` if `docker` is not on PATH.
- Stale local Python server on port `9999` returned empty responses during smoke. Use a fresh port such as `10001` for future local media-link tests.
- Next parser priority is the remaining must-have platforms: Douyin, WeChat Channels, and Xiaohongshu public links. Do not treat generic page scraping as sufficient for these platforms.
- If quota is low, stop development immediately, update `AGENTS.md` / `docs/PROJECT_STATE.md` / `docs/DEVELOPMENT_LOG.md` / `docs/GITHUB_SYNC.md` as needed, commit, push, and leave exact next steps for the next agent.
