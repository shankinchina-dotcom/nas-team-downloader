# NAS Team Resource Downloader

## Project Shape

- `backend/`: Go HTTP API, SQLite persistence, parser, download worker, file library.
- `frontend/`: Vue admin console.
- `deploy/`: Docker and Docker Compose deployment files.
- `docs/`: operator notes and API notes.
- `data/`: runtime SQLite database and downloads. This directory is ignored and must not be committed.

## 唯一代码源与运行目录（重要，先读）

**唯一代码源（canonical）：** `/Users/shankluo/AI/Codex/imgxiugai`
所有功能、文档、submodule 与 Docker 构建定义以本目录 Git 仓库为准。`git commit` / 审查 / 将来 push 只在这里做。

**过渡运行目录（deprecated runtime-only）：** `/Users/shankluo/.grok/worktrees/codex-imgxiugai/httpdows/`
- 这是**独立 Git 对象库**，**不是**本仓库的 linked worktree；历史曾与默认仓分叉（submodule vs vendored `xhs-all-in-one`）。
- **禁止**在 httpdows 继续产生代码 commit、改业务源码、或把它当第二主线。
- 当前 Docker 主栈仍可能从该目录的 compose 启动：bind mount 源指向 `httpdows/` 下的 `deploy/secrets`、`data` 等。用 `docker inspect <容器名> --format '{{range .Mounts}}{{.Type}}: {{.Source}} -> {{.Destination}}{{println}}{{end}}'` 可确认。
- **`data/`、`deploy/secrets/`、`deploy/.env` 暂时仍由 httpdows 运行栈持有，不得迁移**（除非老板在当前闸门单独授权）。写到默认仓 `deploy/secrets/` 不会被现网容器读到。
- 踩坑记录（2026-07-14）：cookie 写到默认仓路径而容器读 httpdows，导致一直用旧 cookie。

## Startup Routine For Any AI Worker

Before making changes, read these files in order:

1. `AGENTS.md`
2. `docs/PROJECT_STATE.md`
3. `docs/DEVELOPMENT_LOG.md`
4. `docs/GITHUB_SYNC.md`
5. **`docs/XHS_STATUS.md`（小红书专用：代码地图、问题记录、失败证据、下一 agent 步骤）**
   — 凡涉及小红书 / XHS / xhs-resolver / XHS-Downloader，**必须先读此文件**，不要只在长日志里搜关键词。

Then run a non-mutating status check:

```bash
find . -maxdepth 2 -type f | sort | sed -n '1,160p'
git status --short
```

If this workspace is not a git repository yet, initialize or connect GitHub only after the owner explicitly asks. Do not create remotes, commits, pushes, deploys, or releases without explicit approval.

## Low Quota / Session Handoff Rule

If an AI worker is close to quota, context, time, or execution limit, stop feature development immediately and switch to handoff mode:

1. Do not start new implementation work.
2. Update `docs/PROJECT_STATE.md` with current status, blockers, and the exact next command or task.
3. Update `docs/DEVELOPMENT_LOG.md` with what changed, what was verified, what failed, and what remains.
4. Update `docs/GITHUB_SYNC.md` if the handoff process itself changed.
5. Run the quickest relevant verification that still fits the remaining budget, or state clearly why it was not run.
6. Commit and push handoff changes to GitHub when GitHub sync is already configured.
7. Final response must include repository URL, branch, latest commit, dirty/clean status, and the next agent's first steps.

This rule exists so Claude, DeepSeek, Codex, or another worker can continue without relying on chat history.

## 子 Agent 额度纪律

- 需要并行实现、独立规格审查或代码质量审查时可以使用子 Agent。
- 同一个未完成任务不得重复创建多个同职责子 Agent；等待超时不等于任务失败，先检查原 Agent 状态。
- 同一任务的修复和复审优先恢复、复用原 Agent，只有原 Agent 明确失败、容量不可用或无法恢复时才替换。
- 子 Agent 完成、失败或不再需要后立即释放，避免占用并发槽位和 5 小时订阅额度。
- 额度不足时不得靠重复创建 Agent 续跑；立即执行上方 Low Quota / Session Handoff Rule。

