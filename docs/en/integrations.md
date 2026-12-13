# Events, webhooks and notifications

[简体中文](../integrations.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

Set `B` to the site URL and `TOKEN` to a session or appropriately scoped [API token](api.md).

## Event stream

`GET /api/v1/events` delivers Server-Sent Events for `post.created`, `post.updated`, `post.deleted`, `comment.created` and `comment.deleted`. Events carry IDs. Fetch the content through the read API. Delivery normally takes about a second. Replay covers the last seven days.

```sh
curl -N "$B/api/v1/events"                 # All forums
curl -N "$B/api/v1/events?forum_id=1"      # One forum
curl -N -H 'Last-Event-ID: 42' "$B/api/v1/events"   # Resume after event 42
```

## Webhooks

Use Webhooks in the user menu to receive the same event JSON via POST. The commands below subscribe to new posts in forum 1, list delivery results, send a ping, disable a subscription and delete it. **Save the secret when creating the webhook. It appears only once.**

```sh
# Subscribe to new posts in forum 1. Save the one-time secret.
curl -X POST "$B/api/v1/webhooks" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/hooks/fansbbs","events":["post.created"],"forum_id":1}'

curl "$B/api/v1/webhooks" -H "Authorization: Bearer $TOKEN"                      # List delivery results
curl -X POST "$B/api/v1/webhooks/1/test" -H "Authorization: Bearer $TOKEN"       # Send a ping now
curl -X PATCH "$B/api/v1/webhooks/1" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"active":false}'
curl -X DELETE "$B/api/v1/webhooks/1" -H "Authorization: Bearer $TOKEN"
```

| Header | Meaning |
| --- | --- |
| `X-Fansbbs-Event` | Event type |
| `X-Fansbbs-Delivery` | Event ID, stable across retries for deduplication |
| `X-Fansbbs-Signature` | `t=<Unix time>,v1=<hex>`. Compute HMAC-SHA256 with the secret over `<t>.<raw request body>`. |

Return a 2xx response within 10 seconds. Events arrive in order. Retry delays grow from 10 seconds to one hour. After 15 consecutive failures delivery stops. Resuming starts at the current time and skips the disabled interval. Each user can register up to 20 webhooks.

Use a public HTTP or HTTPS endpoint. The server checks resolved addresses at connection time, rejects private, loopback and link-local destinations, and refuses redirects. Reserve `FANSBBS_WEBHOOK_ALLOW_PRIVATE=true` for local development.

## Notifications

The sidebar shows unread notifications. The core kinds are `reply` (your post), `quote` (your reply), `mention` (@username), `like` (your post or reply), `watching` (a watched post) and `new_post` (a watched forum).

```sh
curl "$B/api/v1/me/notifications?unread=true" -H "Authorization: Bearer $TOKEN"
curl -X POST "$B/api/v1/me/notifications/read" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{}'   # Mark all as read
```

Opening a post via `POST /api/v1/posts/{id}/read` clears its notifications. Your actions do not notify you. A single reply uses the most specific match per recipient, in order of mention, quote, reply and watch. Repeated mentions in edits and repeated likes on the same content do not generate duplicates. Muted posts and forums suppress notifications.

Read or change email delivery via `GET` or `PUT /api/v1/me/notification-settings`. The `mail` field defaults to `["reply","quote","mention"]`. Read the `notifications` count from `GET /api/v1/me/unread`.
