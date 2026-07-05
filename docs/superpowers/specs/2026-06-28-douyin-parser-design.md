# 抖音公开作品解析设计

## 目标

在现有 NAS 团队资源下载平台中增加抖音公开作品解析，使用户可以直接粘贴抖音分享文案或链接，由 NAS 服务端完成解析和下载。

本版本同时支持：

- 公开视频：解析为一个无水印 MP4 资源。
- 公开图文：每张图片解析为一个独立资源，并按原顺序编号。

不支持登录态、私密作品、好友可见作品、扫码、滑块或客户端抓包。

## 核心方案

采用“双引擎 + 固定上游版本”的服务端方案：

1. Go 原生解析器读取公开分享页内嵌数据，作为无 Cookie 快速路径。
2. 内部 Python `douyin-resolver` Sidecar 使用 `jiji262/douyin-downloader` 的签名、Cookie 和详情接口能力，作为反爬增强路径。

Sidecar 固定依赖上游提交 `b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2`，不直接跟随 `main`，避免无人值守升级破坏生产解析。该上游采用 MIT 许可证，代码仓库为 `https://github.com/jiji262/douyin-downloader`。

不复用 `putyy/res-downloader` 的桌面 MITM 代理。MITM 要求每台客户端配置代理和证书，与 NAS 网页产品形态冲突。

## 反爬边界

抖音没有面向本产品场景的稳定公开 API，任何开源实现都不能保证永久可用。

真实验证结果：固定上游提交可以安装，短链和作品 ID 解析成功；空 Cookie 请求详情接口时连续三次收到“空 200”反爬响应。因此：

- 无 Cookie 时优先使用分享页 SSR 数据。
- SSR 失效时，Sidecar 使用 `msToken`、`X-Bogus/a_bogus` 和可选 Cookie 访问详情接口。
- Cookie 只用于公开作品的反爬校验，不扩大到私密或登录态内容。
- 没有 Cookie 且 SSR、匿名详情接口都失败时，返回可操作错误，不伪装成功。
- 不加入 Playwright、Chromium、扫码或自动登录。Cookie 需要时由管理员在 NAS 环境配置中维护。

## 解析流程

1. 从用户粘贴的整段文字中提取全部 `http://` 或 `https://` 链接，同时保留已有的裸域名补全能力。
2. 对 `v.douyin.com` 短链执行最多 5 次 HTTP 跳转，获取最终分享地址。
3. 从以下位置提取作品 ID 和 `video` / `note` 类型：
   - `/share/video/{id}`
   - `/share/note/{id}`
   - `/video/{id}`
   - `/note/{id}`
   - `modal_id` 或 `aweme_id` 查询参数
4. Go 解析器请求对应分享页，提取 `window._ROUTER_DATA` JSON。
5. 如果 Go 快速路径失败，调用 Docker 内网中的 `douyin-resolver`。
6. Sidecar 使用上游 `URLParser`、`DouyinAPIClient.resolve_short_url` 和 `DouyinAPIClient.get_video_detail` 获取作品数据。
7. Sidecar 依次使用 `aid=6383` 和 `aid=1128`，处理图文被接口过滤的情况。
8. 将统一响应转换为现有 `parser.Resource`，交给批量任务和下载器处理。

解析默认串行；跨请求总并发限制为 2，接口速率限制为每秒 1 至 2 次，失败按 1、2、5 秒退避。单条失败只影响该链接，不中断整批。

## 资源转换

### 视频作品

- `platform`: `douyin`
- `type`: `video`
- `suffix`: `.mp4`
- `contentType`: `video/mp4`
- URL：优先使用最高可用码率的 `bit_rate[].play_addr.url_list`，其次依次检查 `play_addr_h264`、`play_addr_265`、`play_addr_256`、`play_addr` 和 `download_addr`。
- 优先使用无水印直连 CDN；只有没有直连时才构造带签名的播放接口。
- 下载请求保留解析器返回的 `User-Agent`、`Referer` 和必要请求头。

