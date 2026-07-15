# Gate 4：同域名 XHS 路径与 DS220+ 私有 GHCR 部署设计

## 1. 目标

在不改变主平台四渠道下载闭环的前提下，将 XHS_ALL_IN_ONE 从独立端口 `7788` 收敛到同域名路径 `/xhs/`，并建立适合群晖 DS220+ 的私有 GHCR 镜像交付方式。

Gate 4 先完成 Mac 本地构建、切换和网页按钮验收，再进入 DS220+ 原装 2GB 环境的限制试运行。NAS 未通过资源验收前，不得标记为正式部署。

## 2. 已确认决策

- 对外入口使用 `https://download.example.com/xhs/`，不使用独立子域名或公网 `7788` 端口。
- DSM 反向代理只负责整个域名转发到主前端 `8088`；路径分流由项目 Nginx 完成。
- 创建受控 fork `shankinchina-dotcom/XHS_ALL_IN_ONE`，把补丁写入源码，不继续扩大 Dockerfile 字符串替换。
- XHS 保持独立账号、SQLite、媒体目录和文件库，不接入主平台配额。
- 旧 XHS 数据只做停机备份；新密钥配套全新 XHS 数据目录，不迁移或重加密旧数据库。
- NAS 使用私有 GHCR 镜像，通过仅有 `read:packages` 权限的专用 Token 拉取。
- GHCR 同时构建 `linux/amd64` 和 `linux/arm64`；DS220+ 只拉取 `linux/amd64`。
- DS220+ 保持原装 2GB，按限制试运行配置验收，不承诺稳定批量并发。

## 3. 请求路由

