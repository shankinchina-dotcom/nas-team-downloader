# Project State

> **小红书（XHS）专档（必读）：[`docs/XHS_STATUS.md`](./XHS_STATUS.md)**
> 含：代码文件地图、关键 commit、5 条 live 失败证据、下一 agent 排查步骤。
> 不要只在本文或 `DEVELOPMENT_LOG` 里「扫一眼」——小红书开发与问题记录以 `XHS_STATUS.md` 为准。

## Gate 4：Gate 4A 已实现，等待独立复核（2026-07-15，额度交接）

**已确认设计**：同域名 `/xhs/`；DSM 整域名反代到主前端 `8088`，项目 Nginx 分流；受控 fork 固化 Gate 2/3 与基础路径支持；私有 GHCR 双架构镜像；DS220+ 原装 2GB 按并发 1 的限制模式试运行；旧 XHS 数据停机备份，新密钥使用全新 XHS 数据目录，不做数据库迁移。

**规格文档**：`docs/superpowers/specs/2026-07-15-gate4-nas-path-ghcr-design.md`。

**实施计划**：`docs/superpowers/plans/2026-07-15-gate4-nas-deployment.md`。老板已授权 Codex 在每个子闸门完成后自审并自动放行下一闸门，使用单个边界明确的执行 Agent，目标推进到 DS220+ 试运行部署。

**Gate 4A 实现状态**：

- 受控 fork：`https://github.com/shankinchina-dotcom/XHS_ALL_IN_ONE`（公开上游 fork；私有要求仅适用于后续 GHCR 镜像）。
- fork 分支：`codex/gate4-base-path`，commit `f3044c754851c28d986d73e48ca8fee53f1a29dd`，**已 push**。
- 实现：root 与 `/xhs/` 双路径；浏览器 API/媒体 URL 前缀；`_authRetry`；env>YAML；注册默认关闭；production `SECRET_KEY` 校验。
- 执行 Agent 证据：后端 `139 passed`；前端根路径和 `VITE_BASE_PATH=/xhs/` 两次构建通过；`git diff --check` 通过。
- 已知边界：上游 `package-lock.json` 在当前 npm 11 下缺少 `react-is`，`npm ci` 失败；Agent 使用 `npm install --package-lock=false` 构建，未修改 lockfile。独立 Sol 高审查因额度交接被主动停止，**没有审查报告，Gate 4A 尚未批准**。
- 隔离主仓分支：`codex/gate4-nas-deployment`；当前故意保留 `M xhs-all-in-one`，尚未提交 submodule 指针，不得误当工作区干净。

**当前边界**：只完成并推送 fork 实现；尚未批准/集成 submodule，未修改主仓业务代码/CI，未发布镜像，未写真实密钥，未停止容器、迁移数据、部署 NAS 或修改 DSM/Cloudflare。

### Next Owner

- **当前轮到**：下一任 Codex 主控。
- **当前任务**：重新生成 `93fbba2..f3044c7` 审查包，完成 Gate 4A 独立复核；不得重复实现 Gate 4A。
- **下一轮负责 Agent**：单个 Sol 高只读审查 Agent，完成即释放。
- **下一轮启动条件**：先执行 `git -C xhs-all-in-one fetch controlled codex/gate4-base-path`，审查 fork commit；只有复核无 Critical/Important 才能更新 submodule 指针并进入 Gate 4B。

## Gate 3：XHS 安全加固（2026-07-15，本地 commit，未部署现网）

**范围**：唯一代码源 `imgxiugai` 内 `deploy/xhs-aio/Dockerfile` 构建期补丁 + compose + `.env.example` + 文档。**不改** submodule 树/指针、**不改** httpdows、**不读/改** 真实 `.env`/secrets/SQLite、**不** stop/recreate 现网容器。

**机制**：
1. **配置优先级**：镜像内 `config.py` 的 `get_settings` 在 `Settings(**yaml)` 前丢弃「环境中已存在同名字段」的 YAML 值，使 **env > YAML**（含 `SECRET_KEY`、`ENVIRONMENT`、`REGISTRATION_ENABLED` 等全部 Settings 字段，非 SECRET_KEY 特例）。
2. **注册默认关闭**：`registration_enabled: bool = False`；`auth.register` 第一检查为 false → HTTP 403 `Registration is disabled`。
3. **生产密钥校验**：`environment == production` 时 `secret_key` 不得为空 / `dev-only-change-me` / `dev-change-me` / 长度 < 32；失败信息不含密钥值。
4. **Compose**：`ENVIRONMENT=production`；`REGISTRATION_ENABLED=${XHS_AIO_REGISTRATION_ENABLED:-false}`；`SECRET_KEY=${XHS_AIO_SECRET_KEY:?...}` 缺失即 config 失败。