## Naming

- Go packages use short lowercase names.
- API JSON fields use lower camel case.
- Database tables use plural snake_case names.
- Downloaded files are stored by user and date under the configured download root.
- 如无特殊说明，项目文档、设计文档、开发日志和交接文档使用中文编写。

## Versioning

- 每完成一个渠道的视频链接解析并通过浏览器闭环验证，即打一个 Git tag 并创建 GitHub Release。
- 当前版本：`v0.3.0`（B 站 + 直链 + 抖音公开视频/图文 + 微信视频号公开视频）。
- 后续渠道顺序：小红书。
- 新版本流程：实现 → 测试 → Docker 重建 → 浏览器按钮验收 → 更新文档 → 升版打 tag → 推送。

## Verification

- Backend: `cd backend && go test ./...`
- Frontend: `cd frontend && npm run build`
- Full local smoke: `docker compose -f deploy/docker-compose.yml config`
- User-facing flows must be verified by clicking the actual UI buttons in a browser before claiming completion. API scripts are useful for diagnosis, but they are not enough for final acceptance of login, parsing, queueing, downloading, deleting, or file-library behavior.

## SQLite 数据安全

- 后端容器运行期间，禁止从 macOS 宿主机或另一个进程直接打开 `data/app.db`、`data/app.db-wal` 或 `data/app.db-shm`，包括只读 `sqlite3` 查询。
- 在线排查优先使用应用 API 和容器日志。确需检查 SQLite 时，先停止后端容器并确认进程退出，再复制数据库及 WAL/SHM 文件到独立目录后检查副本。
- 重建、恢复或替换数据库前必须保留原文件，并取得老板明确授权；恢复产物放在忽略提交的 `data/recovery/`。
- NAS 部署必须避免让宿主机文件管理器、索引器或其他 SQLite 工具直接访问运行中的数据库文件。

## Boundaries

- Secrets, tokens, cookies, and `.env` files must not be committed.
- The app listens on HTTP inside the NAS network. HTTPS, public domain, certificates, and rate limiting belong to the external reverse proxy.
- v1 supports public links only. Login-only, private, QR-code, slider, and app-only capture flows are out of scope.
- Parser rule updates are independent of application binary updates.
- GitHub is the source of truth for multi-agent handoff once configured. Pull before work, document changes, verify, then commit and push only when explicitly requested.

## Change Discipline

- Do not remove user files or generated media in `canvas/` or `outputs/`.
- Do not edit deployment secrets or production reverse proxy config without explicit approval.
- Run verification before reporting completion.

### GitHub 同步强制清单

**任何 push 到远端的提交都必须包含最新的文档更新。** 这不是可选的——如果本次会话产生了代码变更、验证结果、里程碑事件（PR 合并、打 tag、发 Release），那么 `docs/DEVELOPMENT_LOG.md` 和 `docs/PROJECT_STATE.md` 必须在同一个 commit 或紧随的 commit 中一起推送。

具体来说，以下每种情况都触发文档更新义务：

- 实现或修改了功能 → 记录改了什么、验证结果。
- 跑了测试或浏览器验收 → 记录通过/失败及证据。
- 合并了 PR → 记录合并提交号、包含的功能、验证结论。
- 打了 tag 或发了 Release → 记录版本号、包含的渠道/功能。
- 发现了 bug 或做了 hotfix → 记录问题、根因、修复方式。
- 额度不足需要交接 → 走 Low Quota 流程（见上方）。

**绝对不允许**只推送代码或只推送 Git 操作（merge/tag/release）而不更新文档。下一个 agent 靠读 GitHub 上的文档无缝接手，漏更文档等于断链。
