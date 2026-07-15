# Development Log

> **小红书开发与问题专档：[`docs/XHS_STATUS.md`](./XHS_STATUS.md)**
> 代码地图、失败证据、下一 agent 步骤以专档为准；本日志保留时间线流水。

## 2026-07-15

### Gate 4A：受控 fork 实现完成，独立审查因额度交接停止

**执行目录**：主仓隔离 worktree `.worktrees/gate4-nas-deployment`；XHS submodule 分支 `codex/gate4-base-path`。未在 `httpdows` 写代码。

**远端事实**：创建 `https://github.com/shankinchina-dotcom/XHS_ALL_IN_ONE` 受控 fork；公开仓库的 GitHub fork 只能保持公开。分支 `codex/gate4-base-path` 已 push，commit `f3044c754851c28d986d73e48ca8fee53f1a29dd`。

**实现摘要**：新增前端 `base-path.ts` 与后端 `urls.py`；Vite/Router/Axios/原生 fetch 支持 root 和 `/xhs/`；媒体与导出 URL 生产者/消费者使用公开路径函数；Gate 2 `_authRetry` 与 Gate 3 env>YAML、注册默认关、生产密钥校验迁入正式源码。

**TDD/验证证据**：RED 为 8 failed + 126 passed；GREEN 为 `tests/backend` 139 passed；根路径和 `/xhs/` 前端构建均通过；硬编码扫描无输出；`git diff --check` 通过。上游 lockfile 在 npm 11 下缺少 `react-is`，故 `npm ci` 未通过；执行 Agent 用 `npm install --package-lock=false` 完成不改锁文件的构建。

**审查状态**：Terra 高执行 Agent已完成并释放。Sol 高只读审查已启动，但老板要求低额度立即交接，因此审查 Agent 被关闭，未生成 `/private/tmp/gate4a-review-report.md`。Gate 4A **未获 Codex 审核通过**，不得直接进入 Gate 4B。

**未执行**：未提交主仓 submodule 指针、未改 Nginx/Compose/主前端入口、未创建 CI/GHCR、未操作 data/secrets/.env/SQLite、未停止或重建容器、未部署 NAS/DSM/Cloudflare。

**下一 Agent 首步**：读取四份启动文档和 Gate 4 规格/计划，检出 `codex/gate4-nas-deployment`，重新生成 `93fbba2..f3044c7` review package，派一个 Sol 高只读 Agent完成 Gate 4A 复核。不要重派实现 Agent。

### Gate 4：同域名路径、私有 GHCR 与 DS220+ 2GB 试运行设计

**老板已确认**：`/xhs/` 同域名路径；受控 fork；旧 XHS 数据备份后使用全新数据目录；私有 GHCR + NAS 只读 Token；DS220+ 原装 2GB 采用并发 1 的限制试运行模式。

**设计输出**：新增 `docs/superpowers/specs/2026-07-15-gate4-nas-path-ghcr-design.md`，固化请求路由、fork 边界、双架构镜像、资源上限、数据/密钥顺序、回滚、自动化和网页按钮验收标准，并拆为 Gate 4A 至 4E。

**现有文档收敛**：保留本文件、`PROJECT_STATE.md`、`XHS_STATUS.md` 中此前未提交的 Gate 3 独立审核结论，并将已过期的 Next Owner 更新到 Gate 4 规格审阅。

**未执行**：未创建 fork、未改代码/CI、未发布 GHCR、未操作 `.env`/密钥/SQLite、未停止容器、未迁移数据、未部署 NAS、未修改 DSM/Cloudflare、未 push。

**后续授权**：老板确认规格，并授权 Codex 在子闸门完成后自审、自行放行下一闸门，使用子 Agent 持续推进到 NAS 部署。Cloudflare 不属于本次自动操作范围。

**实施计划**：新增 `docs/superpowers/plans/2026-07-15-gate4-nas-deployment.md`，按 Gate 4A 至 4E 拆分 fork、主仓集成、私有 GHCR、Mac 切换、网页按钮闭环和 DS220+ 2GB 试运行；运行时未知 NAS 地址只允许在 Gate 4E 询问一次。

**Next Owner**：Codex 下发 Gate 4A 给单个 Terra 高执行 Agent，完成后由 Codex 审核。

### Gate 3：XHS 注册与生产密钥配置加固（本地 commit，未 push，未动现网）

**边界**：只改唯一源 `deploy/xhs-aio/Dockerfile`、`deploy/docker-compose.yml`、`deploy/.env.example`、三份 docs。**不改** submodule、httpdows、真实 `.env`/secrets/data、主栈容器。

**补丁机制（Dockerfile Stage2，python 精确替换 + 命中断言）**：
1. `backend/app/core/config.py`：增加 `registration_enabled: bool = False`；`get_settings` 从 `yaml_values` 丢弃 env 中已存在的同名字段再 `Settings(**filtered)`，实现 **env > YAML**；`environment==production` 时拒绝空/`dev-only-change-me`/`dev-change-me`/长度<32 的 `secret_key`（错误信息不含密钥）。
2. `backend/app/api/auth.py`：`register()` 首查 `get_settings().registration_enabled`，false → 403 `Registration is disabled`；login/refresh/logout/me 不动。
3. Compose：`ENVIRONMENT=production`；`REGISTRATION_ENABLED=${XHS_AIO_REGISTRATION_ENABLED:-false}`；`SECRET_KEY=${XHS_AIO_SECRET_KEY:?...}`。
4. `.env.example`：说明密钥≥32、注册默认关、仅初始化时可临时 true 后必须改回。

