# 微信视频号 Cookie 文件化与 Docker 修复实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复 Resolver 镜像缺少微信视频号模块的问题，并将视频号 Cookie 从 Compose 插值环境变量迁移为 NAS 兼容的只读文件。

**Architecture:** Resolver 优先读取 `WECHAT_SPH_COOKIE_FILE`，文件缺失时兼容旧的 `WECHAT_SPH_COOKIE`。Compose 只传文件路径并只读挂载 `deploy/secrets/`，避免 Cookie 原文进入 Compose 插值或容器环境变量。

**Tech Stack:** Python 3.12、pytest、Docker Compose、Go 1.23、Vue/Vitest。

## Global Constraints

- 不得输出、记录、提交 Cookie、token、密码或密钥内容，也不得输出 Cookie 哈希。
- 只允许迁移 `WECHAT_SPH_COOKIE`；`DOUYIN_COOKIE` 保持现状。
- `deploy/secrets/` 权限为 `0700`，`deploy/secrets/wechat_sph_cookie` 权限为 `0600`，并被 Git 忽略。
- Cookie 文件上限为 64 KiB；文件存在时优先于环境变量，空文件表示未配置，文件不存在时回退旧环境变量。
- 不得读取 SQLite，不得删除任务、文件、数据库、卷或镜像。
- 不得 commit、push、tag、release、部署 NAS 或执行网页按钮验收。
- 执行 Agent 发现未知差异、测试失败或密钥迁移异常时立即停止。
- [模型：gpt-5.6-terra；强度：高] -> 边界明确的多文件实现和测试 -> 验证: pytest、Docker build、Compose health。
- [模型：gpt-5.6-sol；强度：高] -> Codex 最终安全与范围审核 -> 验证: 独立 diff、测试和容器证据复核。

---

### Task 1: Resolver Cookie 文件读取

**Files:**
- Create: `resolver/tests/test_wechat_service.py`
- Modify: `resolver/wechat_service.py`

**Interfaces:**
- Produces: `read_cookie_source(cookie_file: str | None, env_cookie: str | None) -> str | None`
- `WechatResolverService.from_env()` 使用 `WECHAT_SPH_COOKIE_FILE` 和 `WECHAT_SPH_COOKIE` 调用该函数。

- [ ] **Step 1: 写红灯测试**

在 `resolver/tests/test_wechat_service.py` 覆盖：文件优先、文件不存在回退环境变量、空文件不回退、结尾换行被去除、超过 `64 * 1024` 字节失败、非法 Cookie 错误不包含密钥。

```python
def test_cookie_file_takes_precedence(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    cookie_file.write_text("hy_token=file-secret\n")
    assert read_cookie_source(str(cookie_file), "hy_token=env-secret") == "hy_token=file-secret"

def test_missing_cookie_file_falls_back_to_environment(tmp_path):
    missing = tmp_path / "missing"
    assert read_cookie_source(str(missing), "hy_token=env-secret") == "hy_token=env-secret"

def test_empty_cookie_file_disables_environment_fallback(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    cookie_file.write_text("")
    assert read_cookie_source(str(cookie_file), "hy_token=env-secret") == ""
```

- [ ] **Step 2: 验证红灯**

Run: 临时 Python 3.12 测试容器安装 `resolver/requirements-dev.txt` 后执行 `pytest -q resolver/tests/test_wechat_service.py`。

Expected: 因 `read_cookie_source` 尚不存在而失败。

- [ ] **Step 3: 最小实现**

在 `resolver/wechat_service.py` 中使用 `pathlib.Path` 读取最多 `64 * 1024 + 1` 字节。文件存在时返回去除单个文本结尾换行后的内容；文件不存在时返回旧环境变量；其他读取错误和超限只抛固定错误文案，不包含路径中的密钥内容或文件内容。

`WechatResolverService.from_env()` 改为：

```python
raw_cookie = read_cookie_source(
    os.environ.get("WECHAT_SPH_COOKIE_FILE"),
    os.environ.get("WECHAT_SPH_COOKIE"),
)
cookies = parse_cookie_header(raw_cookie)
```

- [ ] **Step 4: 验证绿灯和全量 Resolver 测试**

Run: `pytest -q resolver/tests/test_wechat_service.py`。

Expected: 新测试全部通过。

Run: `pytest -q resolver/tests`。

Expected: 全部通过，仅允许已有的 Starlette/httpx 弃用警告。