**验证**：默认仓前端 test/vue-tsc；有测试密钥时 compose config 成功、无密钥失败；`build xhs-all-in-one` 日志含 authRetry + config precedence/security + registration guard；无挂载 Gate3 临时容器黑盒（默认/过短密钥启动失败；注册 403；临时 true 可注册；false 后可 login）。**现网仍为 httpdows 旧镜像，未应用本 Gate 新镜像。** 初始化注册与 NAS 步骤留给 Gate 4。

**下一批**：Gate 4 NAS HTTPS / DEPLOY_NAS / 运行栈切换授权；Gate 5 业务闭环。

## Gate 2 仓库收敛（2026-07-15）+ Gate 2-fix 文档校正

**分叉事实**：默认仓 `/Users/shankluo/AI/Codex/imgxiugai` 与运行目录 `/Users/shankluo/.grok/worktrees/codex-imgxiugai/httpdows` 是**两套独立 Git 对象库**（不是 linked worktree）。共同祖先 `origin/main` @ `e421671`；默认侧 `01865de`→`5a365da`（submodule）；运行侧 `035d287`→`3a31516`（vendored + `api.ts` `_authRetry` 一行）。

**决定**：
- **唯一代码源** = 默认仓 `imgxiugai`。
- **httpdows** = deprecated runtime-only：现网容器/data/secrets/.env 仍挂在此路径；**禁止**再在此写代码 commit。
- **不**切换运行栈、**不**重建容器、**不**迁移数据与密钥（本 Gate）。

**补丁归属**：`refreshAccessToken` 缺少 `{ _authRetry: true }` 是**代码缺陷**（stale/无效 refresh token 触发后，401 会使 refresh 请求再次进入刷新逻辑形成递归）。运行仓 `3a31516` 手改已证明修复点；Gate 2 将该修复固化进唯一源 `deploy/xhs-aio/Dockerfile`（Stage1 node 精确替换 + 命中次数断言），**不修改** submodule 树。清 localStorage 仅为用户侧临时规避。

**`SECRET_KEY` 事实（勿写无证据的「密钥漂移 / 重建集体失效」）**：YAML 覆盖 env，当前使用固定开发默认密钥；风险是密钥公开、JWT 可伪造、Fernet 不安全。单纯重建不会自动改变该固定密钥。

**验证（Gate 2 边界）**：
- 默认仓：`git diff --check`、前端 test/vue-tsc、`compose config`、`build xhs-all-in-one` **成功**（`authRetry patch applied (1 hit)`，产物含 `_authRetry`）。
- 临时干净 clone：submodule init 成功；`compose config` 成功；**缓存构建成功**。
- 干净 clone **无缓存**构建：Stage1 补丁 + 前端 build **成功**；Stage2 apt-get **Docker 内存不足失败**。
- 因此「源码补丁可复现」已验证；「全量无缓存镜像构建」仍待资源充足时补验。
- 本地 commit `5de0a52` + Gate 2-fix 文档 commit，**未 push**。

**下一批（部分完成）**：Gate 3 安全加固已在唯一源完成（见文首）；现网未切换。Gate 4 NAS HTTPS 与 DEPLOY_NAS；运行栈切到唯一源需单独授权。

## 小红书改走独立子平台 XHS_ALL_IN_ONE（2026-07-14）