**验证摘要**（测试密钥为固定非敏感占位，非生产密钥）：
- `git diff --check`；frontend test + vue-tsc。
- 有 `XHS_AIO_SECRET_KEY` 时 compose config 成功；缺失时失败。
- `compose build xhs-all-in-one`：日志含 authRetry / config precedence/security / registration guard。
- 无挂载临时容器 `gate3-xhs-*`：production+默认密钥失败；过短密钥失败；合格密钥+registration=false → register 403；true 可注册；false 后 login 成功。验证后删除临时容器。
- **现网 httpdows 栈仍运行旧镜像**；未切换、未迁移数据。

**未做 / 留给 Gate 4+**：NAS 反代与 HTTPS 7788、DEPLOY_NAS 运维、现网重建、真实密钥写入、业务闭环。

**独立审核（Codex）**：Gate 3 commit、配置优先级、生产密钥校验和注册开关黑盒复验通过；Critical 0、Important 0。现网容器仍为旧镜像，未进入 Gate 4。

### Gate 2-fix：校正 XHS 登录根因与构建验证边界（仅文档，本地 commit，未 push）

**范围**：只改 `docs/PROJECT_STATE.md`、`docs/DEVELOPMENT_LOG.md`、`docs/XHS_STATUS.md`；不改代码/Dockerfile、不重跑 Docker build、不进 Gate 3、不碰 httpdows。

**登录根因校正**（废除「7788 登录卡死非代码 bug」）：
- 触发条件：stale/无效 refresh token。
- 代码缺陷：`refreshAccessToken` 请求缺少 `_authRetry` 时，401 会再次进入刷新逻辑形成递归。
- 清 localStorage 仅为用户侧临时规避；Gate 2 Dockerfile 构建期补丁是正式代码修复。

**`SECRET_KEY` 表述校正**（废除「重建后 token 集体失效 / 密钥漂移」无证据结论）：
- YAML 覆盖 env；当前固定开发默认密钥；风险为公开密钥、JWT 可伪造、Fernet 不安全。
- 单纯重建不会自动改变该固定密钥；历史不同密钥导致旧 token 失效**无证据**。

**构建验证如实记录**：默认仓全量 build 成功；干净 clone 缓存 build 成功；无缓存 Stage1 补丁+前端成功、Stage2 apt OOM；源码补丁可复现已验证，全量无缓存镜像构建待补验。

### Gate 2：仓库收敛唯一代码源 + 固化 XHS `_authRetry`（本地 commit `5de0a52`，未 push）

**分叉事实**：`imgxiugai` 与 `httpdows` 为两套独立对象库（非 linked worktree）。共同 base `e421671`；默认仓 submodule 路径 `01865de`→`5a365da`；运行仓 vendored + `api.ts` 补丁 `035d287`→`3a31516`。对象库分离不表示无法迁提交，但因管理方式不同**不应直接 merge**。

**决定与边界**：
- 唯一代码源 = `/Users/shankluo/AI/Codex/imgxiugai`。
- httpdows = deprecated runtime-only；禁止再写代码 commit；data/secrets/.env 仍挂在该路径，本 Gate **未迁移、未读密钥**。
- **未** stop/recreate 现网容器；**未** push；**未**进 Gate 3/4。

**改动文件**：
- `deploy/xhs-aio/Dockerfile`：Stage1 在 `COPY frontend/` 后、`npm run build` 前，用现有 `node` 对 `src/lib/api.ts` 精确替换 `refreshAccessToken` 的 post 调用，注入 `, { _authRetry: true } as never`；断言旧串命中恰 1 次，结果含 `{ _authRetry: true }`，否则 build 失败。不扩大 context、不改 submodule。此为 **`_authRetry` 缺失代码缺陷的正式修复**。
- `AGENTS.md`：删除「同一 Git 仓库 pull 即可同步」；写明唯一源 / httpdows 定位与数据不迁移。
- 三份 docs（后由 Gate 2-fix 再校正表述）。

**验证（边界）**：
- 默认仓：`git diff --check`；frontend test + vue-tsc；`compose config`；`compose build xhs-all-in-one` **成功**（`authRetry patch applied (1 hit)`）。
- 干净 clone `/private/tmp/nas-team-downloader-gate2-clean`：submodule init 成功；config 成功；**缓存 build 成功**。
- 干净 clone **无缓存** build：Stage1 补丁+前端 **成功**；Stage2 apt-get **cannot allocate memory**。
- 「源码补丁可复现」已验证；「全量无缓存镜像构建」待补验。

**未做**：开放注册、SECRET_KEY 硬化、HTTPS 7788、`DEPLOY_NAS.md`、运行栈切换、push/tag。

## 2026-07-14

### 小红书改走独立子平台 XHS_ALL_IN_ONE 跳转（本机验证通过：build + 起 + 界面 + health）

