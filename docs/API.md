# API Notes

All protected endpoints require:

```http
Authorization: Bearer <token>
```

## Auth

- `POST /api/auth/login`
- `POST /api/auth/register`

## Admin

- `POST /api/invites`
- `POST /api/rules/update`

## Links And Downloads

- `POST /api/links/parse`
- `POST /api/batches`
- `GET /api/tasks`
- `POST /api/tasks/:id/start`
- `POST /api/tasks/:id/cancel`
- `GET /api/files`
- `POST /api/files/:id/download-link`
- `GET /api/files/:id/download`
- `POST /api/files/:id/delete`

`POST /api/files/:id/download-link` returns a short-lived browser download URL:

```json
{
  "url": "/api/files/1/download?downloadToken=..."
}
```

Use this URL from a browser button or anchor so large videos stream through the browser download manager instead of being buffered as frontend blobs.

## Rules

- `POST /api/rules/check-update`
- `POST /api/rules/update`

Rule update payload is a JSON document served from `RULE_UPDATE_URL`:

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
