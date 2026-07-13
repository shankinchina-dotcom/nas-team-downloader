# 小红书（XHS）开发与问题状态

> **任何 agent 做小红书相关工作，先读本文件。**  
> 详细流水账见 `docs/DEVELOPMENT_LOG.md`；全项目状态见 `docs/PROJECT_STATE.md`。

**最后更新：** 2026-07-13（可发现性修复：本文件入库 + `AGENTS.md` 启动清单第 5 项）  
**Git：** 实现提交 `658f07b` 等已在 `origin/main`；**本专档需随本次 docs 提交 push 后，其他 agent 才能从 GitHub 读到。**

---

## 一句话现状

| 维度 | 状态 |
|------|------|
| 产品方向 | 小红书解析 **只用** [JoeanAmier/XHS-Downloader](https://github.com/JoeanAmier/XHS-Downloader) 旁路，不主推自研 SSR 批量 |
| 代码接线 | **已完成并已 push** |
| 实网验收 | **未通过**：5 条解析 **0/5**（`detail_unavailable`） |
| 版本 | **无 v0.4.0**；稳定线仍是 **v0.3.0**（不含小红书定版） |

---

## 代码改了什么（文件地图）

### Compose / 部署

| 路径 | 作用 |
|------|------|
| `deploy/docker-compose.yml` | 服务 `xhs-resolver`；backend `XHS_RESOLVER_URL`、`XHS_COOKIE_FILE`；depends_on healthy |
| `deploy/.env.example` | 环境变量说明 |
| `xhs-resolver/THIRD_PARTY_NOTICES.md` | 上游 GPL-3.0 + 镜像 digest 声明 |
| `deploy/secrets/xhs_cookie` | **本机 Cookie**（gitignore，不在仓库） |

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

---

## 下一 agent 该做什么（不要从零接线）

1. `docker compose -f deploy/docker-compose.yml ps` → 确认 `xhs-resolver` healthy。  
2. 刷新有效 Cookie → `deploy/secrets/xhs_cookie`（`chmod 600`）→ `docker restart deploy-backend-1`。  
3. 在 **xhs-resolver 容器内** 直接 `POST /xhs/detail`，看 `message` / `data`（不要只测 Go）。  
4. 对照上游 README Cookie 教程；查 `/app/Volume/settings.json`、UA、代理。  
5. 单条成功后测 **≥5 条** 解析+入队+done；**网页按钮** 验收。  
6. 更新本文件 + `PROJECT_STATE` + `DEVELOPMENT_LOG`；老板授权后再 tag `v0.4.0`。

---

## 红线

- 不提交、不打印 Cookie / `.env`。  
- 不 force-push / 不打 tag / 不发 Release，除非老板明确授权。  
- 运行中勿直接打开 `data/app.db`。  
