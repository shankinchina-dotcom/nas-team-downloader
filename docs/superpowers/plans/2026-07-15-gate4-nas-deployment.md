# Gate 4 NAS Deployment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将 XHS_ALL_IN_ONE 收敛到同域名 `/xhs/`，通过私有 GHCR 双架构镜像在 Mac 完成切换验收，并部署到原装 2GB 的群晖 DS220+ 试运行。

**Architecture:** DSM 只把整个域名转发到主前端 `8088`；主前端 Nginx 将 `/api/` 转发给 Go 后端，将 `/xhs/api/` 与 `/xhs/` 转发给 XHS 容器。XHS 修复进入受控 fork，主仓固定 submodule commit；NAS 只拉取 GHCR 的 `linux/amd64` 镜像，不执行源码构建。

**Tech Stack:** Go、Vue 3、React/Vite、FastAPI、Nginx、Docker Compose、Git submodule、GitHub Actions、GHCR、Synology Container Manager。

## Global Constraints

- 唯一主仓：`/Users/shankluo/AI/Codex/imgxiugai`；禁止在 `httpdows` 写业务 commit。
- 当前运行数据、secrets 和 `.env` 在明确切换步骤前不得迁移或打印。
- 运行中的 SQLite 不得打开；复制前必须停止相应容器并确认进程退出。
- XHS 旧数据只备份，新栈使用空白 XHS 数据目录和新密钥，不做 schema 或密文迁移。
- DS220+ 原装 2GB：下载并发 1，不运行废弃 `xhs-resolver`，未通过资源验收不得标记正式部署。
- 用户可见流程必须通过真实网页按钮闭环验证。
- 每个子闸门由执行 Agent 回报，Codex 审核后才能进入下一项；老板已授权 Codex 自审放行。
- Cloudflare 不属于本计划；不得修改 DNS、Tunnel、WAF 或公网安全策略。
- 主仓 push、tag 和 Release 只能在代码、文档、Mac 验收均通过后执行；不得 force-push。

---

### Task 1: 建立受控 fork 与失败测试（Gate 4A）

**Files:**
- Modify in fork: `frontend/src/lib/api.ts`
- Modify in fork: `frontend/src/app/router.tsx`
- Modify in fork: `frontend/vite.config.ts`
- Create in fork: `frontend/src/lib/base-path.ts`
- Modify in fork: `tests/backend/test_api.py`
- Create in fork: `backend/app/core/urls.py`

**Interfaces:**
- Produces: `publicApiPath(path: string): string`、`routerBasePath: string`、`public_api_path(path: str) -> str`、`strip_public_api_path(path: str) -> str`。
- Consumes: Vite `import.meta.env.BASE_URL` 和后端 `PUBLIC_BASE_PATH`。

- [ ] **Step 1: 创建 fork 并固定工作分支**

Run:
```bash
gh repo fork cv-cat/XHS_ALL_IN_ONE --org shankinchina-dotcom --clone=false
git -C xhs-all-in-one remote add controlled https://github.com/shankinchina-dotcom/XHS_ALL_IN_ONE.git
git -C xhs-all-in-one fetch controlled
git -C xhs-all-in-one switch -c codex/gate4-base-path 93fbba2
```

Expected: fork 存在；submodule 工作树位于新分支，未修改主仓 submodule 指针。

- [ ] **Step 2: 写前端基础路径失败测试**

在 `tests/backend/test_api.py` 增加源码契约测试，要求：

```python
def test_frontend_uses_configurable_public_base_path():
    base_source = open("frontend/src/lib/base-path.ts", encoding="utf-8").read()
    api_source = open("frontend/src/lib/api.ts", encoding="utf-8").read()
    router_source = open("frontend/src/app/router.tsx", encoding="utf-8").read()
    assert "import.meta.env.BASE_URL" in base_source
    assert "publicApiPath" in api_source
    assert "routerBasePath" in router_source
    assert 'baseURL: "/api"' not in api_source
```

Run: `cd xhs-all-in-one && pytest tests/backend/test_api.py -q`

Expected: FAIL，因为 `base-path.ts` 和新接口尚不存在。

- [ ] **Step 3: 写后端公开路径失败测试**

在 `tests/backend/test_api.py` 增加：

```python
def test_public_api_path_supports_root_and_xhs_prefix(monkeypatch):
    from backend.app.core.config import get_settings
    from backend.app.core.urls import public_api_path, strip_public_api_path

    monkeypatch.setenv("PUBLIC_BASE_PATH", "/xhs")
    get_settings.cache_clear()
    assert public_api_path("files/media/a.jpg") == "/xhs/api/files/media/a.jpg"
    assert strip_public_api_path("/xhs/api/files/media/a.jpg") == "files/media/a.jpg"
    monkeypatch.setenv("PUBLIC_BASE_PATH", "")
    get_settings.cache_clear()
    assert public_api_path("files/media/a.jpg") == "/api/files/media/a.jpg"
```

