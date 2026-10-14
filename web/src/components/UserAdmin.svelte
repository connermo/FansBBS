<script>
  import { api } from '../lib/api.js'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { link, userPath } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime } from '../lib/time.js'

  const roles = { user: '普通用户', moderator: '版主', admin: '管理员' }

  let query = $state('')
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0

  load(true)

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/users', { query: { q: query.trim(), cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  const muted = (user) => user.muted_until && new Date(user.muted_until) > new Date()
  const suspended = (user) => user.suspended_at && (!user.suspended_until || new Date(user.suspended_until) > new Date())

  // Muting and suspending ask for how long and why, in the same dialog.
  const limits = {
    mute: { title: '禁言', verb: '禁言', done: '已禁言' },
    suspend: { title: '暂停账号', verb: '暂停', done: '账号已暂停' },
  }
  const durations = [
    { value: 1, label: '1 天' },
    { value: 7, label: '7 天' },
    { value: 30, label: '30 天' },
    { value: 0, label: '直到手动解除' },
  ]
  let limiting = $state({ open: false, kind: 'mute', user: null, days: 7, reason: '', busy: false, error: '' })

  function openLimit(kind, user) {
    limiting = { open: true, kind, user, days: kind === 'mute' ? 7 : 0, reason: '', busy: false, error: '' }
  }

  async function limit() {
    limiting.busy = true
    limiting.error = ''
    const reason = limiting.reason.trim()
    const body =
      limiting.kind === 'mute'
        ? { mute_days: limiting.days || 3650, mute_reason: reason }
        : { suspended: true, suspend_days: limiting.days, suspend_reason: reason }
    try {
      const saved = await api('PATCH', `/api/v1/users/${limiting.user.id}`, { body })
      const i = list.items.findIndex((u) => u.id === saved.id)
      if (i >= 0) list.items[i] = saved
      limiting.open = false
      toast(limits[limiting.kind].done)
    } catch (err) {
      limiting.error = err.message
    } finally {
      limiting.busy = false
    }
  }

  async function logOut(user) {
    try {
      const { revoked } = await api('POST', `/api/v1/users/${user.id}/logout`)
      toast(revoked ? `已让「${user.display_name}」在 ${revoked} 处退出登录` : `「${user.display_name}」没有登录中的设备`)
    } catch (err) {
      toast(err.message)
    }
  }

  function act(user, action) {
    if (action === 'mute' || action === 'suspend') openLimit(action, user)
    else if (action === 'logout') logOut(user)
    else if (action === 'verify') change(user, { email_verified: true }, '已标记为已验证')
    else if (action === 'close' || action === 'purge' || action === 'merge') {
      closing = { open: true, kind: action, user, into: '', busy: false, error: '' }
    }
  }

  // Closing an account, with or without what it wrote, or folding it into
  // another.
  let closing = $state({ open: false, kind: 'close', user: null, into: '', busy: false, error: '' })
  const closings = {
    close: { title: '注销账号', verb: '注销' },
    purge: { title: '删除账号及其内容', verb: '删除' },
    merge: { title: '合并到其他账号', verb: '合并' },
  }

  async function closeAccount() {
    closing.busy = true
    closing.error = ''
    const { kind, user } = closing
    try {
      if (kind === 'merge') {
        await api('POST', `/api/v1/users/${user.id}/merge`, { body: { into: closing.into.trim().replace(/^@/, '') } })
      } else {
        await api('POST', `/api/v1/users/${user.id}/anonymize`, { body: { delete_content: kind === 'purge' } })
      }
      closing.open = false
      toast({ close: '账号已注销', purge: '账号及其内容已删除', merge: '已合并' }[kind])
      load(true)
    } catch (err) {
      closing.error = err.status === 404 && kind === 'merge' ? `没有用户名为 ${closing.into} 的账号` : err.message
    } finally {
      closing.busy = false
    }
  }

  const actions = (user) => [
    ...(muted(user) ? [] : [{ value: 'mute', label: '禁言…' }]),
    ...(suspended(user) || user.id === session.user?.id ? [] : [{ value: 'suspend', label: '暂停账号…' }]),
    { value: 'logout', label: '退出所有登录' },
    ...(user.email_verified ? [] : [{ value: 'verify', label: '标记邮箱已验证' }]),
    ...(user.id === session.user?.id || user.role === 'admin'
      ? []
      : [
          { value: 'merge', label: '合并到其他账号…' },
          { value: 'close', label: '注销账号（保留内容）…' },
          { value: 'purge', label: '删除账号及其内容…' },
        ]),
  ]

  const until = (time) => (time ? `至 ${fullTime(time).slice(0, 16)}` : '')

  async function change(user, body, done) {
    try {
      const saved = await api('PATCH', `/api/v1/users/${user.id}`, { body })
      const i = list.items.findIndex((u) => u.id === saved.id)
      if (i >= 0) list.items[i] = saved
      toast(done)
    } catch (err) {
      toast(err.message)
      // Put the role menu back to what the server has.
      list.items = [...list.items]
    }
  }
</script>

<form
  class="search"
  role="search"
  onsubmit={(event) => {
    event.preventDefault()
    load(true)
  }}
>
  <input class="input" type="search" placeholder="按用户名、昵称或邮箱搜索" aria-label="搜索用户" bind:value={query} />
  <button class="btn">搜索</button>
