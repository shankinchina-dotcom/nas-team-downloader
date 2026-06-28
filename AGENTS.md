# NAS Team Resource Downloader

## Project Shape

- `backend/`: Go HTTP API, SQLite persistence, parser, download worker, file library.
- `frontend/`: Vue admin console.
- `deploy/`: Docker and Docker Compose deployment files.
- `docs/`: operator notes and API notes.
- `data/`: runtime SQLite database and downloads. This directory is ignored and must not be committed.

## Startup Routine For Any AI Worker

Before making changes, read these files in order:

1. `AGENTS.md`
2. `docs/PROJECT_STATE.md`
3. `docs/DEVELOPMENT_LOG.md`
4. `docs/GITHUB_SYNC.md`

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

## Naming

- Go packages use short lowercase names.
- API JSON fields use lower camel case.
- Database tables use plural snake_case names.
- Downloaded files are stored by user and date under the configured download root.
- 如无特殊说明，项目文档、设计文档、开发日志和交接文档使用中文编写。

## Versioning

- 每完成一个渠道的视频链接解析并通过浏览器闭环验证，即打一个 Git tag 并创建 GitHub Release。
- 当前版本：`v0.1.0`（B 站 + 直链）。
- 后续渠道顺序：抖音 → 微信视频号 → 小红书。
- 新版本流程：实现 → 测试 → Docker 重建 → 浏览器按钮验收 → 更新文档 → 升版打 tag → 推送。

## Verification

- Backend: `cd backend && go test ./...`
- Frontend: `cd frontend && npm run build`
- Full local smoke: `docker compose -f deploy/docker-compose.yml config`
- User-facing flows must be verified by clicking the actual UI buttons in a browser before claiming completion. API scripts are useful for diagnosis, but they are not enough for final acceptance of login, parsing, queueing, downloading, deleting, or file-library behavior.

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
- Update `docs/DEVELOPMENT_LOG.md` after each meaningful development session with date, summary, verification, and next steps.
