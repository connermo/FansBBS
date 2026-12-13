<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import Search from '@lucide/svelte/icons/search'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import Wrench from '@lucide/svelte/icons/wrench'
  import AlarmClock from '@lucide/svelte/icons/alarm-clock'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import { api } from '../lib/api.js'
  import { byDay, costWords, sourceWords, statusTag } from '../lib/agentlogs.js'
  import { link } from '../lib/router.svelte.js'
  import { fullTime } from '../lib/time.js'
  import { untrack } from 'svelte'

  // What an agent did, for its owner to search: its answers, the tools it
  // called and its tasks' runs.
  let { agentId } = $props()
  const id = untrack(() => agentId)

  let agent = $state(null)
  let items = $state([])
  let next = $state('')
  let loading = $state(true)
  let loadError = $state(null)
  let q = $state('')
  let kind = $state('')
  let failed = $state(false)
  let generation = 0

  const kinds = $derived([
    ['', tr('全部')],
    ['answer', tr('回答')],
    ['tool', tr('工具')],
    ['task', tr('定时任务')],
  ])
  const icons = { answer: MessageSquare, tool: Wrench, task: AlarmClock }

  api('GET', `/api/v1/agents/${id}`)
    .then((a) => {
      if (!a.settings) throw Object.assign(new Error(tr('只能查看自己的 Agent 的日志')), { status: 403 })
      agent = a
    })
    .catch((err) => (loadError = err))

  async function load(more = false) {
    const mine = ++generation
    loading = true
    try {
      const page = await api('GET', `/api/v1/agents/${id}/logs`, {
        query: { q: q.trim() || undefined, kind: kind || undefined, failed: failed || undefined, cursor: more ? next : undefined, limit: 50 },
      })
      if (mine !== generation) return
      items = more ? [...items, ...page.items] : page.items
      next = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) loadError = err
    } finally {
      if (mine === generation) loading = false
    }
  }

  // Asked again as the filters change, a moment after typing stops.
  $effect(() => {
    q
    kind
    failed
    const timer = setTimeout(() => untrack(() => load()), 250)
    return () => clearTimeout(timer)
  })

  const groups = $derived(byDay(items))
  const time = (iso) => fullTime(iso).slice(11)
  const loadingIndicator = delayedLoading(() => loading && !items.length, () => `${agentId}:${q}:${kind}:${failed}`)
</script>

<div class="bar">
  <a class="icon-btn" href="/agents/{id}" aria-label={tr('关闭')} title={tr('关闭')} onclick={link}><X size={20} /></a>
  <strong>{agent ? tr('运行日志 · {0}', agent.name) : tr('运行日志')}</strong>
</div>