</form>

<ul>
  {#each list.items as user (user.id)}
    <li>
      <div class="main">
        <div class="name">
          <a href={userPath(user.username)} onclick={link}>{user.display_name}</a>
          <span class="muted">@{user.username}</span>
          {#if muted(user)}<span class="tag">禁言{until(user.muted_until)}{user.mute_reason ? `：${user.mute_reason}` : ''}</span>{/if}
          {#if !user.email_verified}<span class="tag">邮箱未验证</span>{/if}
          {#if user.anonymized}<span class="tag">已注销</span>{/if}
          {#if suspended(user)}<span class="tag">已暂停{until(user.suspended_until)}{user.suspend_reason ? `：${user.suspend_reason}` : ''}</span>{/if}
        </div>
        <div class="muted">{user.email} · {fullTime(user.created_at).slice(0, 10)} 注册</div>
      </div>
      {#if suspended(user)}
        <button class="btn small" onclick={() => change(user, { suspended: false }, '已恢复账号')}>恢复账号</button>
      {/if}
      {#if muted(user)}
        <button class="btn small" onclick={() => change(user, { mute_days: 0 }, '已解除禁言')}>解除禁言</button>
      {/if}
      <span class="role">
        <Select
          label="{user.display_name} 的信任等级"
          value={user.trust_level}
          options={[0, 1, 2, 3, 4].map((value) => ({ value, label: `信任 ${value}` }))}
          onchange={(trust_level) => change(user, { trust_level }, '信任等级已修改')}
        />
      </span>
      <span class="role">
        <Select
          label="{user.display_name} 的角色"
          value={user.role}
          options={Object.entries(roles).map(([value, label]) => ({ value, label }))}
          disabled={user.id === session.user?.id}
          title={user.id === session.user?.id ? '不能修改自己的角色' : ''}
          onchange={(role) => change(user, { role }, '角色已修改')}
        />
      </span>
      {#if !user.anonymized}<span class="act">
        <Select label="处理 {user.display_name}" action placeholder="处理…" options={actions(user)} onchange={(action) => act(user, action)} />
      </span>{/if}
    </li>
  {/each}
</ul>

{#if list.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if list.error}
  <p class="muted">{list.error.message} <button class="btn small" onclick={() => load(false)}>重试</button></p>
{:else if list.items.length === 0}
  <p class="muted">没有找到用户。</p>
{:else if list.cursor}
  <button class="btn more" onclick={() => load(false)}>加载更多</button>
{/if}

<Dialog bind:open={limiting.open} title={limits[limiting.kind].title}>
  {#if limiting.kind === 'mute'}
    <p>禁言期间，「{limiting.user?.display_name}」和其 Agent 不能发帖和回复，但可以登录和浏览。</p>
  {:else}
    <p>暂停期间，「{limiting.user?.display_name}」不能登录，其 Agent 令牌也一并失效；已发布的内容保留。随时可以恢复。</p>
  {/if}
  <div class="field">
    <span>期限</span>
    <Select label="期限" value={limiting.days} options={durations} onchange={(days) => (limiting.days = days)} />
  </div>
  <label class="field">
    <span>原因（会显示给对方，可留空）</span>
    <input class="input" bind:value={limiting.reason} maxlength="500" />
  </label>
  {#if limiting.error}
    <p class="error-text" role="alert">{limiting.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (limiting.open = false)}>取消</button>
    <button class="btn danger" disabled={limiting.busy} onclick={limit}>{limiting.busy ? '处理中…' : limits[limiting.kind].verb}</button>
  </div>
</Dialog>

<Dialog bind:open={closing.open} title={closings[closing.kind].title}>
  {#if closing.kind === 'merge'}
    <p>「{closing.user?.display_name}」的帖子、回复、私信、点赞、收藏、关注、群组、Agent 令牌和 Webhook 都会转到下面的账号，然后注销这个账号。用于同一个人有两个账号的情况。</p>
    <label class="field">
      <span>合并到（用户名）</span>
      <input class="input" bind:value={closing.into} autocapitalize="none" />
    </label>
  {:else if closing.kind === 'purge'}
    <p>注销「{closing.user?.display_name}」，并删除其全部帖子、回复和私信。不能撤销。</p>
  {:else}
    <p>注销「{closing.user?.display_name}」。其帖子和回复保留，显示为「已注销用户」；个人信息、令牌和订阅都会删除。不能撤销。</p>
  {/if}
  {#if closing.error}
    <p class="error-text" role="alert">{closing.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (closing.open = false)}>取消</button>
    <button class="btn danger" disabled={closing.busy || (closing.kind === 'merge' && !closing.into.trim())} onclick={closeAccount}>
      {closing.busy ? '处理中…' : closings[closing.kind].verb}
    </button>
  </div>
</Dialog>

<style>
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  .search {
    display: flex;
    gap: 8px;
    max-width: 420px;
    margin-bottom: 12px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  .main {
    flex: 1;
    min-width: 200px;
    font-size: 13px;
  }

  .name {
    font-size: 14px;
  }

  .name a {
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .name a:hover {
    text-decoration: underline;
  }

  .tag {
    margin-left: 6px;
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 12px;
  }

  .role,
  .act {
    flex: none;
    width: 104px;
    font-size: 13px;
  }

  .more {
    margin-top: 12px;
  }
</style>
