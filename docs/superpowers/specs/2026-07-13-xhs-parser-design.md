# 小红书公开笔记解析设计（v0.4.0 第一刀）

## 目标

在现有 NAS 下载器中增加小红书**公开笔记**链接解析，使用户可粘贴分享链接并完成下载。对标渠道顺序：在 `v0.3.0` 视频号之后。

## 范围

### In scope

- 公开笔记：视频 → 1 条 `xhs/video`；图文 → N 条 `xhs/image`。
- 主机：`*.xiaohongshu.com`、`xhslink.com` 短链。
- 路径：`/explore/{id}`、`/discovery/item/{id}`、`/user/profile/{user}/{noteId}`。
- Go 原生 SSR/HTML 提取（方案 A）。

### Out of scope

- 登录/扫码/滑块/App-only/私密笔记。
- 直播、商品、合集、用户主页批量。
- 第一刀不上 Resolver Cookie 双引擎（SSR 稳定失败后再开方案 B）。
- 新 DB 字段、前端改动（`xhs` 标签已有）。

## 核心改动（≤3）

1. 新增 `backend/internal/parser/xhs.go` + 测试与 fixture。
2. `parser.go` 分流与 `parseLinkKey` 去重。
3. 公开样本浏览器闭环 + 文档更新（定版前）。

## 策略

| 阶段 | 策略 |
|------|------|
| v0.4.0 第一刀 | Go 抓取笔记页 → 解析内嵌 JSON → 输出 Resource + Headers |
| 升级条件 | 公开样本匿名 SSR 稳定无媒体，且错误码已正确 → 再开 Cookie/Resolver |

错误码复用：`cookie_required`、`detail_unavailable`、`upstream_rejected`、`resolver_unavailable`（仅方案 B）。

## 验收

- `go test ./...` 含 URL/短链/视频/图文/登录墙 fixture。
- 浏览器：粘贴 → 自动识别 → 入队 → `done/100%`。
- 定版 `v0.4.0` 需老板授权。
