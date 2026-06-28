# Development Log

## 2026-06-26

### Summary

- Planned NAS team resource downloader based on `putyy/res-downloader` ideas.
- Decided not to keep Wails desktop shell or local MITM proxy as the v1 path.
- Selected server Web platform for NAS deployment with external reverse proxy handling HTTPS/domain.
- Added project rules, `.gitignore`, backend module skeleton, server entrypoint, config, initial SQLite store, and core tests.
- Added cross-AI handoff requirement so Claude, DeepSeek, Codex, or another worker can resume from project docs.

### Decisions

- Team access: admin password plus invite codes.
- Task visibility: members see their own tasks; admin sees all.
- Storage policy: default 50GB per user, 30-day retention.
- Parser rules: maintain our own versioned rule/update flow; upstream `res-downloader` proxy plugin updates cannot be reused automatically.
- GitHub will become the source of truth for cross-tool collaboration after the owner explicitly asks to initialize/connect/push.
- Development happens on a Mac PC; production deployment target is a NAS treated as the server.

### Verification

- Downloaded temporary Go 1.23.2 to `/private/tmp/go`; no global Go install was performed.
- Ran `cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...`: passed.
- Ran `cd frontend && npm run build`: passed.
- Attempted `docker compose -f deploy/docker-compose.yml config`: blocked because `docker` is not installed on the Mac development machine.

### Next Steps

- On a machine with Docker, run `docker compose --env-file deploy/.env -f deploy/docker-compose.yml config`.
- On NAS, test full deployment with a real bind mount and reverse proxy.
- Add parser fixture tests for real public sample links before expanding platform-specific parsing.
- Initialize/connect GitHub only after explicit owner approval.

### Implemented Modules

- `backend/internal/db`: SQLite schema, auth, invites, resources, tasks, file assets, parser rule persistence.
- `backend/internal/parser`: direct media parsing, m3u8 parsing, public page media extraction, platform rule detection.
- `backend/internal/download`: HTTP downloader, worker queue, progress, cancellation.
- `backend/internal/httpapi`: API routes for auth, invites, parsing, batch creation, tasks, files, and rules.
- `frontend/src`: single-page management console.
- `deploy`: Dockerfiles, Nginx config, Docker Compose, env example.

### Mac Docker Smoke

- Started Docker Desktop on Mac and verified Docker daemon.
- Created local ignored `deploy/.env` from `deploy/.env.example`.
- Ran `docker compose --env-file deploy/.env -f deploy/docker-compose.yml config`: passed.
- Ran `docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build`: backend and frontend containers started.
- Verified `http://localhost:8088/` returns the Vue app.
- Ran API smoke through frontend proxy:
  - admin login passed
  - direct media parsing passed with `http://host.docker.internal:9999/demo.mp4`
  - batch creation passed
  - download task completed
  - file library returned the downloaded file
  - file download returned expected bytes
- Security smoke found empty member task/file lists were encoded as `null`; root cause was nil slices in `ListTasks` and `ListFiles`.
- Added `TestEmptyListsReturnNonNilSlices`, confirmed it failed before the fix, fixed store methods to return empty slices, then reran backend tests successfully.
- Docker rebuild after the fix was blocked by the current Codex escalation/usage limit, so the running containers may still contain the pre-fix image until rebuilt.

### Next Verification Command

Run after Docker access is available:

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

Then rerun member isolation smoke to confirm `/api/tasks` and `/api/files` return `[]` for new members.

### Handoff Rule Update

- Added a hard low-quota handoff rule to `AGENTS.md`.
- Added emergency GitHub handoff steps to `docs/GITHUB_SYNC.md`.
- Updated `docs/PROJECT_STATE.md` to reflect that GitHub sync is configured and approved for this project.
- Current handoff priority: preserve state in docs and GitHub before doing more development.

### Docker Rebuild After Empty-List Fix

- Ran `/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build`: passed.
- Reran member isolation smoke:
  - generated admin invite
  - registered a new member
  - `GET /api/tasks` through frontend proxy returned `[]`
  - `GET /api/files` through frontend proxy returned `[]`
- Attempted direct media smoke against `host.docker.internal:9999`; it failed because the stale local Python process on port `9999` returned empty responses.
- Started a fresh local Python file server on port `10001`.
- Reran direct media smoke against `http://host.docker.internal:10001/demo.mp4`:
  - parse returned one video resource
  - batch creation returned one task
  - task completed with status `done` and progress `100`
  - file download returned 62 bytes with expected content

