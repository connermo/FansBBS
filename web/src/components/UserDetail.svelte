<script>
  import { tr } from '../lib/i18n.svelte.js'
  // One account in full: who they are, what they have done, what they
  // belong to, and what was done to them.
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Avatar from './Avatar.svelte'
  import UserActions from './UserActions.svelte'
  import { api } from '../lib/api.js'
  import { forums } from '../lib/feed.svelte.js'
  import { link, route, userPath } from '../lib/router.svelte.js'
  import { fullTime, relativeTime } from '../lib/time.js'
  import { roles, muted, suspended } from '../lib/users.js'
  import { verbs, describe } from '../lib/actions.js'

  let user = $state(null)
  let error = $state(null)
  let actions = $state({ items: [], cursor: '' })

  $effect(() => {
    route.username
    load()
  })

  async function load() {
    user = null
    error = null
    try {
      user = await api('GET', `/api/v1/admin/users/${route.username}`)
      actions = { items: [], cursor: '' }
      await loadActions()
    } catch (err) {
      error = err
    }
  }

  async function loadActions() {
    const page = await api('GET', '/api/v1/admin/actions', {
      query: { target_kind: 'user', target_id: user.id, cursor: actions.cursor, limit: 30 },
    })
    actions.items.push(...page.items)
    actions.cursor = page.next_cursor ?? ''
  }

  function changed(saved) {
    user = { ...user, ...saved }
    actions = { items: [], cursor: '' }
    loadActions()
  }

  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? `#${id}`
  const until = (time) => (time ? tr('至 {0}', fullTime(time).slice(0, 16)) : tr('直到手动解除'))
</script>

<p class="back"><a href="/admin/users" onclick={link}><ArrowLeft size={14} />{tr('用户列表')}</a></p>

