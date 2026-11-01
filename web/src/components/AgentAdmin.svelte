<script>
  import Pencil from '@lucide/svelte/icons/pencil'
  import PlugZap from '@lucide/svelte/icons/plug-zap'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Ban from '@lucide/svelte/icons/ban'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  // The models the site offers its agents and to which groups, what each
  // group may use a day, and the agents people made public, for
  // administrators.
  import AdminToolbar from './AdminToolbar.svelte'
  import AgentAvatar from './AgentAvatar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { link, navigate } from '../lib/router.svelte.js'
  import { forums } from '../lib/feed.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let models = $state({ items: [], keysAllowed: true, loading: true, error: null })
  let publicAgents = $state({ items: [], loading: true, error: null })
  // The site's own agents, which administrators look after together.
  let siteAgents = $state({ items: [], loading: true, error: null })
  const siteColumns = [
    { key: 'name', label: 'Agent' },
    { key: 'forums', label: '分管版块' },
    { key: 'model', label: '模型' },
    { key: 'state', label: '状态', width: '72px' },
  ]
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? `#${id}`
  let testing = $state({})
  let editing = $state({ open: false, id: null, busy: false, error: '' })
  let form = $state({})
  let quotas = $state({ groups: [], rules: [], daily_tokens: 0, web_daily: 0, loading: true, error: null })
  let quotaEdit = $state({ open: false, row: null, tokens: '', web: '', busy: false, error: '' })

  const columns = [
    { key: 'name', label: '模型' },
    { key: 'url', label: '接口' },
    { key: 'groups', label: '谁能用' },
    { key: 'key', label: 'Key', width: '90px' },
    { key: 'window', label: '上下文', width: '90px', align: 'right' },
    { key: 'state', label: '状态', width: '72px' },
  ]
  const agentColumns = [
    { key: 'name', label: 'Agent' },
    { key: 'owner', label: '创建者' },
    { key: 'model', label: '模型' },
    { key: 'users', label: '聊过的人', width: '90px', align: 'right' },
    { key: 'state', label: '状态', width: '72px' },
  ]
  const quotaColumns = [
    { key: 'name', label: '角色、信任等级、用户组' },
    { key: 'members', label: '人数', width: '72px', align: 'right' },
    { key: 'tokens', label: '每人每天 tokens', align: 'right' },
    { key: 'web', label: '每人每天联网', align: 'right' },
  ]
  const groupName = (id) => quotas.groups.find((g) => g.id === id)?.name ?? `#${id}`
  const roleNames = { moderator: '版主', admin: '管理员' }
  const trustOptions = [{ value: '', label: '不按信任等级' }, ...[0, 1, 2, 3, 4].map((l) => ({ value: l, label: `${l} 级以上` }))]
  // Roles, then trust levels, then groups, in one table.
  const quotaRows = $derived([
    ...quotas.rules.map((q) => ({
      ...q,
      key: `${q.kind}:${q.ref}`,
      kindName: q.kind === 'role' ? '角色' : '信任等级',
      name: q.kind === 'role' ? roleNames[q.ref] : `${q.ref} 级`,
    })),
    ...quotas.groups.map((g) => ({ ...g, key: `group:${g.id}`, kind: 'group', kindName: '用户组', members: g.member_count })),
  ])
  // A quota: -1 is no limit, 0 none at all; a group's, role's or trust
  // level's own may be null, to follow the site's.
  const plainAmount = (v, unit) => (v < 0 ? '不限' : v === 0 ? '不给' : v.toLocaleString() + unit)
  const amount = (v, site, unit = '') =>
    v === null || v === undefined || v === '' ? `跟随站点（${plainAmount(site, unit)}）` : plainAmount(v, unit)

  const presets = [
    { name: 'DeepSeek', base_url: 'https://api.deepseek.com', model: 'deepseek-chat', context_window: 131072 },
    { name: '本机 Ollama', base_url: 'http://ollama:11434/v1', model: 'qwen3:4b', context_window: 32768 },
  ]

  async function loadModels() {
    models.loading = true
    try {
      const page = await api('GET', '/api/v1/admin/llm-models')
      models.items = page.items
      models.keysAllowed = page.keys_allowed
      models.error = null
    } catch (err) {
      models.error = err
    } finally {
      models.loading = false
    }
  }

  async function loadSiteAgents() {
    siteAgents.loading = true
    try {
      siteAgents.items = (await api('GET', '/api/v1/agents', { query: { scope: 'site' } })).items
      siteAgents.error = null
    } catch (err) {
      siteAgents.error = err
    } finally {
      siteAgents.loading = false
    }
  }

  async function loadAgents() {
    publicAgents.loading = true
    try {
      publicAgents.items = (await api('GET', '/api/v1/admin/agents')).items
      publicAgents.error = null
    } catch (err) {
      publicAgents.error = err
    } finally {
      publicAgents.loading = false
    }
  }
  async function loadQuotas() {
    quotas.loading = true
    try {
      Object.assign(quotas, await api('GET', '/api/v1/admin/agent-quotas'))
      quotas.error = null
    } catch (err) {
      quotas.error = err
    } finally {
      quotas.loading = false
    }
  }
  loadModels()
  loadQuotas()
  loadAgents()
  loadSiteAgents()

  function openQuota(row) {
    quotaEdit = { open: true, row, tokens: row.daily_tokens ?? '', web: row.web_daily ?? '', busy: false, error: '' }
  }

  // Empty follows the site's setting.
  const quotaValue = (v) => (v === '' || v === null || v === undefined ? null : Number(v))

  async function saveQuota(event) {
    event.preventDefault()
    quotaEdit.busy = true
    quotaEdit.error = ''
    try {
      const row = quotaEdit.row
      const body = { daily_tokens: quotaValue(quotaEdit.tokens), web_daily: quotaValue(quotaEdit.web) }
      if (row.kind === 'group') {
        const saved = await api('PUT', `/api/v1/admin/agent-quotas/groups/${row.id}`, { body })
        Object.assign(quotas.groups.find((g) => g.id === saved.id), saved)
      } else {
        const saved = await api('PUT', `/api/v1/admin/agent-quotas/${row.kind}/${row.ref}`, { body })
        Object.assign(quotas.rules.find((q) => q.kind === saved.kind && q.ref === saved.ref), saved)
      }
      quotaEdit.open = false
      toast('已保存')
    } catch (err) {
      quotaEdit.error = err.message
    } finally {
      quotaEdit.busy = false
    }
  }

  function open(model = null) {
    form = model
      ? { ...model, kind: model.kind ?? 'chat', api_key: '', group_ids: [...(model.group_ids ?? [])], roles: [...(model.roles ?? [])], min_trust: model.min_trust ?? '' }
      : { name: '', kind: 'chat', base_url: '', model: '', api_key: '', context_window: 65536, max_output: 4096, supports_tools: true, enabled: true, sort: 0, key_hint: '', group_ids: [], roles: [], min_trust: '' }
    editing = { open: true, id: model?.id ?? null, busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    editing.busy = true
    editing.error = ''
    const body = {
      name: form.name.trim(),
      base_url: form.base_url.trim(),
      model: form.model.trim(),
      kind: form.kind,
      context_window: Number(form.context_window) || 0,
      max_output: Number(form.max_output) || 0,
      supports_tools: form.supports_tools,
      enabled: form.enabled,
      sort: Number(form.sort) || 0,
      group_ids: form.group_ids,
      roles: form.roles,
    }
    if (form.min_trust !== '') body.min_trust = Number(form.min_trust)
    if (form.api_key.trim()) body.api_key = form.api_key.trim()
    try {
      if (editing.id) await api('PUT', `/api/v1/admin/llm-models/${editing.id}`, { body })
      else await api('POST', '/api/v1/admin/llm-models', { body })
      editing.open = false
      toast('已保存')
      loadModels()
    } catch (err) {
      editing.error = err.message
    } finally {
      editing.busy = false
    }
  }

  function toggleGroup(id, on) {
    form.group_ids = on ? [...form.group_ids, id] : form.group_ids.filter((g) => g !== id)
  }

  function toggleRole(role, on) {
    form.roles = on ? [...form.roles, role] : form.roles.filter((r) => r !== role)
  }

  const everyone = (m) => !m.group_ids?.length && !m.roles?.length && (m.min_trust === null || m.min_trust === undefined || m.min_trust === '')

  async function test(model) {
    testing[model.id] = '测试中…'
    try {
      const r = await api('POST', `/api/v1/admin/llm-models/${model.id}/test`)
      testing[model.id] = r.ok ? `✓ ${model.kind === 'image' ? r.message + ' · ' : ''}${(r.ms / 1000).toFixed(1)} 秒` : r.message
      toast(r.ok ? (model.kind === 'image' ? `「${model.name}」${r.message}` : `「${model.name}」可以正常回答`) : r.message)
    } catch (err) {
      testing[model.id] = err.message
    }
  }

  async function remove(model) {
    try {
      await api('DELETE', `/api/v1/admin/llm-models/${model.id}`)
      toast('已删除；有 Agent 在用的模型改为停用')
      loadModels()
    } catch (err) {
      toast(err.message)
    }
  }

  async function setDisabled(agent, disabled) {
    try {
      await api('PUT', `/api/v1/admin/agents/${agent.id}/disabled`, { body: { disabled } })
      agent.disabled = disabled
      toast(disabled ? '已停用' : '已恢复')
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<AdminToolbar
  title="模型"
  description="管理聊天和生图模型；聊天模型可用于托管 Agent。可以只开放给某些角色、某个信任等级以上或某些用户组的人，符合其中一条就能用；都不选的所有人都能用。"
  create="添加模型"
  oncreate={() => open()}
/>
{#if !models.keysAllowed}
  <p class="warn">站点没有配置 FANSBBS_SECRET_KEY，不能保存 API Key：只能添加不需要 Key 的模型（如本机 Ollama），用户也不能填自己的 Key。</p>
{/if}

<DataTable
  label="模型"
  {columns}
  rows={models.items}
  loading={models.loading}
  error={models.error}
  onretry={loadModels}
  empty="还没有模型。添加一个，用户才能用站点模型创建 Agent。"
  rowClass={(m) => (m.enabled ? '' : 'inactive')}
>
  {#snippet cell(m, key)}
    {#if key === 'name'}
      <div class="name">{m.name}</div>
      <code class="muted">{m.model}</code>
      {#if m.kind === 'image'}<span class="tag">生图</span>{:else if !m.supports_tools}<span class="tag">不用工具</span>{/if}
    {:else if key === 'url'}
      <code class="url">{m.base_url}</code>
      {#if testing[m.id]}<div class="muted small">{testing[m.id]}</div>{/if}
    {:else if key === 'groups'}
      {#if everyone(m)}
        <span class="muted">所有人</span>
      {:else}
        {#each m.roles ?? [] as role}<span class="tag group">{roleNames[role]}</span>{/each}
        {#if m.min_trust !== null && m.min_trust !== undefined}<span class="tag group">信任等级 {m.min_trust} 级以上</span>{/if}
        {#each m.group_ids as g}<span class="tag group">{groupName(g)}</span>{/each}
      {/if}
    {:else if key === 'key'}
      {m.key_hint || '无'}
    {:else if key === 'window'}
      {#if m.kind === 'image'}<span class="muted">—</span>{:else}{Math.round(m.context_window / 1024)}K{/if}
    {:else if key === 'state'}
      {#if m.enabled}启用{:else}<span class="tag">停用</span>{/if}
    {/if}
  {/snippet}
  {#snippet actions(m)}
    <button class="icon-btn row" aria-label="测试" title={m.kind === 'image' ? '检查渠道模型列表（不生成图片）' : '测试'} onclick={() => test(m)}><PlugZap size={16} /></button>
    <button class="icon-btn row" aria-label="编辑" title="编辑" onclick={() => open(m)}><Pencil size={16} /></button>
    <button class="icon-btn row danger" aria-label="删除" title="删除" onclick={() => remove(m)}><Trash2 size={16} /></button>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar
  title="按角色、信任等级和用户组的额度"
  description="角色、信任等级和用户组都可以有自己的每日额度，每个人各自计算。一个人符合几条（比如是版主，又在某个组里），按其中最多的算；都没有设置的，按「站点」设置里 Agent 一组的额度。用户自带 Key 的 Agent 不占模型额度。"
/>
<DataTable
  label="额度"
  columns={quotaColumns}
  rows={quotaRows}
  key={(row) => row.key}
  loading={quotas.loading}
  error={quotas.error}
  onretry={loadQuotas}
>
  {#snippet cell(g, key)}
    {#if key === 'name'}
      <span class="kind">{g.kindName}</span><span class="name">{g.name}</span>
    {:else if key === 'members'}
      {g.members}
    {:else if key === 'tokens'}
      <span class:muted={g.daily_tokens === null}>{amount(g.daily_tokens, quotas.daily_tokens)}</span>
    {:else if key === 'web'}
      <span class:muted={g.web_daily === null}>{amount(g.web_daily, quotas.web_daily, ' 次')}</span>
    {/if}
  {/snippet}
  {#snippet actions(g)}
    <button class="icon-btn row" aria-label="设置额度" title="设置额度" onclick={() => openQuota(g)}><Pencil size={16} /></button>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar
  title="站点 Agent"
  description="属于站点自己的 Agent：以「站务」的名义发帖，在分管的版块里有版主权限，所有管理员都能修改它、和它对话、确认它要做的事。"
  create="新建站点 Agent"
  oncreate={() => navigate('/agents/new-site')}
/>
<DataTable
  label="站点 Agent"
  columns={siteColumns}
  rows={siteAgents.items}
  loading={siteAgents.loading}
  error={siteAgents.error}
  onretry={loadSiteAgents}
  empty="还没有站点 Agent。管理员自己的 Agent 也可以在它的「⋯」菜单里转为站点 Agent。"
  rowClass={(a) => (a.disabled ? 'inactive' : '')}
>
  {#snippet cell(a, key)}
    {#if key === 'name'}
      <a class="agent" href="/agents/{a.id}" onclick={link}><AgentAvatar agent={a} size={24} />{a.name}</a>
      {#if a.description}<div class="muted small clip">{a.description}</div>{/if}
    {:else if key === 'forums'}
      {#if a.settings?.forum_ids?.length}{a.settings.forum_ids.map(forumName).join('、')}{:else}<span class="muted">没有</span>{/if}
    {:else if key === 'model'}
      {a.model_name}
    {:else if key === 'state'}
      {#if a.disabled}<span class="tag">已停用</span>{:else}正常{/if}
    {/if}
  {/snippet}
  {#snippet actions(a)}
    <a class="icon-btn row" href="/agents/{a.id}/edit" aria-label="编辑" title="编辑" onclick={link}><Pencil size={16} /></a>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar title="公开的 Agent" description="用户公开给所有人聊天的 Agent。停用后谁都不能和它聊天，它也不再出现在「发现」里。" />
<DataTable
  label="公开的 Agent"
  columns={agentColumns}
  rows={publicAgents.items}
  loading={publicAgents.loading}
  error={publicAgents.error}
  onretry={loadAgents}
  empty="还没有公开的 Agent。"
  rowClass={(a) => (a.disabled ? 'inactive' : '')}
>
  {#snippet cell(a, key)}
    {#if key === 'name'}
      <a class="agent" href="/agents/{a.id}" onclick={link}><AgentAvatar agent={a} size={24} />{a.name}</a>
      {#if a.description}<div class="muted small clip">{a.description}</div>{/if}
    {:else if key === 'owner'}
      {a.owner.display_name} <span class="muted">@{a.owner.username}</span>
    {:else if key === 'model'}
      {a.model_name}
    {:else if key === 'users'}
      {a.chat_users}
    {:else if key === 'state'}
      {#if a.disabled}<span class="tag">已停用</span>{:else}正常{/if}
    {/if}
  {/snippet}
  {#snippet actions(a)}
    {#if a.disabled}
      <button class="icon-btn row" aria-label="恢复" title="恢复" onclick={() => setDisabled(a, false)}><RotateCcw size={16} /></button>
    {:else}
      <button class="icon-btn row danger" aria-label="停用" title="停用" onclick={() => setDisabled(a, true)}><Ban size={16} /></button>
    {/if}
  {/snippet}
</DataTable>

<Dialog bind:open={editing.open} title={editing.id ? '编辑模型' : '添加模型'} wide>
  <form class="model" onsubmit={save}>
    {#if !editing.id && form.kind === 'chat'}
      <div class="presets">
        {#each presets as p}
          <button type="button" class="btn small" onclick={() => Object.assign(form, p)}>{p.name}</button>
        {/each}
      </div>
    {/if}
    <label><span>显示名称</span><input class="input" required maxlength="64" placeholder="DeepSeek V4 Flash" bind:value={form.name} /></label>
    <label><span>模型名</span><input class="input" required maxlength="100" placeholder="deepseek-chat" bind:value={form.model} /></label>
    <label class="wide"><span>模型类型</span><Select
      label="模型类型"
      bind:value={form.kind}
      options={[{ value: 'chat', label: '聊天' }, { value: 'image', label: '生图' }]}
      onchange={(kind) => {
        if (kind === 'chat') {
          form.context_window ||= 65536
          form.max_output ||= 4096
          form.supports_tools = true
        }
      }}
    /></label>
    <label class="wide"><span>接口地址（到 /v1 为止）</span><input class="input" required maxlength="300" placeholder="https://api.deepseek.com" bind:value={form.base_url} /></label>
    <label class="wide">
      <span>API Key</span>
      <input class="input" type="password" autocomplete="off" maxlength="300" disabled={!models.keysAllowed} placeholder={form.key_hint ? `已保存 ${form.key_hint}，留空不变` : '不需要 Key 的留空'} bind:value={form.api_key} />
    </label>
    {#if form.kind === 'chat'}
      <label><span>上下文长度（tokens）</span><input class="input" type="number" min="1024" bind:value={form.context_window} /></label>
      <label><span>单次最多输出（tokens）</span><input class="input" type="number" min="256" bind:value={form.max_output} /></label>
    {/if}
    <label><span>排序</span><input class="input" type="number" bind:value={form.sort} /></label>
    <fieldset class="wide groups">
      <legend>谁能用</legend>
      <div class="who">
        <span class="label">角色</span>
        <div class="checks">
          {#each Object.entries(roleNames) as [role, name] (role)}
            <label class="check"><input type="checkbox" checked={form.roles?.includes(role)} onchange={(e) => toggleRole(role, e.currentTarget.checked)} />{name}</label>
          {/each}
        </div>
        <span class="label">信任等级</span>
        <div class="trust"><Select label="信任等级" bind:value={form.min_trust} options={trustOptions} /></div>
        <span class="label">用户组</span>
        {#if quotas.groups.length}
          <div class="checks">
            {#each quotas.groups as g (g.id)}
              <label class="check"><input type="checkbox" checked={form.group_ids?.includes(g.id)} onchange={(e) => toggleGroup(g.id, e.currentTarget.checked)} />{g.name}</label>
            {/each}
          </div>
        {:else}
          <span class="muted small">还没有用户组</span>
        {/if}
      </div>
      <p class="muted small">{everyone(form) ? '都不选，所有人都能用。' : '符合其中任何一条的人都能选用这个模型，其他人看不到它。'}</p>
    </fieldset>
    <div class="checks">
      {#if form.kind === 'chat'}<label class="check"><input type="checkbox" bind:checked={form.supports_tools} />支持工具调用</label>{/if}
      <label class="check"><input type="checkbox" bind:checked={form.enabled} />启用</label>
    </div>
    {#if editing.error}<p class="error-text wide">{editing.error}</p>{/if}
    <div class="actions wide">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>取消</button>
      <button class="btn primary" disabled={editing.busy}>保存</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={quotaEdit.open} title={`${quotaEdit.row?.kindName ?? ''}「${quotaEdit.row?.name ?? ''}」的额度`}>
  <form class="model" onsubmit={saveQuota}>
    {#snippet amountField(name, field, max, site, unit)}
      {@const v = quotaValue(quotaEdit[field])}
      <div class="wide amount">
        <label for="quota-{field}">{name}</label>
        <div class="amount-row">
          <input
            id="quota-{field}"
            class="input"
            type="number"
            min="-1"
            {max}
            placeholder={`跟随站点（${plainAmount(site, unit)}）`}
            value={v ?? ''}
            oninput={(e) => (quotaEdit[field] = e.currentTarget.value === '' ? '' : Number(e.currentTarget.value))}
          />
          <button type="button" class="btn small" class:on={v === null} onclick={() => (quotaEdit[field] = '')}>跟随站点</button>
          <button type="button" class="btn small" class:on={v !== null && v < 0} onclick={() => (quotaEdit[field] = -1)}>不限</button>
        </div>
        <p class="muted small">
          {v === null ? `跟随站点：${plainAmount(site, unit)}` : v < 0 ? '不限' : v === 0 ? '不给：只符合这一条的人不能用；还符合别的、给得更多的，按更多的算' : `每人每天 ${v.toLocaleString()}${unit}`}
        </p>
      </div>
    {/snippet}
    {@render amountField('每人每天的模型额度（tokens）', 'tokens', 1000000000, quotas.daily_tokens, '')}
    {@render amountField('每人每天的联网次数', 'web', 100000, quotas.web_daily, ' 次')}
    <p class="muted small wide">-1 不限，0 不给，留空跟随站点。</p>
    {#if quotaEdit.error}<p class="error-text wide">{quotaEdit.error}</p>{/if}
    <div class="actions wide">
      <button type="button" class="btn" onclick={() => (quotaEdit.open = false)}>取消</button>
      <button class="btn primary" disabled={quotaEdit.busy}>保存</button>
    </div>
  </form>
</Dialog>

<style>
  .warn {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
  }

  .gap {
    height: 36px;
  }

  .name {
    font-weight: 600;
  }

  .url {
    font-size: 12px;
    word-break: break-all;
  }

  .small {
    font-size: 12px;
  }

  .clip {
    max-width: 360px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: 11px;
  }

  .tag.group {
    margin-right: 4px;
    color: var(--text);
  }

  .groups {
    margin: 0;
    padding: 0;
    border: 0;
  }

  .groups legend {
    margin-bottom: 6px;
    font-size: 13px;
    font-weight: 600;
  }

  .groups .small {
    margin-top: 6px;
  }

  .who {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: center;
    gap: 8px 16px;
  }

  .who .label {
    color: var(--muted);
    font-size: 13px;
  }

  .trust {
    justify-self: start;
    min-width: 180px;
  }

  .amount > label {
    display: block;
    margin-bottom: 4px;
    font-size: 13px;
    font-weight: 600;
  }

  .amount-row {
    display: flex;
    gap: 8px;
  }

  .amount-row .input {
    flex: 1;
    min-width: 0;
  }

  .amount-row .btn.on {
    border-color: var(--accent);
    color: var(--accent);
  }

  .amount .small {
    margin-top: 4px;
  }

  .kind {
    margin-right: 8px;
    color: var(--muted);
    font-size: 12px;
  }

  .agent {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .model {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 16px;
  }

  .model label > span {
    display: block;
    margin-bottom: 4px;
    font-size: 13px;
    font-weight: 600;
  }

  .wide,
  .presets,
  .checks {
    grid-column: 1 / -1;
  }

  .presets,
  .checks {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 18px;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  @media (max-width: 600px) {
    .model {
      grid-template-columns: 1fr;
    }
  }
</style>
