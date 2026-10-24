<script>
  import Pencil from '@lucide/svelte/icons/pencil'
  import PlugZap from '@lucide/svelte/icons/plug-zap'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Ban from '@lucide/svelte/icons/ban'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  // The models the site offers its agents, and the agents people made
  // public, for administrators.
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

  const columns = [
    { key: 'name', label: '模型' },
    { key: 'url', label: '接口' },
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
  loadModels()
  loadAgents()

  function open(model = null) {
    form = model
      ? { ...model, api_key: '' }
      : { name: '', base_url: '', model: '', api_key: '', context_window: 65536, max_output: 4096, supports_tools: true, enabled: true, sort: 0, key_hint: '' }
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
  description="托管 Agent 可以选用的模型，任何 OpenAI 兼容接口都可以。每人每天的额度和开关在「站点」设置的 Agent 一组里。"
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