<div class="scroll">
  {#if loadError}
    <div class="state">
      <p>{loadError.status === 404 ? tr('这个 Agent 不存在。') : loadError.message}</p>
      <a class="btn plain" href="/agents" onclick={link}>{tr('返回')}</a>
    </div>
  {:else}
    <div class="content">
      <div class="filters">
        <label class="find">
          <Search size={14} />
          <input type="search" placeholder={tr('搜索做过的事、工具、出错原因')} aria-label={tr('搜索日志')} bind:value={q} />
        </label>
        <div class="row">
          <div class="seg" role="radiogroup" aria-label={tr('类型')}>
            {#each kinds as [v, label]}
              <button type="button" role="radio" aria-checked={kind === v} class:on={kind === v} onclick={() => (kind = v)}>{label}</button>
            {/each}
          </div>
          <label class="only"><input type="checkbox" bind:checked={failed} />{tr('只看出错')}</label>
        </div>
        <p class="muted note">{tr('保留 90 天。别人和它聊天时，这里只记下回答了谁、用了多少，不记他们说了什么、查了什么。')}</p>
      </div>

      {#if loading && !items.length}
        {#if loadingIndicator.visible}
          <div aria-busy="true" aria-label={tr('加载中')}>
            {#each [1, 2, 3, 4, 5] as _}<span class="skeleton line"></span>{/each}
          </div>
        {/if}
      {:else if !items.length}
        <div class="empty">
          <ScrollText size={28} />
          <p>{q.trim() || kind || failed ? tr('没有找到。') : tr('还没有记录。和它聊几句，或者让它跑一次定时任务，这里就会有了。')}</p>
        </div>
      {:else}
        {#each groups as group (group.key)}
          <h2>{group.label}</h2>
          <ol>
            {#each group.items as l (l.id)}
              {@const Icon = icons[l.kind] ?? Wrench}
              {@const tag = statusTag(l.status)}
              <li class:failed={tag?.tone === 'bad'}>
                <time datetime={l.ts} title={fullTime(l.ts)}>{time(l.ts)}</time>
                <span class="icon" aria-hidden="true"><Icon size={14} /></span>
                <div class="what">
                  <p>
                    <span class="summary">{l.summary}</span>
                    {#if sourceWords[l.source] && !(l.source === 'task' && l.kind === 'task')}<span class="tag">{sourceWords[l.source]}</span>{/if}
                    {#if tag}<span class="tag {tag.tone}">{tag.words}</span>{/if}
                  </p>
                  {#if l.error}<p class="error-text">{l.error}</p>{/if}
                  {#if l.kind === 'answer' && costWords(l.attrs)}<p class="muted cost">{costWords(l.attrs)}</p>{/if}
                  {#if l.url || l.chat_id}
                    <p class="links">
                      {#if l.url}<a href={l.url} onclick={link}>{tr('查看')}{l.url.includes('/p/') ? tr('帖子') : ''}</a>{/if}
                      {#if l.chat_id}<a href="/agents/{id}/c/{l.chat_id}" onclick={link}>{tr('打开对话')}</a>{/if}
                    </p>
                  {/if}
                </div>
              </li>
            {/each}
          </ol>
        {/each}
        {#if next}
          <div class="more"><button class="btn small" disabled={loading} onclick={() => load(true)}>{loading ? tr('加载中…') : tr('加载更多')}</button></div>
        {/if}
      {/if}
    </div>
  {/if}
</div>

<style>
  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 12px;
  }

  .bar strong {
    overflow: hidden;
    font-size: var(--font-size-body, 15px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content {
    max-width: 720px;
    margin: 0 auto;
    padding: 4px 40px 32px;
  }

  .state {
    padding: 48px 16px;
    text-align: center;
  }

  .filters {
    margin-bottom: 8px;
  }

  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    color: var(--muted);
  }

  .find:focus-within {
    border-color: var(--accent);
  }

  .find input {
    flex: 1;
    min-width: 0;
    padding: 8px 0;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-input, 13.5px);
  }

  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    margin-top: 10px;
  }

  .seg {
    display: inline-flex;
    padding: 3px;
    border-radius: 9px;
    background: var(--tint);
  }

  .seg button {
    padding: 4px 12px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: var(--font-size-secondary, 12.5px);
    cursor: pointer;
  }

  .seg button.on {
    background: var(--surface);
    box-shadow: 0 1px 3px rgb(0 0 0 / 12%);
    color: var(--text);
    font-weight: 600;
  }

  .only {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--font-size-secondary, 13px);
    cursor: pointer;
  }

  .only input {
    accent-color: var(--accent);
  }

  .note {
    margin-top: 10px;
    font-size: var(--font-size-secondary, 12px);
  }

  .skeleton.line {
    display: block;
    height: 44px;
    margin-top: 10px;
    border-radius: 10px;
  }

  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    padding: 48px 16px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13.5px);
    text-align: center;
  }

  h2 {
    margin: 20px 0 6px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    font-weight: 700;
  }

  ol {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
  }

  li {
    display: grid;
    grid-template-columns: 44px 18px 1fr;
    gap: 8px;
    padding: 10px 14px;
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.55;
  }

  li + li {
    border-top: 1px solid var(--border);
  }

  time {
    color: var(--muted);
    font-size: var(--font-size-label, 12px);
    font-variant-numeric: tabular-nums;
    line-height: 20px;
  }

  .icon {
    display: flex;
    height: 20px;
    align-items: center;
    color: var(--muted);
  }

  li.failed .icon {
    color: var(--danger);
  }

  .what {
    min-width: 0;
  }

  .summary {
    overflow-wrap: anywhere;
  }

  .tag {
    display: inline-block;
    margin-left: 6px;
    padding: 0 7px;
    border-radius: 999px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    line-height: 18px;
    vertical-align: 1px;
  }

  .tag.bad {
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--danger);
  }

  .tag.wait {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .error-text {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 12px);
    overflow-wrap: anywhere;
  }

  .cost {
    font-size: var(--font-size-secondary, 12px);
  }

  .links {
    display: flex;
    gap: 12px;
    margin-top: 2px;
    font-size: var(--font-size-secondary, 12px);
  }

  .links a {
    color: var(--accent);
    text-decoration: none;
  }

  .links a:hover {
    text-decoration: underline;
  }

  .more {
    margin-top: 14px;
    text-align: center;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 12px 32px;
    }

    li {
      grid-template-columns: 40px 16px 1fr;
      padding: 10px;
    }
  }
</style>
