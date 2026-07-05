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

## 2026-06-30

### 抖音双引擎实现

- 完成 Resolver Sidecar、固定上游依赖、视频/图文标准化、候选媒体代理、健康与只读更新检查。
- 完成 Go SSR 快速路径、Sidecar 降级、状态 API、错误映射和 Resolver 内网 URL 安全校验。
- 完成下载器有限重试和完整性校验；收紧为仅重试 408、429、5xx、网络错误和传输中断，空响应与非网络客户端错误不重试。
- 完成前端 Resolver 状态和检查按钮；状态接口失败与任务/文件/配额刷新解耦。
- 完成 Compose 三容器和 NAS 中文部署文档；实际 `.env` 未修改。

### TDD 与代码审查修复

- SSR CDN 候选丢失：增加配置 Resolver 时的安全媒体代理，并证明图文 index 与 Sidecar 一致后才代理。
- SSR 代理白名单：Go 与 Sidecar 同步允许 `douyinpic.com`、`douyinvod.com`、`byteimg.com`、`snssdk.com`、`douyin.com` 及其子域；全部候选被过滤时保留直链。
- 下载器：新增 503 后成功、长度不足三次失败、4xx 不重试、退避期间取消、空响应不重试、非 HTTP 协议不重试和文件 Close 错误测试。
- 前端：新增 Resolver 文案、空版本号、状态 best-effort 加载测试。
- 子 Agent 使用规则：老板指出 5 小时订阅额度有限；同一任务不得因等待或额度中断重复创建同职责 Agent，完成后立即释放。

### 自动化验证

- Resolver 全量测试此前 51 项通过。
- 后端 Task 5 后全量测试、download race 和 `go vet ./...` 通过。
- 最新真实 SSR 结构修复后，parser 全量测试通过；后端全量尚需重跑。
- 前端 3 个测试文件、10 项测试通过，生产构建通过。
- `git diff --check` 在文档更新前通过。

### Docker 与按钮验证

- 使用独立 Compose 项目 `nas-downloader-douyin`、端口 `8089` 启动三容器，Resolver 健康，后端与 Resolver 无宿主机端口。
- `GET http://localhost:8089/api/health` 返回成功。
- 浏览器真实点击登录通过，Resolver 状态显示正常和固定版本 `b73c22a`。
- 点击“检查解析器更新”返回 `upstream_check_failed`；主任务和文件面板不受影响。
- 老板提供的短链点击解析返回 `detail_unavailable`，随后按系统化调试流程定位，不把失败当成功。

### 真实问题根因

- `https://v.douyin.com/FtEtnpSrLic/` 目标作品已下架/失效，公开页面显示作品不存在。
- 无 Cookie Sidecar 详情 API 收到空 200（anti-bot）。
- `www.douyin.com/video/{id}` 当前不再携带 SSR Router Data，但 `www.iesdouyin.com/share/video/{id}/` 和图文 `/share/note/{id}/` 仍有。
- 真实 Router Data 的 `videoInfoRes` 在路由对象顶层；旧 fixture 多包了一层 `page`。已新增真实结构红灯测试，修复直链到官方分享页的规范化，并兼容两种层级。
- 首次规范化实现错误处理了短链查询参数，导致安全回归测试失败；已限制为仅 `/video/{id}` 和 `/note/{id}` 直达路径，恶意跳转拦截测试重新通过。

### 当前阻塞与交接

- 最新后端镜像已重建，但内置浏览器随后断开，标签读取持续超时，未能完成最新修复后的按钮复验。
- 尝试用本地 API 做诊断时，5 小时执行额度耗尽，命令被拒绝；没有绕过限制。
- 当前工作区未提交、未推送；分支 `codex/douyin-dual-engine`。
- 下一步先跑后端全量测试，再在 `http://localhost:8089/` 用视频 `7656352827400293682` 和图文 `7656991689156214410` 做真实按钮闭环，最后做 20 条链接连续 3 轮批量验证。

## 2026-07-01

### 真实按钮闭环

- 视频 `https://www.douyin.com/video/7656352827400293682`：点击“自动识别”和“加入下载队列”后，任务无需刷新自动更新为 `done / 100%`，文件库自动出现 123.5 MB 文件。
- 图文 `https://www.douyin.com/note/7656991689156214410`：识别出 1 张图片，任务无需刷新完成，文件库增加约 1023.8 KB。
- 点击图文文件“下载”真实触发浏览器下载事件。
- 点击单项“删除”后文件数从 2 回到 1，配额从 124.5 MB 回到 123.5 MB。
- 创建两个图文文件记录，勾选后点击“删除选中 (2)”并确认；文件数从 3 回到 1，配额从 125.5 MB 回到 123.5 MB。

### 批量问题、根因与修复