```text
https://download.example.com
          |
          v
DSM 反向代理：整域名 -> 127.0.0.1:8088
          |
          v
主前端 Nginx
|- /api/*      -> backend:8080/api/*
|- /xhs/api/*  -> xhs-all-in-one:8000/api/*
|- /xhs/*      -> xhs-all-in-one:8000/*
`- /*          -> 主 Vue 管理台
```

Nginx 必须先匹配 `/xhs/api/`，再匹配 `/xhs/`。`/xhs` 永久重定向到 `/xhs/`，避免相对路径基准不一致。XHS API 转发关闭代理缓冲并保留较长读取超时，兼容事件流和长任务。

主平台的“小红书工作台”按钮打开同源 `/xhs/`。Compose 不再映射 XHS 的宿主机 `7788` 端口；XHS 只通过 Compose 内部网络访问。

## 4. 受控 fork 的源码边界

受控 fork 负责以下能力：

1. Vite 静态资源基础路径支持 `/xhs/`。
2. React Router 使用与构建基础路径一致的 `basename`。
3. Axios、原生 `fetch`、图片地址和下载地址统一通过路径辅助函数生成 `/xhs/api/*`。
4. FastAPI 返回的媒体、导出和下载 URL 使用可配置公开前缀，不再硬编码 `/api/*`。
5. OAuth 文档中的登录地址与公开前缀一致。
6. 把 Gate 2 的 `_authRetry` 修复写入正式源码。
7. 把 Gate 3 的环境变量优先级、注册开关和生产密钥校验写入正式源码。
8. 保留直接以根路径运行的能力，路径前缀由构建和运行配置显式指定。

fork 必须补充路径函数单元测试、路由测试和前端构建测试。主仓库通过 submodule 固定 fork 的已验证 commit，不跟随浮动分支。

## 5. 私有 GHCR 交付

主仓库的 GitHub Actions 在另行授权后构建以下镜像：

- 主 Vue 前端。
- Go 后端。
- 抖音/视频号解析器。
- XHS_ALL_IN_ONE。

工作流必须初始化受控 submodule，构建 `linux/amd64` 与 `linux/arm64` manifest，并使用 commit SHA 作为不可变标签。可读版本标签只作为入口，NAS Compose 最终固定到已验收 digest。

镜像内不得包含 `.env`、Cookie、Token、SQLite、下载数据或生产密钥。NAS 通过 `docker login ghcr.io` 保存只读拉取凭据，凭据不写入仓库或 Compose。

DS220+ 不执行 `docker compose build`，只执行镜像拉取和启动。这样避免 2GB 内存设备承担 Node、Go、Python 依赖安装和多阶段构建。

## 6. 2GB NAS 运行配置

NAS 专用 Compose 配置采用以下初始限制：

| 服务 | 初始内存上限 |
|---|---:|
| `xhs-all-in-one` | 640MB |
| `douyin-resolver` | 320MB |
| `backend` | 192MB |
| `frontend` | 64MB |

- `MAX_CONCURRENT_DOWNLOADS=1`。
- NAS 配置不启动已废弃的 `xhs-resolver`。
- 同一时间只允许一个下载或媒体处理任务进入重负载阶段。
- 保留 healthcheck 和 `restart: unless-stopped`，但验收时任何自动重启都视为失败证据，不能用重启掩盖资源不足。

上述数值是试运行起点，不是稳定性承诺。若 XHS 因 640MB 限制退出，不通过提高交换分区或无限重启规避；应停止 NAS 上线，继续使用 Mac 或扩充内存后重测。

## 7. 数据与密钥

Mac 运行栈从 `httpdows` 切到唯一代码源前，先只读确认容器工作目录、挂载源和镜像 ID。由于旧 XHS 运行镜像元数据已经丢失，停止旧栈前必须创建可识别的本地回滚镜像。

数据处理顺序：

1. 获得单独授权后停止涉及 SQLite 的容器并确认进程退出。
2. 复制主平台 `data/`、WAL/SHM 和下载目录到受控备份位置；不打开数据库内容。
3. 复制 secrets 和 `.env` 时只操作文件，不打印内容。
4. 对旧 `data/xhs_aio/` 做带日期的完整备份，保留原目录。
5. 新栈创建空白 XHS 数据目录，并使用新生成的生产密钥。
6. 临时打开 XHS 注册，创建管理员后立即关闭注册并重新创建容器验证登录。

旧 XHS 数据不做 schema 迁移、字段读取或密文重加密。主平台数据只做停机复制，不做 schema 变更。

## 8. 回滚

切换前必须具备：旧容器配置、旧挂载路径、旧运行镜像快照、数据备份和端口占用记录。新栈失败时：

1. 停止新栈。
2. 不删除新数据目录，只将其标记为失败现场。
3. 使用旧镜像和原挂载路径恢复旧栈。
4. 验证主平台登录、任务列表、文件库和旧 XHS 入口状态。

回滚不允许覆盖原数据，也不允许使用 `docker compose down -v`、`git reset` 或清理命令。

## 9. 验证

### 9.1 自动化验证

- Go：`cd backend && go test ./...`
- 主前端：`cd frontend && npm test && npm run build`
- XHS fork：前端测试、类型检查、生产构建和后端测试。
- Compose：缺失生产密钥时配置失败；测试密钥下配置成功。
- GHCR：manifest 同时包含 `linux/amd64` 和 `linux/arm64`。
- 干净环境使用只读凭据拉取固定 digest，不触发本地构建。

### 9.2 Mac 网页闭环

- 主平台登录。
- 点击“小红书工作台”打开 `/xhs/`。
- XHS 初始化注册、关闭注册、重新登录。
- B 站、抖音、视频号分别完成解析、入队、状态动态更新、文件下载和删除。
- XHS 完成一次公开作品处理。

API 脚本只能作为诊断证据，不能替代按钮验收。

### 9.3 DS220+ 试运行

- 冷启动后所有容器保持 healthy。
- 顺序完成 B 站、抖音、视频号各一个任务以及一次 XHS 处理。
- 连续运行至少 30 分钟，无 OOM、无容器重启、无持续增长的交换空间。
- DSM 管理界面和文件服务没有明显卡死。
- 任一条件失败即停止 NAS 上线，不宣称部署完成。

## 10. 闸门拆分

### Gate 4A：受控 fork

只修改 fork 源码并推送 fork；不改主仓库、不操作容器。

### Gate 4B：唯一代码源集成

更新 submodule、Nginx、主前端入口、Compose 和测试；只做本地 commit，不 push 主仓库。

### Gate 4C：私有 GHCR

在单独获得 CI/CD 与镜像发布授权后新增工作流，构建双架构私有镜像并验证只读拉取。

### Gate 4D：Mac 切换

在单独获得容器停止、数据复制、`.env` 和密钥操作授权后执行；完成浏览器按钮验收和回滚验证。

### Gate 4E：DS220+ 试运行

在单独获得 NAS 部署、DSM 反向代理和 NAS 凭据配置授权后执行。Cloudflare、DNS 和公网安全策略仍需逐步单独确认。

## 11. 协作与模型分配

- Gate 4A、4B：`[模型：Grok；强度：Terra 高等价] -> [边界明确的源码实现与测试] -> 验证: [单元测试、类型检查、构建、主控审查]`
- Gate 4C：`[模型：Grok；强度：Terra 高等价] -> [CI 与多架构构建配置] -> 验证: [workflow 静态审查、manifest、干净拉取]`
- 安全、数据和切换审核：`[模型：Codex；强度：Sol 高] -> [涉及密钥、运行栈与回滚] -> 验证: [逐项证据、差异审计、回滚演练]`
- 浏览器验收：Grok 执行，Codex 复核，老板完成最终按钮确认。

每次只执行一个子闸门。执行 Agent 回报改动文件、命令、验证、未完成项和红线情况后停止，由 Codex 审核，老板决定是否进入下一闸门。

## 12. 本设计不授权的操作

- 修改真实 `.env`、Token、Cookie 或密钥。
- 停止、重建或迁移当前运行栈。
- 打开运行中 SQLite 或执行数据库迁移。
- 创建或修改 GitHub Actions、发布 GHCR 镜像。
- push 主仓库、tag、Release。
- 修改 DSM、Cloudflare、DNS、证书或生产反向代理。

