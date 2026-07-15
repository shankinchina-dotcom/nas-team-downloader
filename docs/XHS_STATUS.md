# 小红书（XHS）开发与问题状态

> **任何 agent 做小红书相关工作，先读本文件。**
> 详细流水账见 `docs/DEVELOPMENT_LOG.md`；全项目状态见 `docs/PROJECT_STATE.md`。

**最后更新：** 2026-07-15（Gate 2-fix：校正 7788 登录根因与构建验证边界）
**Git：** 默认仓 Gate 2 `5de0a52` + Gate 2-fix 文档 commit（本地，未 push）。视觉三文件已在 `5a365da`。

---

## 一句话现状

| 维度 | 状态 |
|------|------|
| 产品方向 | **改用独立子平台**：挂载 [cv-cat/XHS_ALL_IN_ONE](https://github.com/cv-cat/XHS_ALL_IN_ONE)（MIT，自带 x-s 签名 + 采集/下载），控制台加「小红书」卡片**新标签跳转**。旧的 XHS-Downloader 服务器端旁路已确认硬阻塞、不再作主路径 |
| 代码源 | **唯一代码源** = `/Users/shankluo/AI/Codex/imgxiugai`；`httpdows` = deprecated runtime-only（独立对象库，禁止再写代码 commit） |
| 代码接线 | submodule `93fbba2` + compose + 前端卡片 + `deploy/xhs-aio` 补丁层 **已完成** |
| 已验证（本机） | build/health/点击闭环/视觉升级；Gate 2：**源码补丁可复现**（默认仓全量 build 成功；干净 clone 缓存 build 成功；无缓存 Stage1 补丁+前端成功，Stage2 apt OOM 待补验） |
| 未做 | 生产 `SECRET_KEY` / 关闭开放注册（Gate 3）；NAS HTTPS 7788（Gate 4）；运行栈切到唯一源构建；业务闭环验收（Gate 5）；全量无缓存镜像构建补验 |
| 版本 | **无 v0.4.0**；稳定线仍是 **v0.3.0**（不含小红书定版） |
| 当前状态 | **代码源已收敛到默认仓；现网容器仍跑 httpdows，未本轮重建** |

---

## 当前方案：独立子平台 XHS_ALL_IN_ONE 跳转（2026-07-14）

**背景**：服务器端签名逆向硬阻塞（见文末「历史：0/5 根因」），改为并列挂一个成熟开源运营平台，通过跳转让团队自助使用，现有下载链路零改动。

**产品形态（老板已知情同意）**：小红书走**独立闭环**——文件落在 XHS_ALL_IN_ONE 自己的容器（`data/xhs_aio/`），**不进本站文件库、不计配额**；它有**独立账号/登录体系**，与团队账号不互通。

**代码地图（本轮）**：

| 路径 | 作用 |
|------|------|
| `.gitmodules` / `xhs-all-in-one/` | submodule，固定 commit `93fbba2` |
| `deploy/docker-compose.yml` | 新增服务 `xhs-all-in-one`：`build.context ../xhs-all-in-one` + `dockerfile ../deploy/xhs-aio/Dockerfile`，`${XHS_AIO_PORT:-7788}:8000`，`CONFIG_FILE=/app/config/override.yaml`，卷隔离 `data/xhs_aio/`，healthcheck `/api/health`，无 depends_on |
| `deploy/xhs-aio/Dockerfile` | **上游 Dockerfile 修正副本**：① `libgl1-mesa-glx`→`libgl1`；② Stage1 在 `COPY frontend` 后用 node 对 `src/lib/api.ts` 做确定性 `_authRetry` 替换（断言旧串恰 1 次）。context 仍是 submodule，**不改 submodule 文件** |
| `deploy/xhs-aio/config.yaml` | **override 配置**（挂载到容器）：开 `frontend.serve_static: true`，绕过上游 config 优先级 bug（否则根路径 404） |
| `deploy/.env.example` | `XHS_AIO_PORT=7788`、`XHS_AIO_SECRET_KEY`（`.env` 未改） |
| `frontend/src/App.vue` | `openXhs()` → `window.open(location.hostname:7788)`；全宽「小红书 外部工具」卡片（`.xhs-external`，`.xhs-btn` 小红书红 CTA + `<PlatformIcon name="xhs">`）；`task-channels` 各 tab 加 `<PlatformIcon>` + 品牌色小圆点 |
| `frontend/src/components/PlatformIcon.vue` | 内联 SVG 单色 logo 组件（xhs/douyin/wechat/bilibili），`currentColor` 继承品牌色，离线无外链 |
| `frontend/src/styles.css` | `.xhs-btn`（小红书红 `#FF2442`）、`.plat-dot`、`.task-channels button.active` 品牌色描边 |

**关键点**：
- 端口 **7788**（原定 8089 与本机旧 `nas-downloader-douyin` worktree 前端冲突）。跳转 URL 用 `location.hostname` 拼端口，本机/NAS 自适应，**无需前端环境变量注入**。
- XHS_ALL_IN_ONE 无预发布镜像，**必须源码 build**；单容器 + SQLite，零外部依赖。AI 与小红书登录都是它 Web 界面里运行时配。
- **上游/运行补丁（放我们仓库、随构建分发，不动 submodule 树）**：① Dockerfile 包名 `libgl1`；② 构建期 `api.ts` `refreshAccessToken` 加 `{ _authRetry: true }`（自运行仓 `3a31516` 迁回；**正式代码修复**，见下节）；③ override yaml 开 `serve_static`。
- **`SECRET_KEY` 现状（事实，非无证据推断）**：上游 `config.py` 用 YAML 覆盖 env，compose 传入的 `SECRET_KEY` 不生效；进程实际使用固定开发默认密钥。风险是密钥公开、JWT 可伪造、Fernet 加密不安全。**单纯重建不会自动改变这个固定密钥**；若历史实例曾用过不同密钥，旧 token 才会失效，**目前无证据证明发生过密钥漂移**。Gate 3 处理。
- 现有 `xhs-resolver` 服务**保留不动**（老板要求「其他不变」），后续清理另议。

**已验证（本机）**：build/health/根路径 HTML；8088→7788 点击闭环；主前端视觉 `5a365da`。Gate 2 构建边界见下节「构建验证」。

**待做（不在 Gate 2）**：
1. **生产 `SECRET_KEY` / 关闭开放注册**（Gate 3）。
2. **NAS HTTPS 与 7788 入口**（Gate 4；`docs/DEPLOY_NAS.md` 本 Gate 未改）。
3. **业务浏览器闭环**（Gate 5）。
4. 全量无缓存镜像构建补验（资源充足时）。

---

## 7788「验证登录状态」卡死排查结论（2026-07-14 / Gate 2-fix 校正）

**现象**：主前端点「打开小红书工作台 ↗」新标签开 `http://localhost:7788`，页面卡在"验证登录状态…"不进登录/注册页，不报错、不超时、无跳转。

**机制（校正后，不再定性为「非代码 bug」）**：
1. **触发条件**：localStorage 中存在 stale/无效 `spider_xhs_refresh_token`（过期或验签失败等），bootstrap 走 refresh 分支。
2. **代码缺陷**：上游 `refreshAccessToken` 对 `/auth/refresh` 的请求**未携带** `{ _authRetry: true }`。响应拦截器在 401 时会再次进入刷新逻辑；refresh 请求自身若 401，就会**递归刷新**，页面卡在 checking。
3. 因此 **`_authRetry` 缺失属于代码缺陷**，不是「纯用户环境问题」。
4. **清 localStorage / 无痕窗口**只是用户侧**临时规避**（去掉触发条件），不是正式修复。
5. **正式修复**：Gate 2 在 `deploy/xhs-aio/Dockerfile` 构建期对 `api.ts` 做确定性补丁（断言旧串恰 1 次），使唯一源构建的镜像含 `_authRetry`。运行仓 `3a31516` 曾手改同一处；submodule 树本身仍无此行。

**`SECRET_KEY` 相关（与登录卡死分开写）**：
- YAML 优先级覆盖 `SECRET_KEY` 环境变量；当前实际使用固定开发默认密钥。
- 风险：密钥公开、JWT 可伪造、Fernet 不安全（Gate 3）。
- **不得**写「重建后 token 集体失效 / 密钥漂移」——无证据；固定默认密钥下单纯重建不会自动改密钥。

**构建验证（Gate 2 如实边界）**：
- 默认仓 `compose build xhs-all-in-one`：**成功**（日志 `authRetry patch applied (1 hit)`；产物含 `_authRetry`）。
- 临时干净 clone（`/private/tmp/nas-team-downloader-gate2-clean`，HEAD `5de0a52`）+ submodule `93fbba2`：`compose config` 成功；**缓存构建成功**。
- 干净 clone **无缓存**构建：Stage1 补丁与前端 build **成功**（再次出现 `authRetry patch applied (1 hit)`）；Stage2 `apt-get` 因 Docker **内存不足**失败。
- 结论：**「源码补丁可复现」已验证**；**「全量无缓存镜像构建」仍待资源充足时补验**。

---

## 历史：XHS-Downloader 服务器端方案（已废弃为主路径）

> 以下为搁置前的根因记录，保留供参考。当前主路径已改为上方「独立子平台跳转」。



## 代码改了什么（文件地图）

### Compose / 部署

| 路径 | 作用 |
|------|------|
| `deploy/docker-compose.yml` | 服务 `xhs-resolver`；backend `XHS_RESOLVER_URL`、`XHS_COOKIE_FILE`；depends_on healthy |
| `deploy/.env.example` | 环境变量说明 |
| `xhs-resolver/THIRD_PARTY_NOTICES.md` | 上游 GPL-3.0 + 镜像 digest 声明 |
| `deploy/secrets/xhs_cookie` | **本机 Cookie**（gitignore，不在仓库）。⚠️ 容器实际读 `httpdows/deploy/secrets/xhs_cookie`，见 `AGENTS.md`「容器运行路径」段 |

`xhs-resolver` 要点：

- 镜像：`joeanamier/xhs-downloader:latest@sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823`
- **必须** `command: ["python", "main.py", "api"]`（默认是 TUI）
- 健康检查：`GET http://127.0.0.1:5556/docs`
- 数据卷：`xhs_downloader_volume` → `/app/Volume`

### Backend Go

| 路径 | 作用 |
|------|------|
| `backend/internal/parser/xhs.go` | 主路径 `resolveXhsViaDownloader` → `POST /xhs/detail`；映射 `作品类型`/`下载地址`；Cookie 入 JSON body；无 resolver URL 时才 fallback 自研 SSR |
| `backend/internal/parser/xhs_test.go` | SSR fixture + **mock 上游 API** 测试 |
| `backend/internal/parser/parser.go` | `isXhsHost` 分流、`SetXhsResolverURL` / `SetXhsCookie` |
| `backend/internal/config/config.go` | `XHS_RESOLVER_URL`、`XHS_COOKIE_FILE`、`XHS_COOKIE` |
| `backend/cmd/server/main.go` | 启动时注入 resolver URL 与 Cookie |

### 设计文档

| 路径 | 作用 |
|------|------|
| `docs/superpowers/specs/2026-07-13-xhs-upstream-integration-design.md` | 为何接 XHS-Downloader、集成策略 |
| `docs/superpowers/specs/2026-07-13-xhs-parser-design.md` | 早期自研 SSR 设计（已非主路径） |

### 关键 commit（节选）

| Commit | 说明 |
|--------|------|
| `04a4721` | Gate A 自研 SSR + 审查修复 |
| `a5b178e` | Cookie 文件方案（Gate B） |
| `658f07b` | **feat: 接入 XHS-Downloader API 旁路** |
| `71b9c84` | config 测试 |
| `c321f7e` / `c832e27` | 交接与 push 状态文档 |
| （本轮） | `docs/XHS_STATUS.md` 入库 + AGENTS/PROJECT_STATE 入口，解决「另一 agent 找不到小红书记录」 |

---

## 问题记录（实网）

### 失败：5 条批量解析（2026-07-13）

**条件**

- `deploy-xhs-resolver-1` healthy
- backend `XHS_RESOLVER_URL=http://xhs-resolver:5556`
- Cookie 文件存在且含 `web_session`
- 5 条 `xiaohongshu.com/explore/{id}?xsec_token=...`

**结果**

| 步骤 | 结果 |
|------|------|
| 管理台 `POST /api/links/parse` | **5/5 失败**，错误 `detail_unavailable` |
| 入队/下载 | 未执行（无资源） |
| `xhs-resolver` 日志 | 每条：`开始处理作品：{id}` → `{id} 获取数据失败` |
| 上游 HTTP | `POST /xhs/detail` 返回 200，但 `data` 为空对象 `{}` |

**结论**

- Go → sidecar **契约与路由正常**（请求到了上游）。
- 失败在 **XHS-Downloader 容器内拉小红书详情**（反爬 / Cookie 是否够用 / UA / Volume 配置等）。
- **不是**「没写小红书代码」；是 **live 解析未通**。

### 历史对照

- 老板本机网页曾用 **旧 SSR + Cookie** 路径 **单条成功**。
- 切到 XHS-Downloader 主路径后，**5 条 live 未再成功**。
- 自研 SSR 仍留在仓库作 `XHS_RESOLVER_URL` 为空时的 fallback，**Compose 默认不走**。

### 2026-07-14 排查进展（根因定位中）

- **容器运行路径发现**：`docker inspect` 显示容器 bind mount 源是 `/Users/shankluo/.grok/worktrees/codex-imgxiugai/httpdows/`，不是工作目录。cookie 必须写到 httpdows 路径。已写入 `AGENTS.md`「容器运行路径」段。
- **cookie 解密成功**：从老板当前 Chrome 会话解密 15 条 `.xiaohongshu.com` 域 cookie（含 HttpOnly 的 `web_session`），用 macOS Keychain + PBKDF2 + AES-128-CBC 解密，写入 `httpdows/deploy/secrets/xhs_cookie`（995 字节）。
- **根本错误是 HTTP 400 Bad Request**（不是之前推测的"反爬/Cookie 够不够"）：上游日志 `HTTPStatusError("Client error '400 Bad Request' for url '...explore/{id}?xsec_token=...'")`。
- **行为对比**：旧 cookie（无效 web_session）→ 直接 GET 笔记页面返回 300031；新 cookie（老板 Chrome 解密，有效）→ 返回 **400**。cookie 被认可了，但 xsec_token 这层被拒。
- **最可能根因**：xsec_token 已过期或与 cookie 不完全配套。直接 GET 笔记页面（绕过 XHS-Downloader）也是 400，说明不是 XHS-Downloader 的问题。
- **新鲜链接验证**：老板刚从浏览器复制的链接（带新鲜 xsec_token）+ 完整 cookie（16 条所有域）+ 完整浏览器 header + 宿主机 IP → 直接 GET 笔记页面仍 **HTTP 400**。排除 xsec_token 过期、请求头、IP、cookie 完整性四个假设。
- **根因确认**：小红书反爬升级，笔记页面 GET 请求需要 **x-s 签名**（前端 JS 生成），服务器端单纯 HTTP 请求（即使带完整 cookie+xsec_token）也被 400。浏览器有 JS 自动签名所以能打开。
- **选项 1b 验证**：从 GitHub 最新源码构建镜像（新 digest `2942a7d...`），测试还是 400，日志一样。**XHS-Downloader 最新源码也无法解决**，不是版本问题，是架构层面限制（服务器端不执行 JS）。
- **结论：硬阻塞，搁置。** XHS-Downloader 服务器端方案搞不定当前反爬，需换能执行 JS 生成签名的方案（如浏览器自动化）或等作者适配。

---

## 下一 agent 该做什么（搁置后重启排查）

**前提**：XHS-Downloader 服务器端方案已确认搞不定小红书当前反爬（x-s 签名），不要重复验证。

1. **先分析小红书反爬原理**：研究当前小红书笔记页面 GET 请求需要的 x-s / x-t 签名机制（前端 JS 如何生成、依赖哪些参数），确认 400 的具体原因。可参考小红书 web 端 JS 源码或社区逆向分析。
2. **再研究合适的 GitHub 项目**：找能处理 x-s 签名的小红书解析项目，评估集成可行性。候选方向：
   - Playwright/Puppeteer 浏览器自动化（能执行 JS 生成签名）
   - XHS-Downloader 的 `script_server` 用户脚本模式（浏览器端提取+签名，推送到服务器下载）
   - 其他有 x-s 签名能力的开源项目
3. **选定方案后更新本文档 + `PROJECT_STATE` + `DEVELOPMENT_LOG`**，记录方案选择、集成方式、验证结果，再开始实现。
4. 实现前先和老板确认方案。

**不要重复做的事**：
- 不要再试 XHS-Downloader 服务器端 API（新旧版本都 400，已确认）。
- 不要只换 cookie/xsec_token（新鲜链接+完整 cookie 也 400，根因是缺 x-s 签名）。
- 不要重复解密 Chrome cookie（已验证 cookie 有效，不是 cookie 问题）。

---

## 红线

- 不提交、不打印 Cookie / `.env`。
- 不 force-push / 不打 tag / 不发 Release，除非老板明确授权。
- 运行中勿直接打开 `data/app.db`。
