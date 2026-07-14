# 小红书独立子平台跳转集成 — 多成员评审与验收报告

**日期**：2026-07-14
**场景**：全流程交付（product-reviewer 评审 → 代码实现 → qa-lead 验收）
**参与成员**：产品评审员 + 安全官 + 设计师 + 调查员 + QA负责人

---

## 📌 TL;DR（执行摘要）

- **整体结论**：🟡 本机验证通过 / 🔴 NAS 生产 **NO-GO**
- **阻塞项数量**：2（生产上线前必须解决，不阻塞本机 commit）
  1. SECRET_KEY 被上游 config.py 优先级 bug 吞掉，env 密钥不生效 → 子平台跑在弱/硬编码密钥下
  2. XHS_ALL_IN_ONE 开放注册，任何人可注册账号
- **交付清单**：前端卡片已改（全宽独立 section + "外部工具 ↗" 标识）、xhs-all-in-one 子模块固定 commit 93fbba2、compose 已加服务、QA #7 浏览器闭环 ✅ 通过
- **下一步**：本机 commit 固化（本回合执行）；#8 SECRET_KEY 修复 + 关闭开放注册为 NAS 上线前置条件

---

## 🎯 核心结论卡片

| 项目 | 内容 |
|------|------|
| Go / No-Go | 🟡 本机 Go / 🔴 NAS 生产 No-Go |
| 严重度分布 | 🔴 2 / 🟠 1 / 🟡 2 / 🟢 0 |
| 关键行动项 | 4 条（见行动清单） |
| 建议负责人 | 主理人（commit）+ 老板（NAS 上线前授权 #8 与反代） |

---

## 1. 各成员核心结论

### 🔍 产品评审员（产品形态评审）
- **核心判断**：GO 有条件。集成形态正确——小红书作为独立子平台跳转，文件不进本站文件库、不计配额，认知清晰。
- **关键建议**：3 个上线 blocker 中，"外部工具"标识已随前端修正落地（QA 已验证 bundle 含文案）；剩余 SECRET_KEY、反代路径为 NAS 上线前事项。

### 🛡️ 安全官（OWASP + 供应链审计）
- **核心判断**：🔴 NO-GO（仅针对 NAS 生产）。上游 `config.py` 用 `Settings(**yaml_values)` 显式参数覆盖 env，导致 `SECRET_KEY` 环境变量完全失效；dev 默认值 `dev-change-me` 或容器内写死值即生效。叠加 XHS_ALL_IN_ONE 默认开放注册，构成两个高危项。
- **关键建议**：不碰 `deploy/.env`；生产密钥走本地 gitignore 文件挂载覆盖（已在 `config.yaml` 加安全红线注释，当前零密钥入库）；上线前必须关闭开放注册或加反代鉴权。

### 🎨 设计师（设计系统与视觉）
- **核心判断**：原方案将小红书卡片塞进两列 `.grid` 导致布局失衡（空档 + 三卡片挤两列）。已修：移出 grid 作全宽 `.xhs-external` section，加 `.ext-badge` 低饱和蓝徽标，文案强化"单独注册登录"。
- **关键建议**：保持全宽独立分区，不要回退进渠道 grid。

### 🔧 调查员（部署与接线核对）
- **核心判断**：接线正确——前端 `openXhs()` 端口 7788 与 compose `xhs-all-in-one` 映射 7788 一致；两处上游 patch（Dockerfile `libgl1`、config.yaml `serve_static`）到位；复现性此前断裂因改动未 commit。
- **关键建议**：本回合整体 commit 固化 submodule gitlink（93fbba2）与各改动，消除复现性风险。

### ✅ QA负责人（#7 浏览器闭环验收）
- **核心判断**：✅ 闭环通过（Quick 强度，实跑 docker + curl）。
  - `deploy-frontend-1` / `xhs-all-in-one` 均 healthy，8088、7788 暴露
  - 主前端 bundle 含 `打开小红书工作台 ↗`、`外部工具 ↗`、`7788`
  - 7788 子平台 HTTP 200 + `/api/health` → `{"status":"ok","service":"spider-xhs"}`
  - 两容器日志无 error
- **关键建议**：闭环已打通，无阻塞；生产项仍归安全官两条 NO-GO。

---

## 2. 综合审查发现（去重合并后按严重度排序）

| # | 严重度 | 类别 | 位置 | 问题描述 | 建议 | 来源成员 |
|---|--------|------|------|---------|------|---------|
| 1 | 🔴 | 安全/配置 | `xhs-all-in-one/core/config.py` | `Settings(**yaml_values)` 用 default.yaml 显式参数覆盖 env，`SECRET_KEY` 环境变量失效，跑在弱/硬编码密钥下 | 本地 gitignore 覆盖 security 段 或 patch config.py 让 env 优先；NAS 上线前必修 | 安全官 + 调查员 |
| 2 | 🔴 | 安全/认证 | `xhs-all-in-one` 默认配置 | 开放注册，任何拿到地址的人可注册子平台账号 | 上线前关闭开放注册或加反代鉴权层 | 安全官 |
| 3 | 🟠 | 产品/上线 | `deploy/.env` / 反代 | NAS 上线需生产 SECRET_KEY 与反代路径 `/xhs/`，当前未处理 | 走本地覆盖方案填生产密钥；反代为上线前考虑项，不擅自做 | 产品评审员 + 安全官 |
| 4 | 🟡 | 设计/布局 | `frontend/src/App.vue` + `styles.css` | 原卡片塞两列 grid 致布局失衡 | 已修：全宽 `.xhs-external` section + `.ext-badge` | 设计师（已落地） |
| 5 | 🟡 | 工程/复现 | 工作目录未 commit | 改动未提交，复现性断裂 | 本回合整体 commit 固化（含 submodule gitlink） | 调查员 |

