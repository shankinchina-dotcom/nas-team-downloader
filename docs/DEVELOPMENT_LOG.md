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
