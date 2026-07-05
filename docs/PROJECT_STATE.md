# Project State

## 最新交接状态（2026-07-05）

当前开发位于隔离分支 `codex/douyin-dual-engine`。本轮稳定性功能提交为 `1d2d5cb`，已随本次 GitHub 同步推送并更新 Draft PR #2；抖音视频与图文已完成有效 Cookie 环境下的连续三轮浏览器按钮验收，可以进入 `v0.2.0` 发布准备阶段。

### 本轮修复

- 复现第二轮批量下载中的单任务 HTTP 403：配置 Resolver 后，Go 仍优先采用 SSR 返回的抖音临时 CDN 直链，导致部分任务绕过带 Cookie 的媒体代理。
- 调整为 Resolver 已配置时优先并只采用 Resolver 资源；未配置 Resolver 时保留原生 SSR 兼容路径。
- Resolver 请求遇到网络错误、HTTP 429 或未知 5xx 时最多尝试 3 次；`cookie_required`、`upstream_rejected`、`detail_unavailable` 等明确业务错误不重试，也不降级保存不可靠直链。
- 新增并更新回归测试，覆盖 Resolver 优先、JSON/非 JSON 429 与 5xx、响应体断流、三次失败上限、业务错误不重试，以及视频和图文不降级为 SSR 临时直链。

### 浏览器按钮验收

- Mac Docker 独立项目：`nas-downloader-douyin`；地址：`http://localhost:8089/`。
- 使用 19 个公开视频作品和 1 个公开图文作品，每轮都实际点击“自动识别”和“加入下载队列”，连续执行 3 轮。
- 每轮解析均为 `20/20` 候选；累计任务 `60`、完成 `60`、错误 `0`、取消 `0`、运行中 `0`。
- 文件库从 0 无刷新动态增长到 20、40、60，证明任务状态和文件列表轮询正常。
- Cookie 只存在于忽略提交且权限受控的本机 `deploy/.env`，未输出到日志、文档或 Git。

### 自动化验证

- 后端：使用 `golang:1.23-alpine` 执行 `go test ./... -count=1`，全部通过。
- Resolver：容器内执行 `pytest -q`，53 项通过，保留 1 条 Starlette/httpx 弃用警告。
- 前端：`npm run build` 通过。
- Docker：三镜像首次重建成功；最终补丁因 Docker Hub 的 `alpine:3.21` 元数据连接失败，改用当前项目后端镜像作为等价本地运行时基底重编译 Go 二进制。最终后端镜像已更新，Resolver 健康，后端与前端在 `8089` 正常运行。

### SQLite 事故与处理

- 重建测试栈时，`data/app.db` 首页损坏并报 `file is not a database`；下载文件未丢失。
- 事故前曾在 Linux 后端容器运行期间，从 macOS 宿主机直接打开同一个 WAL 数据库。该跨环境并发访问不能视为安全操作，现已写入 `AGENTS.md` 禁止重犯。
- 经老板授权，损坏库、SQLite `.recover` 输出和检查库均保存在忽略提交的 `data/recovery/`，随后初始化全新测试库完成验收。
- 2026-07-05 经老板明确授权，已通过页面确认流程和业务 API 删除新测试库的 60 个文件记录，清空 60 个终态任务，配额归零；另删除旧损坏库遗留的 39 个孤立下载文件。当前任务数、文件数和 `data/downloads/` 残留均为 0。

### 已知风险

- Sidecar 在响应头已转发后若 CDN 流中断，无法在同一 HTTP 响应中无损切换候选；Go 完整性校验会拒绝残片并重试，但仍可能重复命中同一候选。
- 当前 SQLite 仍使用宿主机 bind mount。NAS 正式部署前应单独评估 named volume、停机备份和恢复演练，不能直接把本次 Mac 测试数据迁到 NAS。
- 本次最终镜像使用本地运行时基底完成；网络恢复后应再用仓库原始 Dockerfile 做一次干净构建，NAS 镜像不得依赖 `/private/tmp` 构建文件。

### 下一步（严格按顺序）

1. 复核最终 Git diff 和验证结果。
2. 请求老板授权提交、推送当前分支，并更新 Draft PR #2。
3. 提交推送后再单独请求授权创建 `v0.2.0` tag 和 GitHub Release。
4. 发布完成后开始下一个必选渠道“微信视频号”；小红书排在其后。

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