Run: `cd xhs-all-in-one && pytest tests/backend/test_api.py::test_public_api_path_supports_root_and_xhs_prefix -q`

Expected: FAIL，因为 `urls.py` 和 `public_base_path` 尚不存在。

### Task 2: 实现 XHS `/xhs/` 基础路径（Gate 4A）

**Files:**
- Create in fork: `frontend/src/lib/base-path.ts`
- Modify in fork: `frontend/vite.config.ts`
- Modify in fork: `frontend/src/app/router.tsx`
- Modify in fork: `frontend/src/lib/api.ts`
- Modify in fork: `frontend/src/pages/settings/settings-page.tsx`
- Modify in fork: `frontend/src/pages/platforms/xhs/drafts-page.tsx`
- Modify in fork: `frontend/src/pages/platforms/xhs/rewrite-page.tsx`
- Modify in fork: `frontend/src/pages/platforms/xhs/image-studio-page.tsx`
- Modify in fork: `backend/app/core/config.py`
- Create in fork: `backend/app/core/urls.py`
- Modify in fork: `backend/app/core/deps.py`
- Modify in fork: `backend/app/api/files.py`
- Modify in fork: `backend/app/api/drafts.py`
- Modify in fork: `backend/app/api/notes.py`
- Modify in fork: `backend/app/api/platforms/xhs/analytics.py`
- Modify in fork: `backend/app/services/ai_service.py`
- Modify in fork: `backend/app/adapters/xhs/creator_api_adapter.py`

**Interfaces:**
- `publicApiPath("auth/login")` returns `/api/auth/login` at root and `/xhs/api/auth/login` under `/xhs/`.
- `public_api_path("files/media/a.jpg")` returns a browser-visible absolute path.
- `strip_public_api_path()` converts browser-visible media paths back to storage-relative API paths.

- [ ] **Step 1: 实现前端路径函数**

`frontend/src/lib/base-path.ts`:

```ts
const baseUrl = import.meta.env.BASE_URL || "/";
const normalizedBase = `/${baseUrl.replace(/^\/+|\/+$/g, "")}`;

export const routerBasePath = normalizedBase === "/" ? "/" : normalizedBase;

export function publicApiPath(path: string): string {
  const suffix = path.replace(/^\/+/, "");
  return `${routerBasePath === "/" ? "" : routerBasePath}/api/${suffix}`;
}

export function isPublicApiPath(value: string): boolean {
  return value.startsWith(publicApiPath(""));
}
```

- [ ] **Step 2: 配置 Vite 与 Router**

`frontend/vite.config.ts` 从 `VITE_BASE_PATH` 读取基础路径，默认 `/`；开发代理匹配 `${basePath}api` 并在转发前移除基础路径。`BrowserRouter` 使用 `routerBasePath`。

Run: `cd xhs-all-in-one/frontend && VITE_BASE_PATH=/xhs/ npm run build`

Expected: 构建成功，`dist/index.html` 中静态资源 URL 以 `/xhs/` 开头。

- [ ] **Step 3: 替换前端硬编码 API 路径**

Axios `baseURL`、原生 `fetch`、支付图片和三个媒体 URL 判定点全部调用 `publicApiPath()` 或 `isPublicApiPath()`；禁止新增字符串拼接形式的 `"/api/"`。

Run:
```bash
rg -n 'fetch\("/api|baseURL: "/api|src="/api|startsWith\("/api/' xhs-all-in-one/frontend/src
```

Expected: 无输出。

- [ ] **Step 4: 实现后端公开路径函数并替换生产者**

在 `Settings` 增加 `public_base_path: str = ""`。`urls.py` 规范化前缀，拒绝尾部 `/` 差异；所有媒体、导出和下载 URL 通过 `public_api_path()` 生成。内部消费者使用 `strip_public_api_path()`，同时兼容根路径历史值。

Run: `cd xhs-all-in-one && pytest tests/backend -q`

Expected: 全部通过。

- [ ] **Step 5: 验证根路径与 `/xhs/` 两种构建**

Run:
```bash
cd xhs-all-in-one/frontend && npm run build
cd xhs-all-in-one/frontend && VITE_BASE_PATH=/xhs/ npm run build
```

Expected: 两次均成功。

### Task 3: 将 Gate 2/3 修复迁入 fork 源码（Gate 4A）

**Files:**
- Modify in fork: `frontend/src/lib/api.ts`
- Modify in fork: `backend/app/core/config.py`
- Modify in fork: `backend/app/api/auth.py`
- Modify in fork: `tests/backend/test_api.py`

- [ ] **Step 1: 写 `_authRetry`、注册和密钥失败测试**