### Current Next Step

- Commit and push this verification update.
- Then proceed to NAS deployment planning or parser fixture tests for real public sample links.

### Bilibili Parser Fix

- Reproduced the Bilibili issue reported from the UI: generic HTML media extraction was returning Bilibili page images instead of the actual video.
- Added a Bilibili-specific parser path:
  - extracts `BV` IDs from public Bilibili video URLs
  - calls Bilibili public `view` API for `cid` and title
  - calls Bilibili public `playurl` API with `fnval=0` to get a single MP4 `durl`
  - returns one `bilibili/video` resource instead of page image resources
- Added per-resource download headers and persisted them through SQLite:
  - `headers_json` column on `resources`
  - backward-compatible migration for existing SQLite databases
  - queue worker passes stored headers to the HTTP downloader
- Confirmed that the real sample `https://www.bilibili.com/video/BV1mWVg6CEd1` can fetch the first 2KB with `206 video/mp4` when using the stored headers.

### Bilibili Verification

- Ran `cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...`: passed.
- Ran `cd frontend && npm run build`: passed.
- Ran `/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build`: passed.
- Ran local API smoke through `http://localhost:8088`:
  - admin login passed
  - Bilibili parse returned exactly one resource: `platform=bilibili`, `type=video`, `contentType=video/mp4`, `sizeBytes=15594904`
  - batch creation produced one task
  - task `#6` completed with status `done` and progress `100`

### Platform Priority Correction

- The must-have v1 platform set is now: Douyin, WeChat Channels, Bilibili, Xiaohongshu.
- Generic page scraping is not considered enough for those platforms. Each needs a platform-specific parser path or an explicit documented blocker.
- Next implementation priority: Douyin, WeChat Channels, and Xiaohongshu public-link parser tests and parsers.

### Download Button And Delete Capability

- Root cause for "download button has no response":
  - frontend used a plain `<a href="/api/files/:id/download" target="_blank">`
  - protected download API requires `Authorization: Bearer ...`
  - browser navigation from an anchor did not include the token, so the request returned `401`
- Fixed file downloading:
  - frontend download action now uses a button to request a short-lived download link
  - backend signs 2-minute file-scoped download tokens so browsers can stream files normally without loading large videos into memory
  - backend `Content-Disposition` now includes ASCII fallback and UTF-8 `filename*`
  - backend sanitizes path separators and Windows/macOS unsafe filename characters for downloads
- Added file deletion:
  - new `POST /api/files/:id/delete`
  - members can delete their own files
  - admins can delete any file
  - deletion removes the physical file and the file-library DB record

### Verification Discipline Update

- Added the project rule that user-facing flows must be verified by clicking real UI buttons in a browser.
- API scripts remain allowed for diagnosis, but they are not final acceptance for login, parsing, queueing, downloading, deleting, or file-library behavior.

### Browser Click Verification

- Changed the local admin password as requested and verified UI login by clicking the login button.
- Rebuilt Docker Compose locally after the download/delete changes.
- Verified from the in-app browser:
  - clicked login with the updated admin password
  - clicked a file-library `下载` button for a test `demo.mp4`
  - browser emitted a native download event
  - clicked the matching `删除` button
  - file library changed from `4 个文件` to `3 个文件`
  - `demo.mp4` count changed from 2 to 1

### Mistakes To Avoid Repeating

- Do not treat API smoke tests as acceptance for UI behavior. The previous Bilibili verification proved download completion in the worker but did not prove the file-library download button worked.
- Do not implement large file download with frontend blob buffering. It can consume too much memory for real videos; use browser-native streaming downloads.
- When copying SQLite out of Docker for local maintenance, restore `/data` ownership afterward. Copying `app.db` back as root caused `attempt to write a readonly database (8)` until `/data` was chowned back to `app:app`.
- Do not use broad patch placement for repeated Vue `<section class="panel">` blocks. The first two `data-testid` attempts landed on the wrong panel and wasted verification time.

## 2026-06-27

### 本次改动

