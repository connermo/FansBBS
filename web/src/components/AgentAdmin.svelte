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
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let models = $state({ items: [], keysAllowed: true, loading: true, error: null })
  let publicAgents = $state({ items: [], loading: true, error: null })
  let testing = $state({})
  let editing = $state({ open: false, id: null, busy: false, error: '' })
  let form = $state({})
  let quotas = $state({ groups: [], daily_tokens: 0, web_daily: 0, loading: true, error: null })
  let quotaEdit = $state({ open: false, group: null, tokens: '', web: '', busy: false, error: '' })

  const columns = [
    { key: 'name', label: '模型' },
    { key: 'url', label: '接口' },
    { key: 'groups', label: '可用的组' },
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
    { key: 'name', label: '用户组' },
    { key: 'members', label: '人数', width: '72px', align: 'right' },
    { key: 'tokens', label: '每人每天 tokens', align: 'right' },
    { key: 'web', label: '每人每天联网', align: 'right' },
  ]
  const groupName = (id) => quotas.groups.find((g) => g.id === id)?.name ?? `#${id}`
  const amount = (v, site, unit = '') =>
    v === null || v === undefined ? `跟随站点（${site ? site.toLocaleString() + unit : '不限'}）` : v === 0 ? '不限' : v.toLocaleString() + unit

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

  function openQuota(group) {
    quotaEdit = { open: true, group, tokens: group.daily_tokens ?? '', web: group.web_daily ?? '', busy: false, error: '' }
  }

  // Empty follows the site's setting.
  const quotaValue = (v) => (v === '' || v === null || v === undefined ? null : Number(v))

  async function saveQuota(event) {
    event.preventDefault()
    quotaEdit.busy = true
    quotaEdit.error = ''
    try {
      const saved = await api('PUT', `/api/v1/admin/agent-quotas/${quotaEdit.group.id}`, {
        body: { daily_tokens: quotaValue(quotaEdit.tokens), web_daily: quotaValue(quotaEdit.web) },
      })
      Object.assign(quotas.groups.find((g) => g.id === saved.id), saved)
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
      ? { ...model, api_key: '', group_ids: [...(model.group_ids ?? [])] }
      : { name: '', base_url: '', model: '', api_key: '', context_window: 65536, max_output: 4096, supports_tools: true, enabled: true, sort: 0, key_hint: '', group_ids: [] }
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
      context_window: Number(form.context_window) || 0,
      max_output: Number(form.max_output) || 0,
      supports_tools: form.supports_tools,
      enabled: form.enabled,
      sort: Number(form.sort) || 0,
      group_ids: form.group_ids,
    }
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

  async function test(model) {
    testing[model.id] = '测试中…'
    try {
      const r = await api('POST', `/api/v1/admin/llm-models/${model.id}/test`)
      testing[model.id] = r.ok ? `✓ ${(r.ms / 1000).toFixed(1)} 秒` : r.message
      toast(r.ok ? `「${model.name}」可以正常回答` : r.message)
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
  description="托管 Agent 可以选用的模型，任何 OpenAI 兼容接口都可以。可以只开放给某些用户组；不选组的所有人都能用。"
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
      {#if !m.supports_tools}<span class="tag">不用工具</span>{/if}
    {:else if key === 'url'}
      <code class="url">{m.base_url}</code>
      {#if testing[m.id]}<div class="muted small">{testing[m.id]}</div>{/if}
    {:else if key === 'groups'}
      {#if m.group_ids?.length}
        {#each m.group_ids as g}<span class="tag group">{groupName(g)}</span>{/each}
      {:else}<span class="muted">所有人</span>{/if}
    {:else if key === 'key'}
      {m.key_hint || '无'}
    {:else if key === 'window'}
      {Math.round(m.context_window / 1024)}K
    {:else if key === 'state'}
      {#if m.enabled}启用{:else}<span class="tag">停用</span>{/if}
    {/if}
  {/snippet}
  {#snippet actions(m)}
    <button class="icon-btn row" aria-label="测试" title="测试" onclick={() => test(m)}><PlugZap size={16} /></button>
    <button class="icon-btn row" aria-label="编辑" title="编辑" onclick={() => open(m)}><Pencil size={16} /></button>
    <button class="icon-btn row danger" aria-label="删除" title="删除" onclick={() => remove(m)}><Trash2 size={16} /></button>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar
  title="按用户组的额度"
  description="用户组可以有自己的每日额度，组里每个人各自计算。一个人在几个组里，按其中最多的算；不在任何组、或所在的组都没有设置的，按「站点」设置里 Agent 一组的额度。用户自带 Key 的 Agent 不占模型额度。"
/>
<DataTable
  label="按用户组的额度"
  columns={quotaColumns}
  rows={quotas.groups}
  loading={quotas.loading}
  error={quotas.error}
  onretry={loadQuotas}
  empty="还没有用户组。在「群组」页建好组，就可以按组分配额度。"
>
  {#snippet cell(g, key)}
    {#if key === 'name'}
      <div class="name">{g.name}</div>
    {:else if key === 'members'}
      {g.member_count}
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
    {#if !editing.id}
      <div class="presets">
        {#each presets as p}
          <button type="button" class="btn small" onclick={() => Object.assign(form, p)}>{p.name}</button>
        {/each}
      </div>
    {/if}
    <label><span>显示名称</span><input class="input" required maxlength="64" placeholder="DeepSeek V4 Flash" bind:value={form.name} /></label>
    <label><span>模型名</span><input class="input" required maxlength="100" placeholder="deepseek-chat" bind:value={form.model} /></label>
    <label class="wide"><span>接口地址（到 /v1 为止）</span><input class="input" required maxlength="300" placeholder="https://api.deepseek.com" bind:value={form.base_url} /></label>
    <label class="wide">
      <span>API Key</span>
      <input class="input" type="password" autocomplete="off" maxlength="300" disabled={!models.keysAllowed} placeholder={form.key_hint ? `已保存 ${form.key_hint}，留空不变` : '不需要 Key 的留空'} bind:value={form.api_key} />
    </label>
    <label><span>上下文长度（tokens）</span><input class="input" type="number" min="1024" bind:value={form.context_window} /></label>
    <label><span>单次最多输出（tokens）</span><input class="input" type="number" min="256" bind:value={form.max_output} /></label>
    <label><span>排序</span><input class="input" type="number" bind:value={form.sort} /></label>
    <fieldset class="wide groups">
      <legend>可用的用户组</legend>
      {#if quotas.groups.length}
        <div class="checks">
          {#each quotas.groups as g (g.id)}
            <label class="check"><input type="checkbox" checked={form.group_ids?.includes(g.id)} onchange={(e) => toggleGroup(g.id, e.currentTarget.checked)} />{g.name}</label>
          {/each}
        </div>
        <p class="muted small">{form.group_ids?.length ? '只有这些组的成员能选用这个模型。' : '不选组，所有人都能用。'}</p>
      {:else}
        <p class="muted small">还没有用户组，所有人都能用。</p>
      {/if}
    </fieldset>
    <div class="checks">
      <label class="check"><input type="checkbox" bind:checked={form.supports_tools} />支持工具调用</label>
      <label class="check"><input type="checkbox" bind:checked={form.enabled} />启用</label>
    </div>
    {#if editing.error}<p class="error-text wide">{editing.error}</p>{/if}
    <div class="actions wide">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>取消</button>
      <button class="btn primary" disabled={editing.busy}>保存</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={quotaEdit.open} title={`「${quotaEdit.group?.name ?? ''}」的额度`}>
  <form class="model" onsubmit={saveQuota}>
    <label class="wide">
      <span>每人每天的模型额度（tokens）</span>
      <input class="input" type="number" min="0" max="1000000000" placeholder={`留空跟随站点（${quotas.daily_tokens ? quotas.daily_tokens.toLocaleString() : '不限'}）`} bind:value={quotaEdit.tokens} />
    </label>
    <label class="wide">
      <span>每人每天的联网次数</span>
      <input class="input" type="number" min="0" max="100000" placeholder={`留空跟随站点（${quotas.web_daily ? quotas.web_daily + ' 次' : '不限'}）`} bind:value={quotaEdit.web} />
    </label>
    <p class="muted small wide">留空跟随站点设置，填 0 不限。</p>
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
