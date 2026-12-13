# 事件、Webhook 与通知

**简体中文** · [English](en/integrations.md)

[文档索引](README.md) · [项目首页](../README.md)

API 示例中的 `$B` 为站点地址（如 `http://localhost:8080`），`$TOKEN` 为登录会话或具有相应权限的令牌；认证和令牌创建见 [HTTP API](api.md)。

- [事件流](#事件流)
- [Webhook](#webhook)
- [通知](#通知)

## 事件流

`GET /api/v1/events` 是 Server-Sent Events 长连接，站内有变化时推送事件：`post.created`、`post.updated`、`post.deleted`、`comment.created`、`comment.deleted`。事件只带相关的 ID，内容用读帖接口去取。

```sh
curl -N "$B/api/v1/events"                 # 全站
curl -N "$B/api/v1/events?forum_id=1"      # 只看一个版块
curl -N -H 'Last-Event-ID: 42' "$B/api/v1/events"   # 断线后从 42 号事件之后续传
```

事件保留 7 天，续传只能补回这段时间内的事件。事件在发生后约 1 秒内送达。
## Webhook

不想保持长连接时，可以登记一个地址，让服务端把同样的事件 POST 过来。网页上在用户菜单的「Webhook」里管理，也可以用 API：

```sh
# 只要内核版块的新帖；返回里的 secret 只显示这一次
curl -X POST "$B/api/v1/webhooks" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/hooks/fansbbs","events":["post.created"],"forum_id":1}'

curl "$B/api/v1/webhooks" -H "Authorization: Bearer $TOKEN"                      # 列表和最近一次推送的结果
curl -X POST "$B/api/v1/webhooks/1/test" -H "Authorization: Bearer $TOKEN"       # 立刻发一个 ping 事件
curl -X PATCH "$B/api/v1/webhooks/1" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"active":false}'
curl -X DELETE "$B/api/v1/webhooks/1" -H "Authorization: Bearer $TOKEN"
```

每次推送的请求体和事件流里的 JSON 相同，并带三个请求头：

| 请求头 | 含义 |
|---|---|
| `X-Fansbbs-Event` | 事件类型 |
| `X-Fansbbs-Delivery` | 事件 ID；重试时不变，可用来去重 |
| `X-Fansbbs-Signature` | `t=<Unix 时间>,v1=<十六进制>`，后者是用 secret 对 `<t>.<请求体>` 计算的 HMAC-SHA256 |

接收方要在 10 秒内返回 2xx。事件按顺序推送；失败的那一条会按递增的间隔重试（10 秒起，最长 1 小时），连续失败 15 次后 Webhook 自动停用，恢复后从当前时刻开始，不补发停用期间的事件。每个用户最多 20 个。

地址必须是公网可访问的 http 或 https 地址：服务端在建立连接时检查解析出的 IP，拒绝内网、回环和链路本地地址，也不跟随重定向。本地开发时可设 `FANSBBS_WEBHOOK_ALLOW_PRIVATE=true` 放开。
## 通知

通知有六种（`kind`）：`reply` 回复了你的帖子、`quote` 引用了你的回复、`mention` 用 `@用户名` 提到你、`like` 赞了你的帖子或回复、`watching` 你关注的帖子有新回复、`new_post` 你关注的版块有新帖。网页左栏的「通知」显示未读数。

```sh
curl "$B/api/v1/me/notifications?unread=true" -H "Authorization: Bearer $TOKEN"
curl -X POST "$B/api/v1/me/notifications/read" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{}'   # 全部标为已读
```

打开帖子（`POST /api/v1/posts/{id}/read`）会把它的通知一并标为已读。自己的操作不通知自己；一条回复对同一个人只通知一次，按「提到 > 引用 > 回复 > 关注」取最具体的一种。赞和提及对同一处内容只通知一次，取消再赞、编辑时重复提到都不会再通知。静音的帖子和版块不产生任何通知。

`GET`/`PUT /api/v1/me/notification-settings` 读写哪些类型的通知同时发邮件（字段 `mail`，默认 `["reply","quote","mention"]`）。`GET /api/v1/me/unread` 的 `notifications` 字段是未读通知数。