测试必须覆盖：refresh 请求携带 `_authRetry`；`REGISTRATION_ENABLED=false` 返回 403；生产环境默认、空或少于 32 字符密钥启动失败；环境变量覆盖 YAML。

Run: `cd xhs-all-in-one && pytest tests/backend/test_api.py -q`

Expected: 新测试先失败。

- [ ] **Step 2: 迁移最小修复**

把当前 `deploy/xhs-aio/Dockerfile` 中 Gate 2/3 的逻辑按原行为写进 fork 源码，不扩大安全功能范围。

Run:
```bash
cd xhs-all-in-one && pytest tests/backend -q
cd xhs-all-in-one/frontend && VITE_BASE_PATH=/xhs/ npm run build
```

Expected: 全部通过。

- [ ] **Step 3: 提交并推送 fork 分支**

Run:
```bash
git -C xhs-all-in-one add frontend backend tests
git -C xhs-all-in-one commit -m "fix: support proxied base path and secure auth config"
git -C xhs-all-in-one push -u controlled codex/gate4-base-path
```

Expected: fork 分支可见；主仓仍只显示 submodule 工作树变化。

### Task 4: 集成唯一主仓（Gate 4B）

**Files:**
- Modify: `.gitmodules`
- Modify: `xhs-all-in-one` submodule pointer
- Modify: `deploy/xhs-aio/Dockerfile`
- Modify: `deploy/docker-compose.yml`
- Modify: `deploy/.env.example`
- Modify: `frontend/nginx.conf`
- Modify: `frontend/src/App.vue`
- Modify: `frontend/src/api.test.ts`
- Modify: `docs/DEPLOY_NAS.md`

- [ ] **Step 1: 写主前端入口与 Nginx 失败测试**

在 `frontend/src/api.test.ts` 增加源码契约断言：XHS 入口使用 `/xhs/`，Nginx 同时包含 `/xhs/api/`、`/xhs/`，Compose 不映射 `7788`。

Run: `cd frontend && npm test`

Expected: 新测试失败。

- [ ] **Step 2: 更新 submodule 来源和指针**

`.gitmodules` 指向 `https://github.com/shankinchina-dotcom/XHS_ALL_IN_ONE.git`，submodule 固定 Task 3 的 commit。运行 `git submodule sync -- xhs-all-in-one` 后确认状态。

- [ ] **Step 3: 简化 XHS Dockerfile**

删除 Gate 2/3 的字符串补丁，保留 `libgl1` 修正；构建阶段设置 `ARG VITE_BASE_PATH=/xhs/`，运行环境设置 `PUBLIC_BASE_PATH=/xhs`。

- [ ] **Step 4: 增加 Nginx 路由并修改入口**

Nginx 添加 `/xhs` 到 `/xhs/` 的 301、`/xhs/api/` API 转发和 `/xhs/` 静态转发；`App.vue` 使用 `window.open("/xhs/", "_blank", "noopener")`。

- [ ] **Step 5: 增加 NAS 资源配置**

Compose 移除 XHS 宿主机端口；增加 NAS override 文件 `deploy/docker-compose.nas.yml`，不启动 `xhs-resolver`，并设置 640MB/320MB/192MB/64MB 内存上限与并发 1。

Run:
```bash
cd frontend && npm test && npm run build
cd backend && go test ./...
XHS_AIO_SECRET_KEY=0123456789abcdef0123456789abcdef docker compose -f deploy/docker-compose.yml config
```

Expected: 全部成功；最终配置不暴露 7788。

### Task 5: 私有 GHCR 双架构流水线（Gate 4C）

**Files:**
- Create: `.github/workflows/build-images.yml`
- Create: `deploy/docker-compose.ghcr.yml`
- Modify: `docs/DEPLOY_NAS.md`

- [ ] **Step 1: 新增构建工作流**

工作流只在手工触发和 `main` 指定路径变更时运行；使用 `actions/checkout` 的 `submodules: recursive`、QEMU、Buildx 和 `GITHUB_TOKEN` 登录 GHCR。四个镜像同时构建 `linux/amd64,linux/arm64`，标签至少包含完整 commit SHA。

- [ ] **Step 2: 静态验证工作流与 Compose**

Run:
```bash
docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.nas.yml -f deploy/docker-compose.ghcr.yml config
git diff --check
```

Expected: Compose 只引用 GHCR 镜像且无 `build:`；配置不包含真实凭据。

- [ ] **Step 3: 推送主仓并观察工作流**

先更新 `PROJECT_STATE` 和 `DEVELOPMENT_LOG`，再提交并 push `codex/gate4-nas-deployment`。通过 GitHub 检查四个 job；失败则停在 Gate 4C 修复，不进入运行栈切换。

- [ ] **Step 4: 验证 manifest 与只读拉取**

