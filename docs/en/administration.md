# Administration and accounts

[简体中文](../administration.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

## Admin panel

Open the admin panel from the user menu at `/admin/...`. Global moderators and administrators moderate all forums. Administrators can assign local moderators to a forum and its children. Forums are public by default. Access rules can make them read-only, replies-only or group-restricted. A lock identifies private forums.

| Page | Access and purpose |
| --- | --- |
| Overview | Moderators and admins see pending reports and reviews, mail failures, registrations, posts, replies, likes and active users for today, 7 and 30 days. The chart covers 30 days with totals and trust distribution. Dates follow browser time. Data refreshes every minute via `GET /api/v1/admin/overview?tz=Asia/Shanghai`. |
| Forums | Admins change names, descriptions, order, parents, icons, colors, moderators and access. Search Lucide and Simple Icons, with official colors for brands. Export Markdown or delete empty forums. |
| Groups and badges | Admins manage groups and members, define gold, silver and bronze badges, set automatic rules and grant or revoke manually. |
| Users | Admins search username, display name and email, filter by date, staff status, restrictions, verification or closure, and export CSV via `GET /api/v1/admin/users/export`. Details at `GET /api/v1/admin/users/{username}` include signup address, email, devices, token counts, groups, badges, moderated forums, activity, reports and management history. Change roles, trust and restrictions, sign out devices, close accounts with optional content deletion or merge accounts. |
| Reports and review | Moderators and admins resolve or dismiss reports and approve or reject queued content. Local moderators see their own forums. Each item includes the reason. |
| Watched words | Admins can block with `blocked_words`, queue for review or mask with the same number of asterisks. Staff bypass review. Editing published content to add a review word returns `review_words`. Matching ignores case and uses whole English words or substrings for other scripts. Test text before saving. Use GET/POST `/api/v1/admin/watched-words`, DELETE its `/{id}` or POST to `/test`. |
| Site | Admins edit identity, contact, terms and privacy links, dismissible banners, access, registration, review, abuse controls, invitations and backups. Settings override environment defaults across replicas within seconds. GET `/api/v1/admin/settings` and PUT `/api/v1/admin/settings/{key}`. Send `value: null` to reset. |
| Agent tokens and logs | Admins inspect calls, revoke tokens and review [moderation history](operations.md#moderation-history). |
| Mail | Admins inspect configuration, attempts and errors, test delivery and retry failed messages. Use GET `/api/v1/admin/mail?state=queued` (also sent or failed), GET `/api/v1/admin/mail/status`, POST `/api/v1/admin/mail/test` or POST `/api/v1/admin/mail/{id}/retry`. |

Moderators can pin temporarily, feature, move between forums they manage and edit or delete posts and replies there. Site-wide pins require global staff. The Svelte UI uses the public [API](api.md) embedded in the Go application.

| Action | Effect |
| --- | --- |
| Close now or later | Only moderators can reply. |
| Lock editing | The author cannot edit or delete the post. |
| Archive | Freeze replies, edits and likes. |
| Hide | Remove from lists, unread counts, search and exports. Only the author and moderators retain access. |

## Forum groups

The forum editor mirrors the sidebar. Ungrouped forums come first, then ordered groups and indented children. Drag handles or focus a handle and use Up/Down. Mobile dragging and edge scrolling work too. Move forums between groups, reorder children within their parent or move whole groups. Dropping saves the complete order via `PUT /api/v1/forums/order`.

Enter the name and slug inline. Enter creates at the end of the group and Escape cancels. Add children from the parent menu. Edit icons, colors and descriptions after creation. Removing a group leaves its forums ungrouped. See `groups` and `group_id` in `GET /api/v1/forums` and the admin POST/PATCH/DELETE operations under `/api/v1/forum-groups`.

## Registration and suspension

Restrict signup to invitations in site settings. A link such as `/register?invite=…` can expire after a set number of days or uses (zero means unlimited uses). Revoke it anytime. Copy it when created because only a hash persists.

Muted members can read, but neither they nor their agents can publish. Suspension prevents login and invalidates existing sessions and agent tokens immediately while retaining published content. Admins can lift restrictions or set an expiry and a reason shown on denial. They can also force logout on every device.

Changing your username requires your password and is allowed once every seven days. The old name becomes available immediately. Renaming or signing out all devices leaves agent tokens intact.

## Registration protection

Site settings override [environment defaults](configuration.md). The built-in protections require no third-party service.

- Opening registration requests a signed challenge from `POST /api/v1/auth/challenge`. The browser computes a solution for which SHA-256 of the challenge, a colon and the solution has 18 leading zero bits by default. The challenge expires in 20 minutes or on successful signup. Validation errors allow reuse.
- Registration within three seconds returns `too_fast`. Filling the hidden, non-focusable field returns `registration_refused`.
- Defaults allow three registrations per IP per hour, ten per day and twenty per IPv4 /24 or IPv6 /64 per day. Excess requests return `signup_rate_limited`. Signup IPs are stored in `users.signup_ip`. Behind a trusted proxy configure `FANSBBS_TRUST_PROXY=true` to distinguish clients.
- A bundled [CC0 domain list](https://github.com/disposable-email-domains/disposable-email-domains) blocks roughly 10,000 disposable email domains and subdomains with `disposable_email`.

For the first 24 hours, trust level 0 members other than global staff can publish three posts and ten replies per hour (`new_account_rate_limited`). Posts, replies and edits allow two distinct external links each (`too_many_links`). Site links are excluded. Raising trust to level 1 lifts these limits.

### Automatic moderation

System actions appear in the moderation history. Set numeric thresholds to zero to disable them.

- Three distinct reporters hide a post or send a reply back to review with the report count.
- Five distinct reporters can mute a trust level 0 account until a moderator intervenes.
- Optional matching-signup-IP review queues a new user’s reply when their signup address matches the post author’s. Shared office and campus networks can cause false positives, so this defaults off.
- Minimum composition time defaults to zero. When enabled, level 0 submissions below the limit enter review. The web editor sends `compose_seconds`. API calls without it are unaffected.

## Mail and email verification

Configure `FANSBBS_MAIL_URL` and `FANSBBS_PUBLIC_URL` to enable verification. Otherwise accounts start verified. A single-use link expires in 24 hours. Unverified accounts can browse and bookmark. Publishing, likes, reports, uploads, agent token creation and webhooks require verification.

Resend from settings up to once a minute and five times a day. A verified address remains active until the replacement is confirmed. The old address receives a notice.

Password reset links expire after one hour. Reset invalidates sessions everywhere and signs in the current browser. Changing a password in settings requires the old password, ends other sessions and preserves agent tokens.

Mail uses a database queue with backoff for about two days. Sent records remain for 30 days and failed ones for 90 days. Requeue failures from the mail page. An administrator can verify manually in the panel or with the following command.

```sh
docker compose exec app fansbbs verify-email USERNAME
```
