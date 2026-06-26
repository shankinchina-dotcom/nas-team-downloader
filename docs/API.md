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
- `GET /api/files/:id/download`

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
