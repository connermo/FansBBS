<script>
  import BadgeMinus from '@lucide/svelte/icons/badge-minus'
  import BadgePlus from '@lucide/svelte/icons/badge-plus'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash from '@lucide/svelte/icons/trash'
  import Award from '@lucide/svelte/icons/award'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import UserPicker from './UserPicker.svelte'
  import { api } from '../lib/api.js'
  import { toast } from '../lib/ui.svelte.js'

  const tiers = [
    { value: 'gold', label: '金' },
    { value: 'silver', label: '银' },
    { value: 'bronze', label: '铜' },
  ]
  const rules = [
    { value: '', label: '只能手动授予' },
    { value: 'posts', label: '发帖数达到' },
    { value: 'replies', label: '回复数达到' },
    { value: 'likes_received', label: '获赞数达到' },
    { value: 'days', label: '注册天数达到' },
  ]
  const ruleText = (b) => (b.rule ? `${rules.find((r) => r.value === b.rule)?.label} ${b.threshold}` : '手动授予')

  let badges = $state({ items: [], loading: true, error: null })
  const columns = [
    { key: 'name', label: '勋章' },
    { key: 'rule', label: '授予方式', width: '200px' },
    { key: 'count', label: '获得人数', width: '88px', align: 'right' },
  ]
  // The badge being made or changed; id is null for a new one.
  let editing = $state({ open: false, id: null, name: '', description: '', tier: 'bronze', rule: '', threshold: 1, enabled: true, busy: false, error: '' })
  let granting = $state({ open: false, badge: null, username: '', reason: '', revoke: false, busy: false, error: '' })
  let removing = $state({ open: false, badge: null, busy: false })

  async function load() {
    try {
      badges.items = (await api('GET', '/api/v1/badges')).items
      badges.error = null
    } catch (err) {
      badges.error = err
    } finally {
      badges.loading = false
    }
  }
  load()

  function edit(b = null) {
    editing = b
      ? { open: true, id: b.id, name: b.name, description: b.description, tier: b.tier, rule: b.rule, threshold: b.threshold, enabled: b.enabled, busy: false, error: '' }
      : { open: true, id: null, name: '', description: '', tier: 'bronze', rule: '', threshold: 1, enabled: true, busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    editing.busy = true
    editing.error = ''
    const body = {
      name: editing.name.trim(),
      description: editing.description.trim(),
      tier: editing.tier,
      rule: editing.rule,
      threshold: Number(editing.threshold) || 0,
      enabled: editing.enabled,
    }
    try {
      if (editing.id) await api('PATCH', `/api/v1/badges/${editing.id}`, { body })
      else await api('POST', '/api/v1/badges', { body })
      editing.open = false
      toast('勋章已保存')
      load()
    } catch (err) {
      editing.error = err.status === 409 ? '已有同名的勋章' : err.message
    } finally {
      editing.busy = false
    }
  }

  async function grant(event) {
    event.preventDefault()
    granting.busy = true
    granting.error = ''
    const username = granting.username.trim().replace(/^@/, '')
    try {
      if (granting.revoke) {
        await api('DELETE', `/api/v1/badges/${granting.badge.id}/grants/${encodeURIComponent(username)}`)
      } else {
        await api('POST', `/api/v1/badges/${granting.badge.id}/grants`, { body: { username, reason: granting.reason.trim() } })
      }
      granting.open = false
      toast(granting.revoke ? '已收回勋章' : '已授予勋章')
      load()
    } catch (err) {
      granting.error = err.status === 422 || err.status === 404 ? (granting.revoke ? '这位用户没有这枚勋章' : `没有用户名为 ${username} 的用户`) : err.message
    } finally {
      granting.busy = false
    }
  }

  async function remove() {
    removing.busy = true
    try {
      await api('DELETE', `/api/v1/badges/${removing.badge.id}`)
      removing.open = false
      toast('勋章已删除')
      load()
    } catch (err) {
      toast(err.message)
    } finally {
      removing.busy = false
    }
  }
</script>

<AdminToolbar
  title="勋章"
  description="勋章分金、银、铜三级。设了规则的勋章由系统每隔几分钟自动授予达到门槛的用户；也可以手动授予或收回。获得的勋章显示在用户主页上。"
  create="新建勋章"
  oncreate={() => edit()}
/>

<DataTable label="勋章" {columns} rows={badges.items} loading={badges.loading} error={badges.error} onretry={load} empty="还没有勋章。">
  {#snippet cell(b, key)}
    {#if key === 'name'}
      <div class="named">
        <span class="medal {b.tier}" title="{tiers.find((t) => t.value === b.tier)?.label}牌"><Award size={15} /></span>
        <div>
          <div class="name">{b.name}</div>
          {#if b.description}<div class="muted desc">{b.description}</div>{/if}
        </div>
      </div>
    {:else if key === 'rule'}
      {ruleText(b)}{#if b.rule && !b.enabled}<span class="tag">已停用</span>{/if}
    {:else if key === 'count'}
      {b.grant_count}
    {/if}
  {/snippet}
  {#snippet actions(b)}
    <button class="icon-btn row" aria-label="授予" title="授予" onclick={() => (granting = { open: true, badge: b, username: '', reason: '', revoke: false, busy: false, error: '' })}><BadgePlus size={16} /></button>
    <button class="icon-btn row" aria-label="收回" title="收回" onclick={() => (granting = { open: true, badge: b, username: '', reason: '', revoke: true, busy: false, error: '' })}><BadgeMinus size={16} /></button>
    <button class="icon-btn row" aria-label="编辑" title="编辑" onclick={() => edit(b)}><Pencil size={16} /></button>
    <button class="icon-btn row danger" aria-label="删除" title="删除" onclick={() => (removing = { open: true, badge: b, busy: false })}><Trash size={16} /></button>
  {/snippet}
</DataTable>

<Dialog bind:open={editing.open} title={editing.id ? '编辑勋章' : '添加勋章'}>
  <form onsubmit={save}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={editing.name} required maxlength="30" />
    </label>
    <label class="field">
      <span>说明（显示在勋章上）</span>
      <input class="input" bind:value={editing.description} maxlength="200" />
    </label>
    <div class="field">
      <span>等级</span>
      <Select label="等级" bind:value={editing.tier} options={tiers} />
    </div>
    <div class="field">
      <span>自动授予</span>
      <Select label="自动授予规则" bind:value={editing.rule} options={rules} />
    </div>
    {#if editing.rule}
      <label class="field">
        <span>门槛</span>
        <input class="input narrow" type="number" min="0" step="1" bind:value={editing.threshold} required />
      </label>
      <label class="check"><input type="checkbox" bind:checked={editing.enabled} /> 启用自动授予</label>
    {/if}
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>取消</button>
      <button class="btn primary" disabled={editing.busy || !editing.name.trim()}>{editing.busy ? '保存中…' : '保存'}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={granting.open} title="{granting.revoke ? '收回' : '授予'}「{granting.badge?.name}」">
  <form onsubmit={grant}>
    <label class="field">
      <span>用户名</span>
      <UserPicker label="勋章的用户名" clear={false} bind:value={granting.username} />
    </label>
    {#if !granting.revoke}
      <label class="field">
        <span>理由（显示在对方主页，可留空）</span>
        <input class="input" bind:value={granting.reason} maxlength="200" />
      </label>
    {/if}
    {#if granting.error}
      <p class="error-text" role="alert">{granting.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (granting.open = false)}>取消</button>
      <button class="btn primary" disabled={granting.busy || !granting.username.trim()}>{granting.revoke ? '收回' : '授予'}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={removing.open} title="删除勋章">
  <p>删除「{removing.badge?.name}」后，所有人的这枚勋章都会一起消失。</p>
  <div class="actions">
    <button class="btn" onclick={() => (removing.open = false)}>取消</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>删除</button>
  </div>
</Dialog>

<style>
  .named {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .name {
    font-weight: 600;
  }

  .desc {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 11px);
  }

  .tag {
    margin-left: 6px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .medal {
    display: inline-flex;
    flex: none;
    padding: 6px;
    border-radius: 999px;
  }

  .medal.gold {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .medal.silver {
    background: var(--neutral-soft);
    color: var(--neutral);
  }

  .medal.bronze {
    background: var(--bronze-soft);
    color: var(--bronze);
  }

  .narrow {
    width: 140px;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--font-size-secondary, 13px);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