Run:
```bash
GATE4_COMMIT="$(git rev-parse HEAD)"
docker buildx imagetools inspect "ghcr.io/shankinchina-dotcom/nas-team-downloader-xhs:${GATE4_COMMIT}"
```

Expected: 同时包含 `linux/amd64` 和 `linux/arm64`。使用独立 `read:packages` Token 完成一次干净 pull，输出中不得出现 Token。

### Task 6: Mac 运行栈安全切换（Gate 4D）

**Files:**
- Modify ignored runtime files only: `deploy/.env`、`deploy/secrets/*`、`data/`
- Modify docs after verification: `docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md`、`docs/XHS_STATUS.md`

- [ ] **Step 1: 记录旧栈只读证据**

记录容器 ID、镜像 ID、挂载源、端口和 health；禁止读取 SQLite 与 secret 内容。

- [ ] **Step 2: 创建旧 XHS 回滚镜像**

对仍运行但原镜像元数据丢失的 XHS 容器执行带日期标签的 `docker commit`，随后 inspect 验证镜像存在。该镜像只保存在本机，不推送。

- [ ] **Step 3: 停机复制**

停止旧栈并确认后端/XHS 进程退出；复制主平台 data、WAL/SHM、下载和 secrets 到唯一源，保留原目录。执行前用 `XHS_BACKUP_DIR="data/recovery/xhs_aio-$(date +%Y%m%d-%H%M%S)"` 生成唯一备份目录，旧 XHS 数据复制到该目录，新 `data/xhs_aio/` 为空。

- [ ] **Step 4: 写入忽略配置并启动新栈**

生成不少于 32 字符的新 XHS 密钥；首次以注册开启启动，创建管理员后关闭注册并重建 XHS 容器。所有值写入忽略文件，不打印。

- [ ] **Step 5: 验证回滚路径**

在不删除新数据的前提下验证旧 compose 配置和回滚镜像能够解析；不实际覆盖已验证的新数据。

### Task 7: Mac 网页按钮验收（Gate 4D）

**Files:**
- Modify docs only after evidence: `docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md`、`docs/XHS_STATUS.md`

- [ ] **Step 1: 主平台闭环**

浏览器完成登录；B 站、抖音、视频号各完成解析、入队、动态状态、文件下载和删除。

- [ ] **Step 2: XHS 同域名闭环**

点击“小红书工作台”必须打开 `http://localhost:8088/xhs/`；完成登录和一条公开作品处理；网络请求不得访问 `:7788` 或主平台 `/api` 的错误服务。

- [ ] **Step 3: 记录证据并自审**

记录按钮、最终状态、容器 health 和错误日志摘要。任何必须刷新页面才能看到状态、404、401 刷新递归或跨服务 API 错路由都阻塞 Gate 4E。

### Task 8: DS220+ 2GB 试运行部署（Gate 4E）

**Files:**
- Runtime only on NAS: Container Manager project、私有 registry credential、NAS 数据目录
- Modify after verification: `docs/DEPLOY_NAS.md`、`docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md`

- [ ] **Step 1: 发现并验证 NAS 入口**

优先使用本机已配置的 SSH 别名或当前已登录 DSM 浏览器；若两者都不存在，只询问一次 NAS 地址并等待。确认 DS220+ 架构为 `x86_64`、Container Manager 可用、目标卷空间充足。

- [ ] **Step 2: 配置私有 GHCR 只读凭据**

在 NAS 上登录 GHCR，凭据仅保存于 Docker credential store；不得写入 Compose 或仓库。拉取固定 digest 后确认镜像为 `linux/amd64`。

- [ ] **Step 3: 创建 NAS 数据目录和 Compose 项目**

使用 `docker-compose.yml` + NAS override + GHCR override；只暴露 `8088`，不暴露 `7788`。数据目录归属运行 UID/GID，SQLite 目录不被其他索引器扫描。

- [ ] **Step 4: 启动并配置 DSM 反向代理**

将已发现并验证的 NAS 地址保存为当前 shell 的 `NAS_HOST`，先以内网 `http://${NAS_HOST}:8088/` 验证，再在 DSM 配置整域名代理到 `127.0.0.1:8088`。本任务不修改 Cloudflare；若域名 DNS 尚未指向 NAS，则保留内网验收结果并记录外网阻塞。

- [ ] **Step 5: 2GB 压力验收**

冷启动后顺序完成 B 站、抖音、视频号和 XHS；连续观察至少 30 分钟。要求无 OOM、无容器重启、交换空间不持续增长、DSM 管理界面无明显卡死。

- [ ] **Step 6: 最终收口**

通过后更新三份进度文档，记录镜像 digest、Compose 版本、NAS 验收和回滚入口；提交并 push。未通过则标记“NAS 试运行失败/需扩容”，保留 Mac 稳定运行栈，不宣称部署完成。
