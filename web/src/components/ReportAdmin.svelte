<script>
  import { untrack } from 'svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  const statuses = { open: '待处理', resolved: '已处理', dismissed: '已驳回' }

  let status = $state('open')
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

<div class="filter">
  <Select
    label="举报状态"
    bind:value={status}
    options={[
      { value: 'open', label: '待处理' },
      { value: 'resolved', label: '已处理' },
      { value: 'dismissed', label: '已驳回' },
      { value: 'all', label: '全部' },
    ]}
  />
  <span class="muted">关闭举报不会改动被举报的内容；需要删除时，打开帖子后删除。</span>
</div>

<ul>
  {#each list.items as report (report.id)}
    <li>
      <div class="main">
        <div class="what">
          <span class="kind">{report.comment_id ? '回复' : '帖子'}</span>
          {#if report.removed}
            <span>{report.title}</span><span class="tag">内容已删除</span>
          {:else}
            <a href="/f/{report.forum_id}/p/{report.post_id}" onclick={link}>{report.title}</a>
          {/if}
          {#if status === 'all'}<span class="tag state">{statuses[report.status]}</span>{/if}
        </div>
        <p class="excerpt">{report.excerpt}</p>
        <p class="reason"><strong>举报原因：</strong>{report.reason}</p>
        <p class="muted">
          {report.reporter.display_name} 举报于 <span title={fullTime(report.created_at)}>{relativeTime(report.created_at)}</span>
        </p>
      </div>
      {#if report.status === 'open'}
        <div class="buttons">
          <button class="btn small primary" onclick={() => close(report, 'resolved')}>已处理</button>
          <button class="btn small" onclick={() => close(report, 'dismissed')}>驳回</button>
        </div>
      {:else}
        <button class="btn small" onclick={() => close(report, 'open')}>重新打开</button>
      {/if}
    </li>
  {/each}
</ul>

{#if list.loading}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if list.error}
  <p class="muted">{list.error.message} <button class="btn small" onclick={() => load(false)}>重试</button></p>
{:else if list.items.length === 0}
  <p class="muted">{status === 'open' ? '没有待处理的举报。' : '没有举报。'}</p>
{:else if list.cursor}
  <button class="btn more" onclick={() => load(false)}>加载更多</button>
{/if}

<style>
  .filter {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-bottom: 12px;
    font-size: 13px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 14px 0;
    border-top: 1px solid var(--border);
  }

  .main {
    flex: 1;
    min-width: 0;
    font-size: 13px;
  }

  .what {
    font-size: 14px;
    font-weight: 600;
  }

  .what a {
    color: var(--text);
  }

  .kind {
    margin-right: 6px;
    color: var(--muted);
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

  .tag.state {
    background: var(--bg);
    color: var(--muted);
  }

  .excerpt {
    margin: 6px 0;
    padding: 6px 10px;
    border-left: 3px solid var(--border);
    background: var(--bg);
    color: var(--muted);
    overflow-wrap: anywhere;
  }

  .reason {
    margin-bottom: 4px;
    overflow-wrap: anywhere;
  }

  .buttons {
    display: flex;
    flex: none;
    gap: 8px;
  }

  .more {
    margin-top: 12px;
  }
</style>