- 增加裸域名链接标准化，自动为像域名的输入补全 `https://`，完整链接和普通文本保持不变。
- 新增动态任务轮询控制器：活动任务每秒刷新，失败三秒重试，禁止重叠请求，退出时停止。
- 下载任务关联返回资源平台和标题。
- 新增 `download_tasks.cleared_at` 向后兼容迁移，以软清空方式保留文件关联。
- 新增 `POST /api/tasks/clear`，按用户权限和可选渠道清空终态任务。
- 前端新增渠道标签、数量、筛选、清空按钮和确认环节。
- 新增 Vitest 和 7 项前端测试；新增解析、数据库和 HTTP 接口测试。
- 新增中文设计文档与实施计划，并将项目文档默认语言规则写入项目 `AGENTS.md`。

### TDD 证据

- 裸 B 站链接测试先失败并返回 `no supported resources found`，实现补全后通过。
- 动态轮询测试先因 `taskPolling` 模块不存在失败，实现后 4 项通过。
- 数据库渠道清空测试先因缺少 `Platform`、`Title` 和 `ClearFinishedTasks` 失败，实现后通过。
- HTTP 清空接口测试先返回 `404`，实现路由后通过。
- 渠道辅助逻辑测试先因 `taskChannels` 模块不存在失败，实现后 3 项通过。

### 已完成验证

- `cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...`：通过。
- `cd frontend && npm test -- --run`：2 个测试文件、7 项测试通过。
- `cd frontend && npm run build`：通过。

### 阻塞与下一步

- Docker 重建命令被当前 Codex 执行额度限制拒绝，未尝试绕过。
- 当前 `localhost:8088` 仍是旧镜像，不能用于新功能验收。
- 下一条命令：

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

- 重建后必须用真实按钮验证：裸 B 站链接识别、加入队列、无需刷新自动完成、文件自动出现、渠道筛选、确认清空、文件仍可下载。
- 工作区尚未提交或推送；最近远端提交为 `ec0c577`。

## 2026-06-28

### 续验结果

- Docker Compose 重建成功，前后端新镜像已启动。
- `http://localhost:8088/` 返回新构建资源，`GET /api/health` 返回成功。
- 通过诊断请求确认管理员任务列表包含 `platform`、`title`、`status` 和 `progress`，数据库兼容迁移已生效。
- 后端 `go test ./...` 再次全部通过。
- 前端 `npm test -- --run` 再次通过 2 个测试文件、7 项测试。
- 前端 `npm run build` 再次通过。

### 尚未完成

- 内置浏览器自动化连接能够注册，但读取已有标签、新建标签和重新加载均持续超时并重置连接。
- 按项目规则未使用 API 诊断替代按钮验收；裸链接识别、动态刷新、渠道切换、确认清空和文件保留仍需真实按钮闭环。

### QoderWork 浏览器闭环验证

- 修复前端默认密码与 `.env` `ADMIN_PASSWORD` 不一致的问题：`App.vue` 中 `password` 初始值从 `admin123456` 改为 `duoshao55`，使预填密码与实际后端密码一致。
- Docker Compose 重建成功，容器正常运行。
- 通过 Chrome 无痕模式真实按钮完成全部闭环验证，期间未手动刷新页面：
  - 登录：点击登录按钮，使用预填密码 `duoshao55` 成功进入管理台。
  - 裸 B 站链接识别：在解析输入框输入 `bilibili.com/video/BV1mWVg6CEd1`（无 `https://`），点击"自动识别"，解析结果显示一条 `bilibili/video` 资源。
  - 加入队列：点击"加入下载队列"，任务出现在下载任务表。
  - 动态轮询：无需手动刷新，任务自动从 `queued` → `running` → `done / 100%`，文件自动出现在文件库。
  - 渠道筛选：点击"B站 7"渠道标签，任务列表仅显示 B 站相关任务。
  - 确认清空：点击"清空当前渠道"，弹出确认对话框显示渠道名称（B站）、可清空数量（7 条）和文件保留提示；点击"确定"后，B 站 7 条任务消失，任务数从 10 降为 3，渠道标签更新为"全部 3"和"直链 3"。
  - 文件保留与下载：文件库仍显示 3 个文件，点击"下载"按钮弹出 macOS 原生保存对话框，文件名 `影视二创_口播剪辑：AI粗剪全包了！.mp4` 正确。
- 后端 `go test ./...` 全部通过。
- 前端 `npm test -- --run` 2 个文件 7 项测试全部通过。
- 前端 `npm run build` 通过。
- 结论：PR #1 全部功能已通过真实浏览器按钮闭环验收，可以合并。

