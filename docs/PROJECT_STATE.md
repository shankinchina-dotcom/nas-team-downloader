# Project State

## 最新交接状态（2026-06-27）

本地工作区已完成但尚未提交以下改动：

- 裸域名链接自动补全：`bilibili.com/video/...` 会在后端解析入口补成 `https://...`。
- 下载状态动态更新：存在 `queued/running` 任务时每秒刷新任务和文件，终态后停止，失败三秒重试，退出时清理。
- 任务渠道管理：任务接口返回 `platform/title`，前端提供全部、B站、视频号、抖音、小红书、直链渠道标签和数量。
- 任务软清空：新增 `download_tasks.cleared_at` 兼容迁移和 `POST /api/tasks/clear`；只隐藏 `done/error/canceled`，保留活动任务、文件库和物理视频。
- 前端新增 Vitest，当前共有 2 个测试文件、7 项测试。

已完成验证：

- 后端：`go test ./...` 全部通过。
- 前端：`npm test -- --run`，2 个测试文件、7 项测试全部通过。
- 前端：`npm run build` 通过。

未完成验证：

- 裸 B 站链接、动态状态、渠道标签、确认清空和文件保留尚未完成真实浏览器按钮闭环，不能宣称交付完成。
- Git 提交和推送未执行，工作区为 dirty；最近已推送提交仍为 `ec0c577`。

2026-06-28 补充验证：

- Docker Compose 已成功重建并重新创建前后端容器。
- `http://localhost:8088/` 返回新前端资源，`/api/health` 返回 `{"ok":true}`。
- 管理员登录后，`GET /api/tasks` 返回 `platform/title`，证明新后端和 `cleared_at` 迁移已生效。
- 后端全量测试、前端 7 项测试和生产构建再次通过。
- 内置浏览器控制在读取、新建标签时持续超时，因此真实按钮闭环仍待完成。

下一位代理应先恢复内置浏览器控制；若容器已停止，再运行：

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

然后使用浏览器真实点击完成以下闭环，期间不得手动刷新页面：登录；输入裸 B 站链接并自动识别；加入队列；观察任务自动变为 `done/100%`；观察文件自动出现；切换 B站渠道；点击清空当前渠道并确认；确认任务消失但文件仍可下载。完成后更新中文日志，再按老板指令提交和推送。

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