**决策**：小红书服务器端签名逆向硬阻塞（x-s 签名，见下条），改为挂载开源运营平台 [cv-cat/XHS_ALL_IN_ONE](https://github.com/cv-cat/XHS_ALL_IN_ONE)（MIT，自带 x-s 签名 + 采集/下载）作为**独立子平台**，控制台加「小红书」卡片**新标签跳转**。产品形态：小红书走独立闭环，**文件不进本站文件库/配额**，账号体系独立不互通；现有四渠道（B站/直链/抖音/视频号）链路一行未改。

**改动**：
- submodule `xhs-all-in-one` 固定到 `93fbba2`（`.gitmodules`）。
- `deploy/docker-compose.yml` 新增服务 `xhs-all-in-one`：端口 `${XHS_AIO_PORT:-7788}:8000`（原定 8089 与本机旧 `nas-downloader-douyin` worktree 栈的前端冲突，改 7788），数据卷隔离到 `data/xhs_aio/`（独立 SQLite，不碰 `data/app.db`），healthcheck `/api/health`，**不加 depends_on**。现有 `xhs-resolver` 保留不动。
- `deploy/.env.example` 加 `XHS_AIO_PORT=7788`、`XHS_AIO_SECRET_KEY`（`deploy/.env` 未改）。
- `frontend/src/App.vue`：`<script setup>` 加 `openXhs()`（`window.open(${location.protocol}//${location.hostname}:7788)`，本机/NAS 自适应，无需环境变量注入）；`.grid` 加「小红书」卡片，复用 `.panel`/`button.primary`。
- **修上游两处 bug（不改 submodule，patch 放我们仓库、随 GitHub 分发）**：
  - `deploy/xhs-aio/Dockerfile`（修正副本，compose `build.dockerfile` 指向它，context 仍是 submodule）：上游用 `libgl1-mesa-glx`，Debian trixie 已移除→apt exit 100，改为 `libgl1`。
  - `deploy/xhs-aio/config.yaml`（compose 挂载 + `CONFIG_FILE` 指向）：上游 `config.py` 用 `Settings(**yaml_values)` 把 yaml 当显式参数，压过环境变量，导致 `default.yaml` 的 `serve_static:false` 盖掉 env `FRONTEND_SERVE_STATIC=true`，根路径 404。override yaml 开 `serve_static:true`（config.py 逐 key merge，只覆盖此项）。

**已验证（本机，隔离 project `xhs-aio-verify`，未碰运行中的主栈/SQLite）**：
- `docker compose build`：修正 Dockerfile 后 build 成功（首次因 BuildKit 并行 npm+apt 瞬时 OOM，前端 stage 缓存后重试通过；VM 内存 7.75G）。
- `up` 后容器 3s `healthy`；`GET /api/health` → 200 `{"status":"ok","service":"spider-xhs"}`；**根路径 200 + 前端 HTML**（`<title>Spider_XHS Operations</title>`，加载 assets）。
- `frontend/ npm run build` 通过（端口改 7788 后 vue-tsc + vite）。
- 端口踩坑：首次 `up` 撞 8089（被旧 douyin worktree 前端占），且 curl 到假阳性 `{"ok":true}`（那是旧栈前端）；换 7788 后为真 XHS_ALL_IN_ONE。

**待办 / 未做**：
- **前端卡片点击→新标签跳转的浏览器闭环**未做：运行中的主栈前端在 httpdows worktree、不含本轮改动；需先同步改动到该 worktree + `git submodule update --init xhs-all-in-one` 并重建 frontend，才能真实点击验收。
- **生产 `SECRET_KEY` 隐患**：YAML 优先级覆盖 env，当前实际使用固定开发默认密钥（不生效 env）。风险是密钥公开、JWT 可伪造、Fernet 不安全；单纯重建不会自动改变该固定密钥。NAS 上线前由 Gate 3 处理。
- 验证容器（project `xhs-aio-verify`，端口 7788）暂留供浏览器查看界面，收尾时 `down`。

**未 commit/push**。

### 主前端小红书卡片视觉升级 + 7788 登录卡死排查（本机验收完成）

**主前端视觉升级（老板硬刷验收通过）**：
- 新增 `frontend/src/components/PlatformIcon.vue`：内联 SVG 单色 logo 组件（`xhs`/`douyin`/`wechat`/`bilibili`），`currentColor` 继承品牌色，NAS 内网离线、无外链。
- `frontend/src/App.vue`「小红书 外部工具」卡片：`打开小红书工作台 ↗` 按钮改为小红书红实色 CTA（`.xhs-btn`，`#FF2442`）+ 左侧 `<PlatformIcon name="xhs">`；`task-channels` 各渠道 tab 前加 `<PlatformIcon :name="channel.icon">` + 品牌色小圆点，选中态品牌色描边。
- 品牌 hex：小红书 `#FF2442`、抖音 `#FE2C55`、微信 `#07C160`、B站 `#FB7299`。仅小红书一个红 CTA 点睛，tab 用细描边/小圆点，其余维持深蓝低饱和情报终端风格（品牌色出现面 <5%）。
- `frontend/src/styles.css`：新增 `.xhs-btn`、`.plat-dot`、`.task-channels button.active` 品牌色描边。
- 已同步 httpdows 运行栈 + 重建 frontend 容器（deploy-frontend-1，新 bundle 含四平台色 + `PlatformIcon` + `xhs-btn`）。老板 `Cmd+Shift+R` 硬刷 `http://localhost:8088` 验收通过。

**7788「一直在验证登录状态」排查（2026-07-14 初记；Gate 2-fix 校正定性）**：
- 现象：点「打开小红书工作台 ↗」新标签开 7788，卡在"验证登录状态"不进登录页。
- **触发条件**：localStorage 中 stale/无效 `spider_xhs_refresh_token`。
- **代码缺陷**：`refreshAccessToken` 对 `/auth/refresh` 未带 `{ _authRetry: true }` 时，401 拦截器会再次进入刷新逻辑，形成递归，页面卡在 checking。（初记曾误判为「非代码 bug / 纯会话恢复」，**已废止**。）
- **用户侧临时规避**：清 localStorage / 无痕窗口。
- **正式修复**：运行仓 `3a31516` 手改；Gate 2 默认仓 `deploy/xhs-aio/Dockerfile` 构建期确定性补丁（`5de0a52`）。
- **`SECRET_KEY`**：YAML 覆盖 env，当前固定开发默认密钥（公开/可伪造风险）。**不得**归因「重建后密钥漂移导致 token 集体失效」——无证据；单纯重建不改变该固定密钥。

**Git 状态（事后校对）**：视觉升级三文件已在默认仓 `5a365da` 提交；运行仓对应 `3a31516`（另含 `api.ts` 补丁）。

### 小红书 0/5 根因定位完成 + 搁置

**容器运行路径发现**：`docker inspect` 显示容器 bind mount 源是 `/Users/shankluo/.grok/worktrees/codex-imgxiugai/httpdows/`，不是默认工作目录。运行时文件（cookie/secrets）必须写到 httpdows 路径。说明见 `AGENTS.md`「唯一代码源与运行目录」（Gate 2 已纠正「同一仓库」误述）。

**cookie 解密成功**：从老板当前 Chrome 会话解密 15 条 `.xiaohongshu.com` 域 cookie（含 HttpOnly 的 `web_session`），用 macOS Keychain + PBKDF2 + AES-128-CBC 解密，写入 `httpdows/deploy/secrets/xhs_cookie`。

**根因定位**：上游日志实际错误是 **HTTP 400 Bad Request**。排除四个假设：xsec_token 过期（新鲜链接也 400）✗、请求头不完整（完整 header 也 400）✗、IP 问题（宿主机也 400）✗、cookie 不完整（加 acw_tc 16 条还 400）✗。

**根因**：小红书反爬升级，笔记页面 GET 需 **x-s 签名**（前端 JS 生成），服务器端单纯 HTTP 请求被 400。浏览器有 JS 自动签名所以能打开。

**选项 1b 验证**：从 GitHub 最新源码构建镜像（新 digest `2942a7d...`），测试还是 400。XHS-Downloader 最新源码也无法解决，是架构限制（服务器端不执行 JS）。

**结论：硬阻塞，搁置。** docker-compose.yml 已恢复到 Docker Hub 镜像（digest 固定），临时构建镜像已清理。下个 agent 重启排查前先读 `docs/XHS_STATUS.md`「下一 agent 该做什么」：先分析反爬原理 → 研究合适 GitHub 项目 → 更新文档 → 再实现。

**未 commit/push**：文档改动待老板授权推送。

## 2026-07-13

### 文档可发现性：小红书专档 + AGENTS 入口

- **问题**：另一 agent 读项目文档时「没看到小红书代码开发及问题记录」。
- **根因**：
  1. 记录已写在 `PROJECT_STATE` 文首与本日志 `2026-07-13` 段，但埋在长文里，无独立入口；
  2. 本地曾建 `docs/XHS_STATUS.md` 但**未 commit/push**，远端 agent 根本拉不到；
  3. `AGENTS.md` 启动清单只有 4 个通用文件，未点名小红书专档。
- **修复**：
  - 入库 `docs/XHS_STATUS.md`（代码地图 + 5 条 0/5 证据 + 排查步骤）；
  - `AGENTS.md` 启动清单第 5 项强制读 `XHS_STATUS.md`；
  - `PROJECT_STATE` / 本日志文首加显式链接。

### 文档校对：push 状态补齐

- 老板询问文档是否更新完整；核对后发现交接段仍写「未 push」，与事实不符。
- 已 push：`origin/main` @ `c321f7e`（含 XHS-Downloader 集成 + 5 条失败交接）。
- 本条修正 `PROJECT_STATE` / 本日志中的 Git 状态；**live 5 条未过**仍是当前阻塞。

### 交接：文档更新，下一 agent 接手小红书 live

- 老板要求：更新项目文档，后续其他 agent 继续。
- 已写清：集成完成项、**5 条实网 0/5** 证据、下一 agent 排查顺序与红线（见 `PROJECT_STATE` 文首）。
- 随后老板授权 **push 完成**（见上条）；未 tag、未 Release。

### 小红书：5 条实网验收失败（XHS-Downloader 路径）

- 条件：`xhs-resolver` healthy；backend `XHS_RESOLVER_URL=http://xhs-resolver:5556`；`/run/secrets/xhs_cookie` 非空且含 `web_session`；5 条 explore 链接均带 `xsec_token`。
- 管理台 API：`POST /api/links/parse` **5/5** 返回 `detail_unavailable`；未入队。
- 上游日志（每条）：`开始处理作品：{id}` → `{id} 获取数据失败`；`POST /xhs/detail` HTTP 200 但 `data` 为空对象。
- 结论：Go→sidecar 契约与路由正常；失败在 XHS-Downloader 拉取/解析小红书页面（反爬/Cookie/UA/配置）。
- 未宣称批量通过。

### 小红书：接入 XHS-Downloader 旁路

- 老板要求：**只要 XHS-Downloader**。
- Gate1 Compose：`xhs-resolver` 镜像 `joeanamier/xhs-downloader@sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823`，`command: python main.py api`，health `/docs`，volume `xhs_downloader_volume`。
- Gate2 Go：`resolveXhsViaDownloader` → `POST /xhs/detail`；映射 `作品类型/下载地址`；Cookie 入 JSON；mock 测试通过。
- 自研 SSR 仅在 `XHS_RESOLVER_URL` 为空时 fallback（本地单测）；Compose 生产路径始终走上游。
- 验证：`go test ./...` 通过；`xhs-resolver` healthy；backend 已重建且 `XHS_RESOLVER_URL` 生效。
- Live：见上条 5 条失败记录。
- 合规：`xhs-resolver/THIRD_PARTY_NOTICES.md`（GPL-3.0）。
- 关键 commit：`658f07b`、`71b9c84`；其后已 push 至 origin；未打 v0.4.0。

### 小红书：GitHub 高星方案调研 → 改接 XHS-Downloader

- 老板要求：批量必须可靠；应集成开源高星高频方案，而非继续自研解析。
- 调研：
  - **JoeanAmier/XHS-Downloader**（~11.9k★，GPL-3.0，Python，2026-06 仍有推送）：批量链接、API 模式、Docker、Cookie、图文/视频 → **定为上游**
  - xpzouying/xiaohongshu-mcp（~14.6k★，Go，更新很新）：MCP 向，下载契约次优
  - putyy/res-downloader：MITM，与项目边界不符
- 集成设计已写：`docs/superpowers/specs/2026-07-13-xhs-upstream-integration-design.md`
- 后续已实施接线（见上方「接入 XHS-Downloader 旁路」）；live 验收仍未通过。

### 小红书 Gate B：匿名 SSR 失败 + Cookie 方案 B

- 续作 Gate B 真实样本探针：
  - urllib/curl 笔记详情 → 404/sec，`300031` 无法浏览
  - Playwright Chrome：explore 可列卡片；笔记+token → `/login`；无 `masterUrl` 可下媒体
- 结论：Gate A 纯 SSR **无法**完成公开笔记下载闭环，必须 Cookie（或更重 Resolver），不伪造成功。
- 实现方案 B（最小，Go 侧）：
  - `SetXhsCookie` / 请求头 `Cookie`
  - `LoadXhsCookie(file, env)`（文件优先，64KiB，禁 CR/LF）
  - `isXhsNoteAccessBlocked`：300031 / 暂时无法浏览 / 404 / login
  - config `XHS_COOKIE_FILE` / `XHS_COOKIE`；compose 挂 secrets
  - 测试：Cookie 头、300031、LoadXhsCookie
- 验证：`go test ./internal/parser ./internal/config` 通过
- **阻塞**：无老板提供的 Web Cookie，无法做网页按钮验收
- 未 push、未 tag

### 会话暂停交接

- 老板要求更新文档后休息，晚点再续。
- **远端已发布**：`v0.3.0`（视频号）；Release 见 GitHub。
- **本地未推送**：`04a4721` 小红书 Gate A（含审查修复）；`main` ahead origin 1。
- **暂停项**：小红书真实样本 SSR / 浏览器 Gate B。
- 续作入口：读文首 `PROJECT_STATE`「会话交接 / 暂停」；先确认 git 状态，再决定是否 push 或重启 Gate B。
- 本条为 handoff 文档更新；随后单独 commit docs（若有）。

### 小红书 Gate A 完成（含审查修复，本地 commit）

- Commit：`04a4721` `feat: 小红书公开笔记解析 Gate A（含审查修复）`（**未 push**）。
- 范围：后端 parser + 设计规格 + 状态文档；无 Docker 浏览器、无 Resolver/Cookie、无前端/DB。
- 实现：`xhs.go` / `xhs_test.go`；`parser.go` 以 `isXhsHost` 整站进 `parseXhs`。
- 审查修复：
  - C1 整站分流；非笔记路径 `detail_unavailable`，不降级 `type=page`
  - C2 `type=video` 无流禁止封面图回落
  - I1 sanitize 数组 `undefined`
  - I2 多 key `noteDetailMap` 且无 expected 时失败
  - I4 每条 Resource 独立 headers map
- 验证：`gofmt` 干净；Docker Go 1.23 `go test ./internal/parser` 与 `go test ./...` 通过。
- 未做：真实网络 SSR、浏览器按钮、Compose 重建、push、`v0.4.0`。
- 开放风险：线上 SSR 可能需 Cookie；字段/CDN 可能漂移。

### 测试数据清理与 v0.3.0 定版

- 老板指令顺序：先清理回归测试数据 → 定版发布 → 再做小红书。
- 清理：Playwright 点击文件库「全选当页」「删除选中」与任务「清空当前渠道」；任务/文件/配额归零；API 复核 0/0/`usedBytes=0`。
- 定版内容：`v0.3.0` = v0.2.0 能力 + 微信视频号公开视频 + Cookie 文件挂载 + Resolver 非 root UID/GID + 列表 200 上限 UI 提示 + 前端登录默认密码清空。
- 文档：`AGENTS.md` 当前版本改为 `v0.3.0`；更新 `PROJECT_STATE.md` / 本日志。
- 发布：commit → push `main` → tag `v0.3.0` → GitHub Release。
- 下一步：小红书公开链接解析。

### 四渠道网页按钮回归（下载跑通第 1 步）

- 目标：直链 / B 站 / 抖音 / 视频号各 1 条真实 UI 闭环。
- 栈状态：`deploy-*` 三容器 Up；前端 `8088` 与 `/api/health` 正常；Resolver 健康且视频号 Cookie 已配置。本 worktree 无 `deploy/.env` 文件，但运行中容器环境可用。
- 直链媒体：宿主机 `python3 -m http.server 10002` 提供 `/tmp/nas-dl-media/demo.mp4`，容器经 `host.docker.internal:10002` 访问。
- UI：临时 Playwright + 本机 Chrome 点击登录、「自动识别」、「加入下载队列」；不手工刷新等待任务完成。
- 结果：`#332` 直链、`#333` B 站、`#334` 抖音、`#335` 视频号 全部 `done / 100%`；文件数 0→4；错误均为 `-`。
- API 复核：`/api/tasks` 4 条 done，`/api/files` 4 条，配额 usedBytes 增长。
- 未清理测试数据、未改代码业务逻辑、未 push/tag/release；仅同步进度文档。

### Gate 1–4：下载跑通阶段收口（子代理实现 + 主控闸口审核）

老板授权「开始做吧」后按闸口推进；每个闸口主控审核通过后再进入下一闸。

#### Gate 1：清除前端写死密码

- 子代理将 `frontend/src/App.vue` 中 `username`/`password` 默认值改为 `''`（移除真实密码字面量）。
- 主控回读确认无 `duoshao55` 等默认密钥；前端测试与 build 通过。
- 未碰 secrets / SQLite / `.env`。

#### Gate 2：视频号收口前自动化复验

- 子代理只读验证（主控采信报告并对照状态）：
  - Go 1.23 容器：`gofmt` 干净、`go test ./... -count=1` 通过、`go vet ./...` 通过。
  - Resolver：`74 passed`，1 条既有 FastAPI/httpx 弃用警告。
  - 前端：测试通过、生产构建通过。
  - Compose：本机无 `deploy/.env`，无 env-file 的 `config` 可渲染；未打印密钥。
- 未声称浏览器按钮验收；未 commit/push。

#### Gate 3：任务/文件列表 200 条上限 UI 提示

- 新增 `frontend/src/listLimits.ts`：`LIST_DISPLAY_LIMIT = 200`、`listLimitHint(count, limit)`。
- `App.vue` 统计栏「任务数」「文件数」以及「下载任务」「文件库」标题：当列表长度 ≥ 200 时显示「仅显示最近 200 条」。
- 未改后端 API、未做分页。
- 主控复验：`cd frontend && npm test -- --run` → 5 files / 16 tests passed；`npm run build` 通过。

#### Gate 4：文档同步与本地 commit

- 更新 `docs/PROJECT_STATE.md` / `docs/DEVELOPMENT_LOG.md`：Gate 1–4 结论、下一步改为四渠道网页回归。
- 本地 commit 包含：视频号解析与 Resolver、Cookie 文件与 Compose UID/GID、第三方声明、前端密码清理与 200 上限提示、相关文档与规格。
- **未 push、未打 tag、未发 Release。**

### 阶段目标调整：先跑通下载，暂不部署 NAS

- 老板确认当前不以 NAS 部署为目标，优先把本机下载闭环跑通。
- 完成一次全项目只读代码审查（含已发布主干 + 未提交视频号改动），结论写入 `docs/PROJECT_STATE.md`「当前阶段目标与优先级」。
- **本阶段优先**：视频号工作区收口（授权后 commit）、清除前端写死密码、现有四渠道网页回归、列表 200 上限体验、按需失败重试；小红书在视频号稳定后再开。
- **本阶段延后**：服务端重解析/URL 白名单/SSRF、完成时强制配额、密码哈希升级、默认密钥强制、限流、文件过期清理、抖音 Cookie 文件化、NAS 重建与备份演练、商业合规评估。
- 审查中的安全项多为历史基线问题，不阻塞本机下载跑通；视频号 Gate 7-fix 功能质量维持「可收口」判断。
- 本次仅更新文档，未改业务代码；未 commit、未 push、未打 tag、未发布 Release。

### 微信视频号 Gate 7-fix 实现待主控验证

- 按 TDD 增加 Resolver 空 Cookie 路由、URL 分流、两阶段请求和错误映射、完整原始视频 URL、Go Resolver 重试与响应契约、NAS UID/GID 配置和第三方声明测试。
- 初始 Go 定向红灯明确发现三项缺陷：`weixin.qq.com/other?id=...` 被误分流、该链接实际调用视频号 Resolver、候选 URL 使完整 raw URL 被短 URL 替换。
- Resolver 改为始终注册视频号路由；Python 与 Go 同步拒绝 `channels.weixin.com`，且 `weixin.qq.com` 仅接受 `/sph/<id>`。
- 第二阶段先识别 HTTP 429/5xx 为 `upstream_unavailable` 后才解析 JSON；移除候选 URL 和按长度选择逻辑，响应与 Go 下载资源保持上游 `videoUrl` 的完整 query。
- Compose Resolver 新增 `RESOLVER_UID`/`RESOLVER_GID` 非 root 用户覆盖，`.env.example` 与 NAS 文档写明 Linux `id -u`、`id -g`、`chown`、`0700/0600` 与 macOS Docker Desktop 的差异。未修改真实 `deploy/.env`、密钥目录、Cookie 或 SQLite。
- 第三方声明保留原抖音内容，并新增 `ltaoo/wx_channels_download` 提交 `c317138dd1f071dcd66d3512cee6da166bd89881`、Copyright 2025 ltaoo、Commons Clause + MIT 原文与销售限制说明；文档明确不构成法律意见或保证。

### Gate 7-fix 验证

- RED：`docker run --rm -v "$PWD":/src -w /src/backend golang:1.23-alpine go test ./internal/parser -run 'Test(IsWechatSphURL|ParseLinkDoesNotRouteWeixinQueryIDToWechat|ParseWechatResolver)' -count=1` 失败，原因见上方三项分流和 URL 保留缺陷。
- GREEN：同一 Go 定向命令通过；`docker run --rm -v "$PWD":/src -w /src/backend golang:1.23-alpine go test ./... -count=1` 完成并返回退出码 `0`。
- Resolver：使用现有 Resolver 测试镜像，在容器 `/tmp` 临时安装已声明的 `pytest==9.1.1`、`httpx==0.28.1` 后执行 `python -m pytest -q -p no:cacheprovider`，结果 `74 passed`、1 条既有 FastAPI/httpx 弃用警告；未写入工作区、镜像或全局环境。
- 未运行 Compose 重建、Linux UID/GID 实机模拟、前端构建或网页按钮验收；这些由 Codex 主控在 Gate 7 后续验证中执行。未 commit、未 push、未打 tag、未发布 Release。

### Gate 7-fix Codex 主控返工与复验

- 主控审核发现 UID/GID 使用 `app:app` 对跨 NAS 的可移植性不足，且第三方声明中的 Commons Clause 不是固定提交原文。先修改测试，定向执行得到 2 项预期红灯，再将 Compose 默认改为数字非 root `1000:1000`，并替换为上游固定提交的许可证原文；定向测试转为 `2 passed`。
- NAS 文档改为读取并填写数字 UID/GID，不再向 `.env` 追加重复变量；视频号测试重载 `app` 模块后恢复原环境，避免污染后续测试；清理视频号实现中未使用的导入、常量和内部 headers。
- Go：Go 1.23 容器完成 `gofmt` 检查、`go test ./... -count=1` 和 `go vet ./...`；首次使用 Alpine 登录 shell 导致镜像 PATH 被重置，改用普通 shell 后命令通过，该失败不是代码失败。
- Resolver：临时容器 `74 passed`，保留 1 条既有 FastAPI/httpx 弃用警告；前端 4 个测试文件、12 项测试通过，生产构建通过；Compose、`git diff --check` 和密钥追踪检查通过。
- 使用仓库原始三个 Dockerfile 完成无缓存构建，三个 Compose 服务强制重建并运行；Resolver 以 `uid=1000 gid=1000` 非 root 身份运行且能读只读 Cookie 文件，健康检查正常，后端 `/api/health` 返回成功。
- Linux UID/GID 模拟：在最新 Resolver 镜像内创建属主 `1234:1234`、目录 `0700`、文件 `0600` 的测试 Cookie，降权到 `1234:1234` 后成功读取并解析；测试值不是真实 Cookie，临时容器退出后自动清理。
- 网页真实点击登录、“自动识别”和“加入下载队列”；任务 `#331` 无刷新从 `queued / 0%` 变为 `done / 100%`，文件数从 188 增至 189，“视频号 2”渠道筛选仅显示两条视频号任务。未点击下载、删除或清空。
- 当前待独立复审；未 commit、未 push、未打 tag、未发布 Release。

### Gate 7-fix 独立复审

- 复用原 `Sol 高` 审查 Agent 完成只读复审，结果为 Critical 0、Important 0，可进入下一发布闸门；审查完成后立即释放 Agent。
- 收尾 3 项 Minor：NAS 管理员路径改为明确使用第 3 步记录的数字 UID/GID，避免重新执行 `id` 得到 `0:0`；Python 两阶段测试补齐 `User-Agent`、`Accept`、`Content-Type` 断言；中文许可证摘要补充“收费或取得其他对价”。
- Minor 修正后 Resolver 全量仍为 `74 passed`；因许可证声明会复制进镜像，使用原 Dockerfile 再次无缓存重建并重启 Resolver，最终健康，后端健康接口正常。
- Gate 7-fix 至此完成，仍未 commit、未 push、未打 tag、未发布 Release；这些操作属于下一闸门。

### 微信视频号 Gate 6-browser 网页按钮验收

- 在 `http://localhost:8088/` 登录管理台，基线为任务 200 条、文件 187 个；未清理或修改既有任务和文件。
- 输入公开样本 `https://weixin.qq.com/sph/A9j0TTkdIW`，实际点击“自动识别”，得到 1 条 `wechat/video` 候选和真实作品标题。
- 实际点击“加入下载队列”，全程未点击刷新。任务 `#330` 依次显示 `queued / 0%`、`running / 6%`，进度连续更新到 `95%` 后成为 `done / 100%`。
- 文件数无刷新从 187 增长到 188，新文件大小为 24.2 MB。渠道标签自动显示“视频号 1、抖音 199”，点击“视频号 1”后任务筛选正确。
- 任务总数保持 200 是列表显示上限导致旧任务被截断，不影响新任务创建和渠道计数。
- 本闸门未执行文件下载、删除、任务清空、commit、push、tag、release 或 NAS 部署。

### 微信视频号 Gate 6-fix

- 经老板批准，将视频号 Cookie 从 `deploy/.env` 迁移到忽略提交的 `deploy/secrets/wechat_sph_cookie`；源变量已清空，目录权限为 `0700`、文件权限为 `0600`。
- Resolver 新增文件式 Cookie 读取：文件存在时优先、空文件表示未配置、文件不存在时回退旧环境变量；限制为 64 KiB，读取和格式错误使用固定文案且不泄漏密钥。
- Compose 删除视频号 Cookie 原文插值，改为只读挂载 `deploy/secrets/` 并传入文件路径；`DOUYIN_COOKIE` 保持原配置。
- Resolver Dockerfile 补充复制 `wechat_service.py`，修复 `ModuleNotFoundError`。
- 新增 7 项文件 Cookie 测试。执行 Agent先验证缺少读取函数的红灯，再实现并得到绿灯；Resolver 全量测试从 53 项增加到 60 项。
- Codex 独立审核确认：Resolver 环境变量中不存在 `WECHAT_SPH_COOKIE` 原文，只存在文件路径变量；`/run/secrets` 为只读挂载；镜像包含微信模块；视频号健康接口显示 Cookie 已配置。

### Gate 6-fix 验证

- Go 1.23 容器：相关文件 `gofmt` 无差异，`go test ./... -count=1` 全部通过。
- Resolver Python 3.12 临时容器：`60 passed`，保留 1 条 Starlette/httpx 弃用警告。
- 前端：4 个测试文件、12 项测试通过，生产构建通过。
- 原始三个 Dockerfile 构建和 `up -d --force-recreate` 成功；Resolver 健康，后端和前端运行。
- 当前本机地址为 `http://localhost:8088/`；前端和 `/api/health` 正常，`/wechat/health` 正常。
- 未执行网页按钮验收、commit、push、tag、release 或 NAS 部署。

### 微信视频号 Gate 6 自动化与 Docker 审核

- 执行 Agent 使用 Docker 中的 Go 1.23 完成格式和全量测试，Resolver 使用临时开发测试容器完成 53 项测试，前端完成 12 项测试和生产构建；Compose 配置检查退出 0。
- 首次 Resolver 测试误用了不含 `pytest` 的生产镜像。Codex 审核后确认这是测试入口错误，不是代码失败，要求复用同一 Agent 改用 `requirements-dev.txt`，未重复创建同职责 Agent。
- 仓库原始三个 Dockerfile 构建成功；`docker compose up -d --force-recreate` 失败，Resolver 容器进入重启状态，后端和前端停留在 `Created`。
- Codex 独立查看容器状态和筛选后的异常日志，确认 Resolver 因镜像缺少 `wechat_service.py` 报 `ModuleNotFoundError`。
- 同时确认 Compose 会把当前 Cookie 中的 `$...` 片段当成变量插值。未记录或输出 Cookie 值，但该行为会改变传入容器的 Cookie，必须在真实样本验收前处理。
- Gate 6 未进入网页按钮验收。修复 Dockerfile属于新代码变更，修改 `.env` 或 Cookie 属于项目红线，均留待老板批准 Gate 6-fix。

### 微信视频号 Gate 5B-fix2 最终修正

- 复现 `TestParseLinkDoesNotRoutePublicAccountToWechat` 失败。根因不是公众号被错误分流，而是测试把通用规则返回的 `Platform: "wechat"` 误当成视频号 Resolver 调用证据。
- 将公众号和非 `/sph/` 微信页面测试改为使用固定 HTML 响应，并直接统计视频号 Resolver transport 的调用次数，避免依赖公网页面内容和平台标签。
- 对 `backend/internal/parser/parser.go`、`wechat.go` 和 `wechat_test.go` 执行 `gofmt`。
- 在系统临时目录复制 `backend/` 并故意恢复宽泛主机分流；非 `/sph/` 微信页面测试检测到 Resolver 被调用 1 次并按预期失败，确认回归测试有效。工作区生产代码未为此验证而改动。

### 验证

- `docker run --rm -v "$PWD/backend":/src -w /src golang:1.23-alpine go test ./... -count=1`：全部通过。
- 容器内 `gofmt -d` 检查：无差异。
- `python3 -m py_compile resolver/app.py resolver/wechat_service.py`：通过。

### 未执行

- 未重建 Docker Compose，未进行网页按钮闭环验收；这些属于下一闸门 Gate 6。
- 未 commit、未 push、未打 tag、未发布 Release。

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

## 2026-07-13

### 网页端测试数据清理

- 经老板明确授权，在 `http://localhost:8088/` 通过实际网页按钮清理测试数据。
- 先选择“全部”渠道并点击“清空当前渠道”，任务列表从 200 条变为 0 条。
- 文件库先点击“全选当页”，再点击“删除选中 (10)”，随后按页面重复同一按钮流程，直到文件库归零。
- 最终页面显示：任务数 0、文件数 0、已用空间 0 B / 50.0 GB、运行中 0。
- 未直接读取 SQLite，未使用命令行删除下载文件；本轮未改业务代码，未提交、未推送、未打 tag 或发布 Release。

### 微信视频号 Gate 7 发布前终审

- 在 Gate 6 自动化、Docker 和真实网页按钮验收通过后，启动独立 `Sol 高` 只读终审；审查完成后立即释放 Agent，没有重复创建同职责 Agent。
- 终审未发现 Critical，但确认 7 项 Important，发布结论为阻塞；因此未创建分支、未提交、未 push、未打 `v0.3.0` tag、未发布 GitHub Release。
- Codex 主控逐项复核确认：Linux NAS 的 UID/权限问题、空 Cookie 路由 404、`weixin.qq.com?id=` 分流过宽、第二阶段 429/5xx 错误映射、候选 URL 无真实故障切换和核心测试不足均成立。
- 使用 GitHub 固定提交核对 `ltaoo/wx_channels_download`：许可证为 Commons Clause + MIT。公开发布前需补齐第三方版权和限制声明；若产品价值主要来自该软件功能，不得直接销售，商业化需单独评估或取得授权。
- 本轮只做审查、外部许可证核对和中文进度源更新；未改业务代码、未读取 SQLite、未修改 `.env` 或 Cookie、未删除数据。
- 下一步需经老板确认开启 `Gate 7-fix`，先写红灯测试，再完成边界修复、Linux NAS 权限模拟、全量验证和再次独立终审。