### Task 2: Docker、Compose 与本机密钥迁移

**Files:**
- Modify: `resolver/Dockerfile`
- Modify: `deploy/docker-compose.yml`
- Modify: `deploy/.env.example`
- Modify: `.gitignore`
- Modify: `docs/DEPLOY_NAS.md`
- Secret migration: `deploy/.env` -> `deploy/secrets/wechat_sph_cookie`（均不得提交）

**Interfaces:**
- Consumes: `WECHAT_SPH_COOKIE_FILE` from Task 1.
- Produces: `/run/secrets/wechat_sph_cookie` read-only container path.

- [ ] **Step 1: 修复 Resolver 镜像文件清单**

把 Dockerfile 的应用复制行改为：

```dockerfile
COPY app.py service.py wechat_service.py upstream.txt THIRD_PARTY_NOTICES.md ./
```

- [ ] **Step 2: 改为只读密钥目录挂载**

Resolver Compose 配置删除 `WECHAT_SPH_COOKIE: ${WECHAT_SPH_COOKIE:-}`，增加：

```yaml
environment:
  WECHAT_SPH_COOKIE_FILE: /run/secrets/wechat_sph_cookie
volumes:
  - ./secrets:/run/secrets:ro
```

保持 `DOUYIN_COOKIE` 原配置不变。

- [ ] **Step 3: 更新忽略规则、示例和 NAS 文档**

- `.gitignore` 增加 `deploy/secrets/`。
- `.env.example` 删除视频号 Cookie 原文变量，改为中文注释说明 Cookie 放在 `deploy/secrets/wechat_sph_cookie`。
- `DEPLOY_NAS.md` 写明 `mkdir -p deploy/secrets`、`chmod 700 deploy/secrets`、安全写入 Cookie、`chmod 600`、更新后重建 Resolver；禁止把 Cookie 粘贴到命令行参数、日志或 Git。

- [ ] **Step 4: 安全迁移当前本机 Cookie**

使用不会打印值的本地脚本读取 `.env` 中 `WECHAT_SPH_COOKIE=` 后的完整原始文本，写入目标文件；仅验证目标文件非空且权限正确。迁移成功后把 `.env` 中该变量保留为空值。不得输出 Cookie、哈希或派生片段。

若源变量缺失、为空、重复出现或目标文件写入失败，立即停止且不得清空源值。

- [ ] **Step 5: 配置和镜像验证**

Run: `docker compose --env-file deploy/.env -f deploy/docker-compose.yml config --quiet`。

Expected: 退出 0，且不再出现由视频号 Cookie 引起的变量插值警告。

Run: `docker compose --env-file deploy/.env -f deploy/docker-compose.yml build douyin-resolver`。

Expected: 退出 0，镜像内 `/app/wechat_service.py` 存在。

### Task 3: 全量验证与本地栈恢复

**Files:**
- Modify: `docs/PROJECT_STATE.md`
- Modify: `docs/DEVELOPMENT_LOG.md`

- [ ] **Step 1: 自动化回归**

Run: Docker Go 1.23 `gofmt -d` 检查和 `go test ./... -count=1`。

Run: Resolver 临时测试容器 `pytest -q resolver/tests`。

Run: `cd frontend && npm test -- --run && npm run build`。

Expected: 全部退出 0。

- [ ] **Step 2: 原始 Dockerfile 重建并启动**

Run: `docker compose --env-file deploy/.env -f deploy/docker-compose.yml build`。

Run: `docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --force-recreate`。

Expected: Resolver 健康，后端和前端运行；不得使用 `down -v`。

- [ ] **Step 3: 健康与密钥安全验证**

- `docker compose ... ps` 显示三个服务运行，Resolver 健康。
- `http://localhost:${WEB_PORT}` 返回前端页面，`/api/health` 返回成功；当前本机 `WEB_PORT=8088`。
- `/wechat/health` 通过容器内请求显示 Cookie 已配置，但不得输出 Cookie。
- `docker inspect` 验证 Resolver 环境变量中不存在 `WECHAT_SPH_COOKIE=` 原文，只存在文件路径变量。

- [ ] **Step 4: 更新中文进度源并停止**

在 `PROJECT_STATE.md` 和 `DEVELOPMENT_LOG.md` 记录改动、测试、容器状态、未执行网页验收、未提交和未推送。执行 Agent 按 Gate 报告格式停止并把 `Next Owner` 交给 Codex。
