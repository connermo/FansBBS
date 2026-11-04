<script>
  import Check from '@lucide/svelte/icons/check'
  import X from '@lucide/svelte/icons/x'
  import AdminToolbar from './AdminToolbar.svelte'
  import Byline from './Byline.svelte'
  import DataTable from './DataTable.svelte'
  import { api } from '../lib/api.js'
  import { loadUnread } from '../lib/feed.svelte.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // What new accounts wrote, waiting for a moderator of its forum.
  let queue = $state({ items: [], loading: true, error: null })
  let busy = $state(null)
  const columns = [
    { key: 'content', label: '内容' },
    { key: 'author', label: '作者', width: '160px' },
    { key: 'time', label: '提交', width: '90px' },
  ]

  async function load() {
    try {
      queue.items = (await api('GET', '/api/v1/review')).items
      queue.error = null
    } catch (err) {
      queue.error = err
    } finally {
      queue.loading = false
    }
  }
  load()

  async function decide(item, action) {
    busy = `${item.kind}:${item.id}`
    try {
      await api('POST', `/api/v1/review/${item.kind}/${item.id}`, { body: { action } })
      queue.items = queue.items.filter((i) => i !== item)
      toast(action === 'approve' ? '已通过，内容已公开' : '已拒绝并删除')
      loadUnread()
    } catch (err) {
      toast(err.message)
    } finally {
      busy = null
    }
  }
</script>

<AdminToolbar
  title="审核"
  description="开启「新用户先审后发」后信任等级为 0 的用户发的内容，以及含有「送审」敏感词的内容，先在这里等待审核，通过后才公开；拒绝即删除。你只会看到自己管理的版块里的内容。"
/>

<DataTable label="待审核" {columns} rows={queue.items} key={(item) => `${item.kind}:${item.id}`} loading={queue.loading} error={queue.error} onretry={load} empty="没有等待审核的内容。">
  {#snippet cell(item, key)}
    {#if key === 'content'}
      <div class="what">
        <span class="kind">{item.kind === 'post' ? '发帖' : '回复'}</span>
        {#if item.reason}<span class="kind why">{item.reason}</span>{/if}
        <a href="/f/{item.post.forum_id}/p/{item.post.id}" onclick={link}>{item.post.title}</a>
      </div>
      <p class="excerpt">{item.excerpt}</p>
    {:else if key === 'author'}
      <Byline {item} />
    {:else if key === 'time'}
      <span title={fullTime(item.created_at)}>{relativeTime(item.created_at)}</span>
    {/if}
  {/snippet}
  {#snippet actions(item)}
    <button class="icon-btn row" aria-label="通过" title="通过" disabled={busy !== null} onclick={() => decide(item, 'approve')}><Check size={16} /></button>
    <button class="icon-btn row danger" aria-label="拒绝" title="拒绝" disabled={busy !== null} onclick={() => decide(item, 'reject')}><X size={16} /></button>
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

  .kind {
    flex: none;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .why {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .excerpt {
    display: -webkit-box;
    margin-top: 2px;
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
    white-space: pre-line;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
  }
</style>
