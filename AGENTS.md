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

## Naming

- Go packages use short lowercase names.
- API JSON fields use lower camel case.
- Database tables use plural snake_case names.
- Downloaded files are stored by user and date under the configured download root.

## Verification

- Backend: `cd backend && go test ./...`
- Frontend: `cd frontend && npm run build`
- Full local smoke: `docker compose -f deploy/docker-compose.yml config`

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
