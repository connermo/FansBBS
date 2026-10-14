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

  let suspending = $state({ open: false, user: null, reason: '', busy: false, error: '' })

  async function suspend() {
    suspending.busy = true
    suspending.error = ''
    try {
      const saved = await api('PATCH', `/api/v1/users/${suspending.user.id}`, { body: { suspended: true, suspend_reason: suspending.reason.trim() } })
      const i = list.items.findIndex((u) => u.id === saved.id)
      if (i >= 0) list.items[i] = saved
      suspending.open = false
      toast('账号已暂停')
    } catch (err) {
      suspending.error = err.message
    } finally {
      suspending.busy = false
    }
  }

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
          {#if muted(user)}<span class="tag">禁言至 {fullTime(user.muted_until)}</span>{/if}
          {#if !user.email_verified}<span class="tag">邮箱未验证</span>{/if}
          {#if user.suspended_at}<span class="tag">已暂停{user.suspend_reason ? `：${user.suspend_reason}` : ''}</span>{/if}
        </div>
        <div class="muted">{user.email} · {fullTime(user.created_at).slice(0, 10)} 注册</div>
      </div>
      {#if !user.email_verified}
        <button class="btn small" onclick={() => change(user, { email_verified: true }, '已标记为已验证')}>标记已验证</button>
      {/if}
      {#if user.suspended_at}
        <button class="btn small" onclick={() => change(user, { suspended: false }, '已恢复账号')}>恢复账号</button>
      {:else if user.id !== session.user?.id}
        <button class="btn small" onclick={() => (suspending = { open: true, user, reason: '', busy: false, error: '' })}>暂停</button>
      {/if}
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
      {#if muted(user)}
        <button class="btn small" onclick={() => change(user, { mute_days: 0 }, '已解除禁言')}>解除禁言</button>
      {:else}
        <span class="mute">
          <Select
            label="禁言 {user.display_name}"
            action
            placeholder="禁言…"
            options={[
              { value: 1, label: '1 天' },
              { value: 7, label: '7 天' },
              { value: 30, label: '30 天' },
              { value: 3650, label: '长期' },
            ]}
            onchange={(days) => change(user, { mute_days: days }, `已禁言 ${days} 天`)}
          />
        </span>
      {/if}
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

<Dialog bind:open={suspending.open} title="暂停账号">
  <p>暂停「{suspending.user?.display_name}」后，这个账号不能登录，它的 Agent 令牌立即失效；已发布的内容保留。随时可以恢复。</p>
  <label class="field">
    <span>原因（会在对方尝试登录时显示，可留空）</span>
    <input class="input" bind:value={suspending.reason} maxlength="500" />
  </label>
  {#if suspending.error}
    <p class="error-text" role="alert">{suspending.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (suspending.open = false)}>取消</button>
    <button class="btn danger" disabled={suspending.busy} onclick={suspend}>{suspending.busy ? '处理中…' : '暂停'}</button>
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
  .mute {
    flex: none;
    width: 104px;
    font-size: 13px;
  }

  .more {
    margin-top: 12px;
  }
</style>