- 20 行相同作品首次解析耗时长；根因是输入阶段只按完整 URL 去重，带不同查询参数的同一作品会重复请求。
- 新增红灯测试，确认同一抖音作品的不同查询参数会发出 2 次请求；修复后按 `作品类型 + aweme ID` 去重，只请求一次。
- 串行批量压测第三轮超过 Nginx 默认 60 秒，前端收到 504 HTML 后显示 `Unexpected token '<'`。
- 新增批量并发红灯测试，改为有序、最多 2 路解析并发；测试同时覆盖并发上限和结果顺序，parser race 测试通过。
- 新增前端 API 红灯测试：非 JSON 504 不再直接 `JSON.parse`，现在显示 `HTTP 504`。
- 删除真实下载已证明不再使用的 Go SSR 代理候选代码；SSR 成功保持 CDN 直链，Sidecar 只在 SSR 失败时降级。

### 批量压测记录

- 压测输入是同一有效图文作品的 20 个变体，只用于队列和反爬压力诊断，不能代表 20 个不同作品。
- 旧串行实现：一轮解析出 15 个候选且 15/15 下载成功；一轮 20/20 解析和下载成功；第三轮 Nginx 504。
- 并发优化后：一轮 20 个候选在 15 秒内解析完成，20/20 下载成功，无任务卡死、空文件或新增下载错误。
- 继续压测后，Resolver 日志证明 20 个 SSR 请求全部触发反爬并降级；无 Cookie Sidecar 详情接口返回空 200，重试后 502，最终再次触发 504。
- 最终结论：无 Cookie 环境未通过连续 3 轮稳定性验收，不能发布 `v0.2.0`。必须配置有效 `DOUYIN_COOKIE`，并使用 20 个不同的公开作品重新验收。

### 自动化与 Docker 验证

- Resolver：`/private/tmp/nas-resolver-venv/bin/python -m pytest -q`，53 项通过；存在 1 条 Starlette/httpx 弃用警告。
- 后端：`go test -count=1 ./...` 与 `go vet ./...` 通过；`go test -race -count=1 ./internal/parser` 通过。
- 前端：`npm test -- --run`，4 个测试文件、12 项通过；`npm run build` 通过。
- Compose：`config --quiet` 通过；最终前端、后端、Resolver 三镜像重建并启动，`GET http://localhost:8089/api/health` 返回 `{"ok":true}`。
- Resolver 容器实际用户为 `uid=999(app) gid=999(app)`；最终网页点击登录通过，显示 Resolver 正常版本 `b73c22a`。
- 实际 `deploy/.env` 未修改，Cookie、密钥和 token 未进入工作区。

### 最终代码审查修复

- Sidecar 和 Go 下载器在未发送 Range 时只接受 HTTP 200，拒绝 206 分片，避免残片按自身 Content-Length 被误判完整。
- 无 Cookie 的空详情改为 `cookie_required`；已配置 Cookie 仍被上游拒绝改为 `upstream_rejected`，Go 保留该错误码。
- 解析并发由“每条输入一个 goroutine + 信号量”改为固定 2 worker；200 条阻塞输入测试确认不会按输入数量增长 goroutine。
- Resolver 状态改为后台 best-effort 加载，登录、加入队列和手工刷新不再等待状态请求完成。
- Resolver 容器切换为非 root 用户；项目 `.gitignore` 增加 Python 字节码和 pytest 缓存规则。
- 未实现流传输开始后的候选热切换：一旦响应头已发送就无法无损换源。Go 完整性校验会拒绝残片并重试，但重复命中首候选仍是已知可用性风险。

### Git 与下一步

- 分支：`codex/douyin-dual-engine`；基线提交：`0eedbba`；工作区仍未提交、未推送。
- 下一步：老板提供有效 Cookie 后写入本机忽略的 `deploy/.env`，重建容器，用 20 个不同作品连续完成 3 轮按钮验收。
- 批量验收通过前不 commit、不 push、不打 `v0.2.0` tag、不发 Release，也不开始微信视频号开发。

## 2026-07-05

### 抖音批量 403 根因与修复

- 有效 Cookie 写入本机忽略的 `deploy/.env` 后，第一轮 20 个不同公开视频/图文作品下载全部成功；第二轮出现 1 个 HTTP 403。
- 失败任务保存的是 `aweme.snssdk.com` 临时 CDN 直链，而首轮同作品使用的是 Resolver `/media/{aweme_id}/{index}` 代理地址。
- 根因是 Go 解析顺序仍为 SSR 优先：SSR 偶尔成功时直接持久化短期直链，绕过带 Cookie 的 Resolver 媒体代理，批量请求时可能被抖音拒绝。
- 先新增红灯测试，确认“配置 Resolver 仍返回 SSR 直链”和“未知 502 不重试”；测试按预期失败。
- 修复后，配置 Resolver 时只接受 Resolver 标准资源；未配置时保留 SSR。网络错误、429 和未知 5xx 最多尝试 3 次，明确业务错误直接返回。
- 相关回归测试更新为：配置 Resolver 后不得降级保存视频或图文 SSR 临时直链。
- 代码审查发现非 JSON 429/5xx 和响应体断流会在状态分类前返回，实际无法重试；补充红灯测试后保留响应状态并将读取中断分类为可重试错误。
- 重试测试现覆盖 JSON/非 JSON 429 与 5xx、响应体断流、三次失败上限，以及三类明确业务错误只请求一次。

