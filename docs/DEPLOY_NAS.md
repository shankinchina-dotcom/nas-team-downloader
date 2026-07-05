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

## NAS 首次部署

1. 将完整项目目录同步到 NAS，例如 `/volume1/docker/nas-team-downloader`。
2. 创建环境文件：

```bash
cp deploy/.env.example deploy/.env
```

3. 编辑 NAS 上的 `deploy/.env`：

```bash
ADMIN_PASSWORD=<strong initial admin password>
SESSION_SECRET=<long random string>
WEB_PORT=8088
# 公开作品被反爬限制时再填写；默认留空。
DOUYIN_COOKIE=
```

`DOUYIN_COOKIE` 只保存在 NAS 的 `deploy/.env`，不得提交到 Git，也不得粘贴到网页。

4. 启动容器：

```bash
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

5. 先通过局域网访问：

```text
http://<nas-lan-ip>:8088
```

6. 在 NAS 中配置反向代理：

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
