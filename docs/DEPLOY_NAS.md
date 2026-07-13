# NAS 部署

## 运行模型

- Mac 是开发和验收环境，NAS 是正式服务器。
- Docker Compose 运行前端、Go 后端和内部抖音解析器三个容器。
- 只有前端映射宿主机端口；后端和抖音解析器仅在 Compose 内部网络通信。
- 域名、HTTPS、证书续期和公网限流由 NAS 反向代理处理。

## Mac 本地验证

在项目根目录执行：

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose \
  --env-file deploy/.env \
  -f deploy/docker-compose.yml \
  up -d --build
```

打开 `http://localhost:8088`，完成登录、解析、加入队列和文件下载的按钮验收。

视频号解析需要 Cookie 时，先创建只读挂载使用的本机密钥文件：

```bash
mkdir -p deploy/secrets
chmod 700 deploy/secrets
touch deploy/secrets/wechat_sph_cookie
chmod 600 deploy/secrets/wechat_sph_cookie
```

使用本机安全文本编辑器把 Cookie 写入 `deploy/secrets/wechat_sph_cookie`。不要把 Cookie
粘贴到命令行参数、终端日志、`deploy/.env` 或 Git。更新后只重建解析器：

```bash
/Applications/Docker.app/Contents/Resources/bin/docker compose \
  --env-file deploy/.env \
  -f deploy/docker-compose.yml \
  up -d --build --force-recreate douyin-resolver
```

## NAS 首次部署

1. 将完整项目目录同步到 NAS，例如 `/volume1/docker/nas-team-downloader`。
2. 创建环境文件：

```bash
cp deploy/.env.example deploy/.env
```

3. 在 Linux NAS 上获取将读取 Cookie 文件的宿主机用户数字 UID/GID：

```bash
id -u
id -g
```

把结果填写到 `deploy/.env` 已有的对应行。Resolver Compose 服务会用这两个值覆盖容器
用户，始终以非 root 身份访问只读挂载；不要删除这两个变量或改为 `0`。例如当前 NAS
用户的 UID/GID 分别为 `1026` 和 `100` 时，填写：

```text
RESOLVER_UID=1026
RESOLVER_GID=100
```

macOS Docker Desktop 的绑定目录由 Desktop 虚拟机共享，本地开发通常可保留默认数字
`1000:1000`；Linux NAS 直接采用宿主机文件权限，必须使用实际数字 UID/GID。

4. 编辑 NAS 上的 `deploy/.env`：

```bash
ADMIN_PASSWORD=<strong initial admin password>
SESSION_SECRET=<long random string>
WEB_PORT=8088
# 公开作品被反爬限制时再填写；默认留空。
DOUYIN_COOKIE=
```

`DOUYIN_COOKIE` 只保存在 NAS 的 `deploy/.env`，不得提交到 Git，也不得粘贴到网页。

5. 创建视频号 Cookie 密钥目录和文件，并令其属主与上一步 UID/GID 一致：

```bash
mkdir -p deploy/secrets
chown 1026:100 deploy/secrets
chmod 700 deploy/secrets
touch deploy/secrets/wechat_sph_cookie
chown 1026:100 deploy/secrets/wechat_sph_cookie
chmod 600 deploy/secrets/wechat_sph_cookie
```

将示例中的 `1026:100` 替换为第 3 步记录并写入 `.env` 的数字 UID/GID。如果 NAS
拒绝 `chown`，使用 NAS 管理员终端只执行这两条已替换数字的 `chown`；不要在管理员
终端重新运行 `id -u`、`id -g`，也不要改成 `0:0` 或以 `root` 运行 Resolver。

需要视频号解析时，使用 NAS 的安全文本编辑器写入
`deploy/secrets/wechat_sph_cookie`。不要把 Cookie 粘贴到命令行参数、终端日志、
`deploy/.env` 或 Git。留空文件表示不配置视频号 Cookie。

更新 Cookie 后，重建解析器：

```bash
docker compose --env-file deploy/.env -f deploy/docker-compose.yml \
  up -d --build --force-recreate douyin-resolver
```

6. 启动容器：

```bash
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

7. 先通过局域网访问：

```text
http://<nas-lan-ip>:8088
```

8. 在 NAS 中配置反向代理：

```text
https://download.example.com -> http://127.0.0.1:8088
```

## 数据目录

当前 Compose 默认使用绑定目录 `../data:/data`，不是 Docker 命名卷。以项目目录为基准：

- SQLite：`data/app.db`
- 下载文件：`data/downloads/`

这样可以直接通过 NAS 文件管理器查看和备份。若项目代码和数据需要分开放置，将后端挂载改成 NAS 绝对路径：

```yaml
volumes:
  - /volume1/docker/nas-downloader/data:/data
```

迁移目录后，确认容器内应用用户对目标目录有读写权限，再启动服务。

## 容器检查

```bash
docker compose --env-file deploy/.env -f deploy/docker-compose.yml ps
```

预期：`frontend`、`backend`、`douyin-resolver` 均为运行状态，解析器显示健康；宿主机只暴露 `${WEB_PORT:-8088}`。

## 安全说明

- 公网开放前必须修改 `ADMIN_PASSWORD` 和 `SESSION_SECRET`。
- HTTPS 保持在 NAS 反向代理层，不直接暴露后端 `8080` 或解析器 `8090`。
- v1 只支持公开链接，不支持私密作品、扫码、滑块和 App 内抓包。
- Cookie 属于敏感信息。优先留空；确需使用时采用专用低权限账号，并定期更换。
