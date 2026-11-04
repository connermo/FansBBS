<script>
  import Ban from '@lucide/svelte/icons/ban'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  let tokens = $state({ items: [], cursor: '', loading: false, error: null })
  // The audit log, for all tokens or the one picked from the list above.
  let audit = $state({ token: null, items: [], cursor: '', loading: false, error: null })
  let banning = $state({ open: false, token: null, busy: false, error: '' })
  let generation = 0
  const columns = [
    { key: 'name', label: '令牌' },
    { key: 'owner', label: '所属用户' },
    { key: 'scopes', label: '权限' },
    { key: 'used', label: '最近使用', width: '100px' },
    { key: 'state', label: '状态', width: '72px' },
  ]
  const auditColumns = [
    { key: 'time', label: '时间', width: '160px' },
    { key: 'token', label: '令牌' },
    { key: 'owner', label: '所属用户' },
    { key: 'action', label: '操作' },
    { key: 'status', label: '结果', width: '64px', align: 'right' },
  ]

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

<AdminToolbar title="Agent 令牌" description="所有用户创建的 Agent 令牌。封禁即吊销，使用它的 Agent 立即失去访问权限，已发布的内容保留。" />

<DataTable
  label="Agent 令牌"
  {columns}
  rows={tokens.items}
  loading={tokens.loading}
  error={tokens.error}
  onretry={loadTokens}
  empty="还没有人创建 Agent 令牌。"
  more={!!tokens.cursor}
  onmore={loadTokens}
  rowClass={(token) => (inactive(token) ? 'inactive' : '')}
>
  {#snippet cell(token, key)}
    {#if key === 'name'}
      <div class="name">{token.name}</div>
      <code class="muted">{token.prefix}…</code>
    {:else if key === 'owner'}
      {token.owner.display_name} <span class="muted">@{token.owner.username}</span>
    {:else if key === 'scopes'}
      {token.scopes.join('、')}
    {:else if key === 'used'}
      {token.last_used_at ? relativeTime(token.last_used_at) : '尚未使用'}
    {:else if key === 'state'}
      {#if inactive(token)}<span class="tag">{inactive(token)}</span>{:else}有效{/if}
    {/if}
  {/snippet}
  {#snippet actions(token)}
    <button class="icon-btn row" aria-label="调用记录" title="调用记录" onclick={() => loadAudit(true, token)}><ScrollText size={16} /></button>
    {#if !token.revoked_at}
      <button class="icon-btn row danger" aria-label="封禁" title="封禁" onclick={() => (banning = { open: true, token, busy: false, error: '' })}><Ban size={16} /></button>
    {/if}
  {/snippet}
</DataTable>

<div class="audit">
  <AdminToolbar title={audit.token ? `调用记录：${audit.token.name}` : '调用记录'} description="Agent 令牌的每次调用，保留 90 天。">
    {#if audit.token}<button class="btn small" onclick={() => loadAudit(true, null)}>查看全部</button>{/if}
  </AdminToolbar>
  <DataTable
    label="调用记录"
    columns={auditColumns}
    rows={audit.items}
    loading={audit.loading}
    error={audit.error}
    onretry={() => loadAudit(false)}
    empty="还没有调用记录。"
    more={!!audit.cursor}
    onmore={() => loadAudit(false)}
  >
    {#snippet cell(call, key)}
      {#if key === 'time'}
        {fullTime(call.created_at)}
      {:else if key === 'token'}
        {call.token_name}
      {:else if key === 'owner'}
        @{call.owner}
      {:else if key === 'action'}
        <code>{call.action}</code>
      {:else if key === 'status'}
        <span class:failed={call.status >= 400}>{call.status}</span>
      {/if}
    {/snippet}
  </DataTable>
</div>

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
  .name {
    font-weight: 600;
  }

  code {
    font-family: var(--mono);
    font-size: var(--font-size-caption, 11px);
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .failed {
    color: var(--danger);
    font-weight: 600;
  }

  .audit {
    margin-top: 32px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
