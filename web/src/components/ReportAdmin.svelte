<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Check from '@lucide/svelte/icons/check'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import X from '@lucide/svelte/icons/x'
  import { untrack } from 'svelte'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const statuses = $derived({ open: tr('待处理'), resolved: tr('已处理'), dismissed: tr('已驳回') })

  let status = $state('open')
  const columns = $derived([
    { key: 'content', label: tr('被举报的内容') },
    { key: 'reason', label: tr('原因'), width: '200px' },
    { key: 'reporter', label: tr('举报人'), width: '100px' },
    { key: 'time', label: tr('时间'), width: '90px' },
    { key: 'status', label: tr('状态'), width: '72px' },
  ])
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0

  $effect(() => {
    status
    // load reads the list it is filling, which must not re-trigger this.
    untrack(() => load(true))
  })

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/reports', { query: { status, cursor: list.cursor, limit: 30 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  async function close(report, to) {
    try {
      const saved = await api('PATCH', `/api/v1/reports/${report.id}`, { body: { status: to } })
      // A report that no longer matches the filter leaves the list.
      if (status === 'all') list.items[list.items.findIndex((r) => r.id === saved.id)] = saved
      else list.items = list.items.filter((r) => r.id !== saved.id)
      toast(statuses[to])
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<AdminToolbar title={tr('举报|admin')} description={tr('关闭举报不会改动被举报的内容；需要删除时，打开帖子后删除。版块版主只看到自己版块的举报。')}>
  <Select
    label={tr('举报状态')}
    bind:value={status}
    options={[
      { value: 'open', label: tr('待处理') },
      { value: 'resolved', label: tr('已处理') },
      { value: 'dismissed', label: tr('已驳回') },
      { value: 'all', label: tr('全部') },
    ]}
  />
</AdminToolbar>

<DataTable
  label={tr('举报|admin')}
  {columns}
  rows={list.items}
  loading={list.loading}
  error={list.error}
  onretry={() => load(false)}
  empty={status === 'open' ? tr('没有待处理的举报。') : tr('没有举报。')}
  more={!!list.cursor}
  onmore={() => load(false)}
>
  {#snippet cell(report, key)}
    {#if key === 'content'}
      <div class="what">
        <span class="kind">{report.comment_id ? tr('回复') : tr('帖子')}</span>
        {#if report.removed}
          <span>{report.title}</span><span class="tag">{tr('已删除')}</span>
        {:else}
          <a href="/f/{report.forum_id}/p/{report.post_id}" onclick={link}>{report.title}</a>
        {/if}
      </div>
      <p class="excerpt">{report.excerpt}</p>
    {:else if key === 'reason'}
      {report.reason}
    {:else if key === 'reporter'}
      {report.reporter.display_name}
    {:else if key === 'time'}
      <span title={fullTime(report.created_at)}>{relativeTime(report.created_at)}</span>
    {:else if key === 'status'}
      <span class="tag" class:open={report.status === 'open'}>{statuses[report.status]}</span>
    {/if}
  {/snippet}
  {#snippet actions(report)}
    {#if report.status === 'open'}
      <button class="icon-btn row" aria-label={tr('已处理')} title={tr('已处理')} onclick={() => close(report, 'resolved')}><Check size={16} /></button>
      <button class="icon-btn row" aria-label={tr('驳回')} title={tr('驳回')} onclick={() => close(report, 'dismissed')}><X size={16} /></button>
    {:else}
      <button class="icon-btn row" aria-label={tr('重新打开')} title={tr('重新打开')} onclick={() => close(report, 'open')}><RotateCcw size={16} /></button>
    {/if}
  {/snippet}
</DataTable>

<style>
  .what {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .what a {
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  .what a:hover {
    text-decoration: underline;
  }

  .kind {
    flex: none;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .excerpt {
    display: -webkit-box;
    margin-top: 2px;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    white-space: nowrap;
  }

  .tag.open {
    background: var(--warning-soft);
    color: var(--warning);
  }
</style>