**方案转向**：服务器端签名逆向（x-s）确认硬阻塞后（见下段），老板决策改为挂载开源运营平台 [cv-cat/XHS_ALL_IN_ONE](https://github.com/cv-cat/XHS_ALL_IN_ONE)（MIT，自带 x-s 签名 + 采集/下载）作为**独立子平台**，控制台加「小红书」卡片**新标签跳转**。小红书走独立闭环——文件不进本站文件库/配额，账号体系独立不互通；现有四渠道链路一行未改。详见 `docs/XHS_STATUS.md`。

- **改动**：submodule `xhs-all-in-one`（固定 `93fbba2`）+ `deploy/docker-compose.yml` 服务 `xhs-all-in-one`（`${XHS_AIO_PORT:-7788}:8000`、数据卷隔离 `data/xhs_aio/`、无 depends_on）+ `frontend/src/App.vue` 卡片（`openXhs` → `window.open(location.hostname:7788)`）+ `deploy/.env.example`（`.env` 未改）。**修上游 bug（patch 放我们仓库，不动 submodule）**：`deploy/xhs-aio/Dockerfile`（`libgl1` + 构建期 `_authRetry` 守卫）、`deploy/xhs-aio/config.yaml`（开 `serve_static`）。现有 `xhs-resolver` 保留不动。
- **已验证（本机）**：build 成功、容器 3s healthy、`/api/health` 200、根路径 200 + 前端 HTML；前端 `npm run build` 通过。**浏览器闭环已验证**：主前端 `http://localhost:8088` 点「打开小红书工作台 ↗」新标签开 `http://localhost:7788`，端口一致，health ok。**主前端视觉升级已验收**（已 commit：`5a365da` 等）。端口原定 8089 与本机旧栈冲突，改 7788。
- **已知问题 / 待办**：① Gate 3 已在**唯一源镜像构建层**修复 env 优先级、注册默认关、生产密钥校验——**现网 httpdows 容器尚未重建，仍可能是旧行为**；② HTTPS 下 `location.protocol` 拼 7788 明文端口风险（Gate 4）；③ 运行栈尚未切到唯一代码源构建；④ 7788 `_authRetry` 同理取决于现网是否用 Gate 2+ 镜像。

## 小红书搁置状态（2026-07-14）

**小红书解析搁置**：根因定位完成，是小红书反爬升级（笔记页面 GET 需 x-s 签名，前端 JS 生成），XHS-Downloader 服务器端方案（新旧版本）都无法解决，HTTP 400。

- 2026-07-14 完整排查：cookie 有效（从 Chrome 解密）、新鲜 xsec_token、完整 header、宿主机 IP → 都 400。
- 从 GitHub 最新源码构建镜像也 400，确认是架构限制（服务器端不执行 JS）。
- **下个 agent 重启排查前**，先读 `docs/XHS_STATUS.md`「下一 agent 该做什么」：先分析小红书反爬原理 → 研究合适 GitHub 项目 → 更新文档 → 再实现。
- v0.4.0 搁置，稳定线仍为 v0.3.0。

## 会话交接（2026-07-13 深夜，给下一 agent）

老板要求：**更新文档，后续其他 agent 接手。**
后续补充：另一 agent 反映「项目文档里看不到小红书开发与问题记录」——已新增独立专档并写入 `AGENTS.md` 启动清单。

### 仓库与版本

| 项 | 值 |
|----|-----|
| 远端 | `https://github.com/shankinchina-dotcom/nas-team-downloader` |
| 分支 | `main` |
| 已发布 tag | **`v0.3.0`**（B 站 + 直链 + 抖音 + 视频号） |
| Release | https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.3.0 |
| 本地 HEAD | 见本轮「文档可发现性」提交（含 `docs/XHS_STATUS.md`） |
| 与 origin | push 后应与 `origin/main` 同步 |
| Cookie | `deploy/secrets/xhs_cookie`、`wechat_sph_cookie` **忽略提交，勿读勿打印** |

### 下一 agent 必读顺序

```text
1. AGENTS.md
2. docs/PROJECT_STATE.md（本文）
3. docs/XHS_STATUS.md          ← 小红书代码 + 问题 + 失败证据（专档）
4. docs/DEVELOPMENT_LOG.md    ← 时间线流水（小红书条目在 2026-07-13 段顶部）
5. docs/superpowers/specs/2026-07-13-xhs-upstream-integration-design.md
6. git status -sb && git log -10 --oneline
7. docker compose -f deploy/docker-compose.yml ps
```

### 下一 agent：小红书优先任务（未完成）

**目标**：让 XHS-Downloader 旁路在 live 上稳定解析，并完成 **≥5 条** 批量验收（解析→入队→done）。

**已完成（勿重复搭架子）**

- Compose 服务 `xhs-resolver`：镜像 `joeanamier/xhs-downloader:latest@sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823`，`command: ["python","main.py","api"]`，health `GET :5556/docs`，volume `xhs_downloader_volume`
- backend：`XHS_RESOLVER_URL=http://xhs-resolver:5556`，`XHS_COOKIE_FILE=/run/secrets/xhs_cookie`
- Go：`resolveXhsViaDownloader` → `POST /xhs/detail`（`download=false`，cookie 进 body）；mock 单测通过
- GPL：`xhs-resolver/THIRD_PARTY_NOTICES.md`
- 自研 SSR 仅当 `XHS_RESOLVER_URL` 为空时 fallback（Compose 下不走）

**阻塞 / 失败证据（必须从这里继续）**

- 2026-07-13 实网测 **5 条** explore 链接（均带 `xsec_token`，Cookie 含 `web_session`）：
  - 管理台 API 解析 **0/5**，全部 `detail_unavailable`
  - `xhs-resolver` 日志对每条：`开始处理作品：…` → `… 获取数据失败`，响应 `data={}`
  - **结论**：HTTP 接线正常；失败在 **上游容器拉小红书 HTML/接口**（Cookie 质量、反爬、UA、是否需 Volume 配置等），不是 Go 映射写错
- 更早：老板本机网页曾用**旧 SSR 路径**单条成功；切到 XHS-Downloader 后 live 未再过批量

**建议排查顺序（下一 agent）**

```text
1. 确认 deploy-xhs-resolver-1 healthy，backend 环境 XHS_RESOLVER_URL 正确
2. 用有效 Cookie（老板浏览器点开笔记后重导 secrets/xhs_cookie，chmod 600）
3. 在 xhs-resolver 容器内直接 POST /xhs/detail，对照 message/data
4. 查上游 Volume/settings.json、User-Agent、代理；必要时对照 XHS-Downloader README Cookie 教程
5. 单条成功后再测 5 条批量；网页按钮验收 ≥3 或 ≥5
6. 文档更新；**代码已在 origin/main**；live 通过后老板授权再谈 v0.4.0 tag/Release
```

**可选备选（仅 live 长期失败时再评估）**

- 解析失败时回退自研 SSR（产品决策，需老板点头）
- 升级/固定 XHS-Downloader 其他 tag、加代理

### 渠道能力一览

| 渠道 | 状态 | 说明 |
|------|------|------|
| 直链 | ✅ v0.3.0 | 已验收 |
| B 站 | ✅ v0.3.0 | 已验收 |
| 抖音 | ✅ v0.3.0 | 已验收 |
| 视频号 | ✅ v0.3.0 | 已验收 |
| 小红书 | 🔀 独立子平台跳转 / **本机验证通过** | XHS_ALL_IN_ONE（7788）新标签跳转，不进本站文件库；build+界面+health+点击闭环已验，主前端品牌色/logo 已上 |

### 续作红线

- 不 force-push / 不 tag / 不 Release，除非老板当轮明确授权（常规 push 已完成至 `c321f7e`）。
- 不读运行中 SQLite；不提交、不打印 secrets / Cookie。
- 不改 Cloudflare / 生产反代，除非老板明确要求。

## 当前决策：小红书走 XHS-Downloader（已在 origin/main）

- 方向：JoeanAmier/XHS-Downloader 旁路，不要再主推自研 SSR 批量。
- 设计：`docs/superpowers/specs/2026-07-13-xhs-upstream-integration-design.md`
- 实现 commit：`658f07b`（feat 旁路）+ `71b9c84`（config 测试）+ `c321f7e`（交接文档）；**已 push**。

## 小红书 Gate A（Go 原生解析 + 审查修复）（2026-07-13）

- 状态：Gate A 完成（`04a4721`，**已随后续提交 push 到 origin**）；其后改接 XHS-Downloader，SSR 仅 fallback。
- 实现：`backend/internal/parser/xhs.go` + `xhs_test.go`；`parser.go` 用 `isXhsHost` 整站分流 + `parseLinkKey` 去重。
- 能力：`xiaohongshu.com` / `xhslink.com`；路径 explore / discovery/item / user/profile；短链 ≤5 跳；`__INITIAL_STATE__` 类 marker；视频 1 条 / 图文 N 条；登录墙 `cookie_required`；无媒体不降级 `type=page`。
- 审查修复：C1 整站分流；C2 视频禁止封面回落；I1 sanitize 数组 undefined；I2 多 key map 无 expected 失败；I4 headers 独立 map。
- 验证：`gofmt` 干净；`go test ./internal/parser` 与 `go test ./...` 通过（Docker Go 1.23）。
- 设计：`docs/superpowers/specs/2026-07-13-xhs-parser-design.md`。
- 明确未做：真实网络 SSR、Docker 重建验收、浏览器按钮、Resolver/Cookie、v0.4.0。

## v0.3.0 定版发布（2026-07-13）

- 版本：`v0.3.0`（在 v0.2.0 基础上增加微信视频号公开视频解析与下载）。
- 已支持渠道：B 站公开视频、直链媒体、抖音公开视频/图文、微信视频号公开视频。
- 定版前完成：Gate 7-fix、Gate 1–4 收口、四渠道网页按钮回归、回归测试数据清理。
- 发布动作：文档更新 → 本地 commit → push `main` → tag `v0.3.0` → GitHub Release。
- Release：https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.3.0
- 明确未包含：小红书、NAS 正式部署、安全 hardening 包。

## 回归测试数据清理（2026-07-13，定版前）

- 老板授权顺序：先清理测试数据，再定版，再做小红书。
- 在 `http://localhost:8088/` 实际点击：文件库「全选当页」+「删除选中」（确认对话框）；任务「全部」渠道 +「清空当前渠道」（确认对话框）。
- UI 最终：任务 0、文件 0、运行中 0、已用 0 B / 50.0 GB。
- API 复核：`/api/tasks` 0、`/api/files` 0、`usedBytes` 0。
- 未直接读取 SQLite，未改 `.env` / Cookie / 业务代码。

## 当前阶段目标与优先级（2026-07-13）

老板确认：**暂不部署 NAS**；先把下载功能跑通，再按渠道定版。

### 当前下一步（严格按顺序）

1. ~~v0.3.0 定版~~ → 已完成。
2. ~~小红书 XHS-Downloader 接线 + push~~ → 已完成（origin `c321f7e`）。
3. **小红书 live（当前唯一阻塞）**：修好上游「获取数据失败」，完成 **≥5 条** 解析+下载验收（见文首交接）。
4. live 通过后，老板授权再谈 `v0.4.0` tag/Release。
5. NAS / 安全小补丁可并行，但不阻塞小红书 live（除非老板改优先级）。

### 本阶段明确延后

- `v0.4.0` 定版（须 live 验收通过 + 老板授权）。
- 批次创建改为服务端重解析 / URL 白名单 / 禁私网（SSRF 加固）。
- 完成下载时强制配额拦截；密码哈希升级；登录限流。
- 文件 30 天自动清理；抖音 Cookie 改文件挂载。
- NAS 目标架构重建、停机备份与恢复演练。
- Commons Clause 商业销售合规评估。

## 四渠道网页回归通过（2026-07-13）

- 环境：`http://localhost:8088/`（Compose 服务 `deploy-frontend-1` / `deploy-backend-1` / `deploy-douyin-resolver-1` 运行中；Resolver 健康，`/wechat/health` 显示 Cookie 已配置）。
- 方法：Playwright 驱动本机 Google Chrome，实际点击「进入控制台」「自动识别」「加入下载队列」；任务无手工刷新等待至 `done / 100%`。
- 基线：登录后任务 0、文件 0、已用 0 B。
- 结果：

| 渠道 | 样本 | 任务 | 状态 | 文件数累计 |
|------|------|------|------|------------|
| 直链 | `http://host.docker.internal:10002/demo.mp4` | `#332` | done 100% | 1 |
| B 站 | `https://www.bilibili.com/video/BV1mWVg6CEd1` | `#333` | done 100% | 2 |
| 抖音 | `https://v.douyin.com/FtEtnpSrLic/` | `#334` | done 100% | 3 |
| 视频号 | `https://weixin.qq.com/sph/A9j0TTkdIW` | `#335` | done 100% | 4 |

- API 复核：4 任务均为 `done`，错误列空；4 文件入库；配额 `usedBytes > 0`。
- 说明：本 worktree 无跟踪中的 `deploy/.env`，运行中容器仍带已有密钥配置；回归未读取 Cookie 明文、未改 secrets、未 push。
- 本轮未点击文件库「下载/删除」、未清空任务；未打 tag、未发 Release。

### 代码审查摘要（服务上述目标）

全项目只读审查结论：架构与渠道测试纪律较好；视频号 Gate 7-fix 功能质量过关。审查中的安全 Critical/Important 多为 v0.1–v0.2 基线遗留，**在本机跑通阶段不作为优先修复包**。详见 `docs/DEVELOPMENT_LOG.md` 同日条目。

### Gate 1–4 主控进度（2026-07-13）

- **Gate 1**（子代理实现 + 主控审核）：`App.vue` 登录默认值清空；前端 12→后增至 16 测 + build 通过；无写死密码残留。
- **Gate 2**（子代理只读验证 + 主控审核）：Go gofmt/`go test ./...`/`go vet` 通过；Resolver `74 passed`；前端测试与 build 通过；compose 无 `.env` 时 `config` 可渲染；未做浏览器验收。
- **Gate 3**（子代理实现 + 主控复验）：`listLimits.ts` + UI 提示「仅显示最近 200 条」；主控复跑 `npm test` 16 passed、`npm run build` 通过。
- **Gate 4**：文档同步并本地 commit 视频号与上述改动；**禁止 push/tag/release，除非老板另授。**

## 网页端测试数据清理完成（2026-07-13）

- 经老板明确授权，使用 `http://localhost:8088/` 网页端完成测试数据清理。
- 实际点击“全部”渠道的“清空当前渠道”，任务数由 200 归零；随后使用文件库“全选当页”和“删除选中”按钮逐页清理，文件数由 189 归零。
- 页面最终核对：任务数 0、文件数 0、已用空间 0 B / 50.0 GB、运行中 0。
- 本次未直接读取 SQLite，未使用命令行删除下载文件，未修改代码、`.env`、Cookie 或部署配置；未提交、未推送、未打 tag 或发布 Release。

## 微信视频号 Gate 7-fix 主控验证完成、待独立复审（2026-07-13）

- Gate 7 终审确认的代码与发布材料阻断项已按 TDD 实现，当前仍不得提交、推送、打 tag 或发布 Release。
- Resolver 无论 Cookie 缺失或密钥文件为空，均注册 `/wechat/health` 与 `/wechat/resolve`；解析请求返回明确的 `cookie_required`，不再表现为 404。
- 视频号 URL 分流已收窄：`weixin.qq.com` 仅接受 `/sph/<id>`，其他路径即使带 `?id=` 也交给通用解析；`channels.weixin.qq.com` 保持接受，错误域名 `channels.weixin.com` 被拒绝。
- 第二阶段 HTTP 429/5xx 在 JSON 解码前映射为 `upstream_unavailable`；Go 侧覆盖 Resolver 成功契约、下载 headers、429/5xx 三次重试、业务错误不重试与无效成功响应拒绝。
- 已移除候选 URL 和按长度择短 URL 的伪故障切换逻辑；Resolver 响应和 Go 资源均保存上游完整 `videoUrl`，包括全部 query 参数。
- Compose Resolver 使用数字 `RESOLVER_UID`/`RESOLVER_GID` 覆盖运行用户，默认值为非 root `1000:1000`；`.env.example` 与 NAS 文档已补充 Linux UID/GID、`chown`、`0700/0600` 和 macOS/Linux 差异说明。Linux 临时容器以 `1234:1234`、目录 `0700`、文件 `0600` 成功读取测试 Cookie；重建后的 Mac Resolver 以 `1000:1000` 运行并可读只读挂载。未读取或修改真实 `deploy/.env`、Cookie 或 SQLite。
- `resolver/THIRD_PARTY_NOTICES.md` 已保留抖音声明，并补充 `ltaoo/wx_channels_download` 固定提交、版权、Commons Clause + MIT 原文、销售限制和非法律保证说明。
- Codex 独立自动化验证：Go 1.23 临时容器完成格式检查、`go test ./... -count=1` 和 `go vet ./...`；Resolver `74 passed`，保留 1 条既有 FastAPI/httpx 弃用警告；前端 12 项测试和生产构建通过；Compose、diff 与密钥追踪检查通过。
- 使用仓库原始三个 Dockerfile 完成无缓存构建并强制重建服务；Resolver 健康，后端 `/api/health` 正常，视频号健康接口显示 Cookie 已配置。
- 网页按钮复验通过：实际点击“自动识别”得到 1 条 `wechat/video` 和完整媒体 query；点击“加入下载队列”后任务 `#331` 无刷新从 `queued / 0%` 变为 `done / 100%`，文件数从 188 增至 189；“视频号 2”筛选只显示 `#330`、`#331`。
- 独立 `Sol 高` 复审结果为 Critical 0、Important 0；3 项 Minor 已由 Codex 收尾，包括 NAS 管理员 `chown` 数字说明、完整请求头断言和中文许可证摘要。Gate 7-fix 已完成，可等待老板授权下一发布闸门；本闸门未提交、推送、打 tag 或发布 Release。

## 微信视频号 Gate 7 终审阻塞状态（2026-07-13）

- Codex 主控完成发布前复核，独立 `Sol 高` 审查未发现 Critical，但确认 7 项 Important；`v0.3.0` 当前不得提交、推送、打 tag 或发布 Release。
- 发布阻断项：Linux NAS 上非 root Resolver 与 `0700/0600` bind mount 的 UID 权限不兼容；空 Cookie 时视频号路由未注册；`weixin.qq.com` 任意 `?id=` 被误分流；第二阶段 429/5xx 未先按 HTTP 状态映射为可重试错误；候选 URL 只择一保存，没有实际故障切换；核心两阶段协议和错误映射测试不足；第三方来源及 Commons Clause + MIT 限制尚未写入发布材料。
- 主控已逐项读取实现复核：上述问题均有直接代码证据。Mac Docker 的真实按钮验收仍然有效，但不能替代 Linux NAS 文件权限验证，也不能覆盖未测试的错误路径。
- 上游 `ltaoo/wx_channels_download` 固定提交的许可证为 Commons Clause + MIT：允许非销售用途下按许可证使用和分发，但不得销售其价值主要来自该软件功能的产品或服务；公开发布前必须补齐版权与限制声明，商业化需另行评估或取得授权。
- 修复必须另开 `Gate 7-fix`，按 TDD 覆盖上述边界，并重新执行 Go、Resolver、前端、Compose、Docker、真实网页按钮和 Linux 权限场景验证。当前工作区仍未提交、未推送。
- 修复建议不做数据库 schema 变更：移除没有兑现的候选故障切换声明，优先保存上游原始完整 URL；若未来需要跨候选重试，应作为独立数据模型设计闸门处理。

## 微信视频号 Gate 6-browser 完成状态（2026-07-13）

- 在 `http://localhost:8088/` 使用真实公开样本 `https://weixin.qq.com/sph/A9j0TTkdIW` 完成网页按钮闭环。
- 实际点击“进入控制台”和“自动识别”，页面生成 1 条 `wechat/video` 解析候选，并显示真实作品标题。
- 实际点击“加入下载队列”后未手工刷新：任务 `#330` 从 `queued / 0%` 自动更新为 `running / 6%`，随后连续增长到 `16%`、`26%`、`36%`、`44%`、`55%`、`65%`、`75%`、`85%`、`95%`，最终为 `done / 100%`。
- 文件库数量从 187 自动增长到 188，新文件大小为 24.2 MB；点击“视频号 1”渠道标签后只显示该视频号任务，错误列为 `-`。
- 任务列表有 200 条显示上限，因此新增任务后总数保持 200，渠道计数从“抖音 200”变为“视频号 1、抖音 199”；这是列表截断行为，不是任务未创建。
- 本闸门未点击文件下载或删除，未清空任务，未读取 SQLite，未提交、未推送、未打 tag 或发布 Release。

## 微信视频号 Gate 6-fix 完成状态（2026-07-13）

- `resolver/Dockerfile` 已复制 `wechat_service.py`，原始三个 Dockerfile 构建成功；Compose 三个服务已重新创建并运行，Resolver 健康。
- 视频号 Cookie 已从 `deploy/.env` 迁移到忽略提交的 `deploy/secrets/wechat_sph_cookie`。目录权限为 `0700`、文件权限为 `0600`，Compose 只读挂载到 `/run/secrets`。
- Resolver 优先读取 `WECHAT_SPH_COOKIE_FILE`，文件缺失时兼容旧环境变量，空文件表示未配置；文件内容限制为 64 KiB，读取和格式错误不包含密钥内容。
- Compose 不再传入 `WECHAT_SPH_COOKIE` 原文，配置检查无视频号 Cookie 变量插值警告；容器环境中只有文件路径变量，密钥挂载为只读。
- Codex 独立验证：Go 全量测试通过；Resolver 60 项测试通过并保留 1 条现有弃用警告；前端 12 项测试和生产构建通过；`http://localhost:8088/` 与 `/api/health` 正常，`/wechat/health` 显示 Cookie 已配置。
- Gate 6-fix 后续网页按钮验收已经通过；未读取 SQLite、未删除数据、未提交、未推送、未打 tag 或发布 Release。

## 微信视频号 Gate 5B-fix2 状态（2026-07-13）

- 微信视频号分流已收窄：`channels.weixin.qq.com` 直接进入视频号解析；`weixin.qq.com` 仅在存在 `/sph/<id>` 路径或 `id` 查询参数时进入视频号解析。公众号和其他微信页面继续走通用页面解析。
- 修复了回归测试的错误判定方式：通用规则可能把公众号页面资源标记为 `wechat`，因此平台标签不能证明视频号 Resolver 被调用。测试现通过受控 HTTP transport 直接统计 `/wechat/resolve` 调用次数。
- 在临时副本中故意恢复宽泛主机分流后，非 `/sph/` 的 `weixin.qq.com` 用例按预期检测到 Resolver 被调用并失败，证明回归测试能捕获该问题。
- Docker 中使用 Go 1.23 执行 `go test ./... -count=1`，全部通过；相关 Go 文件 `gofmt` 检查无差异；`resolver/app.py` 和 `resolver/wechat_service.py` 通过 `python3 -m py_compile`。
- Gate 6 自动化和 Docker 阻塞已修复；网页按钮验收仍未执行，未提交、未推送、未打 tag 或发布 Release。

## 最新交接状态（2026-07-05）

PR #2 已合并到 `main`，合并提交为 `6df097c`。`v0.2.0` 已完成定版发布，支持 B 站、直链和抖音公开视频/图文；GitHub Release：<https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.2.0>。

### 本轮修复

- 复现第二轮批量下载中的单任务 HTTP 403：配置 Resolver 后，Go 仍优先采用 SSR 返回的抖音临时 CDN 直链，导致部分任务绕过带 Cookie 的媒体代理。
- 调整为 Resolver 已配置时优先并只采用 Resolver 资源；未配置 Resolver 时保留原生 SSR 兼容路径。
- Resolver 请求遇到网络错误、HTTP 429 或未知 5xx 时最多尝试 3 次；`cookie_required`、`upstream_rejected`、`detail_unavailable` 等明确业务错误不重试，也不降级保存不可靠直链。
- 新增并更新回归测试，覆盖 Resolver 优先、JSON/非 JSON 429 与 5xx、响应体断流、三次失败上限、业务错误不重试，以及视频和图文不降级为 SSR 临时直链。

### 浏览器按钮验收

- Mac Docker 独立项目：`nas-downloader-douyin`；地址：`http://localhost:8089/`。
- 使用 19 个公开视频作品和 1 个公开图文作品，每轮都实际点击“自动识别”和“加入下载队列”，连续执行 3 轮。
- 每轮解析均为 `20/20` 候选；累计任务 `60`、完成 `60`、错误 `0`、取消 `0`、运行中 `0`。
- 文件库从 0 无刷新动态增长到 20、40、60，证明任务状态和文件列表轮询正常。
- Cookie 只存在于忽略提交且权限受控的本机 `deploy/.env`，未输出到日志、文档或 Git。

### 自动化验证

- 后端：使用 `golang:1.23-alpine` 执行 `go test ./... -count=1`，全部通过。
- Resolver：容器内执行 `pytest -q`，53 项通过，保留 1 条 Starlette/httpx 弃用警告。
- 前端：`npm run build` 通过。
- Docker：2026-07-05 使用仓库原始三个 Dockerfile 完成无缓存干净构建，后端、前端和 Resolver 新镜像均成功生成并重启。Resolver 健康，`GET /api/health` 返回成功，后端与前端在 `8089` 正常运行。

### SQLite 事故与处理

- 重建测试栈时，`data/app.db` 首页损坏并报 `file is not a database`；下载文件未丢失。
- 事故前曾在 Linux 后端容器运行期间，从 macOS 宿主机直接打开同一个 WAL 数据库。该跨环境并发访问不能视为安全操作，现已写入 `AGENTS.md` 禁止重犯。
- 经老板授权，损坏库、SQLite `.recover` 输出和检查库均保存在忽略提交的 `data/recovery/`，随后初始化全新测试库完成验收。
- 2026-07-05 经老板明确授权，已通过页面确认流程和业务 API 删除新测试库的 60 个文件记录，清空 60 个终态任务，配额归零；另删除旧损坏库遗留的 39 个孤立下载文件。当前任务数、文件数和 `data/downloads/` 残留均为 0。

### 已知风险

- Sidecar 在响应头已转发后若 CDN 流中断，无法在同一 HTTP 响应中无损切换候选；Go 完整性校验会拒绝残片并重试，但仍可能重复命中同一候选。
- 当前 SQLite 仍使用宿主机 bind mount。NAS 正式部署前应单独评估 named volume、停机备份和恢复演练，不能直接把本次 Mac 测试数据迁到 NAS。
- 原始 Dockerfile 干净构建风险已关闭；NAS 部署仍需在目标架构上重新构建或使用匹配架构的镜像，并完成停机备份和恢复演练。

### 下一步（历史，2026-07-05；已被「当前阶段目标与优先级」覆盖）

1. ~~在 NAS 目标架构上重新构建或使用匹配架构镜像，完成停机备份和恢复演练。~~ → 延后到下载跑通之后。
2. ~~开始下一个必选渠道“微信视频号”。~~ → 视频号 Gate 7-fix 已完成验证，待授权收口提交。
3. 微信视频号收口稳定后，再开发小红书（若本阶段范围包含）。

## 最新交接状态（2026-06-28）

PR #1 已合并到 `main`，v0.1.0 已定版发布。

- 已支持渠道：B 站公开视频、直链媒体。
- 核心功能：裸链接自动补全、动态任务轮询、渠道标签筛选与软清空、文件库下载与删除。
- 配额用量条：文件库显示"已用 X / 50 GB"进度条，下载增加用量、删除回收用量，实时更新。
- 批量文件管理：文件库支持多选勾选、分页（每页 10 条）、单页全选、批量下载（逐个触发浏览器下载）、批量删除（确认对话框）。
- Docker 数据卷改为 bind mount（`data/`），文件可从 Finder 直接管理。
- 浏览器闭环验证全部通过（Chrome 无痕模式，全程未手动刷新）。批量管理 UI 验收待手动确认。
- 后端 `go test ./...`、前端 `npm test -- --run`（7 项）、`npm run build` 均通过。
- GitHub Release: https://github.com/shankinchina-dotcom/nas-team-downloader/releases/tag/v0.1.0

## 下一步

以文首「会话交接 / 暂停」为准。渠道顺序摘要：

1. ~~抖音公开链接解析~~ → v0.2.0 已发布。
2. ~~微信视频号~~ → v0.3.0 已发布。
3. **小红书公开链接** → Gate A 本地 commit `04a4721`（未 push）；Gate B 真实样本暂停。
4. NAS 部署与安全 hardening → 渠道跑通之后。

每个渠道需要独立的解析路径，不能依赖通用页面抓取。渠道完成标准仍是：测试 → Docker 重建 → 浏览器按钮验收；升版打 tag 仅在老板明确授权后执行。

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
