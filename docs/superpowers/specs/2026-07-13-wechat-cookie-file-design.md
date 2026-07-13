# 微信视频号 Cookie 文件化与 Docker 修复设计

## 背景

Gate 6 自动化测试通过，但原始 Docker Compose 启动失败：

- `resolver/Dockerfile` 没有复制 `wechat_service.py`，Resolver 启动时报 `ModuleNotFoundError`。
- `deploy/.env` 中的视频号 Cookie 包含 `$...` 片段，Compose 将其当作变量插值并替换为空，导致传入容器的 Cookie 被破坏。

本设计只解决这两个 Gate 6 阻塞，不扩展视频号解析能力，不修改数据库或下载数据。

## 方案比较

### 方案 A：在 `.env` 中手工转义 `$`

把 Cookie 中每个 `$` 改成 `$$`。改动最少，但 Cookie 每次更新都要重新处理，人工遗漏后 Compose 仍会静默改坏密钥，不适合 NAS 部署和跨 Agent 维护。

### 方案 B：Compose `env_file` raw 格式

让 Compose 按原始文本读取 `.env`。配置较简洁，但依赖较新的 Docker Compose 能力，不同 NAS 的 Compose 版本兼容性不可控。

### 方案 C：只读文件挂载（采用）

把视频号 Cookie 保存到忽略提交的 `deploy/secrets/wechat_sph_cookie`，将 `deploy/secrets/` 只读挂载到 Resolver 的 `/run/secrets/`。Resolver 从 `WECHAT_SPH_COOKIE_FILE=/run/secrets/wechat_sph_cookie` 读取内容，不再让 Compose 解析 Cookie 值。

该方案不依赖 Swarm，也不把 Cookie 放进容器环境变量；Mac Docker Desktop 和 NAS Compose 都能使用普通只读 bind mount。

## 组件改动

### Resolver

- `resolver/Dockerfile` 复制 `wechat_service.py`。
- `WechatResolverService.from_env()` 优先读取 `WECHAT_SPH_COOKIE_FILE` 指向的文件。
- 文件存在时，其内容优先于旧的 `WECHAT_SPH_COOKIE` 环境变量；空文件表示未配置 Cookie。
- 文件不存在时回退到旧环境变量，保留直接运行 Resolver 的兼容性。
- 文件无法读取、内容超过 64 KiB 或 Cookie 格式非法时启动失败，不把密钥内容写入异常或日志。

### Docker Compose

- 删除 Resolver 的 `WECHAT_SPH_COOKIE: ${WECHAT_SPH_COOKIE:-}` 插值。
- 设置固定路径 `WECHAT_SPH_COOKIE_FILE=/run/secrets/wechat_sph_cookie`。
- 将宿主机 `./secrets` 只读挂载到 `/run/secrets`。
- `DOUYIN_COOKIE` 保持现状，本闸门不改变抖音鉴权方式。

### 本机密钥迁移

- 创建忽略提交且权限为 `0700` 的 `deploy/secrets/`。
- 从当前 `deploy/.env` 提取 `WECHAT_SPH_COOKIE` 的原始值，写入权限为 `0600` 的 `deploy/secrets/wechat_sph_cookie`；迁移过程不得在终端、日志或文档输出 Cookie。
- 将 `deploy/.env` 中原 Cookie 值清空，避免 Compose 继续对其执行插值。
- 验证只允许检查文件存在、非空、权限和 Cookie 可解析，不输出内容、摘要或哈希。

### 文档与忽略规则

- `.gitignore` 忽略 `deploy/secrets/`。
- `deploy/.env.example` 不再要求填写视频号 Cookie 原文，改为文件式密钥提示。
- `docs/DEPLOY_NAS.md` 增加 Mac 和 NAS 创建密钥文件、权限设置、更新 Cookie 和重建 Resolver 的中文步骤。

## 测试设计

先写并运行失败测试，再修改生产代码：

1. 文件 Cookie 优先于环境变量。
2. 文件不存在时回退环境变量。
3. 空文件表示未配置，不回退旧值。
4. 文件含结尾换行时可正常解析。
5. 文件过大、不可读或格式非法时失败，错误不包含 Cookie。
6. Docker 构建后容器内存在 `/app/wechat_service.py`。
7. Compose 配置不再产生由视频号 Cookie 引起的变量插值警告。

完成后运行：

- Resolver 全量 `pytest -q`。
- Docker 中 Go `go test ./... -count=1` 和 `gofmt` 检查。
- 前端 `npm test -- --run` 与 `npm run build`。
- Compose 原始 Dockerfile 重建和健康检查。

网页实际点击解析、入队、动态任务状态和文件库属于 Gate 6 后续验收，不在 Gate 6-fix 内执行。

## 风险与回滚

- 不删除原 `.env` 文件，只清空已经迁移的视频号 Cookie 值。
- 若文件读取路径失败，可恢复 `WECHAT_SPH_COOKIE` 环境变量注入；恢复前必须确保 Cookie 中的 `$` 不再被 Compose 插值。
- 本闸门不读取 SQLite，不删除任务或文件，不 push、tag、release 或部署 NAS。