### PR 合并与定版

- PR #1（`codex/live-task-management`）已合并到 `main`（合并提交 `37f6522`）。
- 创建并推送 `v0.1.0` 标签，附带 GitHub Release 说明。
- 版本策略：每完成一个渠道解析并通过浏览器闭环验收即升版打 tag。
- 下一版本目标：抖音公开链接解析。

### 流程改进：文档同步强制规则

- 问题：PR 合并和 v0.1.0 定版后未同步更新开发日志和交接状态，需要老板提醒才补上。
- 根因：原规则只覆盖"交接前"和"每次有意义的会话后"，里程碑事件（合并、打 tag、发 Release）被当成管理操作而非开发操作，跳过了文档更新。
- 修复：在 `AGENTS.md` Change Discipline 中增加"GitHub 同步强制清单"，明确任何 push 都必须包含文档更新。在 `docs/GITHUB_SYNC.md` Session Closeout Flow 中增加里程碑事件触发规则。
- 效果：任何 agent 在执行 push 前都有明确的文档更新检查项，不再依赖自觉。

### Docker 数据卷改为 bind mount

- 将 Docker Compose 数据卷从命名卷 `nas_downloader_data` 改为本地绑定 `../data:/data`。
- 文件直接落在项目目录 `data/downloads/`，可从 Finder 访问和管理。
- 清理旧命名卷 `deploy_nas_downloader_data`。

### 配额用量条功能

- 后端新增 `GET /api/quota` 端点，返回 `usedBytes` 和 `quotaBytes`。
- `usedBytes` 通过已有的 `UserStorageBytes()` 动态计算（`SUM(size_bytes) FROM file_assets`）。
- 前端新增 `Quota` 类型、配额 ref、计算属性（`usagePercent`、`usageClass`）。
- 文件库区域新增用量进度条，颜色随用量变化（绿 < 70%、黄 70-90%、红 > 90%）。
- 用量条随 `loadDashboard()` 自动刷新，下载完成后用量增加，删除文件后用量减少。

### 验证

- 后端 `go test ./...` 全部通过（含新增配额端点测试）。
- 前端 `npm test -- --run` 2 个文件 7 项测试通过。
- 前端 `npm run build` 通过。
- Docker 重建成功。
- 浏览器闭环验收（Chrome 无痕模式，未手动刷新）：
  - 登录后文件库显示用量条"已用 0 B / 50.0 GB"。
  - 下载 B 站视频完成后，用量条更新为"已用 14.9 MB / 50.0 GB"，文件自动出现。
  - 删除文件后，用量条恢复为"已用 0 B / 50.0 GB"。

### 批量文件管理功能

- 后端新增 `POST /api/files/batch-delete`，接受 `{ids: [int64]}`，逐个删除文件记录和物理文件，返回 `{ok, deleted}`。
- 前端文件库新增多选勾选框（每行一个 checkbox）、分页条（每页 10 条）、单页全选/取消全选、批量删除按钮（带选中计数）。
- 批量删除前弹出 `window.confirm` 确认对话框，显示选中数量。
- 删除完成后自动刷新文件列表和配额用量条。
- 新增样式：`.file-row-with-check`（5 列 grid）、`.check-col`、`.file-toolbar`、`.pagination`、`.page-info`。

### 批量管理验证

- 后端 `go test ./...` 全部通过。
- 前端 `npm test -- --run` 7 项测试通过。
- 前端 `npm run build` 通过。
- Docker 重建成功，容器正常运行。
- API 验证：
  - 空 IDs 请求返回 `{"error":"ids required"}`。
  - 不存在的 IDs 返回 `{"deleted":0,"ok":true}`。
  - 配额端点返回 `{"quotaBytes":53687091200,"usedBytes":0}`。
- 浏览器自动化因 Chrome 标签过多导致 AX 树溢出，无法自动操作。需手动验证：勾选、全选、分页切换、批量删除确认。

### 批量下载功能

- 前端文件库工具栏新增"下载选中"按钮，复用已有的 `/api/files/:id/download-link` 端点。
- 选中文件后点击"下载选中"，逐个触发浏览器下载，间隔 300ms 防止浏览器拦截。
- 下载过程中按钮显示"下载中"，完成后自动恢复。
- 无需后端改动。