### 图文作品

- `platform`: `douyin`
- `type`: `image`
- `suffix`: 根据 URL 或响应类型确定，无法确定时使用 `.jpg`。
- `contentType`: 对应图片类型，无法确定时使用 `image/jpeg`。
- 每张图片生成一个资源，文件标题格式为 `作品标题_01`、`作品标题_02`，保持作品原始顺序。
- 识别 `aweme_type` 2、68、150，以及 `image_post_info.images`、`image_post_info.image_list`、`images` 和 `image_list`。
- 每张图片保留多个 CDN 候选，按无水印和非 WebP 转码地址优先排序。
- 第一个 CDN 返回 `403` 或下载失败时自动尝试同一图片的下一个候选。
- 根据响应 `Content-Type` 修正扩展名，无法确定时使用 `.jpg`。

## 模块边界

- `backend/internal/parser/parser.go`：通用输入标准化、平台分发和资源去重。
- `backend/internal/parser/douyin.go`：Go 分享页快速解析、统一 Sidecar 客户端和资源转换。
- `backend/internal/parser/douyin_test.go`：使用 `httptest` 覆盖跳转、视频、图文、分享文案、降级和失败路径。
- `resolver/`：Python Sidecar，只暴露健康、解析和上游版本状态接口。
- `resolver/upstream.txt`：记录固定上游完整 SHA，作为更新和审计依据。
- `deploy/docker-compose.yml`：增加只连接内部 Docker 网络、不映射宿主端口的 Sidecar。

不修改数据库结构。现有资源表已经能够保存平台、类型、标题、URL、后缀、内容类型和请求头。

前端不新增独立下载页面。现有解析结果、任务渠道标签、动态轮询、文件库、批量下载和删除能力直接复用 `douyin` 渠道。规则状态区域增加 Sidecar 当前上游 SHA、检查结果和是否需要更新的只读提示，不提供自动升级按钮。

Sidecar 只返回标准化资源数据，不接管下载队列、SQLite、用户归属或文件保存，避免形成第二套任务系统。

## Sidecar 接口

- `GET /health`：返回 `status` 和固定上游 `revision`。
- `POST /resolve`：接收 `{ "url": "公开抖音链接" }`，返回作品 ID、标题、作品类型和每个媒体的候选 URL/请求头。
- `GET /upstream-check`：读取 GitHub 最新提交并返回当前 SHA、最新 SHA 和 `updateAvailable`；网络失败返回检查错误，但健康状态保持正常。

Sidecar 不接受客户端传入 Cookie。Cookie 只从容器环境读取，所有日志字段经过脱敏。Go 后端为 Sidecar 请求设置总超时，拒绝非 JSON、超大响应和未知媒体类型。

## 错误处理

- 分享文案中没有可识别链接：返回无支持资源错误。
- 短链失效或跳转异常：返回抖音链接解析失败，不创建页面占位任务。
- Sidecar 未启动：Go 快速路径仍可工作；只有快速路径失败时返回增强解析器不可用。
- 分享页结构变化且接口兜底也失败：返回明确错误，不把 HTML 页面加入下载队列。
- Sidecar 识别到空 200、登录要求或 Cookie 失效：返回 `cookie_required` 类型错误，日志中不得包含 Cookie。
- 单个图文地址缺失：跳过该图片；所有图片都缺失时整体失败。
- 单个图片 CDN 失败：尝试其余镜像，全部失败后才标记该任务失败。
- 媒体下载完成后校验非空文件、响应类型和已知 `Content-Length`；校验失败进入现有任务错误状态。

## NAS 部署约束