### 自动化验证

- 后端：`golang:1.23-alpine` 容器执行 `go test ./... -count=1`，全部通过。
- Resolver：临时测试容器执行 `pytest -q`，53 项通过；存在 1 条 Starlette/httpx 弃用警告。
- 前端：`npm run build` 通过。
- Docker：`nas-downloader-douyin` 三镜像重建成功。
- 最终代码审查补丁完成后，Docker BuildKit 拉取 `alpine:3.21` 元数据持续失败；未重启 Docker Desktop，改用当前项目后端镜像作为等价本地运行时基底，只覆盖重新编译的 Go 二进制。
- 最终后端镜像 ID 已更新并重启；通过应用 API 验证重启后仍为 60 个 `done` 任务和 60 个文件。仓库 Dockerfile 未修改，NAS 部署前仍需恢复网络后执行原始 Dockerfile 干净构建。
- Docker 网络恢复后，使用仓库原始三个 Dockerfile 执行 `docker compose build --no-cache`；后端、前端和 Resolver 均完成无缓存构建，不再依赖临时运行时基底。
- 三容器使用干净构建镜像强制重建后，Resolver 健康，`GET /api/health` 返回 `{"ok":true}`；任务数、文件数和磁盘下载文件数均为 0。

### SQLite 测试库事故

- 重建后后端循环报 `migrate database: file is not a database (26)`；检查发现 `data/app.db` 首页被清零，下载目录仍完整。
- 事故前使用 macOS `sqlite3` 直接读取了后端容器正在使用的 WAL 数据库。虽然不能仅凭现有证据证明唯一根因，但该跨环境并发访问存在不可接受的数据损坏风险。
- 立即停止容器，未覆盖原库；使用 SQLite `.recover` 生成恢复 SQL 和独立检查库。
- 经老板授权，将损坏库和恢复产物归档到忽略提交的 `data/recovery/`，初始化全新测试库。
- `AGENTS.md` 已增加强制规则：容器运行时禁止宿主机或其他进程直接打开数据库；离线检查前必须停后端并检查副本。

### 三轮真实按钮验收

- 使用 19 个公开视频作品和 1 个公开图文作品，在 `http://localhost:8089/` 重新登录后执行验收。
- 每轮均实际填写链接、点击“自动识别”，结果为 `20/20`；随后点击“加入下载队列”。
- 第 1 轮：任务 20，完成 20，错误 0，文件数无刷新动态到 20。
- 第 2 轮：累计任务 40，完成 40，错误 0，文件数无刷新动态到 40。
- 第 3 轮：累计任务 60，完成 60，错误 0，文件数无刷新动态到 60。
- 最终状态：`done=60`、`error=0`、`queued=0`、`running=0`、`canceled=0`。抖音连续三轮批量稳定性门槛通过。

### Git 状态

- 分支：`codex/douyin-dual-engine`；本轮稳定性功能提交：`1d2d5cb`。
- 功能提交和紧随的交接文档同步提交已一起推送，Draft PR #2 已更新。
- 未创建 `v0.2.0` tag 或 Release；发布动作仍需老板单独授权。

### 验收数据清理

- 经老板明确要求清理全部下载任务文件。
- 网页实际点击“全选当页”与“删除选中 (10)”，确认框通过后文件数从 60 降至 50，证明批量删除按钮闭环正常。
- 剩余 50 个文件通过同一业务层的 `/api/files/batch-delete` 一次删除；随后在网页选择“抖音 60”，点击“清空当前渠道”并确认。
- 页面最终显示任务数 0、文件数 0，配额 `usedBytes=0`。
- 旧测试库损坏后遗留 39 个无数据库记录的孤立下载文件，合计 1,063,028,497 字节；按本次“全部清理”授权删除。
- `data/downloads/` 最终文件数 0、子目录数 0；`data/recovery/` 中的损坏数据库与恢复产物不属于下载文件，按恢复记录要求保留。

### PR 合并与 v0.2.0 发布

- Draft PR #2 标记为可审查后合并到 `main`，合并提交为 `6df097c`。
- 发布前重新执行 Go 全量测试与 `go vet`、前端 12 项测试和生产构建、Resolver 53 项测试、Compose 配置检查，全部通过；Resolver 保留 1 条 Starlette/httpx 弃用警告。
- 使用仓库原始三个 Dockerfile 完成无缓存干净构建，三容器重启后健康接口正常，任务数、文件数和下载目录残留均为 0。
- 创建并推送 `v0.2.0` tag，发布 GitHub Release：<https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.2.0>。
- `v0.2.0` 支持 B 站、直链和抖音公开视频/图文；下一渠道为微信视频号，小红书排在其后。
