# GitHub Sync Design

## Goal

Make the project easy to continue across Codex, Claude, DeepSeek, or any other coding worker when one tool runs out of quota.

## Source Of Truth

Once configured, GitHub is the source of truth:

- `main`: stable branch only.
- Feature branches: `feature/<short-topic>` or `fix/<short-topic>`.
- Pull before starting work.
- Commit only verified, scoped changes.
- Push only after explicit owner approval.

## Required Startup Flow

Every worker must start with:

```bash
cat AGENTS.md
cat docs/PROJECT_STATE.md
cat docs/DEVELOPMENT_LOG.md
cat docs/GITHUB_SYNC.md
git status --short
```

If a remote exists:

```bash
git remote -v
git branch --show-current
git fetch --all --prune
```

Do not run `git pull`, create branches, commit, or push unless the current task explicitly asks for Git operations.

## Session Closeout Flow

每次向远端 push 之前（不限于交接），都必须执行以下清单：

1. Run relevant verification commands.
2. Update `docs/PROJECT_STATE.md`：当前状态、已完成的功能、下一步。
3. Append to `docs/DEVELOPMENT_LOG.md`：
   - date
   - changed files or modules
   - verification result
   - known blockers
   - next steps
4. 将文档变更与代码变更一起 commit 和 push（同一个 commit 或紧随 commit）。
5. Summarize whether there are uncommitted changes.

### 里程碑事件同样触发文档更新

以下操作不是交接，但仍然必须同步更新文档后再 push：

- PR 合并（记录合并提交号、功能清单、验收结论）
- 打 tag 或发 Release（记录版本号、包含的渠道和功能）
- Docker 重建并验证通过（记录容器状态和验收结果）
- 任何产生 push 的操作

**原则：下一个 agent 只靠读 GitHub 仓库就能无缝接手。漏更文档等于断链。**

## Low Quota Emergency Handoff

When the current AI worker is about to run out of quota, context, or execution time, GitHub sync becomes the priority over continued development.

Required emergency sequence:

```bash
git status -sb
```

Then update:

- `docs/PROJECT_STATE.md`: current implementation state, blockers, next command.
- `docs/DEVELOPMENT_LOG.md`: latest actions, verification evidence, failures, remaining work.
- `docs/GITHUB_SYNC.md`: only if the handoff process changed.

If tests cannot be run due to quota, record that explicitly in `docs/DEVELOPMENT_LOG.md`. Do not claim success without verification.

If GitHub remote is configured and the owner has already approved sync for this project, commit and push:

```bash
git add AGENTS.md docs backend frontend deploy .gitignore
git commit -m "docs: update handoff state"
git push
```

The final handoff message must tell the next agent:

- repo URL
- branch
- latest commit
- whether the worktree is clean
- exact first files to read
- exact next command to run

## Commit Style

Use concise conventional commits:

- `docs: add collaboration handoff notes`
- `feat: add invite-based auth`
- `feat: add download task queue`
- `test: cover parser behavior`
- `deploy: add docker compose`

## Repository Setup Plan

Only after explicit approval:

```bash
git init
git add AGENTS.md docs backend frontend deploy .gitignore
git commit -m "chore: initialize nas downloader"
git branch -M main
git remote add origin <github-repo-url>
git push -u origin main
```

If the owner wants a private repo created through GitHub, use the GitHub connector or `gh repo create` only after approval.

## Conflict Rules

- Never overwrite another worker's changes blindly.
- If `git status --short` shows unrelated edits, preserve them and work around them.
- If a merge conflict appears, stop and document the conflicted files unless the task explicitly asks to resolve conflicts.