---

## ✅ 行动清单

| # | 行动 | 负责方 | 紧急度 | 期望完成 |
|---|------|--------|--------|---------|
| 1 | 本机整体 commit：submodule gitlink(93fbba2) + 前端卡片修正 + compose/xhs-aio/config.yaml/.gitignore/.env.example/AGENTS.md/docs 全部改动（不 push、不 tag） | 主理人（本回合） | P1 | 本回合 |
| 2 | #8 SECRET_KEY 修复：提供本地 gitignore 覆盖 security 段方案 或 patch config.py 让 env 优先；文档说明 env 无效根因 | 主理人 + 老板授权 | P0 | NAS 上线前 |
| 3 | 关闭 XHS_ALL_IN_ONE 开放注册 或 加反代 `/xhs/` 鉴权层（上线前必做） | 老板授权 + 主理人 | P0 | NAS 上线前 |
| 4 | 维持前端全宽独立分区形态，不回退进渠道 grid | 主理人 | P2 | 已落地，持续 |

---

## ⚠️ 待完善 / 已知局限

- **生产 NO-GO 未解除**：第 1、2 条 🔴 为 NAS 上线硬阻塞，本机 commit 不受其影响，但上线前必须解决。
- **反代路径未做**：`/xhs/` 反向代理属于上线前考虑项，本回合不擅自改动生产反代/Cloudflare。
- **未 push/tag/Release**：按纪律，发布动作需老板单独授权。
- **QA 强度为 Quick**：验证了跳转链路与端口一致性，未做子平台内完整用户流程（注册/登录/采集）的端到端点击，因该流程需真实小红书账号且属子平台自身范畴。

---

## 📚 成员产出索引

- gstack-product-reviewer（产品评审员）原始产出：GO 有条件，3 上线 blocker，外部工具标识已落地
- gstack-security-officer（安全官）原始产出：🔴 NO-GO（config.py env 失效 + 开放注册），供应链项细化，密钥勿入库
- gstack-designer（设计师）原始产出：布局失衡诊断 + 全宽 section 修复建议（已落地）
- gstack-investigator（调查员）原始产出：接线核对、SECRET_KEY bug 定位、复现性断裂告警
- gstack-qa-lead（QA负责人）原始产出：#7 浏览器闭环 ✅ 通过（docker ps + curl 证据）

---

## 交付清单（代码变更 + 测试覆盖 + 发布检查清单 + 回滚预案）

**代码变更**
- `frontend/src/App.vue`：小红书卡片移出 grid → 全宽 `.xhs-external` section，`openXhs()` 跳 7788
- `frontend/src/styles.css`：新增 `.ext-badge` 样式
- `deploy/docker-compose.yml`：新增 `xhs-all-in-one` 服务（build + 7788 映射 + 卷隔离 + healthcheck）
- `deploy/xhs-aio/config.yaml`：仅 `frontend.serve_static: true` + 安全红线注释（零密钥）
- `deploy/xhs-aio/Dockerfile`：patch `libgl1-mesa-glx→libgl1`
- `deploy/.env.example`：`XHS_AIO_PORT` / `XHS_AIO_SECRET_KEY`
- `.gitignore`：加 `.workbuddy/`；`.gitmodules` + `xhs-all-in-one/` submodule（93fbba2）
- `AGENTS.md` / `docs/XHS_STATUS.md` / `docs/PROJECT_STATE.md` / `docs/DEVELOPMENT_LOG.md`：同步更新

**测试覆盖**
- #7 浏览器闭环：✅ 通过（docker + curl 实跑，详见 QA 结论）

**发布检查清单（NAS 上线前）**
- [ ] #8 SECRET_KEY 本地覆盖生效（env 真正进入子平台）
- [ ] 关闭开放注册 / 反代鉴权
- [ ] 反代 `/xhs/` 路径配置（如走统一域名）
- [ ] 镜像 rebuild 并浏览器实测

**回滚预案**
- 移除 compose 中 `xhs-all-in-one` 服务定义即可隔离子平台，不影响主栈（抖音/视频号/直链）
- submodule 固定 93fbba2，回退只需 `git submodule update --checkout` 至该 commit
- 前端卡片回退：`git revert` 对应 App.vue / styles.css 提交

---

> 本报告由软件工坊 AI 协作生成，关键决策请由工程负责人复核。
