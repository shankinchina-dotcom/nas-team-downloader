# 小红书：接入上游高星方案（替代自研 SSR）

## 背景

- 自研 Go SSR（Gate A）单条偶发可用，**批量不稳定**（Cookie 失效、404/300031、Go HTTP 指纹与浏览器差异）。
- 老板要求：不能批量则不行；应接入 GitHub **高星、高频维护** 的小红书方案，而非继续堆自研解析。

## 调研结论（2026-07-13）

| 仓库 | Stars | 最近推送 | 语言 | 许可证 | 是否适合本项目 |
|------|------:|----------|------|--------|----------------|
| [JoeanAmier/XHS-Downloader](https://github.com/JoeanAmier/XHS-Downloader) | **~11.9k** | 2026-06-29 | Python | **GPL-3.0** | **首选**：官方支持批量链接、API 模式、`/xhs/detail`、Docker、Cookie 可选 |
| [xpzouying/xiaohongshu-mcp](https://github.com/xpzouying/xiaohongshu-mcp) | ~14.6k | 2026-07-13 | Go | 未声明 SPDX | MCP/Agent 向，非「解析→媒体 URL」下载器主战场，作备选 |
| [putyy/res-downloader](https://github.com/putyy/res-downloader) | ~18.6k | 2026-06-18 | Go | Apache-2.0 | 桌面 MITM/代理抓包路径，与本项目「公开链接服务端解析」边界不符 |
| [jackwener/xiaohongshu-cli](https://github.com/jackwener/xiaohongshu-cli) | ~2.3k | 2026-03 | Python | 未声明 | CLI/互动向，下载不是核心 |
| yt-dlp 小红书 extractor | 巨大 | 活跃 | Python | Unlicense | 画质/站点变更 issue 多，批量与 Cookie 体验弱于专用工具 |

**XHS-Downloader 关键能力（与需求对齐）：**

- 支持 explore / discovery / profile / xhslink 链接
- **单次多链接**（空格分隔；程序自动提取）
- 图文 + 视频；可选 Cookie（未设 Cookie 视频可能低清）
- **`python main.py api`** → FastAPI：`POST /xhs/detail`（`url` 必需，`cookie`/`proxy`/`download` 可选）
- Docker 镜像：`joeanamier/xhs-downloader`
- 内置请求延时，适合批量时节流

## 推荐集成方案（≤3 个核心改动）

对齐抖音/视频号：**旁路 Sidecar + Go 契约**，不把 GPL 代码 import 进主仓库。

1. **新增 Compose 服务 `xhs-resolver`**  
   - 镜像固定 tag（先用官方镜像或 Dockerfile 钉死 commit/`2.7`）  
   - 环境/卷：Cookie 文件 `deploy/secrets/xhs_cookie`（只读）、可选 proxy  
   - 启动：`python main.py api`（端口内网，如 5556）  
   - 健康检查：`/docs` 或自建 thin `/health` 包装（若上游无 health，用 TCP/docs）

2. **Go `parser` 改调上游 API，不再主路径自研 SSR**  
   - `XHS_RESOLVER_URL=http://xhs-resolver:5556`  
   - `POST {base}/xhs/detail`，`download=false`，只取媒体 URL 列表 → 映射 `[]Resource`（`platform=xhs`）  
   - 批量：Go 对多链接并发有限（如 2）+ 失败单条 `ParseError` 聚合；或若上游单请求多链稳定则透传  
   - Cookie：优先 `XHS_COOKIE_FILE` 读入后传请求体 `cookie` 字段（不落日志）  
   - 自研 `xhs.go` SSR 降为可选 fallback 或删除主路径（验收通过后删减）

3. **验收与合规**  
   - 浏览器：一次粘贴 **≥3** 条笔记 → 全部解析候选 → 入队 → 全部 done  
   - `resolver/THIRD_PARTY_NOTICES` 或独立 `xhs-resolver/THIRD_PARTY_NOTICES` 声明 **GPL-3.0** 与固定版本  
   - 网络进程边界：主程序 Apache/MIT 部分不静态链接 GPL 源码

## 刻意不做

- 不嵌 MITM / 浏览器自动化（res-downloader 路线）
- 不一次做账号主页批量爬取（可后置）
- 不在第一刀引入 MCP 全套

## 风险

| 风险 | 缓解 |
|------|------|
| GPL-3.0 | 独立容器 + HTTP；NOTICE；不 copy 源进 Go 二进制 |
| 上游变更 | 钉镜像 tag/commit；升级独立闸门 |
| 风控 | 沿用上游延时；Cookie；批量并发 ≤2 |
| 自研代码沉没 | Gate A 可保留测试 fixture，主路径切 API |

## 实施顺序

```text
1. 钉版本 + 本地 docker 起 XHS-Downloader API，curl /xhs/detail 单条/三条
2. Go 客户端 + 映射 Resource + 测试（mock upstream）
3. Compose 接入 + Cookie 文件
4. 网页批量验收 ≥3 条
5. 文档 + 授权后 push；再谈 v0.4.0
```

## 当前决策

- **采用** `JoeanAmier/XHS-Downloader` 作小红书解析上游。  
- **废弃主路径** 自研 HTML SSR 作为批量方案（可暂留代码至上游验收通过）。  
