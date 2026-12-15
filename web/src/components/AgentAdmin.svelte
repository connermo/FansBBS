<script>
  import { language, tr } from '../lib/i18n.svelte.js'
  import Pencil from '@lucide/svelte/icons/pencil'
  import PlugZap from '@lucide/svelte/icons/plug-zap'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Pause from '@lucide/svelte/icons/pause'
  import Play from '@lucide/svelte/icons/play'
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
  const providers = $derived([
    { value: 'deepseek', label: 'DeepSeek', baseURL: 'https://api.deepseek.com', docs: 'https://api-docs.deepseek.com/quick_start/agent_integrations/' },
    { value: 'kimi', label: tr('Kimi（月之暗面）'), baseURL: 'https://api.moonshot.cn/v1', docs: 'https://platform.kimi.com/docs/api/chat' },
    { value: 'bailian-cn', label: tr('阿里云百炼（北京）'), baseURL: 'https://dashscope.aliyuncs.com/compatible-mode/v1', docs: 'https://help.aliyun.com/en/model-studio/base-url', hint: tr('请选择与 API Key 一致的地域；工作空间专属地址可直接修改 Base URL。') },
    { value: 'bailian-intl', label: tr('阿里云百炼（新加坡）'), baseURL: 'https://dashscope-intl.aliyuncs.com/compatible-mode/v1', docs: 'https://help.aliyun.com/en/model-studio/base-url', hint: tr('请选择与 API Key 一致的地域；工作空间专属地址可直接修改 Base URL。') },
    { value: 'siliconflow', label: tr('硅基流动（中国）'), baseURL: 'https://api.siliconflow.cn/v1', docs: 'https://api-docs.siliconflow.cn/docs/userguide/quickstart' },
    { value: 'openrouter', label: 'OpenRouter', baseURL: 'https://openrouter.ai/api/v1', docs: 'https://openrouter.ai/developers' },
    { value: 'ollama', label: 'Ollama', baseURL: 'http://ollama:11434/v1', hint: tr('需先启动 Ollama，填写服务器可访问的地址；当前部署未默认启动 Ollama。') },
    { value: 'custom', label: tr('自定义（OpenAI 兼容）'), baseURL: '' },
  ])
  let provider = $state('deepseek')
  const currentProvider = $derived(providers.find((p) => p.value === provider))
  function chooseProvider(value) {
    if (importing.busy) return
    provider = value
    importing.base_url = providers.find((p) => p.value === value)?.baseURL ?? ''
    importing.api_key = ''
    importing.query = ''
    resetCatalog()
  }
  let importing = $state({ open: false, base_url: '', api_key: '', items: [], selected: [], query: '', busy: false, error: '', loaded: false, kind: 'chat', done: 0, context_window: '', max_output: 4096, supports_tools: true, enabled: true, sort: 0, group_ids: [], roles: ['admin'], min_trust: '', temperature: '', top_p: '' })
  const cleanBase = (url) => url.trim().replace(/\/+$/, '').replace(/\/(models|chat\/completions|images\/generations)$/, '')
  const imported = (id) => models.items.some((m) => cleanBase(m.base_url) === cleanBase(importing.base_url) && m.model === id)
  const visibleCatalog = $derived(importing.items.filter((m) => m.id.toLowerCase().includes(importing.query.toLowerCase())))
  function openImport() {
    if (importing.busy) { importing.open = true; return }
    provider = 'deepseek'
    importing = { open: true, base_url: providers[0].baseURL, api_key: '', items: [], selected: [], query: '', busy: false, error: '', loaded: false, kind: 'chat', done: 0, context_window: '', max_output: 4096, supports_tools: true, enabled: true, sort: 0, group_ids: [], roles: ['admin'], min_trust: '', temperature: '', top_p: '' }
  }
  function resetCatalog() {
    importing.items = []
    importing.selected = []
    importing.loaded = false
    importing.error = ''
  }
  async function discover(event) {
    event.preventDefault()
    importing.busy = true
    importing.error = ''
    importing.selected = []
    importing.loaded = false
    try {
      const result = await api('POST', '/api/v1/admin/llm-models/discover', { body: { base_url: cleanBase(importing.base_url), api_key: importing.api_key.trim() } })
      importing.items = result.items
      importing.loaded = true
    } catch (err) { importing.error = err.message }
    finally { importing.busy = false }
  }
  async function importModels(event) {
    event?.preventDefault()
    importing.busy = true
    importing.error = ''
    importing.done = 0
    const selected = [...importing.selected]
    const options = {
      temperature: importing.temperature === '' || importing.temperature == null ? null : Number(importing.temperature),
      top_p: importing.top_p === '' || importing.top_p == null ? null : Number(importing.top_p),
      kind: importing.kind, context_window: Number(importing.context_window) || 0,
      max_output: Number(importing.max_output) || 0, supports_tools: importing.supports_tools,
      enabled: importing.enabled, sort: Number(importing.sort) || 0,
      group_ids: [...importing.group_ids], roles: [...importing.roles],
      ...(importing.min_trust !== '' ? { min_trust: Number(importing.min_trust) } : {}),
    }
    try {
      const current = await api('GET', '/api/v1/admin/llm-models')
      models.items = current.items
      for (const id of selected) {
        if (imported(id)) {
          importing.selected = importing.selected.filter((m) => m !== id)
          continue
        }
        const catalogModel = importing.items.find((m) => m.id === id)
        const saved = await api('POST', '/api/v1/admin/llm-models', { body: {
          name: Array.from(id).slice(0, 64).join(''), model: id, base_url: cleanBase(importing.base_url),
          api_key: importing.api_key.trim(), ...options,
          context_window: options.context_window || catalogModel?.context_window || 0,
        } })
        models.items = [...models.items, saved]
        importing.selected = importing.selected.filter((m) => m !== id)
        importing.done++
      }
      toast(tr('已添加 {0} 个模型', importing.done))
      importing.open = false
      importing.api_key = ''
    } catch (err) {
      importing.error = tr('已添加 {0} 个，其余可重试：{1}', importing.done, err.message)
    } finally { importing.busy = false }
  }
  let publicAgents = $state({ items: [], loading: true, error: null })
  // The site's own agents, which administrators look after together.
  let siteAgents = $state({ items: [], loading: true, error: null })
  const siteColumns = $derived([
    { key: 'name', label: 'Agent' },
    { key: 'forums', label: tr('分管版块') },
    { key: 'model', label: tr('模型') },
    { key: 'state', label: tr('状态'), width: '72px' },
  ])
  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? `#${id}`
  let testing = $state({})
  let editing = $state({ open: false, id: null, busy: false, error: '' })
  let form = $state({})
  let quotas = $state({ groups: [], rules: [], daily_tokens: 0, web_daily: 0, loading: true, error: null })
  let quotaEdit = $state({ open: false, row: null, tokens: '', web: '', busy: false, error: '' })

  const columns = $derived([
    { key: 'name', label: tr('模型') },
    { key: 'url', label: tr('接口') },
    { key: 'groups', label: tr('谁能用') },
    { key: 'key', label: 'Key', width: '90px' },
    { key: 'window', label: tr('上下文'), width: '90px', align: 'right' },
    { key: 'state', label: tr('状态'), width: '72px' },
  ])
  const agentColumns = $derived([
    { key: 'name', label: 'Agent' },
    { key: 'owner', label: tr('创建者') },
    { key: 'model', label: tr('模型') },
    { key: 'users', label: tr('聊过的人'), width: '90px', align: 'right' },
    { key: 'state', label: tr('状态'), width: '72px' },
  ])
  const quotaColumns = $derived([
    { key: 'name', label: tr('角色、信任等级、用户组') },
    { key: 'members', label: tr('人数'), width: '72px', align: 'right' },
    { key: 'tokens', label: tr('每人每天 tokens'), align: 'right' },
    { key: 'web', label: tr('每人每天联网'), align: 'right' },
  ])
  const groupName = (id) => quotas.groups.find((g) => g.id === id)?.name ?? `#${id}`
  const roleNames = $derived({ moderator: tr('版主'), admin: tr('管理员') })
  const trustOptions = $derived([{ value: '', label: tr('不按信任等级') }, ...[0, 1, 2, 3, 4].map((l) => ({ value: l, label: tr('{0} 级以上', l) }))])
  // Roles, then trust levels, then groups, in one table.
  const quotaRows = $derived([
    ...quotas.rules.map((q) => ({
      ...q,
      key: `${q.kind}:${q.ref}`,
      kindName: q.kind === 'role' ? tr('角色') : tr('信任等级'),
      name: q.kind === 'role' ? roleNames[q.ref] : tr('{0} 级', q.ref),
    })),
    ...quotas.groups.map((g) => ({ ...g, key: `group:${g.id}`, kind: 'group', kindName: tr('用户组'), members: g.member_count })),
  ])
  // A quota: -1 is no limit, 0 none at all; a group's, role's or trust
  // level's own may be null, to follow the site's.
  const plainAmount = (v, unit) => (v < 0 ? tr('不限') : v === 0 ? tr('不给') : v.toLocaleString(language.locale) + unit)
  const amount = (v, site, unit = '') =>
    v === null || v === undefined || v === '' ? tr('跟随站点（{0}）', plainAmount(site, unit)) : plainAmount(v, unit)

  const presets = $derived([
    { name: 'DeepSeek', base_url: 'https://api.deepseek.com', model: 'deepseek-chat', context_window: 131072 },
    { name: tr('本机 Ollama'), base_url: 'http://ollama:11434/v1', model: 'qwen3:4b', context_window: 32768 },
  ])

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
      toast(tr('已保存'))
    } catch (err) {
      quotaEdit.error = err.message
    } finally {
      quotaEdit.busy = false
    }
  }

  function supportsOpenRouterRouting(config) {
    if (config.kind !== 'chat') return false
    try {
      const url = new URL(config.base_url.trim())
      return url.protocol === 'https:' && ['openrouter.ai', 'us.openrouter.ai', 'eu.openrouter.ai'].includes(url.hostname)
    } catch {
      return false
    }
  }

  function open(model = null) {
    form = model
      ? { ...model, kind: model.kind ?? 'chat', api_key: '', group_ids: [...(model.group_ids ?? [])], roles: [...(model.roles ?? [])], min_trust: model.min_trust ?? '', temperature: model.temperature ?? '', top_p: model.top_p ?? '' }
      : { name: '', kind: 'chat', base_url: '', model: '', api_key: '', context_window: 65536, max_output: 4096, supports_tools: true, enabled: true, sort: 0, key_hint: '', group_ids: [], roles: ['admin'], min_trust: '', temperature: '', top_p: '' }
    form.openrouter_endpoint = model?.openrouter_endpoint ?? ''
    form.openrouter_allow_fallbacks = model?.openrouter_allow_fallbacks ?? false
    editing = { open: true, id: model?.id ?? null, busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    editing.busy = true
    editing.error = ''
    const body = {
      temperature: form.temperature === '' || form.temperature == null ? null : Number(form.temperature),
      top_p: form.top_p === '' || form.top_p == null ? null : Number(form.top_p),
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
    if (supportsOpenRouterRouting(form)) {
      body.openrouter_endpoint = form.openrouter_endpoint.trim()
      body.openrouter_allow_fallbacks = !!body.openrouter_endpoint && form.openrouter_allow_fallbacks
    }
    if (form.api_key.trim()) body.api_key = form.api_key.trim()
    try {
      if (editing.id) await api('PUT', `/api/v1/admin/llm-models/${editing.id}`, { body })
      else await api('POST', '/api/v1/admin/llm-models', { body })
      editing.open = false
      toast(tr('已保存'))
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
    testing[model.id] = tr('测试中…')
    try {
      const r = await api('POST', `/api/v1/admin/llm-models/${model.id}/test`)
      testing[model.id] = r.ok ? tr('✓ {0}{1} 秒', model.kind === 'image' ? r.message + ' · ' : '', (r.ms / 1000).toFixed(1)) : r.message
      toast(r.ok ? (model.kind === 'image' ? `「${model.name}」${r.message}` : tr('「{0}」可以正常回答', model.name)) : r.message)
    } catch (err) {
      testing[model.id] = err.message
    }
  }

  let toggling = $state({})
  let deleting = $state({ open: false, model: null, busy: false, error: '' })

  async function toggleModel(model) {
    const enabled = !model.enabled
    toggling[model.id] = true
    try {
      await api('PUT', `/api/v1/admin/llm-models/${model.id}/enabled`, { body: { enabled } })
      model.enabled = enabled
      toast(enabled ? tr('已恢复') : tr('已停用'))
    } catch (err) {
      toast(err.message)
    } finally {
      delete toggling[model.id]
    }
  }

  async function removeModel() {
    deleting.busy = true
    deleting.error = ''
    try {
      await api('DELETE', `/api/v1/admin/llm-models/${deleting.model.id}`, { query: { permanent: true } })
      models.items = models.items.filter((m) => m.id !== deleting.model.id)
      deleting.open = false
      toast(tr('已删除'))
    } catch (err) {
      deleting.error = err.code === 'model_in_use' ? tr('已有 Agent 或对话使用此模型，无法删除') : err.message
    } finally {
      deleting.busy = false
    }
  }

  async function setDisabled(agent, disabled) {
    try {
      await api('PUT', `/api/v1/admin/agents/${agent.id}/disabled`, { body: { disabled } })
      agent.disabled = disabled
      toast(disabled ? tr('已停用') : tr('已恢复'))
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<AdminToolbar
  title={tr('模型')}
  description={tr('管理聊天和生图模型；聊天模型可用于托管 Agent。可以只开放给某些角色、某个信任等级以上或某些用户组的人，符合其中一条就能用；都不选的所有人都能用。')}
  create={tr('添加模型')}
  oncreate={openImport}
/>
{#if !models.keysAllowed}
  <p class="warn">{tr('站点没有配置 FANSBBS_SECRET_KEY，不能保存 API Key：只能添加不需要 Key 的模型（如本机 Ollama），用户也不能填自己的 Key。')}</p>
{/if}

<DataTable
  label={tr('模型')}
  {columns}
  rows={models.items}
  loading={models.loading}
  error={models.error}
  onretry={loadModels}
  empty={tr('还没有模型。添加一个，用户才能用站点模型创建 Agent。')}
  rowClass={(m) => (m.enabled ? '' : 'inactive')}
>
  {#snippet cell(m, key)}
    {#if key === 'name'}
      <div class="name">{m.name}</div>
      <code class="muted">{m.model}</code>
      {#if m.kind === 'image'}<span class="tag">{tr('生图')}</span>{:else if !m.supports_tools}<span class="tag">{tr('不用工具')}</span>{/if}
    {:else if key === 'url'}
      <code class="url">{m.base_url}</code>
      {#if testing[m.id]}<div class="muted small">{testing[m.id]}</div>{/if}
    {:else if key === 'groups'}
      {#if everyone(m)}
        <span class="muted">{tr('所有人')}</span>
      {:else}
        {#each m.roles ?? [] as role}<span class="tag group">{roleNames[role]}</span>{/each}
        {#if m.min_trust !== null && m.min_trust !== undefined}<span class="tag group">{tr('信任等级')} {m.min_trust} {tr('级以上')}</span>{/if}
        {#each m.group_ids as g}<span class="tag group">{groupName(g)}</span>{/each}
      {/if}
    {:else if key === 'key'}
      {m.key_hint || tr('无')}
    {:else if key === 'window'}
      {#if m.kind === 'image'}<span class="muted">—</span>{:else}{Math.round(m.context_window / 1024)}K{/if}
    {:else if key === 'state'}
      {#if m.enabled}{tr('启用')}{:else}<span class="tag">{tr('停用')}</span>{/if}
    {/if}
  {/snippet}
  {#snippet actions(m)}
    <button class="icon-btn row" aria-label={tr('测试')} title={m.kind === 'image' ? tr('检查渠道模型列表（不生成图片）') : tr('测试')} onclick={() => test(m)}><PlugZap size={16} /></button>
    <button class="icon-btn row" aria-label={tr('编辑')} title={tr('编辑')} onclick={() => open(m)}><Pencil size={16} /></button>
    <button class="icon-btn row" aria-label={m.enabled ? tr('停用') : tr('启用')} title={m.enabled ? tr('停用') : tr('启用')} disabled={toggling[m.id]} onclick={() => toggleModel(m)}>
      {#if m.enabled}<Pause size={16} />{:else}<Play size={16} />{/if}
    </button>
    <button class="icon-btn row danger" aria-label={tr('删除')} title={tr('删除')} disabled={deleting.busy || toggling[m.id]} onclick={() => deleting = { open: true, model: m, busy: false, error: '' }}><Trash2 size={16} /></button>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar
  title={tr('按角色、信任等级和用户组的额度')}
  description={tr('角色、信任等级和用户组都可以有自己的每日额度，每个人各自计算。一个人符合几条（比如是版主，又在某个组里），按其中最多的算；都没有设置的，按「站点」设置里 Agent 一组的额度。用户自带 Key 的 Agent 不占模型额度。')}
/>
<DataTable
  label={tr('额度')}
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
      <span class:muted={g.web_daily === null}>{amount(g.web_daily, quotas.web_daily, tr('次'))}</span>
    {/if}
  {/snippet}
  {#snippet actions(g)}
    <button class="icon-btn row" aria-label={tr('设置额度')} title={tr('设置额度')} onclick={() => openQuota(g)}><Pencil size={16} /></button>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar
  title={tr('站点 Agent')}
  description={tr('属于站点自己的 Agent：以「站务」的名义发帖，在分管的版块里有版主权限，所有管理员都能修改它、和它对话、确认它要做的事。')}
  create={tr('新建站点 Agent')}
  oncreate={() => navigate('/agents/new-site')}
/>
<DataTable
  label={tr('站点 Agent')}
  columns={siteColumns}
  rows={siteAgents.items}
  loading={siteAgents.loading}
  error={siteAgents.error}
  onretry={loadSiteAgents}
  empty={tr('还没有站点 Agent。管理员自己的 Agent 也可以在它的「⋯」菜单里转为站点 Agent。')}
  rowClass={(a) => (a.disabled ? 'inactive' : '')}
>
  {#snippet cell(a, key)}
    {#if key === 'name'}
      <a class="agent" href="/agents/{a.id}" onclick={link}><AgentAvatar agent={a} size={24} />{a.name}</a>
      {#if a.description}<div class="muted small clip">{a.description}</div>{/if}
    {:else if key === 'forums'}
      {#if a.settings?.forum_ids?.length}{a.settings.forum_ids.map(forumName).join('、')}{:else}<span class="muted">{tr('没有')}</span>{/if}
    {:else if key === 'model'}
      {a.model_name}
    {:else if key === 'state'}
      {#if a.disabled}<span class="tag">{tr('已停用')}</span>{:else}{tr('正常')}{/if}
    {/if}
  {/snippet}
  {#snippet actions(a)}
    <a class="icon-btn row" href="/agents/{a.id}/edit" aria-label={tr('编辑')} title={tr('编辑')} onclick={link}><Pencil size={16} /></a>
  {/snippet}
</DataTable>

<div class="gap"></div>
<AdminToolbar title={tr('公开的 Agent')} description={tr('用户公开给所有人聊天的 Agent。停用后谁都不能和它聊天，它也不再出现在「发现」里。')} />
<DataTable
  label={tr('公开的 Agent')}
  columns={agentColumns}
  rows={publicAgents.items}
  loading={publicAgents.loading}
  error={publicAgents.error}
  onretry={loadAgents}
  empty={tr('还没有公开的 Agent。')}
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
      {#if a.disabled}<span class="tag">{tr('已停用')}</span>{:else}{tr('正常')}{/if}
    {/if}
  {/snippet}
  {#snippet actions(a)}
    {#if a.disabled}
      <button class="icon-btn row" aria-label={tr('恢复')} title={tr('恢复')} onclick={() => setDisabled(a, false)}><RotateCcw size={16} /></button>
    {:else}
      <button class="icon-btn row danger" aria-label={tr('停用')} title={tr('停用')} onclick={() => setDisabled(a, true)}><Ban size={16} /></button>
    {/if}
  {/snippet}
</DataTable>

{#snippet advancedFields(config, busy = false, showRouting = false)}
  <details class="wide advanced">
    <summary>{tr('高级选项')}</summary>
    <fieldset class="model advanced-body" disabled={busy}>
    {#if config.kind === 'chat'}
      <label><span>{tr('Temperature（随机性）')}</span><input class="input" type="number" min="0" max="2" step="0.01" placeholder={tr('服务商默认')} bind:value={config.temperature} /></label>
      <label><span>{tr('Top P（采样范围）')}</span><input class="input" type="number" min="0" max="1" step="0.01" placeholder={tr('服务商默认')} bind:value={config.top_p} /></label>
      <p class="muted small wide">{tr('留空使用服务商默认值；建议只调整 Temperature 或 Top P 其中一项。部分模型只支持特定取值；Agent 单独设置的 Temperature 优先。')}</p>
      <label><span>{tr('上下文长度（tokens）')}</span><input class="input" type="number" min="1024" max="10000000" placeholder={tr('自动读取；未知时 65536')} bind:value={config.context_window} /></label>
      <p class="muted small wide">{tr('上下文长度用于历史压缩，不传给服务商。批量添加留空时优先采用模型列表返回的上限；未提供时回退到 65536 tokens，之后可手动调整。填写数值会覆盖自动读取结果。')}</p>
      <label><span>{tr('单次最多输出（tokens）')}</span><input class="input" type="number" min="256" max="1000000" bind:value={config.max_output} /></label>
      {#if showRouting && supportsOpenRouterRouting(config)}
        <label class="wide"><span>{tr('OpenRouter 推理端点')}</span><input class="input" maxlength="120" placeholder="inference-net/us" bind:value={config.openrouter_endpoint} /></label>
        <p class="muted small wide">{tr('填写 OpenRouter 端点标识，留空使用自动路由。')}</p>
        {#if config.openrouter_endpoint.trim()}
          <label class="check wide"><input type="checkbox" bind:checked={config.openrouter_allow_fallbacks} />{tr('允许回退到其他端点')}</label>
        {/if}
      {/if}
    {/if}
    <label><span>{tr('排序')}</span><input class="input" type="number" bind:value={config.sort} /></label>
    <fieldset class="wide groups">
      <legend>{tr('谁能用')}</legend>
      <div class="who">
        <span class="label">{tr('角色')}</span>
        <div class="checks">
          {#each Object.entries(roleNames) as [role, name] (role)}
            <label class="check"><input type="checkbox" checked={config.roles?.includes(role)} onchange={(e) => config.roles = e.currentTarget.checked ? [...config.roles, role] : config.roles.filter((r) => r !== role)} />{name}</label>
          {/each}
        </div>
        <span class="label">{tr('信任等级')}</span>
        <div class="trust"><Select disabled={busy} label={tr('信任等级')} bind:value={config.min_trust} options={trustOptions} /></div>
        <span class="label">{tr('用户组')}</span>
        {#if quotas.groups.length}
          <div class="checks">
            {#each quotas.groups as g (g.id)}
              <label class="check"><input type="checkbox" checked={config.group_ids?.includes(g.id)} onchange={(e) => config.group_ids = e.currentTarget.checked ? [...config.group_ids, g.id] : config.group_ids.filter((id) => id !== g.id)} />{g.name}</label>
            {/each}
          </div>
        {:else}
          <span class="muted small">{tr('还没有用户组')}</span>
        {/if}
      </div>
      <p class="muted small">{everyone(config) ? tr('都不选，所有人都能用。') : tr('符合其中任何一条的人都能选用这个模型，其他人看不到它。')}</p>
    </fieldset>
    <div class="checks">
      {#if config.kind === 'chat'}<label class="check"><input type="checkbox" bind:checked={config.supports_tools} />{tr('支持工具调用')}</label>{/if}
      <label class="check"><input type="checkbox" bind:checked={config.enabled} />{tr('启用')}</label>
    </div>
    </fieldset>
  </details>
{/snippet}

<Dialog bind:open={deleting.open} title={tr('删除模型')}>
  <p>{tr('永久删除模型「{0}」？', deleting.model?.name ?? '')}</p>
  {#if deleting.error}<p class="error" role="alert">{deleting.error}</p>{/if}
  <div class="actions">
    <button class="btn" disabled={deleting.busy} onclick={() => deleting.open = false}>{tr('取消')}</button>
    <button class="btn danger" disabled={deleting.busy} onclick={removeModel}>{tr('确认删除')}</button>
  </div>
</Dialog>

<Dialog bind:open={importing.open} title={tr('添加模型')} wide>
  <form class="model" onsubmit={discover}>
    <label class="wide"><span>{tr('供应商')}</span><Select label={tr('模型供应商')} bind:value={provider} options={providers} onchange={chooseProvider} disabled={importing.busy} /></label>
    <p class="muted small wide">{tr('选择供应商后填写 API Key，即可读取模型列表。')}{#if currentProvider?.docs}{' '}<a href={currentProvider.docs} target="_blank" rel="noopener noreferrer">{tr('官方文档')}</a>{/if}{#if currentProvider?.hint}<br />{currentProvider.hint}{/if}</p>
    <label class="wide"><span>Base URL</span><input class="input" required type="url" maxlength="300" placeholder="https://api.example.com/v1" bind:value={importing.base_url} oninput={() => { provider = 'custom'; resetCatalog() }} disabled={importing.busy} /></label>
    <label class="wide"><span>{tr('API Key（无需 Key 可留空）')}</span><input class="input" type="password" autocomplete="off" maxlength="300" bind:value={importing.api_key} oninput={resetCatalog} disabled={importing.busy || !models.keysAllowed} /></label>
    <div class="actions wide">
      <button type="button" class="btn" disabled={importing.busy} onclick={() => { const base = importing.base_url; const key = importing.api_key; importing.open = false; importing.api_key = ''; open(); form.base_url = base; form.api_key = key }}>{tr('手动添加单个模型')}</button>
      <button class="btn primary" disabled={importing.busy}>{importing.busy && !importing.loaded ? tr('正在读取…') : tr('读取模型列表')}</button>
    </div>
  </form>
  {#if importing.loaded}
    <form class="model catalog-options" onsubmit={importModels}>
      <label><span>{tr('批量添加为')}</span><Select disabled={importing.busy} label={tr('批量模型类型')} bind:value={importing.kind} options={[{ value: 'chat', label: tr('聊天模型') }, { value: 'image', label: tr('生图模型') }]} /></label>
      <label><span>{tr('搜索模型')}</span><input class="input" placeholder={tr('按模型名称筛选')} bind:value={importing.query} disabled={importing.busy} /></label>
      <p class="muted small wide">{tr('默认仅管理员可用，聊天模型启用工具调用；展开高级选项可统一调整这批模型的参数和权限。')}</p>
      <div class="actions wide">
        <button type="button" class="btn small" disabled={importing.busy} onclick={() => importing.selected = [...new Set([...importing.selected, ...visibleCatalog.filter((m) => !imported(m.id) && Array.from(m.id).length <= 100).map((m) => m.id)])]}>{tr('全选搜索结果')}</button>
        <button type="button" class="btn small" disabled={importing.busy} onclick={() => importing.selected = []}>{tr('清空选择')}</button>
        <span class="muted small">{tr('{0} 个，已选 {1} 个', importing.items.length, importing.selected.length)}</span>
      </div>
      <div class="catalog wide">
        {#each visibleCatalog as m (m.id)}
          <label class="check"><input type="checkbox" disabled={importing.busy || imported(m.id) || Array.from(m.id).length > 100} checked={importing.selected.includes(m.id)} onchange={(e) => importing.selected = e.currentTarget.checked ? [...importing.selected, m.id] : importing.selected.filter((id) => id !== m.id)} /><span>{m.id}{m.context_window ? tr('· 上下文 {0} tokens', m.context_window.toLocaleString(language.locale)) : tr('· 上下文未知（回退 65536）')}{imported(m.id) ? tr('（已添加）') : Array.from(m.id).length > 100 ? tr('（名称过长，请手动添加）') : ''}</span></label>
        {:else}
          <p class="muted">{importing.items.length ? tr('没有匹配的模型') : tr('服务商返回的模型列表为空，可使用手动添加。')}</p>
        {/each}
      </div>
      {@render advancedFields(importing, importing.busy)}
      <div class="actions wide"><button class="btn primary" disabled={importing.busy || !importing.selected.length}>{importing.busy ? tr('正在添加，已完成 {0} 个…', importing.done) : tr('添加选中的 {0} 个模型', importing.selected.length)}</button></div>
    </form>
  {/if}
  {#if importing.error}<p class="error-text" role="alert">{importing.error}</p>{/if}
</Dialog>

<Dialog bind:open={editing.open} title={editing.id ? tr('编辑模型') : tr('添加模型')} wide>
  <form class="model" onsubmit={save}>
    {#if !editing.id && form.kind === 'chat'}
      <div class="presets">
        {#each presets as p}
          <button type="button" class="btn small" onclick={() => Object.assign(form, p)}>{p.name}</button>
        {/each}
      </div>
    {/if}
    <label><span>{tr('显示名称')}</span><input class="input" required maxlength="64" placeholder="DeepSeek V4 Flash" bind:value={form.name} /></label>
    <label><span>{tr('模型名')}</span><input class="input" required maxlength="100" placeholder="deepseek-chat" bind:value={form.model} /></label>
    <label class="wide"><span>{tr('模型类型')}</span><Select
      label={tr('模型类型')}
      bind:value={form.kind}
      options={[{ value: 'chat', label: tr('聊天') }, { value: 'image', label: tr('生图') }]}
      onchange={(kind) => {
        if (kind === 'chat') {
          form.context_window ||= 65536
          form.max_output ||= 4096
          form.supports_tools = true
        }
      }}
    /></label>
    <label class="wide"><span>{tr('接口地址（到 /v1 为止）')}</span><input class="input" required maxlength="300" placeholder="https://api.deepseek.com" bind:value={form.base_url} /></label>
    <label class="wide">
      <span>API Key</span>
      <input class="input" type="password" autocomplete="off" maxlength="300" disabled={!models.keysAllowed} placeholder={form.key_hint ? tr('已保存 {0}，留空不变', form.key_hint) : tr('不需要 Key 的留空')} bind:value={form.api_key} />
    </label>
    {@render advancedFields(form, editing.busy, true)}
    {#if editing.error}<p class="error-text wide">{editing.error}</p>{/if}
    <div class="actions wide">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={editing.busy}>{tr('保存')}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={quotaEdit.open} title={tr('{0}「{1}」的额度', quotaEdit.row?.kindName ?? '', quotaEdit.row?.name ?? '')}>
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
            placeholder={tr('跟随站点（{0}）', plainAmount(site, unit))}
            value={v ?? ''}
            oninput={(e) => (quotaEdit[field] = e.currentTarget.value === '' ? '' : Number(e.currentTarget.value))}
          />
          <button type="button" class="btn small" class:on={v === null} onclick={() => (quotaEdit[field] = '')}>{tr('跟随站点')}</button>
          <button type="button" class="btn small" class:on={v !== null && v < 0} onclick={() => (quotaEdit[field] = -1)}>{tr('不限')}</button>
        </div>
        <p class="muted small">
          {v === null ? tr('跟随站点：{0}', plainAmount(site, unit)) : v < 0 ? tr('不限') : v === 0 ? tr('不给：只符合这一条的人不能用；还符合别的、给得更多的，按更多的算') : tr('每人每天 {0}{1}', v.toLocaleString(language.locale), unit)}
        </p>
      </div>
    {/snippet}
    {@render amountField(tr('每人每天的模型额度（tokens）'), 'tokens', 1000000000, quotas.daily_tokens, '')}
    {@render amountField(tr('每人每天的联网次数'), 'web', 100000, quotas.web_daily, tr('次'))}
    <p class="muted small wide">{tr('-1 不限，0 不给，留空跟随站点。')}</p>
    {#if quotaEdit.error}<p class="error-text wide">{quotaEdit.error}</p>{/if}
    <div class="actions wide">
      <button type="button" class="btn" onclick={() => (quotaEdit.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={quotaEdit.busy}>{tr('保存')}</button>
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
    font-size: var(--font-size-secondary, 13px);
  }

  .gap {
    height: 36px;
  }

  .name {
    font-weight: 600;
  }

  .url {
    font-size: var(--font-size-secondary, 12px);
    word-break: break-all;
  }

  .small {
    font-size: var(--font-size-secondary, 12px);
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
    font-size: var(--font-size-caption, 11px);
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
    font-size: var(--font-size-secondary, 13px);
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
    font-size: var(--font-size-secondary, 13px);
  }

  .trust {
    justify-self: start;
    min-width: 180px;
  }

  .amount > label {
    display: block;
    margin-bottom: 4px;
    font-size: var(--font-size-secondary, 13px);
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
    font-size: var(--font-size-secondary, 12px);
  }

  .agent {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .advanced summary { cursor: pointer; font-weight: 600; padding: 8px 0; }
  .advanced-body { border: 0; padding: 12px 0 0; margin: 0; min-width: 0; }

  .catalog-options { margin-top: 16px; }
  .catalog { max-height: 320px; overflow: auto; display: grid; gap: 8px; overflow-wrap: anywhere; }

  .model {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 16px;
  }

  .model label > span {
    display: block;
    margin-bottom: 4px;
    font-size: var(--font-size-secondary, 13px);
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
    font-size: var(--font-size-secondary, 13px);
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