- Go 快速路径运行在现有后端 Linux 容器中。
- Sidecar 使用 `python:3.12-slim`，通过固定 Git SHA 安装上游包和最小 HTTP 服务依赖。
- 不安装浏览器、Node 运行时、全局 Go 依赖、Chromium 或客户端证书。
- `DOUYIN_COOKIE` 为可选密钥，只能通过 NAS `.env` 注入 Sidecar；不得提交、写入 SQLite、返回 API 或输出日志。
- NAS 通过 Docker Compose 从源码构建时，会使用 NAS 对应的 CPU 架构。
- SQLite 和下载文件继续写入 `../data:/data` 绑定目录。
- Mac 只用于开发和验收，生产运行不依赖 Mac。

## 上游更新策略

- 生产构建始终使用 `resolver/upstream.txt` 中的完整提交 SHA。
- Sidecar 健康接口返回当前 SHA；后台更新检查只比较 GitHub 最新提交并提示差异。
- 不在运行中自动拉取代码，不自动重建或重启容器。
- 更新时修改固定 SHA，并依次通过 Python 契约测试、Go 集成测试、真实视频/图文测试、Docker 重建和网页按钮闭环。
- 上游导入边界只使用其明确导出的 `URLParser` 和 `DouyinAPIClient`，不依赖下载器、SQLite 或桌面模块。
- 保留上游 MIT 许可证和来源说明。

## 测试与验收

### 自动化测试

1. 整段分享文案能提取抖音短链。
2. 短链跳转能提取视频或图文作品 ID。
3. 视频分享页生成一个可下载 MP4 资源，并带正确请求头。
4. 图文分享页按顺序生成多个图片资源和编号标题。
5. Go 分享页缺失数据时调用 Sidecar，Sidecar 返回结构能转换为同一资源模型。
6. Sidecar 覆盖 `aid=6383/1128`、视频多码率、图文多结构和 Cookie 失效错误。
7. 图片第一个 CDN 失败后自动使用第二个候选。
8. 无效链接不会创建页面类型下载任务。
9. Sidecar 健康和上游版本检查返回固定 SHA，检查失败不影响解析。
10. 后端全量 Go 测试、Sidecar Python 测试、前端测试和构建通过。

### 批量稳定性测试

- 使用 20 个公开视频与图文链接组成混合批次。
- 解析并发不超过 2，单条最多重试 3 次。
- 单条解析或下载失败不阻断其他任务。
- 同一批次连续执行 3 轮，记录成功数、失败数和具体错误类型。
- 只有三轮均无系统性失败、无任务卡死、无文件损坏，才宣称满足 v0.2.0 批量验收。

### 真实链接验证

公开视频样例：

`https://v.douyin.com/FtEtnpSrLic/`

该链接已经验证：可跳转到作品 `7656266840415001957`，分享页包含 `window._ROUTER_DATA`，无水印播放地址支持 HTTP Range 并返回 `video/mp4`。

图文作品需使用一个仍然有效的公开分享样例完成最终浏览器验收。没有真实图文样例时只能说明自动化测试通过，不能宣称图文闭环完成。

### 网页按钮闭环

Docker 重建后，必须在 `http://localhost:8088/` 通过真实按钮完成：

1. 登录。
2. 粘贴完整抖音分享文案并点击“自动识别”。
3. 确认视频或图文资源数量、类型、标题和渠道正确。
4. 点击“加入下载队列”。
5. 不刷新页面，观察任务自动进入完成状态。
6. 确认文件自动出现在文件库。
7. 点击文件下载按钮并确认浏览器触发下载。
8. 点击删除按钮并确认文件从文件库消失。

API 请求只能用于诊断，不能替代上述按钮验收。

## 版本交付

抖音公开视频、图文、Sidecar 降级和批量稳定性均通过自动化测试、Docker 重建和网页按钮闭环后，更新 `docs/PROJECT_STATE.md` 与 `docs/DEVELOPMENT_LOG.md`，再准备 `v0.2.0`。提交、推送、打 tag 和发布 Release 均需老板明确授权。
