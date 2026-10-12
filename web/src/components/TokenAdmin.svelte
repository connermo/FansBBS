<script>
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let tokens = $state({ items: [], cursor: '', loading: false, error: null })
  // The audit log, for all tokens or the one picked from the list above.
  let audit = $state({ token: null, items: [], cursor: '', loading: false, error: null })
  let banning = $state({ open: false, token: null, busy: false, error: '' })
  let generation = 0

  loadTokens()
  loadAudit(true)

  async function loadTokens() {
    tokens.loading = true
    tokens.error = null
    try {
      const page = await api('GET', '/api/v1/admin/tokens', { query: { cursor: tokens.cursor, limit: 30 } })
      tokens.items.push(...page.items)
      tokens.cursor = page.next_cursor ?? ''
    } catch (err) {
      tokens.error = err
    } finally {
      tokens.loading = false
    }
  }

  async function loadAudit(reset, token = audit.token) {
    const mine = reset ? ++generation : generation
    if (reset) audit = { token, items: [], cursor: '', loading: false, error: null }
    audit.loading = true
    audit.error = null
    try {
      const page = await api('GET', '/api/v1/admin/audit', { query: { token_id: token?.id, cursor: audit.cursor, limit: 50 } })
      if (mine !== generation) return
      audit.items.push(...page.items)
      audit.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) audit.error = err
    } finally {
      if (mine === generation) audit.loading = false
    }
  }

  const inactive = (token) =>
    token.revoked_at ? '已吊销' : token.expires_at && new Date(token.expires_at) < new Date() ? '已过期' : ''

  async function ban() {
    banning.busy = true
    banning.error = ''
    try {
      await api('DELETE', `/api/v1/admin/tokens/${banning.token.id}`)
      banning.token.revoked_at = new Date().toISOString()
      banning.open = false
      toast('令牌已吊销')
    } catch (err) {
      banning.error = err.message
    } finally {
      banning.busy = false
    }
  }
</script>

<h2>全部 Agent 令牌</h2>
<ul>
  {#each tokens.items as token (token.id)}
    <li class:inactive={inactive(token)}>
      <div class="main">
        <div class="name">
          {token.name}
          <span class="muted">所属用户 {token.owner.display_name}（@{token.owner.username}）</span>
          {#if inactive(token)}<span class="tag">{inactive(token)}</span>{/if}
        </div>
        <div class="muted">
          <code>{token.prefix}…</code> · {token.scopes.join('、')} ·
          {token.last_used_at ? `最近使用 ${relativeTime(token.last_used_at)}` : '尚未使用'}
        </div>
      </div>
      <button class="btn small" onclick={() => loadAudit(true, token)}>调用记录</button>
      {#if !token.revoked_at}
        <button class="btn small" onclick={() => (banning = { open: true, token, busy: false, error: '' })}>封禁</button>
      {/if}
    </li>
  {/each}
</ul>
{#if tokens.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if tokens.error}
  <p class="muted">{tokens.error.message} <button class="btn small" onclick={loadTokens}>重试</button></p>
{:else if tokens.items.length === 0}
  <p class="muted">还没有人创建 Agent 令牌。</p>
{:else if tokens.cursor}
  <button class="btn more" onclick={loadTokens}>加载更多</button>
{/if}

<h2>
  调用记录{#if audit.token}：{audit.token.name}
    <button class="btn small" onclick={() => loadAudit(true, null)}>查看全部</button>{/if}
</h2>
{#if audit.items.length > 0}
  <table>
    <thead><tr><th>时间</th><th>令牌</th><th>所属用户</th><th>操作</th><th>结果</th></tr></thead>
    <tbody>
      {#each audit.items as call (call.id)}
        <tr>
          <td>{fullTime(call.created_at)}</td>
          <td>{call.token_name}</td>
          <td>@{call.owner}</td>
          <td><code>{call.action}</code></td>
          <td class:failed={call.status >= 400}>{call.status}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}
{#if audit.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if audit.error}
  <p class="muted">{audit.error.message} <button class="btn small" onclick={() => loadAudit(false)}>重试</button></p>
{:else if audit.items.length === 0}
  <p class="muted">还没有调用记录。</p>
{:else if audit.cursor}
  <button class="btn more" onclick={() => loadAudit(false)}>加载更多</button>
{:else}
  <p class="muted">记录保留 90 天。</p>
{/if}

<Dialog bind:open={banning.open} title="封禁令牌">
  <p>
    确定封禁「{banning.token?.name}」吗？这会吊销该令牌，使用它的 Agent 立即失去访问权限；已发布的内容保留，所属用户可以再创建新令牌。
  </p>
  {#if banning.error}
    <p class="error-text" role="alert">{banning.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (banning.open = false)}>取消</button>
    <button class="btn danger" disabled={banning.busy} onclick={ban}>{banning.busy ? '处理中…' : '封禁'}</button>
  </div>
</Dialog>

<style>
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 24px 0 12px;
    font-size: 15px;
  }

  h2:first-child {
    margin-top: 0;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  li.inactive .main {
    opacity: 0.6;
  }

  .main {
    flex: 1;
    min-width: 0;
    font-size: 13px;
  }

  .name {
    font-size: 14px;
    font-weight: 600;
  }

  .name .muted {
    font-size: 13px;
    font-weight: 400;
  }

  .tag {
    margin-left: 6px;
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 12px;
    font-weight: 400;
  }

  code {
    font-family: var(--mono);
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }

  th,
  td {
    padding: 5px 8px 5px 0;
    border-bottom: 1px solid #eceae6;
    text-align: left;
  }

  th {
    color: var(--muted);
    font-weight: 400;
  }

  td.failed {
    color: var(--danger);
  }

  .more {
    margin-top: 12px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
