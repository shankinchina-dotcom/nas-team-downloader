# 链接补全、动态状态与任务渠道管理实施计划

> **供智能开发代理执行：** 必须使用 `superpowers:subagent-driven-development`（推荐）或 `superpowers:executing-plans` 按任务逐项实施。所有步骤使用复选框跟踪。

**目标：** 支持裸域名链接自动补全，下载任务自动刷新，并按渠道筛选和软清空终态任务。

**架构：** 裸链接在 Go 解析入口统一标准化；Vue 使用独立轮询控制器避免请求重叠；任务接口通过资源关联返回平台信息，清空接口用 `cleared_at` 软删除保留文件关系。

**技术栈：** Go 1.23、SQLite、Vue 3、TypeScript、Vitest、Docker Compose。

---

### 任务一：裸域名链接自动补全

**文件：**
- 修改：`backend/internal/parser/parser_test.go`
- 修改：`backend/internal/parser/parser.go`

- [ ] 在 `parser_test.go` 增加测试，输入 `bilibili.com/video/BV1mWVg6CEd1`，断言解析器访问 B 站 API 并返回视频资源。
- [ ] 运行 `go test ./internal/parser -run TestParseBilibiliBareDomain -v`，确认因缺少协议失败。
- [ ] 在解析入口增加 `normalizeLink`：`//host/path` 补 `https:`；首段包含点号且没有协议时补 `https://`；完整 HTTP/HTTPS 链接和普通文本保持不变。
- [ ] 重跑解析器测试并确认通过。

### 任务二：动态下载状态轮询

**文件：**
- 修改：`frontend/package.json`
- 修改：`frontend/package-lock.json`
- 新建：`frontend/src/taskPolling.ts`
- 新建：`frontend/src/taskPolling.test.ts`
- 修改：`frontend/src/App.vue`

- [ ] 安装项目内开发依赖 `vitest`，增加 `npm test` 脚本。
- [ ] 在 `taskPolling.test.ts` 用假定时器验证：活动任务一秒后刷新、终态停止、失败后三秒重试、`stop()` 清理定时器。
- [ ] 运行 `npm test -- --run src/taskPolling.test.ts`，确认控制器不存在导致测试失败。
- [ ] 实现 `createTaskPoller(refresh)`，保证只有一个定时器和一个进行中的刷新请求。
- [ ] 在 `App.vue` 中让登录、建批次和手动刷新更新轮询状态；轮询每次同时读取任务和文件；退出及卸载时停止。
- [ ] 重跑前端测试并确认通过。

### 任务三：任务渠道信息与软清空

**文件：**
- 修改：`backend/internal/db/models.go`
- 修改：`backend/internal/db/store.go`
- 修改：`backend/internal/db/store_test.go`
- 修改：`backend/internal/httpapi/server.go`
- 修改：`backend/internal/httpapi/server_test.go`
- 修改：`frontend/src/api.ts`

- [ ] 在数据库测试中先断言迁移新增 `cleared_at`，任务列表返回 `platform/title`，按渠道清空只隐藏终态任务并保留文件记录。
- [ ] 运行 `go test ./internal/db -run 'Test.*Task' -v`，确认新行为尚未实现而失败。
- [ ] 给新建表和兼容迁移增加 `cleared_at`；`ListTasks` 关联 `resources` 并排除已清空任务；实现 `ClearFinishedTasks`。
- [ ] 在 HTTP 测试中先调用 `POST /api/tasks/clear`，验证未登录拒绝、普通用户隔离和响应数量。
- [ ] 新增受鉴权保护的 `POST /api/tasks/clear`，仅接受可选 `platform` 字段。
- [ ] 更新前端 `Task` 类型，加入 `platform` 和 `title`。
- [ ] 重跑后端测试并确认通过。

### 任务四：渠道标签与确认交互

**文件：**
- 修改：`frontend/src/App.vue`
- 修改：`frontend/src/styles.css`

- [ ] 在前端测试中覆盖渠道计数、当前渠道筛选和仅统计终态任务的逻辑，先确认失败。
- [ ] 实现“全部/渠道”标签、数量、当前渠道任务表和“清空当前渠道”按钮。
- [ ] 点击清空时显示渠道、数量和文件保留说明；取消不请求，确认后调用 `/api/tasks/clear` 并刷新。
- [ ] 运行 `npm test -- --run` 与 `npm run build`，确认测试和类型检查通过。

### 任务五：完整验证与中文交接

**文件：**
- 修改：`docs/API.md`
- 修改：`docs/PROJECT_STATE.md`
- 修改：`docs/DEVELOPMENT_LOG.md`

- [ ] 运行后端全量测试：`cd backend && GOMODCACHE=/private/tmp/go-mod-cache GOCACHE=/private/tmp/go-build-cache /private/tmp/go/bin/go test ./...`。
- [ ] 运行前端全量测试和构建：`cd frontend && npm test -- --run && npm run build`。
- [ ] 重建本地 Docker Compose。
- [ ] 通过真实按钮验证裸 B 站链接识别、加入队列、状态自动完成、文件自动出现、渠道筛选、确认清空及文件仍可下载。
- [ ] 用中文更新 API、项目状态和开发日志，并运行 `git diff --check`。
- [ ] 未经老板明确指令，不执行 Git 提交或推送。