{#if error}
  <p class="state">{error.status === 404 ? tr('没有这个用户。') : error.message}</p>
{:else if !user}
  <p class="state" aria-busy="true">{tr('加载中…')}</p>
{:else}
  <header class="head">
    <Avatar {user} size={56} />
    <div class="titles">
      <h2>
        {user.display_name}
        <span class="tag">{roles[user.role]}</span>
        {#if user.anonymized}<span class="tag">{tr('已注销')}</span>{/if}
        {#if muted(user)}<span class="tag warn" title={user.mute_reason}>{tr('禁言')}{until(user.muted_until)}</span>{/if}
        {#if suspended(user)}<span class="tag danger" title={user.suspend_reason}>{tr('已暂停')}{until(user.suspended_until)}</span>{/if}
      </h2>
      <p class="muted">
        <a href={userPath(user.username)} onclick={link}>@{user.username}</a>
        {tr('· 注册于')} {fullTime(user.created_at).slice(0, 10)}
        {#if user.stats.last_active_at}{tr('· 最近活动')} {relativeTime(user.stats.last_active_at)}{/if}
      </p>
    </div>
    <div class="acts"><UserActions {user} onchange={changed} onclosed={load} wide /></div>
  </header>

  <div class="columns">
    <section>
      <h3>{tr('账号')}</h3>
      <dl>
        <div><dt>{tr('邮箱')}</dt><dd>{user.email} {#if !user.email_verified}<span class="tag">{tr('未验证')}</span>{/if}</dd></div>
        <div><dt>{tr('信任等级')}</dt><dd>{tr('{0} 级', user.trust_level)}</dd></div>
        <div><dt>{tr('注册地址')}</dt><dd>{user.signup_ip || tr('未记录')}</dd></div>
        <div><dt>{tr('登录中的设备')}</dt><dd>{user.stats.sessions}</dd></div>
        <div><dt>{tr('Agent 令牌')}</dt><dd>{user.stats.agent_tokens}</dd></div>
        {#if muted(user)}<div><dt>{tr('禁言原因')}</dt><dd>{user.mute_reason || tr('未填')}</dd></div>{/if}
        {#if suspended(user)}<div><dt>{tr('暂停原因')}</dt><dd>{user.suspend_reason || tr('未填')}</dd></div>{/if}
        <div><dt>{tr('群组')}</dt><dd>{user.groups.length ? user.groups.map((g) => g.name).join('、') : tr('无')}</dd></div>
        <div><dt>{tr('勋章')}</dt><dd>{user.badges.length ? user.badges.map((b) => b.name).join('、') : tr('无')}</dd></div>
        <div><dt>{tr('管理的版块')}</dt><dd>{user.moderated_forums.length ? user.moderated_forums.map(forumName).join('、') : tr('无')}</dd></div>
      </dl>
    </section>

    <section>
      <h3>{tr('活动')}</h3>
      <dl>
        <div><dt>{tr('帖子')}</dt><dd>{user.stats.posts}</dd></div>
        <div><dt>{tr('回复')}</dt><dd>{user.stats.comments}</dd></div>
        <div><dt>{tr('点赞')}</dt><dd>{tr('给出')} {user.stats.likes_given}{tr('，收到')} {user.stats.likes_received}</dd></div>
        <div><dt>{tr('举报')}</dt><dd>{tr('提出')} {user.stats.reports_made}{tr('（被驳回')} {user.stats.reports_dismissed}{tr('），被举报')} {user.stats.reports_received}</dd></div>
      </dl>
    </section>
  </div>

  <section class="record">
    <h3>{tr('管理记录')}</h3>
    {#if actions.items.length === 0}
      <p class="muted">{tr('没有针对这个账号的管理操作。')}</p>
    {:else}
      <ul>
        {#each actions.items as a (a.id)}
          <li>
            <span class="when" title={fullTime(a.created_at)}>{fullTime(a.created_at).slice(0, 16)}</span>
            <span class="who">{a.actor ? a.actor.display_name : tr('系统')}</span>
            <span class="verb">{verbs[a.action] ?? a.action}</span>
            <span class="muted">{describe(a)}</span>
          </li>
        {/each}
      </ul>
      {#if actions.cursor}<button class="btn small" onclick={loadActions}>{tr('加载更多')}</button>{/if}
    {/if}
  </section>
{/if}

<style>
  .back {
    margin-bottom: 12px;
    font-size: var(--font-size-secondary, 13px);
  }

  .back a {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--muted);
    text-decoration: none;
  }

  .back a:hover {
    color: var(--text);
  }

  .state {
    color: var(--muted);
  }

  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
    margin-bottom: 24px;
  }

  .titles {
    flex: 1;
    min-width: 200px;
  }

  h2 {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 20px;
  }

  .titles p {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 13px);
  }

  .titles a {
    color: inherit;
    text-decoration: none;
  }

  .titles a:hover {
    text-decoration: underline;
  }

  .acts {
    display: flex;
    gap: 6px;
  }

  .columns {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 24px;
  }

  h3 {
    margin-bottom: 8px;
    font-size: var(--font-size-body, 14px);
  }

  dl {
    margin: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font-size: var(--font-size-secondary, 13px);
  }

  dl div {
    display: flex;
    gap: 12px;
    padding: 7px 12px;
  }

  dl div + div {
    border-top: 1px solid var(--border);
  }

  dt {
    flex: none;
    width: 110px;
    color: var(--muted);
  }

  dd {
    flex: 1;
    margin: 0;
    overflow-wrap: anywhere;
  }

  .record {
    margin-top: 24px;
  }

  .record ul {
    margin: 0 0 8px;
    padding: 0;
    list-style: none;
    font-size: var(--font-size-secondary, 13px);
  }

  .record li {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    padding: 6px 0;
    border-bottom: 1px solid var(--border);
  }

  .when {
    color: var(--muted);
    white-space: nowrap;
  }

  .who {
    font-weight: 600;
  }

  .tag {
    display: inline-block;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    white-space: nowrap;
  }

  .tag.warn {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .tag.danger {
    background: var(--danger-soft);
    color: var(--danger);
  }

  @media (max-width: 767px) {
    .columns {
      grid-template-columns: 1fr;
    }
  }
</style>
