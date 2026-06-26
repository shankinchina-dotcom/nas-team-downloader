# Project State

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
