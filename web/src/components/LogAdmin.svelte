<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The site's log: how the last span went against the one before, then its
  // events or its requests, filtered; a row opens with all that happened in
  // its request.
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { fullTime, relativeTime } from '../lib/time.js'
  import { eventNames, levelNames, eventLabel } from '../lib/logs.js'

  const spans = $derived([
    { value: '1h', label: tr('最近 1 小时') },
    { value: '24h', label: tr('最近 24 小时') },
    { value: '7d', label: tr('最近 7 天') },
    { value: '30d', label: tr('最近 30 天') },
  ])
  const views = $derived([
    { value: 'events', label: tr('事件') },
    { value: 'requests', label: tr('请求') },
  ])
  const categories = $derived([
    { value: '', label: tr('全部类别') },
    { value: 'auth', label: tr('登录与账号') },
    { value: 'security', label: tr('安全') },
    { value: 'content', label: tr('内容') },
    { value: 'moderation', label: tr('管理') },
    { value: 'system', label: tr('系统') },
  ])
  const levels = $derived([
    { value: '', label: tr('全部级别') },
    { value: 'warn', label: tr('警告及以上') },
    { value: 'error', label: tr('只看错误') },
  ])
  const statuses = $derived([
    { value: '', label: tr('全部状态') },
    { value: '4xx', label: '4xx' },
    { value: '5xx', label: '5xx' },
    { value: '401', label: tr('401 未登录') },
    { value: '403', label: tr('403 无权限') },
    { value: '404', label: tr('404 不存在') },
    { value: '429', label: tr('429 限流') },
  ])

  let span = $state('24h')
  let view = $state('events')
  let filter = $state({ category: '', level: '', event: '', status: '', ip: '', username: '', text: '' })
  let overview = $state({ data: null, error: null })
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0
  let detail = $state({ open: false, loading: false, error: null, request: null, events: [], event: null })

  const eventColumns = $derived([
    { key: 'time', label: tr('时间'), width: '110px' },
    { key: 'event', label: tr('事件'), width: '200px' },
    { key: 'who', label: tr('谁 / 来源'), width: '200px' },
    { key: 'what', label: tr('内容') },
  ])
  const requestColumns = $derived([
    { key: 'time', label: tr('时间'), width: '110px' },
    { key: 'request', label: tr('请求') },
    { key: 'status', label: tr('状态'), width: '90px', align: 'right' },
    { key: 'dur', label: tr('耗时'), width: '80px', align: 'right' },
    { key: 'who', label: tr('谁 / 来源'), width: '200px' },
  ])

  loadOverview()
  load(true)

  async function loadOverview() {
    try {
      overview.data = await api('GET', '/api/v1/admin/logs/overview', { query: { since: span } })
      overview.error = null
    } catch (err) {
      overview.error = err
    }
  }

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    const f = filter
    const query =
      view === 'events'
        ? { since: span, category: f.category, level: f.level, event: f.event, ip: f.ip.trim(), username: f.username.trim(), q: f.text.trim() }
        : { since: span, status: f.status, ip: f.ip.trim(), username: f.username.trim(), path: f.text.trim() }
    try {
      const page = await api('GET', `/api/v1/admin/logs/${view}`, { query: { ...query, cursor: list.cursor, limit: 50 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  function reload() {
    loadOverview()
    load(true)
  }

  // A card of the overview shows the rows it counts.
  function show(next) {
    view = next.view
    filter = { category: '', level: '', event: '', status: '', ip: '', username: '', text: '', ...next.filter }
    load(true)
  }

  async function open(row) {
    detail = { open: true, loading: !!row.request_id, error: null, request: null, events: [], event: view === 'events' ? row : null }
    if (!row.request_id) return
    try {
      const got = await api('GET', `/api/v1/admin/logs/requests/${encodeURIComponent(row.request_id)}`)
      detail.request = got.request ?? null
      detail.events = got.events
    } catch (err) {
      detail.error = err
    } finally {
      detail.loading = false
    }
  }

  const count = (name) => overview.data?.events.find((e) => e.event === name) ?? { count: 0, previous: 0 }
  const change = (now, before) => (before === now ? tr('与上一时段持平') : tr('上一时段 {0}', before))
  const cards = $derived.by(() => {
    const o = overview.data
    if (!o) return []
    const r = o.requests.now
    const p = o.requests.previous
    const failed = count('auth.login_failed')
    const probes = count('security.probe')
    const limited = count('security.rate_limited')
    const errors = (o.events ?? []).filter((e) => e.level === 'error').reduce((n, e) => n + e.count, 0)
    return [
      { n: r.count, what: tr('请求'), sub: change(r.count, p.count), to: { view: 'requests' } },
      { n: r.client_errors ?? 0, what: tr('4xx 回应'), sub: change(r.client_errors ?? 0, p.client_errors ?? 0), to: { view: 'requests', filter: { status: '4xx' } } },
      { n: r.server_errors ?? 0, what: tr('5xx 回应'), hot: (r.server_errors ?? 0) > 0, sub: change(r.server_errors ?? 0, p.server_errors ?? 0), to: { view: 'requests', filter: { status: '5xx' } } },
      { n: r.p95_ms ? `${r.p95_ms} ms` : '—', what: tr('p95 耗时'), sub: tr('最慢 {0} ms', r.max_ms ?? 0) },
      { n: failed.count, what: tr('登录失败'), hot: failed.count > 20, sub: change(failed.count, failed.previous), to: { view: 'events', filter: { event: 'auth.login_failed' } } },
      { n: probes.count, what: tr('扫描探测'), hot: probes.count > 0, sub: change(probes.count, probes.previous), to: { view: 'events', filter: { event: 'security.probe' } } },
      { n: limited.count, what: tr('触发限流'), sub: change(limited.count, limited.previous), to: { view: 'events', filter: { event: 'security.rate_limited' } } },
      { n: errors, what: tr('系统错误'), hot: errors > 0, to: { view: 'events', filter: { level: 'error' } } },
    ]
  })

  const detailEvents = () => (detail.events.length ? detail.events : detail.event ? [detail.event] : [])
  const who = (row) => [row.username, row.ip].filter(Boolean).join(' · ') || '—'
  const target = (e) => (e.target_kind ? `${e.target_kind}${e.target_id ? ' #' + e.target_id : ''}${e.target_label ? ' ' + e.target_label : ''}` : '')
  const attrsText = (attrs) =>
    Object.entries(attrs ?? {})
      .map(([k, v]) => `${k}=${typeof v === 'object' ? JSON.stringify(v) : v}`)
      .join('  ')
</script>

<AdminToolbar
  title={tr('日志')}
  description={tr('站点的事件（登录、拒绝、限流、扫描、内容拦截、管理操作、错误）和请求。事件保留 180 天，请求逐条保留 14 天，按分钟的统计保留 400 天，可在「站点」里调整。管理员的 Agent 令牌勾选 logs 权限后，可经 API 和 MCP 读取。')}
>
  <span class="pick"><Select label={tr('时段')} bind:value={span} options={spans} onchange={reload} /></span>
  <button class="btn small" onclick={reload}>{tr('刷新')}</button>
</AdminToolbar>

{#if overview.error}
  <p class="state">{overview.error.message}<button class="btn small" onclick={loadOverview}>{tr('重试')}</button></p>
{:else if overview.data}
  <div class="cards" aria-label={tr('概况')}>
    {#each cards as c (c.what)}
      {#if c.to}
        <button class="card" class:hot={c.hot} onclick={() => show(c.to)}>
          <span class="n">{c.n}</span><span class="what">{c.what}</span>{#if c.sub}<span class="sub">{c.sub}</span>{/if}
        </button>
      {:else}
        <div class="card">
          <span class="n">{c.n}</span><span class="what">{c.what}</span>{#if c.sub}<span class="sub">{c.sub}</span>{/if}
        </div>
      {/if}
    {/each}
  </div>
  {#if overview.data.failed_logins_by_ip?.length || overview.data.probes_by_ip?.length || overview.data.client_errors_by_ip?.length}
    <div class="standouts">
      {#each [[tr('登录失败最多的地址'), overview.data.failed_logins_by_ip, 'events', 'auth.login_failed'], [tr('扫描最多的地址'), overview.data.probes_by_ip, 'events', 'security.probe'], [tr('4xx 最多的地址'), overview.data.client_errors_by_ip, 'requests', '']] as [title, rows, v, ev] (title)}
        {#if rows?.length}
          <section>
            <h3>{title}</h3>
            <ol>
              {#each rows.slice(0, 5) as r (r.keys.ip)}
                <li>
                  <button class="link" onclick={() => show({ view: v, filter: { ip: r.keys.ip, event: ev, status: v === 'requests' ? '4xx' : '' } })}>{r.keys.ip || tr('未知')}</button>
                  <span class="muted">{r.count}</span>
                </li>
              {/each}
            </ol>
          </section>
        {/if}
      {/each}
    </div>
  {/if}
{/if}

<form
  class="filters"
  onsubmit={(event) => {
    event.preventDefault()
    load(true)
  }}
>
  <span class="pick"><Select label={tr('查看')} bind:value={view} options={views} onchange={() => load(true)} /></span>
  {#if view === 'events'}
    <span class="pick"><Select label={tr('类别')} bind:value={filter.category} options={categories} onchange={() => load(true)} /></span>
    <span class="pick"><Select label={tr('级别')} bind:value={filter.level} options={levels} onchange={() => load(true)} /></span>
    <span class="pick"><Select label={tr('事件')} bind:value={filter.event} options={[{ value: '', label: tr('全部事件') }, ...eventNames]} onchange={() => load(true)} /></span>
  {:else}
    <span class="pick"><Select label={tr('状态')} bind:value={filter.status} options={statuses} onchange={() => load(true)} /></span>
  {/if}
  <input class="input" bind:value={filter.ip} placeholder={tr('IP 或网段')} aria-label={tr('IP 或网段')} />
  <input class="input" bind:value={filter.username} placeholder={tr('用户名')} aria-label={tr('用户名')} />
  <input class="input" bind:value={filter.text} placeholder={view === 'events' ? tr('关键字') : tr('路径包含')} aria-label={view === 'events' ? tr('关键字') : tr('路径包含')} />
  <button class="btn small">{tr('筛选')}</button>
</form>

<DataTable
  label={view === 'events' ? tr('事件') : tr('请求')}
  columns={view === 'events' ? eventColumns : requestColumns}
  rows={list.items}
  key={(row) => (view === 'events' ? row.id : row.request_id)}
  loading={list.loading}
  error={list.error}
  onretry={() => load(false)}
  empty={view === 'events' ? tr('这段时间没有符合条件的事件。') : tr('这段时间没有符合条件的请求。')}
  more={!!list.cursor}
  onmore={() => load(false)}
  rowClass={(row) => (row.level === 'error' || row.status >= 500 ? 'bad' : row.level === 'warn' || row.status >= 400 ? 'warn' : '')}
>
  {#snippet cell(row, key)}
    {#if key === 'time'}
      <button class="link time" title={fullTime(row.ts)} onclick={() => open(row)}>{relativeTime(row.ts)}</button>
    {:else if key === 'event'}
      <span class="level {row.level}">{levelNames[row.level]}</span>
      <span class="name" title={row.event}>{eventLabel(row.event)}</span>
      {#if row.code}<code class="code">{row.code}</code>{/if}
    {:else if key === 'who'}
      <span class="who">{who(row)}</span>
    {:else if key === 'what'}
      {#if target(row)}<span class="target">{target(row)}</span>{/if}
      {#if row.message}<span class="message">{row.message}</span>{/if}
      {#if Object.keys(row.attrs ?? {}).length}<span class="attrs muted">{attrsText(row.attrs)}</span>{/if}
    {:else if key === 'request'}
      <button class="link req" onclick={() => open(row)}><b>{row.method}</b> {row.path}</button>
      <span class="muted route">{row.route}{row.agent ? ' · Agent' : ''}{row.cached ? tr('· 缓存') : ''}</span>
    {:else if key === 'status'}
      <span class:bad={row.status >= 500} class:warn={row.status >= 400 && row.status < 500}>{row.status}</span>
      {#if row.code}<span class="muted code-line">{row.code}</span>{/if}
    {:else if key === 'dur'}
      {row.dur_ms} ms
    {/if}
  {/snippet}
</DataTable>

<Dialog bind:open={detail.open} title={tr('日志详情')} wide>
  {#if detail.loading}
    <p class="muted" aria-busy="true">{tr('加载中…')}</p>
  {:else if detail.error}
    <p class="error-text">{detail.error.message}</p>
  {:else}
    {#if detail.request}
      {@const r = detail.request}
      <dl class="fields">
        <dt>{tr('请求 ID')}</dt><dd><code>{r.request_id}</code></dd>
        <dt>{tr('时间')}</dt><dd>{fullTime(r.ts)}</dd>
        <dt>{tr('请求')}</dt><dd><b>{r.method}</b> {r.path}</dd>
        <dt>{tr('路由')}</dt><dd>{r.route}{r.operation ? `（${r.operation}）` : ''}</dd>
        <dt>{tr('状态')}</dt><dd>{r.status}{r.code ? ` · ${r.code}` : ''} · {r.dur_ms} {tr('ms · 收')} {r.bytes_in} {tr('字节 / 发')} {r.bytes_out} {tr('字节')}</dd>
        <dt>{tr('来源')}</dt><dd>{r.ip || '—'}{r.forwarded ? `（X-Forwarded-For: ${r.forwarded}）` : ''}</dd>
        <dt>{tr('用户')}</dt><dd>{r.username || tr('未登录')}{r.agent ? tr('· Agent 令牌 #{0}', r.token_id) : ''}</dd>
        <dt>{tr('客户端')}</dt><dd class="ua">{r.user_agent || '—'}</dd>
      </dl>
    {:else if !detail.event}
      <p class="muted">{tr('这个请求没有逐条保留，或已过保留期。')}</p>
    {/if}
    {#if detailEvents().length}
      <h3 class="sub-head">{detail.request ? tr('这个请求中发生的事件') : tr('事件')}</h3>
      {#each detailEvents() as e (e.id)}
        <div class="event">
          <div>
            <span class="level {e.level}">{levelNames[e.level]}</span>
            <b>{eventLabel(e.event)}</b> <code>{e.event}</code>{#if e.code}<code class="code">{e.code}</code>{/if}
            <span class="muted">{fullTime(e.ts)}</span>
          </div>
          {#if e.message}<p>{e.message}</p>{/if}
          {#if target(e)}<p class="muted">{tr('对象：')}{target(e)}</p>{/if}
          {#if Object.keys(e.attrs ?? {}).length}<pre>{JSON.stringify(e.attrs, null, 2)}</pre>{/if}
        </div>
      {/each}
    {/if}
  {/if}
</Dialog>

<style>
  .state {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--muted);
    margin-bottom: 16px;
  }

  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 10px;
    margin-bottom: 16px;
  }

  .card {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 10px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
  }

  button.card {
    cursor: pointer;
  }

  button.card:hover {
    background: var(--subtle);
  }

  .card.hot {
    border-color: var(--accent);
  }

  .card .n {
    font-size: 22px;
    font-weight: 700;
  }

  .card.hot .n {
    color: var(--accent);
  }

  .card .what {
    font-size: var(--font-size-secondary, 13px);
  }

  .card .sub {
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
  }

  .standouts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 16px;
    margin-bottom: 18px;
  }

  .standouts h3,
  .sub-head {
    margin-bottom: 6px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 600;
  }

  .standouts ol {
    padding-left: 18px;
    font-size: var(--font-size-secondary, 13px);
  }

  .standouts li .muted {
    margin-left: 6px;
  }

  .pick {
    width: 150px;
  }

  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
  }

  .filters .input {
    width: 140px;
  }

  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .link:hover {
    text-decoration: underline;
  }

  .time {
    white-space: nowrap;
  }

  .req {
    overflow-wrap: anywhere;
  }

  .route,
  .code-line,
  .attrs {
    display: block;
    font-size: var(--font-size-caption, 11px);
    overflow-wrap: anywhere;
  }

  .level {
    display: inline-block;
    min-width: 2.5em;
    margin-right: 4px;
    padding: 0 4px;
    border-radius: 4px;
    background: var(--tint);
    font-size: var(--font-size-caption, 11px);
    text-align: center;
  }

  .level.warn {
    background: rgb(230 160 0 / 18%);
  }

  .level.error {
    background: rgb(220 40 40 / 18%);
    color: var(--danger);
  }

  .code {
    margin-left: 4px;
    font-size: var(--font-size-caption, 11px);
  }

  .target {
    display: block;
    overflow-wrap: anywhere;
  }

  .message {
    display: block;
    overflow-wrap: anywhere;
  }

  .who {
    overflow-wrap: anywhere;
  }

  .bad {
    color: var(--danger);
  }

  .warn {
    color: var(--warning);
  }

  .fields {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 4px 12px;
    margin-bottom: 14px;
    font-size: var(--font-size-secondary, 13px);
  }

  .fields dt {
    color: var(--muted);
  }

  .fields dd {
    overflow-wrap: anywhere;
  }

  .event {
    padding: 8px 0;
    border-top: 1px solid var(--border);
    font-size: var(--font-size-secondary, 13px);
  }

  .event p {
    margin-top: 4px;
    overflow-wrap: anywhere;
  }

  .event pre {
    margin-top: 6px;
    padding: 8px;
    overflow-x: auto;
    border-radius: 6px;
    background: var(--tint);
    font-size: var(--font-size-secondary, 12px);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
