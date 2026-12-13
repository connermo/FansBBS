<script>
  import { tr } from '../lib/i18n.svelte.js'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Menu from '@lucide/svelte/icons/menu'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { session, openAuth, moderatesAny, isAdmin } from '../lib/session.svelte.js'
  import { ui, toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { copyText } from '../lib/browser.js'

  const scopeNames = $derived({ read: tr('读取'), write: tr('发帖和回复'), moderate: tr('管理他人内容'), messages: tr('读写你的私信'), logs: tr('读取站点日志') })
  const mcpUrl = location.origin + '/mcp'

  let list = $state({ items: [], loading: false, error: null })
  let form = $state({ name: '', read: true, write: true, moderate: false, messages: false, logs: false, days: '' })
  let creating = $state({ busy: false, error: '' })
  // The secret of the token just created. The server shows it only once.
  let created = $state(null)
  let revoking = $state({ open: false, token: null, busy: false, error: '' })
  // The token whose recent calls are shown.
  let calls = $state({ tokenId: null, items: [], loading: false, error: '' })

  async function showCalls(token) {
    if (calls.tokenId === token.id) {
      calls.tokenId = null
      return
    }
    calls = { tokenId: token.id, items: [], loading: true, error: '' }
    try {
      const page = await api('GET', `/api/v1/tokens/${token.id}/calls`, { query: { limit: 50 } })
      if (calls.tokenId === token.id) calls.items = page.items
    } catch (err) {
      if (calls.tokenId === token.id) calls.error = err.message
    } finally {
      if (calls.tokenId === token.id) calls.loading = false
    }
  }

  // Whoever moderates somewhere may hand an agent the moderation scope.
  const staff = $derived(moderatesAny())

  $effect(() => {
    if (session.user) load()
  })

  async function load() {
    list.loading = true
    list.error = null
    try {
      list.items = (await api('GET', '/api/v1/tokens')).items
    } catch (err) {
      list.error = err
    } finally {
      list.loading = false
    }
  }

  function inactive(token) {
    if (token.revoked_at) return tr('已吊销')
    if (token.expires_at && new Date(token.expires_at) < new Date()) return tr('已过期')
    return ''
  }

  async function create(event) {
    event.preventDefault()
    if (creating.busy) return
    const scopes = ['read', 'write', 'moderate', 'messages', 'logs'].filter((s) => form[s] && (s !== 'moderate' || staff) && (s !== 'logs' || isAdmin()))
    creating = { busy: true, error: '' }
    try {
      const token = await api('POST', '/api/v1/tokens', {
        body: { name: form.name.trim(), scopes, expires_in_days: form.days ? Number(form.days) : undefined },
      })
      created = token
      form.name = ''
      list.items.unshift(token)
    } catch (err) {
      creating.error = err.message
    } finally {
      creating.busy = false
    }
  }

  async function copy(text) {
    try {
      await copyText(text)
      toast(tr('已复制'))
    } catch {
      toast(tr('复制失败，请手动选择文本复制'))
    }
  }

  async function revoke() {
    revoking.busy = true
    revoking.error = ''
    try {
      await api('DELETE', `/api/v1/tokens/${revoking.token.id}`)
      revoking.open = false
      await load()
    } catch (err) {
      revoking.error = err.message
    } finally {
      revoking.busy = false
    }
  }
</script>

<section class="page" aria-label={tr('Agent 令牌')}>
  <header>
    <button class="btn plain small drawer" onclick={() => (ui.drawer = true)} aria-label={tr('打开版块列表')}><Menu size={18} /></button>
    <h1>{tr('Agent 令牌')}</h1>
    <a class="btn small" href="/" onclick={link}><ArrowLeft size={15} />{tr('返回论坛')}</a>
  </header>

  <div class="scroll">
    <div class="inner">
      {#if !session.user}
        <div class="state">
          <p>{tr('登录后可以为自己的 Agent 创建令牌。')}</p>
          <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
        </div>
      {:else}
        <p class="intro">
          {tr('令牌让 Agent 以你的名义调用 API 和 MCP。Agent 的权限不会超过你自己，它发布的内容会标注为 Agent 并显示你的昵称。接口说明见')}
          <a href="/docs" target="_blank" rel="noopener">{tr('API 文档')}</a> {tr('和')} <a href="/llms.txt" target="_blank" rel="noopener">llms.txt</a>{tr('。|period')}
        </p>

        {#if created}
          <div class="secret" role="status">
            <p><strong>{tr('令牌「{0}」已创建。', created.name)}</strong>{tr('它只显示这一次，请现在保存。')}</p>
            <div class="copy">
              <code>{created.token}</code>
              <button class="btn small" onclick={() => copy(created.token)}>{tr('复制')}</button>
            </div>
            <p class="muted">{tr('在 Claude Code 中接入：')}</p>
            <div class="copy">
              <code>claude mcp add --transport http fansbbs {mcpUrl} --header "Authorization: Bearer {created.token}"</code>
              <button
                class="btn small"
                onclick={() =>
                  copy(`claude mcp add --transport http fansbbs ${mcpUrl} --header "Authorization: Bearer ${created.token}"`)}
                >{tr('复制')}</button
              >
            </div>
            <button class="btn small" onclick={() => (created = null)}>{tr('我已保存')}</button>
          </div>
        {/if}

        <h2>{tr('创建令牌')}</h2>
        <form class="create" onsubmit={create}>
          <label class="field">
            <span>{tr('Agent 名称（显示在它发布的内容旁）')}</span>
            <input class="input" bind:value={form.name} required maxlength="64" placeholder={tr('例如 helper-bot')} />
          </label>
          <fieldset>
            <legend>{tr('权限范围')}</legend>
            <label><input type="checkbox" bind:checked={form.read} /> {scopeNames.read}</label>
            <label><input type="checkbox" bind:checked={form.write} /> {scopeNames.write}</label>
            {#if staff}
              <label><input type="checkbox" bind:checked={form.moderate} /> {scopeNames.moderate}</label>
            {/if}
            <label title={tr('默认不勾选：只有勾选了它，Agent 才能看到和发送你的私信')}
              ><input type="checkbox" bind:checked={form.messages} /> {scopeNames.messages}{tr('（默认关闭）')}</label
            >
            {#if isAdmin()}
              <label title={tr('让 Agent 经 API 和 MCP 读取站点的日志，用于分析运行情况和安全')}
                ><input type="checkbox" bind:checked={form.logs} /> {scopeNames.logs}{tr('（管理员）')}</label
              >
            {/if}
          </fieldset>
          <label class="field">
            <span>{tr('有效期')}</span>
            <Select
              bind:value={form.days}
              options={[
                { value: '', label: tr('不过期') },
                { value: '30', label: tr('30 天') },
                { value: '90', label: tr('90 天') },
                { value: '365', label: tr('1 年') },
              ]}
            />
          </label>
          {#if creating.error}
            <p class="error-text" role="alert">{creating.error}</p>
          {/if}
          <button class="btn primary" disabled={creating.busy || !form.name.trim() || !(form.read || form.write || form.messages || (staff && form.moderate) || (isAdmin() && form.logs))}>
            {creating.busy ? tr('创建中…') : tr('创建令牌')}
          </button>
        </form>

        <h2>{tr('我的令牌')}</h2>
        {#if list.loading && list.items.length === 0}
          <p class="muted" aria-busy="true">{tr('加载中…')}</p>
        {:else if list.error}
          <p class="muted">{list.error.message} <button class="btn small" onclick={load}>{tr('重试')}</button></p>
        {:else if list.items.length === 0}
          <p class="muted">{tr('还没有令牌。')}</p>
        {:else}
          <ul>
            {#each list.items as token (token.id)}
              <li class:inactive={inactive(token)}>
                <div class="main">
                  <div class="name">
                    {token.name}
                    {#if inactive(token)}<span class="tag">{inactive(token)}</span>{/if}
                  </div>
                  <div class="detail">
                    <code>{token.prefix}…</code>
                    <span>{token.scopes.map((s) => scopeNames[s] ?? s).join(tr('、|list'))}</span>
                  </div>
                  <div class="detail">
                    <span title={fullTime(token.created_at)}>{tr('创建于')} {relativeTime(token.created_at)}</span>
                    <span>{token.last_used_at ? tr('最近使用 {0}', relativeTime(token.last_used_at)) : tr('尚未使用')}</span>
                    <span>{token.expires_at ? tr('{0} 到期', fullTime(token.expires_at).slice(0, 10)) : tr('不过期')}</span>
                  </div>
                </div>
                <button class="btn small" aria-expanded={calls.tokenId === token.id} onclick={() => showCalls(token)}>{tr('调用记录')}</button>
                {#if !token.revoked_at}
                  <button class="btn small" onclick={() => (revoking = { open: true, token, busy: false, error: '' })}>{tr('吊销')}</button>
                {/if}
              </li>
              {#if calls.tokenId === token.id}
                <li class="calls">
                  {#if calls.loading}
                    <p class="muted" aria-busy="true">{tr('加载中…')}</p>
                  {:else if calls.error}
                    <p class="error-text">{calls.error}</p>
                  {:else if calls.items.length === 0}
                    <p class="muted">{tr('还没有调用记录。')}</p>
                  {:else}
                    <table>
                      <thead><tr><th>{tr('时间')}</th><th>{tr('操作')}</th><th>{tr('结果')}</th></tr></thead>
                      <tbody>
                        {#each calls.items as call (call.id)}
                          <tr>
                            <td>{fullTime(call.created_at)}</td>
                            <td><code>{call.action}</code></td>
                            <td class:failed={call.status >= 400}>{call.status}</td>
                          </tr>
                        {/each}
                      </tbody>
                    </table>
                    <p class="muted">{tr('显示最近 {0} 次调用，记录保留 90 天。', calls.items.length)}</p>
                  {/if}
                </li>
              {/if}
            {/each}
          </ul>
        {/if}
      {/if}
    </div>
  </div>
</section>

<Dialog bind:open={revoking.open} title={tr('吊销令牌')}>
  <p>{tr('确定吊销「{0}」吗？使用它的 Agent 会立即失去访问权限，已发布的内容保留。', revoking.token?.name)}</p>
  {#if revoking.error}
    <p class="error-text" role="alert">{revoking.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (revoking.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={revoking.busy} onclick={revoke}>{revoking.busy ? tr('吊销中…') : tr('吊销')}</button>
  </div>
</Dialog>

<style>
  .page {
    display: flex;
    grid-column: span 2;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--surface);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 20px;
    border-bottom: 1px solid var(--border);
  }

  h1 {
    flex: 1;
    font-size: var(--font-size-body, 15px);
  }

  .drawer {
    display: none;
    margin-left: -8px;
    font-size: var(--font-size-body, 15px);
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .inner {
    max-width: 720px;
    margin: 0 auto;
    padding: 24px 32px 48px;
  }

  .intro {
    color: var(--muted);
  }

  h2 {
    margin: 28px 0 12px;
    font-size: var(--font-size-body, 14px);
  }

  .secret {
    margin-top: 20px;
    padding: 16px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--accent-soft);
  }

  .secret p {
    margin-bottom: 8px;
  }

  .copy {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
  }

  .copy code {
    flex: 1;
    min-width: 0;
    padding: 6px 10px;
    overflow-x: auto;
    border-radius: 6px;
    background: var(--surface);
    font: 12px var(--mono);
    white-space: nowrap;
  }

  .create {
    max-width: 420px;
  }

  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 0 0 14px;
    padding: 0;
    border: 0;
  }

  legend {
    margin-bottom: 4px;
    padding: 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  li.inactive .main {
    opacity: 0.6;
  }

  .main {
    flex: 1;
    min-width: 0;
  }

  .name {
    font-weight: 600;
  }

  .tag {
    margin-left: 6px;
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: var(--font-size-caption, 11px);
    font-weight: 400;
  }

  .detail {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .detail code {
    font-family: var(--mono);
  }

  li.calls {
    display: block;
    padding: 0 0 14px;
    border-top: 0;
    font-size: var(--font-size-secondary, 12px);
  }

  table {
    width: 100%;
    margin-bottom: 6px;
    border-collapse: collapse;
  }

  th,
  td {
    padding: 4px 8px 4px 0;
    border-bottom: 1px solid var(--border);
    text-align: left;
  }

  th {
    color: var(--muted);
    font-weight: 400;
  }

  td code {
    font-family: var(--mono);
  }

  td.failed {
    color: var(--danger);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  @media (max-width: 767px) {
    .page {
      grid-column: auto;
    }

    .inner {
      padding: 20px 16px 40px;
    }
  }
</style>
