# API 说明

所有受保护接口必须携带：

```http
Authorization: Bearer <token>
```

## 认证

- `POST /api/auth/login`
- `POST /api/auth/register`

## 管理员

- `POST /api/invites`
- `POST /api/rules/update`

## 链接、任务与文件

- `POST /api/links/parse`
- `POST /api/batches`
- `GET /api/tasks`
- `POST /api/tasks/:id/start`
- `POST /api/tasks/:id/cancel`
- `POST /api/tasks/clear`
- `GET /api/files`
- `POST /api/files/:id/download-link`
- `GET /api/files/:id/download`
- `POST /api/files/:id/delete`

`POST /api/tasks/clear` 软清空当前用户可见范围内的终态任务，不删除文件库记录或物理文件。`platform` 为空表示全部渠道：

```json
{
  "platform": "bilibili"
}
```

响应返回实际清空数量：

```json
{
  "cleared": 3
}
```

`POST /api/files/:id/download-link` 返回短时有效的浏览器下载地址：

```json
{
  "url": "/api/files/1/download?downloadToken=..."
}
```

前端使用该地址交给浏览器原生下载管理器处理，避免把大视频完整缓存在前端内存。

## 规则更新

- `POST /api/rules/check-update`
- `POST /api/rules/update`

`RULE_UPDATE_URL` 返回的规则文档格式：

```json
{
  "version": "rules-2026-06-26",
  "platforms": {
    "douyin": { "domains": ["douyin.com", "iesdouyin.com"] },
    "wechat": { "domains": ["mp.weixin.qq.com", "channels.weixin.qq.com"] },
    "xhs": { "domains": ["xiaohongshu.com", "xhslink.com"] },
    "bilibili": { "domains": ["bilibili.com", "b23.tv"] }
  }
}
```
